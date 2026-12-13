package ca.maplelane.domain.entities

import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass

/**
 * Another Maple Lane driver on the road around you.
 *
 * This type is the privacy model, written as code. It carries a band and a
 * licence class and **no score**, so there is no way to render another driver's
 * exact number anywhere in the app.
 *
 * As of v0.3.0 that guarantee is stronger than it was. It used to rest on this
 * type's shape, which is only ever as strong as the app build — a modified
 * client could have displayed any field the server chose to send. Now the
 * server does not send one: `NearbyDriverResponse` has no score field, and
 * `backend/pkg/nearby/privacy_test.go` serialises the response and fails if the
 * number appears anywhere in the JSON. The promise is kept at the boundary, not
 * by this class's good manners.
 *
 * If a future change adds a `score` property here, that change is the bug.
 */
data class NearbyDriver(
    val id: String,
    val band: ExperienceBand,
    /** What to actually do about this driver, phrased by the service. */
    val bandGuidance: String,
    val licenceClass: LicenceClass,
    val coordinate: Coordinate,
    val lane: LanePosition,
    /** Metres ahead of you. Negative means behind. */
    val relativeDistanceMetres: Double,
    /**
     * Close enough to matter for a lane decision. Decided by the service, so
     * all three clients agree on the threshold.
     */
    val isImmediate: Boolean
) {
    val isAhead: Boolean get() = relativeDistanceMetres > 0
}

/** Lane relative to your own, not absolute carriageway position. */
enum class LanePosition(val wireName: String, val displayName: String) {
    LEFT("left", "Left"),
    CENTRE("centre", "Your lane"),
    RIGHT("right", "Right");

    companion object {
        fun fromWire(value: String): LanePosition =
            values().firstOrNull { it.wireName == value } ?: CENTRE
    }
}
