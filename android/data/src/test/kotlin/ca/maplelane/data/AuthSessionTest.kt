package ca.maplelane.data

import ca.maplelane.data.remote.AuthenticatedApi
import ca.maplelane.data.remote.ApiClient
import ca.maplelane.data.remote.InMemoryTokenStore
import ca.maplelane.domain.valueobjects.Credentials
import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.test.runTest
import java.net.InetSocketAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * The session machinery, against a real HTTP server.
 *
 * A real one — `com.sun.net.httpserver`, which ships with the JDK — rather than
 * a mock client, because the behaviour under test *is* the HTTP behaviour: that
 * a bearer header is actually written, that a 401 actually comes back as
 * [ApiClient.Failure.Unauthorized], and above all that two requests racing on
 * the same expired token produce exactly one refresh. A test double for the
 * client would assert that this file agrees with itself, and the race would be
 * simulated rather than run. This costs no dependency: the whole point of
 * `HttpURLConnection` over OkHttp was that `:data` stays a plain Kotlin module,
 * and the JDK's own server keeps that promise on the test side too.
 */
class AuthSessionTest {

    private val server: HttpServer =
        HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0).apply {
            // Several threads, deliberately: a single-threaded executor would
            // serialise the concurrent case and the race would never happen.
            executor = Executors.newFixedThreadPool(4)
            start()
        }

    private val baseUrl get() = "http://127.0.0.1:${server.address.port}/api/v1"

    @AfterTest
    fun stop() = server.stop(0)

    private fun onRequest(path: String, handler: (HttpExchange) -> Unit) {
        server.createContext("/api/v1/$path") { exchange ->
            try {
                handler(exchange)
            } finally {
                exchange.close()
            }
        }
    }

    private fun HttpExchange.reply(status: Int, body: String) {
        val bytes = body.toByteArray()
        sendResponseHeaders(status, bytes.size.toLong())
        responseBody.use { it.write(bytes) }
    }

    private fun session(access: String, refresh: String) = """
        {"account_id": "acc-1", "driver_id": null,
         "access_token": "$access", "refresh_token": "$refresh",
         "expires_at": "2026-12-14T12:00:00Z"}
    """.trimIndent()

    private val credentials = Credentials("someone@example.com", "a-very-long-password")

    // MARK: The bearer header

    @Test
    fun `the access token travels as a bearer header and never in the URL`() = runTest {
        val tokens = InMemoryTokenStore()
        val api = AuthenticatedApi(baseUrl, tokens)
        var seenHeader: String? = null
        var seenQuery: String? = null

        onRequest("sessions") { it.reply(200, session("access-1", "refresh-1")) }
        onRequest("accounts/me") { exchange ->
            seenHeader = exchange.requestHeaders.getFirst("Authorization")
            seenQuery = exchange.requestURI.query
            exchange.reply(
                200,
                """{"account_id": "acc-1", "email": "someone@example.com", "driver_id": null}"""
            )
        }

        api.authRepository.signIn(credentials)
        api.client.get("accounts/me")

        assertEquals("Bearer access-1", seenHeader)
        assertNull(seenQuery, "a token in a query string ends up in every access log between here and there")
    }

    // MARK: One refresh, one retry

    @Test
    fun `a 401 is refreshed once and the call retried`() = runTest {
        val tokens = InMemoryTokenStore()
        val api = AuthenticatedApi(baseUrl, tokens)
        val refreshes = AtomicInteger()
        val attempts = AtomicInteger()

        onRequest("sessions") { it.reply(200, session("stale", "refresh-1")) }
        onRequest("sessions/refresh") {
            refreshes.incrementAndGet()
            it.reply(200, session("fresh", "refresh-2"))
        }
        onRequest("hotspots") { exchange ->
            attempts.incrementAndGet()
            if (exchange.requestHeaders.getFirst("Authorization") == "Bearer fresh") {
                exchange.reply(200, "[]")
            } else {
                exchange.reply(401, """{"code": "unauthorized", "message": "token expired"}""")
            }
        }

        api.authRepository.signIn(credentials)
        val body = api.client.get("hotspots")

        assertEquals("[]", body, "the call succeeds on the retry rather than failing")
        assertEquals(1, refreshes.get())
        assertEquals(2, attempts.get(), "one attempt, one retry, and no more")
        assertEquals(
            "refresh-2", tokens.refreshToken(),
            "the rotated token replaces the spent one; keeping the old one would " +
                "mean the next refresh presents something the service has revoked"
        )
    }

    @Test
    fun `a second 401 after a successful refresh gives up rather than looping`() = runTest {
        val tokens = InMemoryTokenStore()
        val api = AuthenticatedApi(baseUrl, tokens)
        val refreshes = AtomicInteger()
        val attempts = AtomicInteger()

        onRequest("sessions") { it.reply(200, session("stale", "refresh-1")) }
        onRequest("sessions/refresh") {
            refreshes.incrementAndGet()
            it.reply(200, session("also-stale", "refresh-2"))
        }
        // A service that refuses every token, however fresh. Without a hard
        // stop this is an infinite loop that drains a battery and floods a log.
        onRequest("hotspots") { exchange ->
            attempts.incrementAndGet()
            exchange.reply(401, """{"code": "unauthorized", "message": "token expired"}""")
        }

        api.authRepository.signIn(credentials)
        assertFailsWith<ApiClient.Failure.Unauthorized> { api.client.get("hotspots") }

        assertEquals(1, refreshes.get(), "exactly one refresh, never a second")
        assertEquals(2, attempts.get(), "exactly two attempts, never a third")
        assertNull(tokens.refreshToken(), "giving up means signing out, not retrying")
    }

    // MARK: The race

    @Test
    fun `two concurrent 401s cause exactly one refresh`() = runTest {
        val tokens = InMemoryTokenStore()
        val api = AuthenticatedApi(baseUrl, tokens)
        val refreshes = AtomicInteger()

        // Both calls must be in flight with the *same* stale token before
        // either is answered, otherwise the second would pick up the refreshed
        // token on its way out and the race would not happen. The latch holds
        // the first two requests until both have arrived.
        val bothArrived = CountDownLatch(2)
        val staleAttempts = AtomicInteger()

        onRequest("sessions") { it.reply(200, session("stale", "refresh-1")) }
        onRequest("sessions/refresh") { exchange ->
            refreshes.incrementAndGet()
            val presented = exchange.requestBody.bufferedReader().readText()
            // Rotation: the service revokes the presented token as it issues
            // the new one, so presenting "refresh-1" twice must fail the second
            // time. This is what makes a double refresh a signed-out user and
            // not merely a wasted request.
            if (presented.contains("refresh-1")) {
                exchange.reply(200, session("fresh", "refresh-2"))
            } else {
                exchange.reply(401, """{"code": "unauthorized", "message": "already revoked"}""")
            }
        }
        onRequest("hotspots") { exchange ->
            val token = exchange.requestHeaders.getFirst("Authorization")
            if (token == "Bearer stale") {
                staleAttempts.incrementAndGet()
                bothArrived.countDown()
                bothArrived.await(5, TimeUnit.SECONDS)
                exchange.reply(401, """{"code": "unauthorized", "message": "token expired"}""")
            } else {
                exchange.reply(200, "[]")
            }
        }

        api.authRepository.signIn(credentials)

        val bodies = listOf(
            async { api.client.get("hotspots") },
            async { api.client.get("hotspots") }
        ).awaitAll()

        assertEquals(listOf("[]", "[]"), bodies, "both calls succeed")
        assertEquals(
            2, staleAttempts.get(),
            "both calls really were in flight on the same dead token — without " +
                "this the test could pass by never racing at all"
        )
        assertEquals(
            1, refreshes.get(),
            "the second caller used the first caller's result. Two refreshes " +
                "would have presented a rotated token and signed a working " +
                "session out"
        )
        assertEquals("refresh-2", tokens.refreshToken())
    }

    // MARK: Giving up

    @Test
    fun `a refused refresh signs the user out rather than looping`() = runTest {
        val tokens = InMemoryTokenStore()
        val api = AuthenticatedApi(baseUrl, tokens)
        val refreshes = AtomicInteger()
        val attempts = AtomicInteger()
        var endedCount = 0
        api.authRepository.onSessionEnded { endedCount++ }

        onRequest("sessions") { it.reply(200, session("stale", "refresh-1")) }
        onRequest("sessions/refresh") {
            refreshes.incrementAndGet()
            it.reply(401, """{"code": "unauthorized", "message": "already revoked"}""")
        }
        onRequest("hotspots") { exchange ->
            attempts.incrementAndGet()
            exchange.reply(401, """{"code": "unauthorized", "message": "token expired"}""")
        }

        api.authRepository.signIn(credentials)
        assertFailsWith<ApiClient.Failure.Unauthorized> { api.client.get("hotspots") }

        assertEquals(1, refreshes.get())
        assertEquals(1, attempts.get(), "no retry: there is nothing to retry with")
        assertNull(tokens.refreshToken(), "a dead refresh token is not kept")
        assertNull(tokens.accessToken())
        assertEquals(
            1, endedCount,
            "the shell is told once, so it can show sign-in rather than stale data"
        )
    }

    @Test
    fun `an unreachable service does not sign anybody out`() = runTest {
        val tokens = InMemoryTokenStore()
        val api = AuthenticatedApi(baseUrl, tokens)

        onRequest("sessions") { it.reply(200, session("access-1", "refresh-1")) }
        api.authRepository.signIn(credentials)

        // Nothing is listening on this port any more.
        server.stop(0)

        assertEquals(false, api.authRepository.refresh())
        assertEquals(
            "refresh-1", tokens.refreshToken(),
            "the token may well still be good; the network being down is not a " +
                "reason to make somebody sign in again"
        )
    }

    // MARK: What the service said

    @Test
    fun `a refused sign-in carries the service's own sentence`() = runTest {
        val api = AuthenticatedApi(baseUrl, InMemoryTokenStore())

        onRequest("sessions") {
            it.reply(
                401,
                """{"code": "unauthorized", "message": "That email and password do not match."}"""
            )
        }

        val failure = assertFailsWith<ApiClient.Failure.Unauthorized> {
            api.authRepository.signIn(credentials)
        }

        assertEquals(
            "That email and password do not match.", failure.reason,
            "one message for a wrong email and a wrong password alike, chosen by " +
                "the service so an attacker cannot learn which half to keep"
        )
    }

    @Test
    fun `an already-registered email comes back as a conflict`() = runTest {
        val api = AuthenticatedApi(baseUrl, InMemoryTokenStore())

        onRequest("accounts") {
            it.reply(
                409,
                """{"code": "conflict", "message": "That email is already registered."}"""
            )
        }

        val failure = assertFailsWith<ApiClient.Failure.Conflict> {
            api.authRepository.signUp(credentials)
        }

        assertEquals("That email is already registered.", failure.reason)
    }

    @Test
    fun `a locked account is rate limited rather than unauthorised`() = runTest {
        val api = AuthenticatedApi(baseUrl, InMemoryTokenStore())

        onRequest("sessions") {
            it.reply(
                429,
                """{"code": "rate_limited", "message": "Too many attempts. Try again in 15 minutes."}"""
            )
        }

        // A separate case because the advice differs: during the lock a correct
        // password still fails, so "check your password" would be wrong.
        val failure = assertFailsWith<ApiClient.Failure.RateLimited> {
            api.authRepository.signIn(credentials)
        }

        assertEquals("Too many attempts. Try again in 15 minutes.", failure.reason)
    }

    @Test
    fun `signing in stores both tokens and signing out forgets them`() = runTest {
        val tokens = InMemoryTokenStore()
        val api = AuthenticatedApi(baseUrl, tokens)

        onRequest("sessions") { it.reply(200, session("access-1", "refresh-1")) }

        val account = api.authRepository.signIn(credentials)
        assertEquals("acc-1", account.id)
        assertEquals("someone@example.com", account.email)
        assertEquals("access-1", tokens.accessToken())
        assertEquals("refresh-1", tokens.refreshToken())

        api.authRepository.signOut()

        assertNull(tokens.accessToken())
        assertNull(tokens.refreshToken())
        assertNull(api.authRepository.currentAccount())
    }

    @Test
    fun `an anonymous deployment sends no header and never tries to refresh`() = runTest {
        // MAPLELANE_AUTH_MODE=off, which is how this app is developed: no
        // account has ever been created, so there is no token to attach and
        // nothing to refresh. The calls must simply work.
        val client = ApiClient(baseUrl)
        var seenHeader: String? = "unset"

        onRequest("hotspots") { exchange ->
            seenHeader = exchange.requestHeaders.getFirst("Authorization")
            exchange.reply(200, "[]")
        }

        assertEquals("[]", client.get("hotspots"))
        assertNull(seenHeader)
    }

    @Test
    fun `a 204 is an empty body rather than a failure`() = runTest {
        // DELETE /sessions and PUT /accounts/me/password both answer 204, and
        // reading a body that is not there throws rather than returning "".
        val client = ApiClient(baseUrl)
        onRequest("sessions") { it.sendResponseHeaders(204, -1) }

        assertTrue(client.get("sessions").isEmpty())
    }
}
