package ca.maplelane.domain.entities

import ca.maplelane.domain.valueobjects.Coordinate
import java.util.UUID

/**
 * A place where collisions keep happening.
 *
 * This is the half of the product that works with zero other users, which is
 * why it is modelled as carefully as the social half.
 */
data class CollisionHotspot(
    val id: UUID = UUID.randomUUID(),
    val name: String,
    val municipality: String,
    val coordinate: Coordinate,
    val yearsOfData: Int,
    val totalCollisions: Int,
    val rearEndCollisions: Int,
    /** Collision counts in 24 buckets, index 0 is midnight. */
    val collisionsByHour: List<Int>
) {
    val collisionsPerYear: Double
        get() = if (yearsOfData <= 0) 0.0 else totalCollisions.toDouble() / yearsOfData

    val rearEndShare: Double
        get() = if (totalCollisions <= 0) 0.0 else rearEndCollisions.toDouble() / totalCollisions

    /**
     * The two-hour window with the most collisions. The single most actionable
     * fact about a hotspot, so the domain computes it rather than leaving each
     * screen to work it out.
     */
    val peakWindow: PeakWindow?
        get() {
            if (collisionsByHour.size != 24) return null
            var bestStart = 0
            var bestTotal = -1
            for (hour in 0 until 24) {
                val total = collisionsByHour[hour] + collisionsByHour[(hour + 1) % 24]
                if (total > bestTotal) {
                    bestTotal = total
                    bestStart = hour
                }
            }
            if (bestTotal <= 0) return null
            return PeakWindow(bestStart, (bestStart + 2) % 24, bestTotal)
        }

    /** How alarming this place is, used to size the marker on the map. */
    val severity: Severity
        get() = when {
            collisionsPerYear < 5 -> Severity.LOW
            collisionsPerYear < 12 -> Severity.MODERATE
            else -> Severity.HIGH
        }

    data class PeakWindow(val startHour: Int, val endHour: Int, val count: Int)

    enum class Severity(val displayName: String) {
        LOW("Low"),
        MODERATE("Elevated"),
        HIGH("Hotspot")
    }
}
