package ca.maplelane.domain

/**
 * Domain-level validation failures.
 *
 * These are domain words, not UI strings. The presentation layer decides how to
 * phrase them for a person; the domain only states what is wrong.
 */
sealed class ValidationError(message: String) : Exception(message) {

    data class YearsOutOfRange(val max: Int) :
        ValidationError("Years licensed must be between 0 and $max.")

    object NegativeCount :
        ValidationError("That number cannot be negative.")

    object HistoryContradictsLicenceClass :
        ValidationError("A G1 licence expires after five years. Check the years or the class.")

    /**
     * The address does not have the shape of an email address.
     *
     * Deliberately not "that address does not exist": nothing here can know
     * that, and there is no verification mail to find out. See the contract's
     * own note that an address is unproven until a link is clicked — this check
     * catches a typo, not a lie.
     */
    object MalformedEmail :
        ValidationError("That does not look like an email address.")

    /**
     * Shorter than the service will accept, caught here so a round trip is not
     * spent learning something the app already knew.
     */
    data class PasswordTooShort(val minimum: Int) :
        ValidationError("A password needs at least $minimum characters.")

    object PasswordsDoNotMatch :
        ValidationError("Those two passwords are not the same.")
}

