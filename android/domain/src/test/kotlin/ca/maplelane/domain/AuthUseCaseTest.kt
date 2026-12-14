package ca.maplelane.domain

import ca.maplelane.domain.entities.Account
import ca.maplelane.domain.repositories.AuthRepository
import ca.maplelane.domain.usecases.ChangePasswordUseCase
import ca.maplelane.domain.usecases.RestoreSessionUseCase
import ca.maplelane.domain.usecases.SignInUseCase
import ca.maplelane.domain.usecases.SignUpUseCase
import ca.maplelane.domain.valueobjects.Credentials
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * What the use cases refuse to send.
 *
 * The interesting assertions here are about absence: that a credential the app
 * can already tell is wrong never becomes a request. A round trip spent being
 * told a password is eleven characters is a round trip, a log line at the
 * service, and — on an account near its limit — one of the ten consecutive
 * failures that lock it.
 *
 * A recording fake rather than the `:data` stub, because `:domain` cannot see
 * `:data` and should not want to.
 */
class AuthUseCaseTest {

    private class Recorder(
        private val account: Account = Account("acc", "someone@example.com"),
        private val refreshSucceeds: Boolean = true
    ) : AuthRepository {

        val sent = mutableListOf<Credentials>()
        var passwordChanges = 0
        var refreshes = 0
        var signOuts = 0
        private var signedIn: Account? = null

        override suspend fun signUp(credentials: Credentials): Account {
            sent += credentials
            return account.also { signedIn = it }
        }

        override suspend fun signIn(credentials: Credentials): Account {
            sent += credentials
            return account.also { signedIn = it }
        }

        override suspend fun refresh(): Boolean {
            refreshes++
            if (!refreshSucceeds) {
                signOut()
                return false
            }
            signedIn = account
            return true
        }

        override suspend fun signOut() {
            signOuts++
            signedIn = null
        }

        override suspend fun currentAccount(): Account? = signedIn

        override suspend fun changePassword(currentPassword: String, newPassword: String) {
            passwordChanges++
        }

        override suspend fun linkDriver(driverId: String) = Unit
        override fun onSessionEnded(listener: () -> Unit) = Unit
    }

    @Test
    fun `a short password never reaches the repository`() = runTest {
        val repository = Recorder()

        assertFailsWith<ValidationError.PasswordTooShort> {
            SignInUseCase(repository)("someone@example.com", "short")
        }

        assertTrue(
            repository.sent.isEmpty(),
            "the service is not asked something the app already knows the answer to"
        )
    }

    @Test
    fun `a malformed address never reaches the repository`() = runTest {
        val repository = Recorder()

        assertFailsWith<ValidationError.MalformedEmail> {
            SignUpUseCase(repository)("someone.example.com", "a-very-long-password", "a-very-long-password")
        }

        assertTrue(repository.sent.isEmpty())
    }

    @Test
    fun `two passwords that disagree never reach the repository`() = runTest {
        val repository = Recorder()

        assertFailsWith<ValidationError.PasswordsDoNotMatch> {
            SignUpUseCase(repository)(
                "someone@example.com",
                "a-very-long-password",
                "a-very-long-passwore"
            )
        }

        assertTrue(
            repository.sent.isEmpty(),
            "the service has no confirmation field, so it would have created an " +
                "account around whichever password was typed first"
        )
    }

    @Test
    fun `a good sign-up sends the normalised address`() = runTest {
        val repository = Recorder()

        SignUpUseCase(repository)(
            "  Someone@Example.COM ",
            "a-very-long-password",
            "a-very-long-password"
        )

        assertEquals(1, repository.sent.size)
        assertEquals("someone@example.com", repository.sent.single().email)
    }

    @Test
    fun `restoring a session with nothing stored returns null without a session`() = runTest {
        val repository = Recorder(refreshSucceeds = false)

        val restored = RestoreSessionUseCase(repository)()

        assertNull(restored)
        assertEquals(1, repository.refreshes, "one attempt, not a retry loop")
        assertEquals(
            1, repository.signOuts,
            "a refusal signs out rather than leaving a dead session in place"
        )
    }

    @Test
    fun `restoring a session returns the account when the refresh works`() = runTest {
        val repository = Recorder()

        val restored = RestoreSessionUseCase(repository)()

        assertEquals("someone@example.com", restored?.email)
        assertEquals(1, repository.refreshes)
    }

    @Test
    fun `a new password that is too short is refused before the call`() = runTest {
        val repository = Recorder()

        assertFailsWith<ValidationError.PasswordTooShort> {
            ChangePasswordUseCase(repository)("whatever-the-old-one-was", "short", "short")
        }

        assertEquals(0, repository.passwordChanges)
    }

    @Test
    fun `the current password is not length checked`() = runTest {
        // It is whatever it already is. Refusing to send a password that
        // predates the twelve-character rule would lock somebody out of the
        // one screen that would fix that.
        val repository = Recorder()

        ChangePasswordUseCase(repository)("old", "a-very-long-password", "a-very-long-password")

        assertEquals(1, repository.passwordChanges)
    }
}
