package ca.maplelane.domain.valueobjects

import ca.maplelane.domain.ValidationError

/**
 * Everything a driver volunteers about their experience.
 *
 * Note what is absent: no name, no licence number, no plate, no vehicle. The
 * app cannot leak identifying information because it never collects any. That
 * is a design rule expressed as a type.
 *
 * Construction throws rather than silently correcting, so bad input cannot
 * travel further into the app.
 */
data class DrivingHistory(
    val yearsLicensed: Int,
    val licenceClass: LicenceClass,
    val atFaultCollisions: Int,
    val insuranceClaims: Int
) {
    init {
        if (yearsLicensed !in 0..MAX_YEARS) throw ValidationError.YearsOutOfRange(MAX_YEARS)
        if (atFaultCollisions < 0) throw ValidationError.NegativeCount
        if (insuranceClaims < 0) throw ValidationError.NegativeCount

        // A G1 holder cannot have been licensed for a decade; the licence
        // expires after five years. Catching it here keeps every screen honest.
        if (licenceClass == LicenceClass.G1 && yearsLicensed > 5) {
            throw ValidationError.HistoryContradictsLicenceClass
        }
    }

    companion object {
        const val MAX_YEARS = 80
    }
}
