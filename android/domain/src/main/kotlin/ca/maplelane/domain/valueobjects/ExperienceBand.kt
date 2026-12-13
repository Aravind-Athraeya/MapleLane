package ca.maplelane.domain.valueobjects

/**
 * The four words other drivers are allowed to see.
 *
 * Deliberately coarse. A precise number invites ranking and comparison; a band
 * invites people to leave more room. The band is the entire public surface of a
 * driver's record.
 *
 * Since v0.3.0 the band is assigned by the backend rather than derived here.
 * The constants remain because they are the app's vocabulary — a screen
 * switches on them to pick a colour — but the score ranges and the copy now
 * come from the service, so recalibrating the bands does not need an app
 * release. See `GET /api/v1/scoring-model`.
 */
enum class ExperienceBand(
    val wireName: String,
    /**
     * A fallback name for previews and for the unlikely case of a band
     * arriving without one. The authoritative display name travels with the
     * score as [RoadScore.bandDisplayName].
     */
    val displayName: String
) {
    LEARNING("learning", "Learning"),
    BUILDING("building", "Building"),
    ESTABLISHED("established", "Established"),
    SEASONED("seasoned", "Seasoned");

    companion object {
        /**
         * An unrecognised band degrades to the most cautious one, never the
         * most reassuring.
         */
        fun fromWire(value: String): ExperienceBand =
            values().firstOrNull { it.wireName == value } ?: LEARNING
    }
}
