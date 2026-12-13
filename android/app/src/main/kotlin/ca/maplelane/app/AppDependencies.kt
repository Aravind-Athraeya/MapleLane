package ca.maplelane.app

import android.content.Context
import ca.maplelane.data.remote.ApiClient
import ca.maplelane.data.remote.RemoteCollisionDataRepository
import ca.maplelane.data.remote.RemoteDriveSituationRepository
import ca.maplelane.data.remote.RemoteDriverRepository
import ca.maplelane.data.remote.RemoteNearbyDriverRepository
import ca.maplelane.domain.repositories.CollisionDataRepository
import ca.maplelane.domain.repositories.DriveSituationRepository
import ca.maplelane.domain.repositories.DriverRepository
import ca.maplelane.domain.repositories.NearbyDriverRepository
import ca.maplelane.domain.usecases.ClearDriverProfileUseCase
import ca.maplelane.domain.usecases.FetchCollisionHotspotsUseCase
import ca.maplelane.domain.usecases.FetchNearbyDriversUseCase
import ca.maplelane.domain.usecases.LoadDriveSituationUseCase
import ca.maplelane.domain.usecases.LoadDriverUseCase
import ca.maplelane.domain.usecases.LoadScoringModelUseCase
import ca.maplelane.domain.usecases.PreviewScoreUseCase
import ca.maplelane.domain.usecases.SaveDrivingHistoryUseCase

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
    private val driveSituationRepository: DriveSituationRepository
) {
    val saveDrivingHistory get() = SaveDrivingHistoryUseCase(driverRepository)
    val loadDriver get() = LoadDriverUseCase(driverRepository)
    val clearDriverProfile get() = ClearDriverProfileUseCase(driverRepository)
    val previewScore get() = PreviewScoreUseCase(driverRepository)
    val loadScoringModel get() = LoadScoringModelUseCase(driverRepository)
    val fetchNearbyDrivers get() = FetchNearbyDriversUseCase(nearbyDriverRepository)
    val fetchCollisionHotspots get() = FetchCollisionHotspotsUseCase(collisionRepository)
    val loadDriveSituation get() = LoadDriveSituationUseCase(driveSituationRepository)

    companion object {
        /**
         * The live app: everything behind the Maple Lane service.
         *
         * One [ApiClient] is shared, so one base URL change moves every screen.
         */
        fun live(
            context: Context,
            baseUrl: String = ApiClient.LOCAL_BASE_URL
        ): AppDependencies {
            val client = ApiClient(baseUrl)
            return AppDependencies(
                driverRepository = RemoteDriverRepository(
                    client = client,
                    cache = SharedPreferencesDriverCache(context)
                ),
                nearbyDriverRepository = RemoteNearbyDriverRepository(client),
                collisionRepository = RemoteCollisionDataRepository(client),
                driveSituationRepository = RemoteDriveSituationRepository(client)
            )
        }
    }
}
