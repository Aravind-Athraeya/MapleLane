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
    private val json: Json = defaultJson
) {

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
    }

    suspend fun get(path: String, query: Map<String, String> = emptyMap()): String =
        request("GET", path, query, body = null)

    suspend fun post(path: String, body: String): String =
        request("POST", path, emptyMap(), body)

    suspend fun put(path: String, body: String): String =
        request("PUT", path, emptyMap(), body)

    suspend fun delete(path: String) {
        request("DELETE", path, emptyMap(), body = null)
    }

    /** Decodes a response body into [T]. */
    inline fun <reified T> decode(payload: String): T = try {
        jsonFormat.decodeFromString<T>(payload)
    } catch (error: Exception) {
        throw Failure.Decoding("${T::class.simpleName}: ${error.message}")
    }

    @Suppress("TooGenericExceptionCaught")
    private suspend fun request(
        method: String,
        path: String,
        query: Map<String, String>,
        body: String?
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
                    connection.inputStream.bufferedReader().use { it.readText() }

                status == HttpURLConnection.HTTP_NOT_FOUND -> throw Failure.NotFound

                // 422: the JSON parsed fine, it just does not describe a real
                // driver. The service explains why in a sentence meant for a
                // driver, so pass it through rather than inventing our own copy.
                status == STATUS_UNPROCESSABLE -> {
                    val errorBody = connection.errorStream
                        ?.bufferedReader()?.use { it.readText() }.orEmpty()
                    throw Failure.Validation(messageFrom(errorBody))
                }

                else -> throw Failure.Server(status)
            }
        } finally {
            connection.disconnect()
        }
    }

    private fun messageFrom(payload: String): String = runCatching {
        json.decodeFromString<ErrorEnvelope>(payload).message
    }.getOrDefault("Those answers do not describe a real driver.")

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

        val defaultJson = Json {
            ignoreUnknownKeys = true
            coerceInputValues = true
        }

        /** Exposed for the inline [decode]. */
        val jsonFormat: Json get() = defaultJson
    }
}
