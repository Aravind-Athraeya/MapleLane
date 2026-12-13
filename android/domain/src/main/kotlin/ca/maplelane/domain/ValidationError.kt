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
}
