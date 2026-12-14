package ca.maplelane.domain.usecases

import ca.maplelane.domain.ValidationError
import ca.maplelane.domain.entities.Account
import ca.maplelane.domain.repositories.AuthRepository
import ca.maplelane.domain.valueobjects.Credentials

/**
 * Registers an account from what a form holds.
 *
 * The confirmation box is checked here rather than in the screen, for the same
 * reason the licence-class contradiction lives in [Credentials] rather than in
 * Profile: it is a rule about credentials, not a rule about Compose, and a rule
 * in a screen is a rule the next screen forgets. The service never sees the
 * confirmation at all — it is a typo guard, not a credential.
 */
class SignUpUseCase(private val repository: AuthRepository) {

    /** @throws ValidationError when the address, the length or the match fails. */
    suspend operator fun invoke(
        email: String,
        password: String,
        confirmation: String
    ): Account {
        Credentials.confirmationProblem(password, confirmation)?.let { throw it }
        // Constructing these is the email and length check; it throws before
        // anything reaches the network, which is the whole point of doing it.
        return repository.signUp(
            Credentials(Credentials.normalisedEmail(email), password)
        )
    }
}

/**
 * Exchanges an email and password for a session.
 *
 * The local checks still run, but note what they are for: saving a round trip
 * and a vague error, not deciding anything. A password of the right length and
 * an address of the right shape prove nothing — only the service knows whether
 * the pair matches, and it answers with one message for both halves being wrong
 * on purpose.
 */
class SignInUseCase(private val repository: AuthRepository) {

    /** @throws ValidationError when the address or the length fails locally. */
    suspend operator fun invoke(email: String, password: String): Account =
        repository.signIn(Credentials(Credentials.normalisedEmail(email), password))
}

/**
 * Brings a session back on launch from the stored refresh token.
 *
 * Returns null when there is nothing to restore, which is the ordinary state on
 * a first run and after a sign-out — not a failure to report.
 */
class RestoreSessionUseCase(private val repository: AuthRepository) {
    suspend operator fun invoke(): Account? =
        if (repository.refresh()) repository.currentAccount() else null
}

class SignOutUseCase(private val repository: AuthRepository) {
    suspend operator fun invoke() = repository.signOut()
}

class CurrentAccountUseCase(private val repository: AuthRepository) {
    suspend operator fun invoke(): Account? = repository.currentAccount()
}

/**
 * Changes the password, having first checked the new one is long enough.
 *
 * The current password is not length-checked: it is whatever it already is, and
 * refusing to send it because it predates the twelve-character rule would lock
 * somebody out of the very screen that would fix that.
 */
class ChangePasswordUseCase(private val repository: AuthRepository) {

    /** @throws ValidationError when the new password is too short or mistyped. */
    suspend operator fun invoke(
        currentPassword: String,
        newPassword: String,
        confirmation: String
    ) {
        Credentials.passwordProblem(newPassword)?.let { throw it }
        Credentials.confirmationProblem(newPassword, confirmation)?.let { throw it }
        repository.changePassword(currentPassword, newPassword)
    }
}

/** Attaches this phone's driver profile to the signed-in account. */
class LinkDriverUseCase(private val repository: AuthRepository) {
    suspend operator fun invoke(driverId: String) = repository.linkDriver(driverId)
}
