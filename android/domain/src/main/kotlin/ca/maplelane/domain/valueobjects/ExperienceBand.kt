package ca.maplelane.domain.valueobjects

/**
 * The four words other drivers are allowed to see.
 *
 * Deliberately coarse. A precise number invites ranking and comparison; a band
 * invites people to leave more room. The band is the entire public surface of a
 * driver's record.
 */
enum class ExperienceBand(
    val displayName: String,
    val scoreRange: IntRange,
    val guidance: String
) {
    LEARNING(
        "Learning", 0..39,
        "Give extra space. Expect hesitation at merges and lights."
    ),
    BUILDING(
        "Building", 40..64,
        "Confident in routine driving, less so in heavy merges."
    ),
    ESTABLISHED(
        "Established", 65..84,
        "Full licence, clean record. No special handling needed."
    ),
    SEASONED(
        "Seasoned", 85..100,
        "A decade or more without a claim."
    );

    companion object {
        fun forScore(value: Int): ExperienceBand =
            values().firstOrNull { value in it.scoreRange } ?: LEARNING
    }
}
