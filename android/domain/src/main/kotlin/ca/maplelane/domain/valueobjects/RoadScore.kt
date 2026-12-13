package ca.maplelane.domain.valueobjects

import kotlin.math.abs
import kotlin.math.min

/**
 * A driver's road score, 0 to 100, higher meaning more experience and a cleaner
 * record.
 *
 * The scoring model lives here rather than in a view model because it is the
 * central business rule of the product. Change it once and every screen, every
 * test and any future server agrees.
 *
 * This weighting is provisional. A plausible starting point, not an actuarial
 * model, and it should be replaced once real collision data exists to calibrate
 * against.
 */
class RoadScore private constructor(val value: Int) {

    val band: ExperienceBand get() = ExperienceBand.forScore(value)

    /**
     * The itemised breakdown shown on the profile screen, so a driver can see
     * exactly what their number is made of.
     */
    fun contributions(history: DrivingHistory): List<Contribution> = buildList {
        val experience = min(history.yearsLicensed, YEARS_CAP) * POINTS_PER_YEAR
        add(
            Contribution(
                label = if (history.yearsLicensed == 1) "1 year licensed"
                else "${history.yearsLicensed} years licensed",
                points = experience,
                maximum = YEARS_CAP * POINTS_PER_YEAR
            )
        )

        add(
            Contribution(
                label = "${history.licenceClass.displayName} licence",
                points = history.licenceClass.scoreContribution,
                maximum = LicenceClass.G.scoreContribution
            )
        )

        if (history.atFaultCollisions == 0) {
            add(Contribution("No at-fault collisions", COLLISION_FREE_BONUS, COLLISION_FREE_BONUS))
        } else {
            val record = maxOf(
                0,
                COLLISION_FREE_BONUS - history.atFaultCollisions * PENALTY_PER_COLLISION
            )
            add(
                Contribution(
                    label = if (history.atFaultCollisions == 1) "1 at-fault collision"
                    else "${history.atFaultCollisions} at-fault collisions",
                    points = record,
                    maximum = COLLISION_FREE_BONUS
                )
            )
        }

        if (history.insuranceClaims > 0) {
            add(
                Contribution(
                    label = if (history.insuranceClaims == 1) "1 insurance claim"
                    else "${history.insuranceClaims} insurance claims",
                    points = -(history.insuranceClaims * PENALTY_PER_CLAIM),
                    maximum = COLLISION_FREE_BONUS
                )
            )
        }
    }

    data class Contribution(val label: String, val points: Int, val maximum: Int) {
        val isPenalty: Boolean get() = points < 0

        /** How full the bar should be, 0 to 1. */
        val fraction: Double
            get() = if (maximum <= 0) 0.0 else min(1.0, abs(points).toDouble() / maximum)
    }

    override fun equals(other: Any?): Boolean = other is RoadScore && other.value == value
    override fun hashCode(): Int = value
    override fun toString(): String = "RoadScore($value)"

    companion object {
        val RANGE = 0..100

        /**
         * Experience is worth up to 60 and stops accruing after ten years: the
         * gap between a new driver and a five-year driver matters far more than
         * the gap between twenty and twenty-five years.
         */
        const val YEARS_CAP = 10
        const val POINTS_PER_YEAR = 6
        const val COLLISION_FREE_BONUS = 30
        const val PENALTY_PER_COLLISION = 18
        const val PENALTY_PER_CLAIM = 4

        fun from(history: DrivingHistory): RoadScore {
            val experience = min(history.yearsLicensed, YEARS_CAP) * POINTS_PER_YEAR
            val licence = history.licenceClass.scoreContribution

            val record = if (history.atFaultCollisions == 0) {
                COLLISION_FREE_BONUS
            } else {
                maxOf(0, COLLISION_FREE_BONUS - history.atFaultCollisions * PENALTY_PER_COLLISION)
            }

            val claims = history.insuranceClaims * PENALTY_PER_CLAIM
            return of(experience + licence + record - claims)
        }

        fun of(value: Int): RoadScore = RoadScore(value.coerceIn(RANGE))
    }
}
