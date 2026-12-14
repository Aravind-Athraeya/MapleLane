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

    private let authRepository: AuthRepository

    /// Whether this build puts a sign-in wall in front of the app, when the
    /// service has not been asked yet.
    ///
    /// The real answer is `accounts_required` from `/client-config`, so that
    /// one deployment gives both apps one answer. This is the floor beneath
    /// it: false, so a cold launch against an unreachable service opens the
    /// app rather than a wall with nothing behind it.
    ///
    /// It stays overridable from the environment because the simulator and CI
    /// sometimes need to force the signed-out path without a service to
    /// configure. Forcing it *on* is honoured; the served value can only ever
    /// turn the gate on, never off, so a forged configuration cannot remove a
    /// wall somebody asked for.
    public let requiresAuthentication: Bool

    public init(
        driverRepository: DriverRepository,
        nearbyDriverRepository: NearbyDriverRepository,
        collisionRepository: CollisionDataRepository,
        driveSituationRepository: DriveSituationRepository,
        driveSessionRepository: DriveSessionRepository,
        // No default: a LocationService is @MainActor, and a default argument
        // is evaluated at the call site where that isolation does not hold.
        location: LocationService,
        routing: RoutingRepository,
        authRepository: AuthRepository = StubAuthRepository(),
        requiresAuthentication: Bool = false
    ) {
        self.driverRepository = driverRepository
        self.nearbyDriverRepository = nearbyDriverRepository
        self.collisionRepository = collisionRepository
        self.driveSituationRepository = driveSituationRepository
        self.driveSessionRepository = driveSessionRepository
        self.location = location
        self.routing = routing
        self.authRepository = authRepository
        self.requiresAuthentication = requiresAuthentication
    }

    /// The live app: everything behind the Maple Lane service.
    ///
    /// One `APIClient` is shared, so one base URL change moves every screen.
    public convenience init(baseURL: URL = APIClient.localBaseURL) {
        // One session store, shared by the client that attaches the access
        // token and the repository that issues one. The refresh token goes to
        // the Keychain; see `KeychainRefreshTokenStorage` for why that and not
        // `UserDefaults`, which is where `DriverCache` keeps a score and is
        // the right place for a score and the wrong one for a credential.
        let tokens = TokenStore(storage: KeychainRefreshTokenStorage())
        let client = APIClient(baseURL: baseURL, tokens: tokens)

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
            routing: RemoteRoutingRepository(client: client),
            authRepository: RemoteAuthRepository(client: client, tokens: tokens),
            requiresAuthentication: AuthMode.current.isRequired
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

    // MARK: Accounts

    public var signUp: SignUpUseCase {
        SignUpUseCase(repository: authRepository)
    }

    public var signIn: SignInUseCase {
        SignInUseCase(repository: authRepository)
    }

    public var restoreSession: RestoreSessionUseCase {
        RestoreSessionUseCase(repository: authRepository)
    }

    public var signOut: SignOutUseCase {
        SignOutUseCase(repository: authRepository)
    }

    public var changePassword: ChangePasswordUseCase {
        ChangePasswordUseCase(repository: authRepository)
    }

    public var linkDriver: LinkDriverUseCase {
        LinkDriverUseCase(repository: authRepository)
    }

    /// Registers a callback for a session ending without the person asking.
    ///
    /// Not a use case: nothing is being done, something is being watched for.
    /// `SessionViewModel` is the only caller, because it owns the question of
    /// which screen the app is showing.
    public func onSessionEnded(_ handler: @escaping @Sendable () async -> Void) async {
        await authRepository.onSessionEnded(handler)
    }
}
