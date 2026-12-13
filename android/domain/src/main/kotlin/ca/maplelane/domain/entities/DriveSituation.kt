package ca.maplelane.domain.entities

import ca.maplelane.domain.valueobjects.ExperienceBand

/**
 * A read model for Drive mode: what is around you, and the one thing worth
 * saying about it.
 *
 * Drive mode is glanced at, not read, so the domain picks the single most
 * important advisory rather than handing a list to the UI and hoping it chooses
 * well.
 */
data class DriveSituation(
    val nearbyDrivers: List<NearbyDriver>,
    val approachingHotspot: CollisionHotspot? = null,
    val distanceToHotspotMetres: Double? = null
) {
    fun driversIn(lane: LanePosition): List<NearbyDriver> =
        nearbyDrivers.filter { it.lane == lane }
            .sortedByDescending { it.relativeDistanceMetres }

    /** The least experienced driver close enough to act on. */
    val mostCautionWorthy: NearbyDriver?
        get() = nearbyDrivers.filter { it.isImmediate() }.minByOrNull { it.band.ordinal }

    val advisory: Advisory
        get() {
            val hotspot = approachingHotspot
            val distance = distanceToHotspotMetres
            if (hotspot != null && distance != null &&
                distance < 600 && hotspot.severity == CollisionHotspot.Severity.HIGH
            ) {
                return Advisory.HotspotAhead(hotspot, distance.toInt())
            }

            val driver = mostCautionWorthy
            if (driver != null && driver.band.ordinal <= ExperienceBand.BUILDING.ordinal) {
                return Advisory.CautionNearby(driver)
            }

            return Advisory.Clear
        }

    sealed class Advisory {
        object Clear : Advisory()
        data class CautionNearby(val driver: NearbyDriver) : Advisory()
        data class HotspotAhead(val hotspot: CollisionHotspot, val metres: Int) : Advisory()
    }
}
