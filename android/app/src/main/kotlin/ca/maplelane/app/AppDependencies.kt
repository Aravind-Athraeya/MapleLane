package ca.maplelane.app

import ca.maplelane.data.inmemory.InMemoryCollisionDataRepository
import ca.maplelane.data.inmemory.InMemoryDriverRepository
import ca.maplelane.data.inmemory.InMemoryNearbyDriverRepository
import ca.maplelane.domain.repositories.CollisionDataRepository
import ca.maplelane.domain.repositories.DriverRepository
import ca.maplelane.domain.repositories.NearbyDriverRepository
import ca.maplelane.domain.usecases.ClearDriverProfileUseCase
import ca.maplelane.domain.usecases.FetchCollisionHotspotsUseCase
import ca.maplelane.domain.usecases.FetchNearbyDriversUseCase
import ca.maplelane.domain.usecases.LoadDriveSituationUseCase
import ca.maplelane.domain.usecases.LoadDriverUseCase
import ca.maplelane.domain.usecases.SaveDrivingHistoryUseCase

/**
 * The composition root: the one place that names concrete types.
 *
 * Every other file depends on interfaces from :domain. Swapping the in-memory
 * stores for Room or a live server means editing this file and nothing else.
 */
class AppDependencies(
    private val driverRepository: DriverRepository = InMemoryDriverRepository(),
    private val nearbyDriverRepository: NearbyDriverRepository = InMemoryNearbyDriverRepository(),
    private val collisionRepository: CollisionDataRepository = InMemoryCollisionDataRepository()
) {
    val saveDrivingHistory get() = SaveDrivingHistoryUseCase(driverRepository)
    val loadDriver get() = LoadDriverUseCase(driverRepository)
    val clearDriverProfile get() = ClearDriverProfileUseCase(driverRepository)
    val fetchNearbyDrivers get() = FetchNearbyDriversUseCase(nearbyDriverRepository)
    val fetchCollisionHotspots get() = FetchCollisionHotspotsUseCase(collisionRepository)
    val loadDriveSituation
        get() = LoadDriveSituationUseCase(fetchNearbyDrivers, collisionRepository)
}
