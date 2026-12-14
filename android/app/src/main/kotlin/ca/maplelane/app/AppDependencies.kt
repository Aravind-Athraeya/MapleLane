package ca.maplelane.app

import android.content.Context
import ca.maplelane.data.remote.ApiClient
import ca.maplelane.data.remote.AuthenticatedApi
import ca.maplelane.data.remote.RemoteCollisionDataRepository
import ca.maplelane.data.remote.RemoteDriveSituationRepository
import ca.maplelane.data.remote.RemoteDriverRepository
import ca.maplelane.data.remote.RemoteDriveSessionRepository
import ca.maplelane.data.remote.RemoteClientConfigRepository
import ca.maplelane.data.remote.RemoteNearbyDriverRepository
import ca.maplelane.data.stub.StubAuthRepository
import ca.maplelane.data.stub.StubClientConfigRepository
import ca.maplelane.data.stub.StubCollisionDataRepository
import ca.maplelane.data.stub.StubDriveSessionRepository
import ca.maplelane.data.stub.StubDriveSituationRepository
import ca.maplelane.data.stub.StubDriverRepository
import ca.maplelane.data.stub.StubNearbyDriverRepository
import ca.maplelane.domain.repositories.AuthRepository
import ca.maplelane.domain.repositories.ClientConfigRepository
import ca.maplelane.domain.repositories.CollisionDataRepository
import ca.maplelane.domain.repositories.DriveSessionRepository
import ca.maplelane.domain.repositories.DriveSituationRepository
import ca.maplelane.domain.repositories.DriverRepository
import ca.maplelane.domain.repositories.NearbyDriverRepository
import ca.maplelane.domain.usecases.ChangePasswordUseCase
import ca.maplelane.domain.usecases.ClearDriverProfileUseCase
import ca.maplelane.domain.usecases.CurrentAccountUseCase
import ca.maplelane.domain.usecases.LinkDriverUseCase
import ca.maplelane.domain.usecases.RestoreSessionUseCase
import ca.maplelane.domain.usecases.SignInUseCase
import ca.maplelane.domain.usecases.SignOutUseCase
import ca.maplelane.domain.usecases.SignUpUseCase
import ca.maplelane.domain.usecases.FetchCollisionHotspotsUseCase
import ca.maplelane.domain.usecases.FetchNearbyDriversUseCase
import ca.maplelane.domain.usecases.LoadDriveSituationUseCase
import ca.maplelane.domain.usecases.LoadDriverUseCase
import ca.maplelane.domain.usecases.LoadScoringModelUseCase
import ca.maplelane.domain.usecases.PreviewScoreUseCase
import ca.maplelane.domain.usecases.BroadcastPositionUseCase
import ca.maplelane.domain.usecases.EndDriveUseCase
import ca.maplelane.domain.usecases.SaveDrivingHistoryUseCase
import ca.maplelane.domain.usecases.StartDriveUseCase

/**
 * The composition root: the one place that names concrete types.
 *
 * Every other file depends on interfaces from :domain. The v0.2.0 comment here
 * claimed that "swapping the in-memory stores for Room or a live server means
 * editing this file and nothing else". v0.3.0 tested that, and it broadly held:
 * the repositories changed and the use cases above them did not. What did
 * change is a different thing — the domain types stopped computing, because the
 * *decisions* moved, not just the storage.
 */
class AppDependencies(
    private val driverRepository: DriverRepository,
    private val nearbyDriverRepository: NearbyDriverRepository,
    private val collisionRepository: CollisionDataRepository,
    private val driveSituationRepository: DriveSituationRepository,
    val driveSessionRepository: DriveSessionRepository,
    /**
     * Which map to draw and where routes come from, decided by the service
     * so a vendor switch is a restart rather than two app-store releases.
     */
    val clientConfigRepository: ClientConfigRepository,
    /**
     * Accounts. Exposed rather than hidden behind use cases alone because the
     * shell needs to register for a forced sign-out, which is an event rather
     * than an action and so has no use case to wrap it.
     */
    val authRepository: AuthRepository,
    /**
     * Where the phone is. One instance, shared: two location clients asking
     * the same question is two GPS warm-ups and two battery costs for one
     * answer. Null in tests and previews, which never need a real fix.
     */
    val location: LocationService? = null
) {
    val saveDrivingHistory get() = SaveDrivingHistoryUseCase(driverRepository)
    val loadDriver get() = LoadDriverUseCase(driverRepository)
    val clearDriverProfile get() = ClearDriverProfileUseCase(driverRepository)
    val previewScore get() = PreviewScoreUseCase(driverRepository)
    val loadScoringModel get() = LoadScoringModelUseCase(driverRepository)
    val fetchNearbyDrivers get() = FetchNearbyDriversUseCase(nearbyDriverRepository)
    val fetchCollisionHotspots get() = FetchCollisionHotspotsUseCase(collisionRepository)
    val loadDriveSituation get() = LoadDriveSituationUseCase(driveSituationRepository)
    val startDrive get() = StartDriveUseCase(driveSessionRepository)
    val broadcastPosition get() = BroadcastPositionUseCase(driveSessionRepository)
    val endDrive get() = EndDriveUseCase(driveSessionRepository)
    val signUp get() = SignUpUseCase(authRepository)
    val signIn get() = SignInUseCase(authRepository)
    val signOut get() = SignOutUseCase(authRepository)
    val restoreSession get() = RestoreSessionUseCase(authRepository)
    val currentAccount get() = CurrentAccountUseCase(authRepository)
    val changePassword get() = ChangePasswordUseCase(authRepository)
    val linkDriver get() = LinkDriverUseCase(authRepository)

    companion object {
        /**
         * Previews and unit tests: fixed answers, no server, no Context.
         *
         * Every argument has a canned default so a test names only the
         * repository it is actually about. [location] stays null — a preview
         * has no GPS, and a test that needs a position passes one in.
         */
        fun stubbed(
            driverRepository: DriverRepository = StubDriverRepository(),
            nearbyDriverRepository: NearbyDriverRepository = StubNearbyDriverRepository(),
            collisionRepository: CollisionDataRepository = StubCollisionDataRepository(),
            driveSituationRepository: DriveSituationRepository = StubDriveSituationRepository(),
            driveSessionRepository: DriveSessionRepository = StubDriveSessionRepository(),
            clientConfigRepository: ClientConfigRepository = StubClientConfigRepository(),
            authRepository: AuthRepository = StubAuthRepository()
        ) = AppDependencies(
            driverRepository = driverRepository,
            nearbyDriverRepository = nearbyDriverRepository,
            collisionRepository = collisionRepository,
            driveSituationRepository = driveSituationRepository,
            driveSessionRepository = driveSessionRepository,
            clientConfigRepository = clientConfigRepository,
            authRepository = authRepository,
            location = null
        )

        /**
         * The live app: everything behind the Maple Lane service.
         *
         * One [ApiClient] is shared, so one base URL change moves every screen.
         */
        fun live(
            context: Context,
            baseUrl: String = ApiClient.LOCAL_BASE_URL
        ): AppDependencies {
            // The client and the auth repository are built together because
            // they need each other: one attaches the bearer token the other
            // owns. Everything downstream just takes the client.
            val api = AuthenticatedApi(baseUrl, EncryptedTokenStore(context))
            val client = api.client
            val drivers = RemoteDriverRepository(
                client = client,
                cache = SharedPreferencesDriverCache(context)
            )
            return AppDependencies(
                driverRepository = drivers,
                nearbyDriverRepository = RemoteNearbyDriverRepository(client),
                collisionRepository = RemoteCollisionDataRepository(client),
                driveSituationRepository = RemoteDriveSituationRepository(client),
                // Asked for the driver id each time rather than handed it, so
                // the session repository never holds both halves of the
                // pairing the pseudonym exists to keep apart.
                driveSessionRepository = RemoteDriveSessionRepository(
                    client = client,
                    driverId = { drivers.currentDriver()?.id }
                ),
                clientConfigRepository = RemoteClientConfigRepository(client),
                authRepository = api.authRepository,
                location = LocationService(context)
            )
        }
    }
}
