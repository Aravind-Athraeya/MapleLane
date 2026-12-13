package ca.maplelane.domain.entities

import ca.maplelane.domain.valueobjects.Coordinate

/**
 * A place where collisions keep happening.
 *
 * This is the half of the product that works with zero other users, which is
 * why it is modelled as carefully as the social half — and why it was the
 * clearest candidate to move server-side in v0.3.0.
 *
 * Severity, collisions per year, rear-end share and the peak two-hour window
 * used to be computed here and again in Swift. They now arrive computed. The
 * payoff is the thing the roadmap has always led with: when real Ontario
 * collision data replaces the placeholders, it lands in one service and every
 * installed app sees it, with no release and no waiting for users to update.
 */
data class CollisionHotspot(
    val id: String,
    val name: String,
    val municipality: String,
    val coordinate: Coordinate,
    val yearsOfData: Int,
    val totalCollisions: Int,
    val rearEndCollisions: Int,
    /**
     * Collision counts in 24 buckets, index 0 is midnight. Still carried in
     * full because the Insights histogram draws every bar.
     */
    val collisionsByHour: List<Int>,

    // Decided by the service.
    val collisionsPerYear: Double,
    val rearEndShare: Double,
    val severity: Severity,
    /** The severity's label as the service phrased it. */
    val severityDisplayName: String,
    /**
     * The two-hour window with the most collisions: the single most actionable
     * fact about a hotspot. Null when nothing has happened here.
     */
    val peakWindow: PeakWindow?,
    /**
     * True while this hotspot's figures are invented placeholders.
     *
     * Previously a blanket assumption documented in the README. Now a fact per
     * row, so a partial import of real data can flip these one at a time and
     * the disclaimer disappears exactly where it stops being true.
     */
    val isPlaceholder: Boolean
) {
    data class PeakWindow(val startHour: Int, val endHour: Int, val count: Int)

    /**
     * How alarming this place is, used to size the marker on the map.
     *
     * The thresholds that decide which case applies live in the service now;
     * these constants are the app's vocabulary for the answer.
     */
    enum class Severity(val wireName: String, val displayName: String) {
        LOW("low", "Low"),
        MODERATE("moderate", "Elevated"),
        HIGH("high", "Hotspot");

        companion object {
            fun fromWire(value: String): Severity =
                values().firstOrNull { it.wireName == value } ?: LOW
        }
    }
}
