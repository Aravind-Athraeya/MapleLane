package ca.maplelane.data.remote

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL

/**
 * The one place this app talks HTTP.
 *
 * Everything above it sees the repository interfaces, exactly as before. This
 * is the type the domain's ports were always waiting for.
 *
 * `HttpURLConnection` rather than OkHttp or Retrofit: five kinds of request do
 * not justify the dependency, and keeping `:data` free of Android libraries
 * means it stays a plain Kotlin module that tests on the JVM in milliseconds —
 * which is the property the three-module split exists to protect.
 */
class ApiClient(
    private val baseUrl: String = LOCAL_BASE_URL,
    private val json: Json = defaultJson,
    /**
     * Who holds the session, asked for lazily.
     *
     * A provider rather than the object itself because the two depend on each
     * other: the client needs a token to send, and getting a new token is an
     * HTTP call through this client. A lambda breaks that knot at the
     * composition root without a second client or a `lateinit`. Null — the
     * default — is an app with no accounts at all, which is still a supported
     * deployment.
     */
    private val authority: () -> Authority? = { null }
) {

    /**
     * The session, from the client's point of view: a token to present, one
     * chance to replace it, and a way to give up.
     *
     * Declared here rather than in the auth repository so that this file does
     * not depend on anything above it. The implementation lives next to the
     * token store in [SessionAuthority].
     */
    interface Authority {
        /** The access token to present, or null when there is none. */
        suspend fun accessToken(): String?

        /**
         * Replaces the access token, at most once per rotation.
         *
         * [presented] is the token that just drew a 401. An implementation
         * compares it with the current one: if they differ, another call has
         * already refreshed and this one must use that result rather than
         * spending the rotated refresh token a second time.
         *
         * @return true when an access token is now available to retry with.
         */
        suspend fun refreshed(presented: String?): Boolean

        /** Forget everything; the next screen is sign-in. */
        suspend fun signOut()
    }

    /** Why a request did not produce an answer. */
    sealed class Failure(message: String) : Exception(message) {
        /** The server said no, and said why in a way worth showing a driver. */
        class Validation(val reason: String) : Failure(reason)
        object NotFound : Failure("not found")
        class Server(val status: Int) : Failure("server returned $status")
        /** Could not reach the server at all. */
        object Unreachable : Failure("could not reach Maple Lane")
        /** Reached it, could not understand it. */
        class Decoding(val detail: String) : Failure("could not decode: $detail")

        /**
         * 401. Either the credentials do not match or the session is over.
         *
         * Carries the service's own sentence. The contract gives one message
         * for a wrong email and a wrong password alike — telling the two apart
         * tells an attacker which half to keep — so this layer must not
         * elaborate on it.
         */
        class Unauthorized(val reason: String) : Failure(reason)

        /** 409. The email is taken, or that driver belongs to another account. */
        class Conflict(val reason: String) : Failure(reason)

        /**
         * 429. Too many failed attempts; the account is locked for a while.
         *
         * A separate case from [Unauthorized] because the advice differs: a
         * correct password during the lock still fails, so "try again" is
         * wrong and "wait" is right.
         */
        class RateLimited(val reason: String) : Failure(reason)
    }

    suspend fun get(
        path: String,
        query: Map<String, String> = emptyMap(),
        authenticated: Boolean = true
    ): String = authorised("GET", path, query, body = null, authenticated = authenticated)

    suspend fun post(path: String, body: String, authenticated: Boolean = true): String =
        authorised("POST", path, emptyMap(), body, authenticated)

    suspend fun put(path: String, body: String, authenticated: Boolean = true): String =
        authorised("PUT", path, emptyMap(), body, authenticated)

    suspend fun delete(path: String, body: String? = null, authenticated: Boolean = true) {
        authorised("DELETE", path, emptyMap(), body, authenticated)
    }

    /** Decodes a response body into [T]. */
    inline fun <reified T> decode(payload: String): T = try {
        jsonFormat.decodeFromString<T>(payload)
    } catch (error: Exception) {
        throw Failure.Decoding("${T::class.simpleName}: ${error.message}")
    }

    /**
     * One request, one refresh, one retry, then out.
     *
     * Written as a straight line rather than by calling itself again on a 401:
     * recursion here is an infinite loop the first time a service returns 401
     * to a freshly minted token, and the loop would be a battery drain and a
     * log flood before anybody noticed. Two attempts, maximum, always.
     *
     * The second 401 signs out. The contract says "try refresh once, then sign
     * out", and a refresh that succeeded into a token the service still
     * rejects means the session is gone whatever the token store believes.
     */
    private suspend fun authorised(
        method: String,
        path: String,
        query: Map<String, String>,
        body: String?,
        authenticated: Boolean
    ): String {
        val session = if (authenticated) authority() else null
        if (session == null) return request(method, path, query, body, token = null)

        val presented = session.accessToken()
        try {
            return request(method, path, query, body, presented)
        } catch (expired: Failure.Unauthorized) {
            // The authority decides whether there is anything to refresh with.
            // Sign-in and sign-up do not come through here at all — they pass
            // `authenticated = false` — so a 401 reaching this point is a
            // session that has expired or been revoked, not a wrong password.
            if (!session.refreshed(presented)) {
                session.signOut()
                throw expired
            }

            return try {
                request(method, path, query, body, session.accessToken())
            } catch (again: Failure.Unauthorized) {
                session.signOut()
                throw again
            }
        }
    }

    @Suppress("TooGenericExceptionCaught")
    private suspend fun request(
        method: String,
        path: String,
        query: Map<String, String>,
        body: String?,
        token: String?
    ): String = withContext(Dispatchers.IO) {
        val suffix = if (query.isEmpty()) "" else
            "?" + query.entries.joinToString("&") { "${it.key}=${it.value}" }

        val connection = try {
            (URL("$baseUrl/$path$suffix").openConnection() as HttpURLConnection)
        } catch (error: IOException) {
            throw Failure.Unreachable
        }

        try {
            connection.requestMethod = method
            connection.connectTimeout = TIMEOUT_MILLIS
            connection.readTimeout = TIMEOUT_MILLIS
            connection.setRequestProperty("Accept", "application/json")

            // The header, and the only place it is ever written. A bearer
            // token in a query string would end up in the service's access log
            // and in any proxy between here and it, which is why it goes here
            // and why nothing in this app builds a URL out of one.
            if (token != null) {
                connection.setRequestProperty("Authorization", "Bearer $token")
            }

            if (body != null) {
                connection.doOutput = true
                connection.setRequestProperty("Content-Type", "application/json")
                connection.outputStream.use { it.write(body.toByteArray()) }
            }

            val status = try {
                connection.responseCode
            } catch (error: IOException) {
                throw Failure.Unreachable
            }

            when {
                status in 200..299 ->
                    // 204 has no body at all, and reading one would throw
                    // rather than return the empty string a caller expects.
                    if (status == HttpURLConnection.HTTP_NO_CONTENT) ""
                    else connection.inputStream.bufferedReader().use { it.readText() }

                status == HttpURLConnection.HTTP_NOT_FOUND -> throw Failure.NotFound

                // 422: the JSON parsed fine, it just does not describe a real
                // driver. The service explains why in a sentence meant for a
                // driver, so pass it through rather than inventing our own copy.
                status == STATUS_UNPROCESSABLE ->
                    throw Failure.Validation(
                        messageFrom(connection.errorBody(), FALLBACK_VALIDATION)
                    )

                status == HttpURLConnection.HTTP_UNAUTHORIZED ->
                    throw Failure.Unauthorized(
                        messageFrom(connection.errorBody(), FALLBACK_UNAUTHORIZED)
                    )

                status == HttpURLConnection.HTTP_CONFLICT ->
                    throw Failure.Conflict(
                        messageFrom(connection.errorBody(), FALLBACK_CONFLICT)
                    )

                status == STATUS_TOO_MANY_REQUESTS ->
                    throw Failure.RateLimited(
                        messageFrom(connection.errorBody(), FALLBACK_RATE_LIMITED)
                    )

                else -> throw Failure.Server(status)
            }
        } finally {
            connection.disconnect()
        }
    }

    private fun HttpURLConnection.errorBody(): String =
        errorStream?.bufferedReader()?.use { it.readText() }.orEmpty()

    /**
     * The service's own sentence, or ours when it did not send one.
     *
     * Its wording wins wherever it exists. These fallbacks only cover a service
     * that answered with a bare status and no envelope, which in practice means
     * something in front of it answered instead.
     */
    private fun messageFrom(payload: String, fallback: String): String = runCatching {
        json.decodeFromString<ErrorEnvelope>(payload).message
    }.getOrDefault(fallback)

    companion object {
        /**
         * Where the service lives during development.
         *
         * 10.0.2.2 is the host machine as seen from the Android emulator;
         * localhost inside the emulator is the emulator itself. On a physical
         * device this has to become the Mac's LAN address, which is one more
         * reason it is a single constant and not sprinkled through the app.
         */
        const val LOCAL_BASE_URL = "http://10.0.2.2:8080/api/v1"

        private const val TIMEOUT_MILLIS = 10_000
        private const val STATUS_UNPROCESSABLE = 422
        private const val STATUS_TOO_MANY_REQUESTS = 429

        private const val FALLBACK_VALIDATION = "Those answers do not describe a real driver."
        private const val FALLBACK_UNAUTHORIZED = "That email and password do not match."
        private const val FALLBACK_CONFLICT = "That is already taken."
        private const val FALLBACK_RATE_LIMITED =
            "Too many attempts. Wait fifteen minutes and try again."

        val defaultJson = Json {
            ignoreUnknownKeys = true
            coerceInputValues = true
        }

        /** Exposed for the inline [decode]. */
        val jsonFormat: Json get() = defaultJson
    }
}
