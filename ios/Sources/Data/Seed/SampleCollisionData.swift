import Foundation

/// Seed data for development.
///
/// The intersections are real Hamilton locations and the shape of the hourly
/// distribution matches the well-documented weekday afternoon peak, but **the
/// counts are invented**. Replace this whole file with a real Ontario
/// collision dataset before anyone relies on a number in this app.
public enum SampleCollisionData {

    /// Totals are derived from the hourly buckets so the two can never disagree.
    private static func hotspot(
        _ name: String,
        _ latitude: Double,
        _ longitude: Double,
        years: Int,
        rearEndShare: Double,
        hours: [Int]
    ) -> CollisionHotspot {
        let total = hours.reduce(0, +)
        return CollisionHotspot(
            name: name,
            municipality: "Hamilton, ON",
            coordinate: Coordinate(latitude: latitude, longitude: longitude),
            yearsOfData: years,
            totalCollisions: total,
            rearEndCollisions: Int((Double(total) * rearEndShare).rounded()),
            collisionsByHour: hours
        )
    }

    public static func hotspots() -> [CollisionHotspot] {
        [
            hotspot("Upper James St & Rymal Rd W", 43.2086, -79.8850,
                    years: 3, rearEndShare: 0.66,
                    hours: [1, 0, 0, 0, 1, 1, 2, 3, 3, 2, 2, 2,
                            3, 2, 3, 4, 6, 5, 3, 2, 1, 1, 1, 0]),

            hotspot("Upper James St & Mohawk Rd", 43.2275, -79.8862,
                    years: 3, rearEndShare: 0.58,
                    hours: [0, 0, 0, 0, 1, 1, 2, 4, 3, 2, 1, 2,
                            2, 2, 2, 3, 5, 4, 3, 1, 1, 1, 0, 0]),

            hotspot("Barton St E & Kenilworth Ave N", 43.2503, -79.8086,
                    years: 3, rearEndShare: 0.41,
                    hours: [1, 1, 0, 0, 0, 1, 1, 2, 2, 2, 2, 3,
                            3, 2, 2, 3, 4, 3, 2, 2, 2, 2, 1, 1]),

            hotspot("Main St W & Dundurn St S", 43.2576, -79.8930,
                    years: 3, rearEndShare: 0.52,
                    hours: [0, 0, 0, 0, 0, 1, 1, 3, 2, 1, 1, 2,
                            2, 1, 2, 2, 4, 3, 2, 1, 1, 1, 0, 0]),

            hotspot("Upper Wentworth St & Limeridge Rd E", 43.2180, -79.8530,
                    years: 3, rearEndShare: 0.61,
                    hours: [0, 0, 0, 0, 0, 0, 1, 2, 2, 1, 1, 2,
                            2, 2, 2, 3, 4, 3, 2, 1, 1, 0, 0, 0]),

            hotspot("Airport Rd W & Upper James St", 43.1633, -79.9180,
                    years: 3, rearEndShare: 0.47,
                    hours: [0, 0, 0, 0, 0, 1, 1, 2, 1, 1, 1, 1,
                            1, 1, 1, 2, 3, 2, 1, 1, 0, 0, 0, 0])
        ]
    }

    /// Other Maple Lane drivers around you, for development on the simulator.
    ///
    /// Spread along Upper James rather than clustered, so the map pins do not
    /// sit on top of one another. Latitude tracks how far ahead or behind a
    /// driver is; longitude offsets them into their lane.
    public static func nearbyDrivers() -> [NearbyDriver] {
        [
            NearbyDriver(band: .learning, licenceClass: .g1,
                         coordinate: Coordinate(latitude: 43.1597, longitude: -79.9229),
                         lane: .right, relativeDistanceMetres: 34),

            NearbyDriver(band: .building, licenceClass: .g2,
                         coordinate: Coordinate(latitude: 43.1643, longitude: -79.9224),
                         lane: .right, relativeDistanceMetres: 118),

            NearbyDriver(band: .seasoned, licenceClass: .g,
                         coordinate: Coordinate(latitude: 43.1528, longitude: -79.9268),
                         lane: .left, relativeDistanceMetres: -22),

            NearbyDriver(band: .established, licenceClass: .g,
                         coordinate: Coordinate(latitude: 43.1689, longitude: -79.9261),
                         lane: .left, relativeDistanceMetres: 205),

            NearbyDriver(band: .building, licenceClass: .g2,
                         coordinate: Coordinate(latitude: 43.1487, longitude: -79.9243),
                         lane: .centre, relativeDistanceMetres: -75)
        ]
    }
}
