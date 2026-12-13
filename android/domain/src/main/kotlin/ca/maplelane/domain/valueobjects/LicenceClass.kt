package ca.maplelane.domain.valueobjects

/**
 * Ontario's graduated licensing levels.
 *
 * The single most useful thing one driver can know about another, and the thing
 * the UK's L plate communicates with a sticker. Maple Lane communicates it
 * digitally and in both directions.
 *
 * What this licence class is *worth* to a road score is no longer here. That
 * weighting moved to the backend in v0.3.0, so it can be recalibrated without
 * an app release. See `backend/pkg/domain/licence.go`.
 */
enum class LicenceClass(val wireName: String, val displayName: String) {
    G1("g1", "G1"),
    G2("g2", "G2"),
    G("g", "G");

    val longDescription: String
        get() = when (this) {
            G1 -> "Learner. Must drive with a fully licensed driver."
            G2 -> "Can drive alone. Restrictions still apply."
            G -> "Full licence."
        }

    companion object {
        fun fromWire(value: String): LicenceClass =
            values().firstOrNull { it.wireName == value } ?: G1
    }
}
