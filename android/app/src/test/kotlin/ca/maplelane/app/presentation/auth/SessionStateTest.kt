package ca.maplelane.app.presentation.auth

import ca.maplelane.app.AppDependencies
import ca.maplelane.data.remote.ApiClient
import ca.maplelane.data.stub.StubAuthRepository
import ca.maplelane.data.stub.StubClientConfigRepository
import ca.maplelane.data.stub.StubData
import ca.maplelane.domain.valueobjects.ClientConfig
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * Which screen an unauthenticated driver sees.
 *
 * The rule this protects is the one that is easiest to break while everything
 * still compiles: `MAPLELANE_AUTH_MODE=off` must keep working. The app has run
 * without accounts since v0.1.0, every developer runs it that way, and a build
 * that demands a sign-in against a service that does not issue sessions is a
 * build nobody can use. Hence two independent questions — does this deployment
 * want accounts, and does this phone have a session — and a gate that only
 * blocks when the answer to the first is yes.
 */
class SessionStateTest {

    private fun state(
        accountsRequired: Boolean = false,
        storedSession: Boolean = false,
        configFails: Boolean = false
    ): Pair<SessionState, StubAuthRepository> {
        val auth = StubAuthRepository(hasStoredSession = storedSession)
        val dependencies = AppDependencies.stubbed(
            authRepository = auth,
            clientConfigRepository = if (configFails) {
                FailingClientConfigRepository
            } else {
                StubClientConfigRepository(
                    ClientConfig.FALLBACK.copy(accountsRequired = accountsRequired)
                )
            }
        )
        return SessionState(dependencies) to auth
    }

    /** A deployment that cannot be reached at all. */
    private object FailingClientConfigRepository :
        ca.maplelane.domain.repositories.ClientConfigRepository {
        override suspend fun current(): ClientConfig = throw ApiClient.Failure.Unreachable
    }

    @Test
    fun `with accounts switched off a driver with no session goes straight to the app`() =
        runTest {
            val (state, _) = state(accountsRequired = false)

            state.restore()

            assertEquals(SessionState.Status.SignedOut, state.status)
            assertTrue(state.showsApp, "this is how the app is developed, and it must keep working")
            assertFalse(state.showsAuthentication)
        }

    @Test
    fun `with accounts required a driver with no session sees sign-in`() = runTest {
        val (state, _) = state(accountsRequired = true)

        state.restore()

        assertTrue(state.showsAuthentication)
        assertFalse(state.showsApp)
    }

    @Test
    fun `a stored session is restored without anybody signing in`() = runTest {
        val (state, auth) = state(accountsRequired = true, storedSession = true)

        state.restore()

        assertEquals(SessionState.Status.SignedIn, state.status)
        assertEquals(StubData.account.email, state.account?.email)
        assertTrue(state.showsApp, "signing in reaches the same RootScreen as before")
        assertEquals(1, auth.refreshCount, "one attempt on launch, not a retry loop")
    }

    @Test
    fun `a refused refresh on launch leaves the driver signed out, not looping`() = runTest {
        // No stored session, so the refresh is refused. The stub signs out
        // rather than retrying, which is the behaviour the real repository has
        // and the one a loop would quietly replace.
        val (state, auth) = state(accountsRequired = true, storedSession = false)

        state.restore()

        assertEquals(SessionState.Status.SignedOut, state.status)
        assertNull(state.account)
        assertEquals(1, auth.refreshCount)
        assertTrue(auth.signedOut)
    }

    @Test
    fun `an unreachable service does not start demanding an account`() = runTest {
        // Falling back to "required" would show a sign-in screen that cannot
        // possibly succeed, which is worse than the offline app the other
        // screens already know how to be.
        val (state, _) = state(configFails = true)

        state.restore()

        assertFalse(state.accountsRequired)
        assertTrue(state.showsApp)
    }

    @Test
    fun `a signed-out driver can still ask for sign-in when it is optional`() = runTest {
        val (state, _) = state(accountsRequired = false)
        state.restore()
        assertTrue(state.showsApp)

        state.askToSignIn()

        assertTrue(
            state.showsAuthentication,
            "otherwise the flow is unreachable in the only mode anybody runs"
        )
        assertFalse(state.showsApp)
    }

    @Test
    fun `signing in closes the gate behind itself`() = runTest {
        val (state, _) = state(accountsRequired = true)
        state.restore()
        state.showSignUp()
        assertTrue(state.isCreatingAccount)

        state.signedIn(StubData.account)

        assertEquals(SessionState.Status.SignedIn, state.status)
        assertTrue(state.showsApp)
        assertFalse(state.isCreatingAccount, "the sign-up screen does not linger behind the app")
    }

    @Test
    fun `a session ended by the service puts the driver back at sign-in`() = runTest {
        val (state, auth) = state(accountsRequired = true, storedSession = true)
        state.restore()
        assertEquals(SessionState.Status.SignedIn, state.status)

        // What a refused refresh does from under a screen that was mid-call.
        auth.signOut()

        assertEquals(SessionState.Status.SignedOut, state.status)
        assertNull(state.account)
        assertTrue(state.showsAuthentication)
    }

    @Test
    fun `signing out with accounts optional returns to the app rather than a wall`() = runTest {
        val (state, _) = state(accountsRequired = false, storedSession = true)
        state.restore()
        assertEquals(SessionState.Status.SignedIn, state.status)

        state.signOut()

        assertEquals(SessionState.Status.SignedOut, state.status)
        assertTrue(state.showsApp, "the deployment never wanted an account in the first place")
    }
}
