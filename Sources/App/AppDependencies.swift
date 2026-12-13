import Foundation

/// The composition root: the one place that knows which concrete types exist.
///
/// Every other file depends on protocols. Swapping the in-memory stores for a
/// database or a live server means editing this file and nothing else — which
/// is the practical payoff of the dependency rule.
@MainActor
public final class AppDependencies: ObservableObject {

    private let driverRepository: DriverRepository
    private let nearbyDriverRepository: NearbyDriverRepository
    private let collisionRepository: CollisionDataRepository

    public init(
        driverRepository: DriverRepository = InMemoryDriverRepository(),
        nearbyDriverRepository: NearbyDriverRepository = InMemoryNearbyDriverRepository(),
        collisionRepository: CollisionDataRepository = InMemoryCollisionDataRepository()
    ) {
        self.driverRepository = driverRepository
        self.nearbyDriverRepository = nearbyDriverRepository
        self.collisionRepository = collisionRepository
    }

    // MARK: Use cases

    public var saveDrivingHistory: SaveDrivingHistoryUseCase {
        SaveDrivingHistoryUseCase(repository: driverRepository)
    }

    public var loadDriver: LoadDriverUseCase {
        LoadDriverUseCase(repository: driverRepository)
    }

    public var clearDriverProfile: ClearDriverProfileUseCase {
        ClearDriverProfileUseCase(repository: driverRepository)
    }

    public var fetchNearbyDrivers: FetchNearbyDriversUseCase {
        FetchNearbyDriversUseCase(repository: nearbyDriverRepository)
    }

    public var fetchCollisionHotspots: FetchCollisionHotspotsUseCase {
        FetchCollisionHotspotsUseCase(repository: collisionRepository)
    }

    public var loadDriveSituation: LoadDriveSituationUseCase {
        LoadDriveSituationUseCase(
            fetchNearbyDrivers: fetchNearbyDrivers,
            collisionRepository: collisionRepository
        )
    }
}

public extension AppDependencies {
    /// A container seeded with a known driver, for previews and tests.
    static func preview() -> AppDependencies {
        let history = try? DrivingHistory(
            yearsLicensed: 4,
            licenceClass: .g2,
            atFaultCollisions: 0,
            insuranceClaims: 1
        )
        return AppDependencies(
            driverRepository: InMemoryDriverRepository(
                seed: history.map { Driver(history: $0) }
            )
        )
    }
}
