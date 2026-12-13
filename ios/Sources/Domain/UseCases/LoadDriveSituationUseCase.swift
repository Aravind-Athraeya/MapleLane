import Foundation

/// Assembles everything Drive mode needs in one call.
///
/// The view model asks one question and gets one answer, including which
/// advisory to show — so the glanceable screen never has to work anything out.
public struct LoadDriveSituationUseCase {

    private let fetchNearbyDrivers: FetchNearbyDriversUseCase
    private let collisionRepository: CollisionDataRepository

    public init(
        fetchNearbyDrivers: FetchNearbyDriversUseCase,
        collisionRepository: CollisionDataRepository
    ) {
        self.fetchNearbyDrivers = fetchNearbyDrivers
        self.collisionRepository = collisionRepository
    }

    public func callAsFunction(at coordinate: Coordinate) async -> DriveSituation {
        // Wide enough to pick up everyone on the road you are on. Narrowing it
        // here would silently hide cars: whether a driver is close enough to
        // act on is decided by relativeDistanceMetres and isImmediate(), which
        // is traffic position, not distance from a point on a map.
        async let driversTask = fetchNearbyDrivers(near: coordinate, radiusMetres: 1_500)
        async let hotspotsTask = collisionRepository.hotspots(
            near: coordinate, radiusMetres: 1_500
        )

        let (drivers, hotspots) = await (driversTask, hotspotsTask)

        let nearest = hotspots.min {
            coordinate.distance(to: $0.coordinate) < coordinate.distance(to: $1.coordinate)
        }

        return DriveSituation(
            nearbyDrivers: drivers,
            approachingHotspot: nearest,
            distanceToHotspotMetres: nearest.map { coordinate.distance(to: $0.coordinate) }
        )
    }
}
