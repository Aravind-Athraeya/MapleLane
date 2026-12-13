import Foundation

/// Collision history, held in memory for now.
///
/// This is the half of the product that works on day one with no other users,
/// so it is the first repository that should be backed by real data.
public actor InMemoryCollisionDataRepository: CollisionDataRepository {

    private let seeded: [CollisionHotspot]

    public init(hotspots: [CollisionHotspot] = SampleCollisionData.hotspots()) {
        self.seeded = hotspots
    }

    public func allHotspots() async -> [CollisionHotspot] {
        seeded
    }

    public func hotspots(near coordinate: Coordinate, radiusMetres: Double) async -> [CollisionHotspot] {
        seeded.filter { coordinate.distance(to: $0.coordinate) <= radiusMetres }
    }
}
