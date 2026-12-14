package ca.maplelane.domain.entities

/**
 * A Maple Lane account: an email address and, optionally, the driver profile
 * it is linked to.
 *
 * **An account is not a driver.** `backend/docs/AUTH_CONTRACT.md` makes that a
 * storage rule — two tables with a nullable link — and this type keeps the same
 * shape so the rule survives the trip to the phone. Nothing here carries a
 * score, a licence class or a position, because nothing that serves other
 * drivers is allowed to read the table this came from. [driverId] is the link
 * and the only link; it is null until somebody chooses to join the two.
 *
 * There is no password field, not even a transient one. A password travels as
 * an argument to one call and is never stored on an object that could end up in
 * a log line or a crash report.
 *
 * The timestamps stay as the service's own RFC 3339 strings. Parsing them would
 * mean `java.time` in the one module whose imports are currently four
 * trigonometry functions, and nothing on screen needs a `Date` — if a screen
 * ever formats these, the formatter belongs in :app with the rest of the
 * platform.
 */
data class Account(
    val id: String,
    val email: String,
    val driverId: String? = null,
    val createdAt: String? = null,
    val lastLoginAt: String? = null
) {
    /** True when this account has a driver profile attached to it. */
    val hasDriverProfile: Boolean get() = driverId != null
}
