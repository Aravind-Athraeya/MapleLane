import Foundation

/// The composition root: the one place that knows which concrete types exist.
///
/// Every other file depends on protocols. `ARCHITECTURE.md` claimed that
/// "swapping the in-memory stores for a database or a live server means
/// editing this file and nothing else". v0.3.0 is that claim being tested, and
/// it broadly held: the repositories changed, and above this line the use
/// cases and view models kept their shapes. What did change is a different
/// thing — the Domain types stopped computing, because the *decisions* moved,
/// not just the storage.
@MainActor
public final class AppDependencies: ObservableObject {

    private let driverRepository: DriverRepository
    private let nearbyDriverRepository: NearbyDriverRepository
    private let collisionRepository: CollisionDataRepository
    private let driveSituationRepository: DriveSituationRepository
    public let driveSessionRepository: DriveSessionRepository

    /// Where the phone is. One instance, shared, because two Core Location
    /// managers asking the same question is two GPS warm-ups and two battery
    /// costs for one answer.
    public let location: LocationService
    /// Routes and the deployment's client configuration.
    public let routing: RoutingRepository

    public init(
        driverRepository: DriverRepository,
        nearbyDriverRepository: NearbyDriverRepository,
        collisionRepository: CollisionDataRepository,
        driveSituationRepository: DriveSituationRepository,
        driveSessionRepository: DriveSessionRepository,
        // No default: a LocationService is @MainActor, and a default argument
        // is evaluated at the call site where that isolation does not hold.
        location: LocationService,
        routing: RoutingRepository
    ) {
        self.driverRepository = driverRepository
        self.nearbyDriverRepository = nearbyDriverRepository
        self.collisionRepository = collisionRepository
        self.driveSituationRepository = driveSituationRepository
        self.driveSessionRepository = driveSessionRepository
        self.location = location
        self.routing = routing
    }

    /// The live app: everything behind the Maple Lane service.
    ///
    /// One `APIClient` is shared, so one base URL change moves every screen.
    public convenience init(baseURL: URL = APIClient.localBaseURL) {
        let client = APIClient(baseURL: baseURL)
        let drivers = RemoteDriverRepository(client: client)
        self.init(
            driverRepository: drivers,
            nearbyDriverRepository: RemoteNearbyDriverRepository(client: client),
            collisionRepository: RemoteCollisionDataRepository(client: client),
            driveSituationRepository: RemoteDriveSituationRepository(client: client),
            // The session repository needs the driver id to start a drive but
            // must not hold it, so it asks for it each time rather than
            // caching both halves in one place.
            driveSessionRepository: RemoteDriveSessionRepository(
                client: client,
                driverID: { await drivers.currentDriver()?.id }
            ),
            location: LocationService(),
            routing: RemoteRoutingRepository(client: client)
        )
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

    public var previewScore: PreviewScoreUseCase {
        PreviewScoreUseCase(repository: driverRepository)
    }

    public var loadScoringModel: LoadScoringModelUseCase {
        LoadScoringModelUseCase(repository: driverRepository)
    }

    public var startDrive: StartDriveUseCase {
        StartDriveUseCase(repository: driveSessionRepository)
    }

    public var broadcastPosition: BroadcastPositionUseCase {
        BroadcastPositionUseCase(repository: driveSessionRepository)
    }

    public var endDrive: EndDriveUseCase {
        EndDriveUseCase(repository: driveSessionRepository)
    }

    public var loadDriveSituation: LoadDriveSituationUseCase {
        LoadDriveSituationUseCase(repository: driveSituationRepository)
    }
}
