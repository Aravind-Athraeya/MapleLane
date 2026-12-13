import Foundation

/// A point on the map, expressed without any dependency on MapKit or CoreLocation.
///
/// Keeping the domain free of Apple framework types is what lets the same
/// domain code run on a server, in a test, or behind a different map provider
/// (MapKit today, Google Maps later) without modification.
public struct Coordinate: Equatable, Hashable {

    public let latitude: Double
    public let longitude: Double

    public init(latitude: Double, longitude: Double) {
        self.latitude = latitude
        self.longitude = longitude
    }

    /// Rough great-circle distance in metres. Good enough for "is this nearby?".
    public func distance(to other: Coordinate) -> Double {
        let earthRadius = 6_371_000.0
        let dLat = (other.latitude - latitude) * .pi / 180
        let dLon = (other.longitude - longitude) * .pi / 180
        let a = sin(dLat / 2) * sin(dLat / 2)
            + cos(latitude * .pi / 180) * cos(other.latitude * .pi / 180)
            * sin(dLon / 2) * sin(dLon / 2)
        return earthRadius * 2 * atan2(sqrt(a), sqrt(1 - a))
    }
}

public extension Coordinate {
    /// Mount Hope, Hamilton, Ontario — the neighbourhood this build centres on.
    static let mountHope = Coordinate(latitude: 43.1566, longitude: -79.9242)
}
