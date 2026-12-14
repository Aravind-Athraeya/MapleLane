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
 * The three rules a sign-up enforces before anything is sent, and the one it
 * cannot.
 *
 * The confirmation box carries the most weight here. The service has no such
 * field — the contract's body is an email and a password — so a mismatch that
 * escapes this screen creates an account whose password is not the one the
 * person believes they chose, and they find out at their next sign-in, by which
 * point there is no password reset to help them.
 */
class SignUpStateTest {

    private fun state(failure: ApiClient.Failure? = null): Pair<SignUpState, StubAuthRepository> {
        val repository = StubAuthRepository(failure = failure)
        return SignUpState(AppDependencies.stubbed(authRepository = repository)) to repository
    }

    @Test
    fun `the two passwords must match before anything is sent`() = runTest {
        val (state, repository) = state()
        state.email = "someone@example.com"
        state.password = "a-very-long-password"
        state.confirmation = "a-very-long-passwore"

        state.submit()

        assertTrue(
            repository.attempts.isEmpty(),
            "the service would have created the account around the first of the two"
        )
        assertEquals("Those two passwords are not the same.", state.errorMessage)
        assertNull(state.account)
    }

    @Test
    fun `a short password is refused before any network call`() = runTest {
        val (state, repository) = state()
        state.email = "someone@example.com"
        state.password = "elevenchars"
        state.confirmation = "elevenchars"

        state.submit()

        assertTrue(repository.attempts.isEmpty())
        assertEquals("A password needs at least 12 characters.", state.errorMessage)
    }

    @Test
    fun `a malformed address is refused before any network call`() = runTest {
        val (state, repository) = state()
        state.email = "someone@example"
        state.password = "a-very-long-password"
        state.confirmation = "a-very-long-password"

        state.submit()

        assertTrue(repository.attempts.isEmpty())
        assertEquals("That does not look like an email address.", state.errorMessage)
    }

    @Test
    fun `the mismatch message waits until the second box has caught up`() {
        val (state, _) = state()
        state.password = "a-very-long-password"

        state.confirmation = "a-very"
        assertNull(
            state.confirmationProblem,
            "shouting mismatch at every keystroke trains a person to ignore it, " +
                "and the one time it matters they will"
        )

        state.confirmation = "a-very-long-passwore"
        assertNotNull(state.confirmationProblem, "same length, different password: now say so")
    }

    @Test
    fun `the submit button is dead until all three boxes agree`() {
        val (state, _) = state()
        state.email = "someone@example.com"
        state.password = "a-very-long-password"

        assertFalse(state.canSubmit, "an empty confirmation is not a confirmation")

        state.confirmation = "a-very-long-password"
        assertTrue(state.canSubmit)
    }

    @Test
    fun `an already-registered address is reported in the service's words`() = runTest {
        // The one thing this screen cannot know in advance. It comes back as a
        // 409 and is shown as-is.
        val (state, _) = state(ApiClient.Failure.Conflict("That email is already registered."))
        state.email = "someone@example.com"
        state.password = "a-very-long-password"
        state.confirmation = "a-very-long-password"

        state.submit()

        assertEquals("That email is already registered.", state.errorMessage)
        assertNull(state.account)
    }

    @Test
    fun `a successful sign-up yields an account with no driver attached`() = runTest {
        val (state, _) = state()
        state.email = "someone@example.com"
        state.password = "a-very-long-password"
        state.confirmation = "a-very-long-password"

        state.submit()

        val account = state.account
        assertNotNull(account)
        assertNull(
            account.driverId,
            "an account is not a driver: the link is nullable and starts null"
        )
        assertEquals("", state.password)
        assertEquals("", state.confirmation)
        assertFalse(state.isSubmitting)
    }
}
