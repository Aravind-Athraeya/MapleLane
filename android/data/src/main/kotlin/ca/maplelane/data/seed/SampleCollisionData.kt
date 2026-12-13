package ca.maplelane.data.seed

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.LanePosition
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import kotlin.math.roundToInt

/**
 * Seed data for development.
 *
 * The intersections are real Hamilton locations and the shape of the hourly
 * distribution matches the well-documented weekday afternoon peak, but **the
 * counts are invented**. Replace this whole file with a real Ontario collision
 * dataset before anyone relies on a number in this app.
 */
object SampleCollisionData {

    /** Totals are derived from the hourly buckets so the two can never disagree. */
    private fun hotspot(
        name: String,
        latitude: Double,
        longitude: Double,
        years: Int,
        rearEndShare: Double,
        hours: List<Int>
    ): CollisionHotspot {
        val total = hours.sum()
        return CollisionHotspot(
            name = name,
            municipality = "Hamilton, ON",
            coordinate = Coordinate(latitude, longitude),
            yearsOfData = years,
            totalCollisions = total,
            rearEndCollisions = (total * rearEndShare).roundToInt(),
            collisionsByHour = hours
        )
    }

    fun hotspots(): List<CollisionHotspot> = listOf(
        hotspot(
            "Upper James St & Rymal Rd W", 43.2086, -79.8850, 3, 0.66,
            listOf(1, 0, 0, 0, 1, 1, 2, 3, 3, 2, 2, 2, 3, 2, 3, 4, 6, 5, 3, 2, 1, 1, 1, 0)
        ),
        hotspot(
            "Upper James St & Mohawk Rd", 43.2275, -79.8862, 3, 0.58,
            listOf(0, 0, 0, 0, 1, 1, 2, 4, 3, 2, 1, 2, 2, 2, 2, 3, 5, 4, 3, 1, 1, 1, 0, 0)
        ),
        hotspot(
            "Barton St E & Kenilworth Ave N", 43.2503, -79.8086, 3, 0.41,
            listOf(1, 1, 0, 0, 0, 1, 1, 2, 2, 2, 2, 3, 3, 2, 2, 3, 4, 3, 2, 2, 2, 2, 1, 1)
        ),
        hotspot(
            "Main St W & Dundurn St S", 43.2576, -79.8930, 3, 0.52,
            listOf(0, 0, 0, 0, 0, 1, 1, 3, 2, 1, 1, 2, 2, 1, 2, 2, 4, 3, 2, 1, 1, 1, 0, 0)
        ),
        hotspot(
            "Upper Wentworth St & Limeridge Rd E", 43.2180, -79.8530, 3, 0.61,
            listOf(0, 0, 0, 0, 0, 0, 1, 2, 2, 1, 1, 2, 2, 2, 2, 3, 4, 3, 2, 1, 1, 0, 0, 0)
        ),
        hotspot(
            "Airport Rd W & Upper James St", 43.1633, -79.9180, 3, 0.47,
            listOf(0, 0, 0, 0, 0, 1, 1, 2, 1, 1, 1, 1, 1, 1, 1, 2, 3, 2, 1, 1, 0, 0, 0, 0)
        )
    )

    /**
     * Other Maple Lane drivers around you, for development.
     *
     * Spread along Upper James rather than clustered, so the map pins do not
     * sit on top of one another.
     */
    fun nearbyDrivers(): List<NearbyDriver> = listOf(
        NearbyDriver(
            band = ExperienceBand.LEARNING, licenceClass = LicenceClass.G1,
            coordinate = Coordinate(43.1597, -79.9229),
            lane = LanePosition.RIGHT, relativeDistanceMetres = 34.0
        ),
        NearbyDriver(
            band = ExperienceBand.BUILDING, licenceClass = LicenceClass.G2,
            coordinate = Coordinate(43.1643, -79.9224),
            lane = LanePosition.RIGHT, relativeDistanceMetres = 118.0
        ),
        NearbyDriver(
            band = ExperienceBand.SEASONED, licenceClass = LicenceClass.G,
            coordinate = Coordinate(43.1528, -79.9268),
            lane = LanePosition.LEFT, relativeDistanceMetres = -22.0
        ),
        NearbyDriver(
            band = ExperienceBand.ESTABLISHED, licenceClass = LicenceClass.G,
            coordinate = Coordinate(43.1689, -79.9261),
            lane = LanePosition.LEFT, relativeDistanceMetres = 205.0
        ),
        NearbyDriver(
            band = ExperienceBand.BUILDING, licenceClass = LicenceClass.G2,
            coordinate = Coordinate(43.1487, -79.9243),
            lane = LanePosition.CENTRE, relativeDistanceMetres = -75.0
        )
    )
}
