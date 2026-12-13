package ca.maplelane.domain.valueobjects

/**
 * A driver's road score, 0 to 100, higher meaning more experience and a cleaner
 * record.
 *
 * **This type no longer computes anything.** The scoring model moved to the
 * backend in v0.3.0, and this is now a carrier for the answer the service
 * returned.
 *
 * The reason is drift. The weighting is provisional and will be recalibrated
 * against real Ontario collision data, and while it lived here it also lived in
 * `RoadScore.swift` — two copies of one business rule, kept in step by hand and
 * by hope. Recalibrating meant two app releases and waiting for users to
 * update. Now it is one deploy, and the apps cannot disagree with the server
 * because they have no opinion to disagree with.
 *
 * The arithmetic that used to be here, and the tests that protected it, are in
 * `backend/pkg/domain/score.go` and `score_test.go`.
 */
data class RoadScore(
    val value: Int,
    val band: ExperienceBand,
    /**
     * The band's name and guidance as the service phrased them. Carried rather
     * than derived so that correcting the copy is a deploy, not a release.
     */
    val bandDisplayName: String,
    val bandGuidance: String,
    /**
     * The itemised breakdown shown on the profile screen, so a driver can see
     * exactly what their number is made of.
     */
    val contributions: List<Contribution>
) {
    data class Contribution(
        val label: String,
        val points: Int,
        val maximum: Int,
        /**
         * How full the bar should be, 0 to 1. Computed by the service so that
         * three platforms cannot round one bar three ways.
         */
        val fraction: Double
    ) {
        val isPenalty: Boolean get() = points < 0
    }

    companion object {
        const val MIN = 0
        const val MAX = 100
    }
}
