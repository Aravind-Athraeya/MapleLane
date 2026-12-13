package ca.maplelane.domain.entities

import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import java.util.UUID
import kotlin.math.abs

/**
 * Another Maple Lane driver on the road around you.
 *
 * This type is the privacy model, written as code. It carries a band and a
 * licence class and **no score**, so there is no way to render another driver's
 * exact number anywhere in the app — not because a screen chooses not to, but
 * because the value does not exist on this side of the wire.
 *
 * If a future change adds a `score` property here, that change is the bug.
 */
data class NearbyDriver(
    val id: UUID = UUID.randomUUID(),
    val band: ExperienceBand,
    val licenceClass: LicenceClass,
    val coordinate: Coordinate,
    val lane: LanePosition,
    /** Metres ahead of you. Negative means behind. */
    val relativeDistanceMetres: Double
) {
    val isAhead: Boolean get() = relativeDistanceMetres > 0

    /** Close enough to matter for a lane decision. */
    fun isImmediate(thresholdMetres: Double = 60.0): Boolean =
        abs(relativeDistanceMetres) <= thresholdMetres
}

/** Lane relative to your own, not absolute carriageway position. */
enum class LanePosition(val displayName: String) {
    LEFT("Left"),
    CENTRE("Your lane"),
    RIGHT("Right")
}
