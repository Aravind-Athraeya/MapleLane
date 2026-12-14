package ca.maplelane.app.presentation.auth

import ca.maplelane.app.AppDependencies
import ca.maplelane.data.remote.ApiClient
import ca.maplelane.data.stub.StubAuthRepository
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * What the sign-in screen refuses to send, and what it says when the service
 * refuses instead.
 *
 * The division of labour is the one Profile already keeps: local checks save a
 * round trip and decide nothing, and the service's wording is shown rather than
 * improved upon. Both halves are worth pinning, because both are easy to get
 * wrong in a way nobody notices — a helpful "wrong password" message is a
 * security bug, and a client-side rule that is stricter than the service's is a
 * person who cannot sign in to an account that exists.
 */
class SignInStateTest {

    private fun state(failure: ApiClient.Failure? = null): Pair<SignInState, StubAuthRepository> {
        val repository = StubAuthRepository(failure = failure)
        return SignInState(AppDependencies.stubbed(authRepository = repository)) to repository
    }

    @Test
    fun `a short password is refused before any network call`() = runTest {
        val (state, repository) = state()
        state.email = "someone@example.com"
        state.password = "elevenchars"

        state.submit()

        assertTrue(
            repository.attempts.isEmpty(),
            "a round trip to be told what the app already knows is a wasted " +
                "second and one of the ten failures that lock an account"
        )
        assertEquals("A password needs at least 12 characters.", state.errorMessage)
        assertNull(state.account)
    }

    @Test
    fun `a malformed address is refused before any network call`() = runTest {
        val (state, repository) = state()
        state.email = "someone.example.com"
        state.password = "a-very-long-password"

        state.submit()

        assertTrue(repository.attempts.isEmpty())
        assertEquals("That does not look like an email address.", state.errorMessage)
    }

    @Test
    fun `the submit button is dead until both boxes are plausible`() {
        val (state, _) = state()
        assertFalse(state.canSubmit, "an empty form submits nothing")

        state.email = "someone@example.com"
        assertFalse(state.canSubmit, "an address alone is not a sign-in")

        state.password = "elevenchars"
        assertFalse(state.canSubmit, "eleven characters is one short")

        state.password = "twelvechars!"
        assertTrue(state.canSubmit)
    }

    @Test
    fun `nothing is said about a box nobody has typed in yet`() {
        val (state, _) = state()

        assertNull(state.emailProblem, "an empty address is not yet a malformed one")
        assertNull(state.passwordProblem)

        state.email = "someone@"
        assertNotNull(state.emailProblem, "once there is something to judge, judge it")
    }

    @Test
    fun `a failed sign-in surfaces the service's own wording`() = runTest {
        // One sentence for a wrong email and a wrong password alike. The
        // service chose that deliberately — telling the two apart tells an
        // attacker which half to keep — and this layer must not elaborate.
        val (state, _) = state(
            ApiClient.Failure.Unauthorized("That email and password do not match.")
        )
        state.email = "someone@example.com"
        state.password = "a-very-long-password"

        state.submit()

        assertEquals("That email and password do not match.", state.errorMessage)
        assertNull(state.account)
    }

    @Test
    fun `a locked account is told to wait rather than to try again`() = runTest {
        val (state, _) = state(
            ApiClient.Failure.RateLimited("Too many attempts. Try again in 15 minutes.")
        )
        state.email = "someone@example.com"
        state.password = "a-very-long-password"

        state.submit()

        assertEquals(
            "Too many attempts. Try again in 15 minutes.", state.errorMessage,
            "a correct password during the lock still fails, so 'check your " +
                "password' would be actively misleading"
        )
    }

    @Test
    fun `an unreachable service says so rather than blaming the password`() = runTest {
        val (state, _) = state(ApiClient.Failure.Unreachable)
        state.email = "someone@example.com"
        state.password = "a-very-long-password"

        state.submit()

        assertEquals("could not reach Maple Lane", state.errorMessage)
    }

    @Test
    fun `a successful sign-in yields the account and drops the password`() = runTest {
        val (state, repository) = state()
        state.email = "  Someone@Example.COM "
        state.password = "a-very-long-password"

        state.submit()

        assertNotNull(state.account)
        assertEquals(
            "someone@example.com", repository.attempts.single().email,
            "normalised on the way out, so capitals in a keyboard's first letter " +
                "do not become a second account"
        )
        assertEquals("", state.password, "not kept a moment longer than the call needed it")
        assertFalse(state.isSubmitting, "the button comes back")
    }

    @Test
    fun `a failure leaves the button usable rather than stuck`() = runTest {
        // A thrown failure must not leave `isSubmitting` true: the screen would
        // then show a disabled button for the rest of the session, which reads
        // as a broken app rather than a failed sign-in.
        val (state, _) = state(ApiClient.Failure.Unreachable)
        state.email = "someone@example.com"
        state.password = "a-very-long-password"

        state.submit()

        assertFalse(state.isSubmitting)
        assertTrue(state.canSubmit, "the password is still there to try again with")
    }
}
