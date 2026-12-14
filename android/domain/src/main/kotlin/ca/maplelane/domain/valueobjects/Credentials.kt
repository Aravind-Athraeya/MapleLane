package ca.maplelane.domain.valueobjects

import ca.maplelane.domain.ValidationError

/**
 * An email address and a password, checked before either leaves the device.
 *
 * Constructing one is the check: a [Credentials] that exists has a plausible
 * address and a long-enough password. The companion offers the same rules
 * without the exception, because a form wants to grey a button out as somebody
 * types rather than to catch something.
 *
 * Local validation is a courtesy, not the guard — the same stance
 * [DrivingHistory] takes. The service validates again and authoritatively, and
 * its refusal is the one that decides. What the local check buys is a person
 * not waiting on a round trip to be told their password is eleven characters.
 *
 * The password is held for exactly as long as it takes to make one call. It is
 * never written to a cache, never put on [ca.maplelane.domain.entities.Account],
 * and never included in a `toString` worth logging — which is why this class
 * overrides it.
 */
data class Credentials(val email: String, val password: String) {

    init {
        emailProblem(email)?.let { throw it }
        passwordProblem(password)?.let { throw it }
    }

    /**
     * Hides the password.
     *
     * A `data class` would otherwise print it, and the first time one of these
     * lands in a log line or a crash report the password is on disk. The cost
     * of this override is a less useful debugger view; that is a trade worth
     * making for the one field in this app that must never be written down.
     */
    override fun toString(): String = "Credentials(email=$email, password=***)"

    companion object {
        /**
         * Twelve, matching `POST /accounts` in the contract.
         *
         * A length floor rather than a character-class rule: forcing a symbol
         * and a digit reliably produces `Password1!` and a sticky note, where
         * length is the requirement that actually costs an attacker something.
         */
        const val MINIMUM_PASSWORD_LENGTH = 12

        /**
         * Trimmed and lowercased, matching the `CITEXT` column and the
         * contract's rule that email is stored normalised. Doing it here means
         * a trailing space pasted from a password manager does not create a
         * second account that looks identical on screen.
         */
        fun normalisedEmail(raw: String): String = raw.trim().lowercase()

        /**
         * Deliberately loose. The grammar an address may legally take is far
         * wider than anything worth encoding, and every strict regex on the
         * internet rejects somebody's real address. This rejects what is
         * certainly a mistake — no `@`, no dot after it, a space in the middle
         * — and lets the service be the judge of the rest.
         */
        private val EMAIL_SHAPE = Regex("^[^\\s@]+@[^\\s@.]+(\\.[^\\s@.]+)+$")

        /** Why this address cannot be sent, or null when it can. */
        fun emailProblem(raw: String): ValidationError? =
            if (EMAIL_SHAPE.matches(normalisedEmail(raw))) null
            else ValidationError.MalformedEmail

        /** Why this password cannot be sent, or null when it can. */
        fun passwordProblem(raw: String): ValidationError? =
            if (raw.length >= MINIMUM_PASSWORD_LENGTH) null
            else ValidationError.PasswordTooShort(MINIMUM_PASSWORD_LENGTH)

        /**
         * Whether a sign-up's two boxes agree.
         *
         * Separate from [passwordProblem] because an empty confirmation while
         * somebody is still typing is not yet a mismatch worth shouting about;
         * the caller decides when to ask.
         */
        fun confirmationProblem(password: String, confirmation: String): ValidationError? =
            if (password == confirmation) null else ValidationError.PasswordsDoNotMatch

        /**
         * Builds credentials, or returns null when they would not be accepted.
         *
         * The non-throwing door, for a form that only wants to know whether it
         * has something worth sending.
         */
        fun of(email: String, password: String): Credentials? =
            if (emailProblem(email) == null && passwordProblem(password) == null) {
                Credentials(normalisedEmail(email), password)
            } else {
                null
            }
    }
}
