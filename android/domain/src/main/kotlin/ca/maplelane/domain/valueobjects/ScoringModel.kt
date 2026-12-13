package ca.maplelane.domain.valueobjects

/**
 * The weighting the service currently uses.
 *
 * Fetched rather than hardcoded. The band boundaries, the points per year and
 * the licence class contributions are all provisional and will be recalibrated
 * against real Ontario collision data; an app that draws its band scale from
 * constants baked into the APK would be wrong the day after that happens, and
 * would keep being wrong until everyone updated.
 */
data class ScoringModel(
    val minimum: Int,
    val maximum: Int,
    /**
     * True while the weighting is a plausible starting point rather than an
     * actuarial model. The screen says so while it is.
     */
    val isProvisional: Boolean,
    val note: String,
    val bands: List<Band>
) {
    data class Band(
        val band: ExperienceBand,
        val displayName: String,
        val guidance: String,
        val lower: Int,
        val upper: Int
    ) {
        /** How wide this band's slice of the scale should be, 0 to 1. */
        fun widthFraction(span: Int): Double =
            if (span <= 0) 0.0 else (upper - lower + 1).toDouble() / span
    }

    /** The number of distinct scores on the scale, inclusive. */
    val span: Int get() = maximum - minimum + 1

    companion object {
        /**
         * A last-resort scale for previews and for a first launch with no
         * connection. Marked clearly so nobody mistakes it for the live model.
         */
        val FALLBACK = ScoringModel(
            minimum = 0,
            maximum = 100,
            isProvisional = true,
            note = "Offline. Showing the last published band layout.",
            bands = listOf(
                Band(ExperienceBand.LEARNING, "Learning",
                    "Give extra space. Expect hesitation at merges and lights.", 0, 39),
                Band(ExperienceBand.BUILDING, "Building",
                    "Confident in routine driving, less so in heavy merges.", 40, 64),
                Band(ExperienceBand.ESTABLISHED, "Established",
                    "Full licence, clean record. No special handling needed.", 65, 84),
                Band(ExperienceBand.SEASONED, "Seasoned",
                    "A decade or more without a claim.", 85, 100)
            )
        )
    }
}
