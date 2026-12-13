import Foundation

/// The other Maple Lane drivers around you.
///
/// Returns `NearbyDriver`, so even this implementation has no access to anyone
/// else's road score. When this becomes a live server client, that property of
/// the port is what keeps the privacy model intact across the wire.
public actor InMemoryNearbyDriverRepository: NearbyDriverRepository {

    private let seeded: [NearbyDriver]

    public init(drivers: [NearbyDriver] = SampleCollisionData.nearbyDrivers()) {
        self.seeded = drivers
    }

    public func drivers(near coordinate: Coordinate, radiusMetres: Double) async -> [NearbyDriver] {
        seeded.filter { coordinate.distance(to: $0.coordinate) <= radiusMetres }
    }
}
