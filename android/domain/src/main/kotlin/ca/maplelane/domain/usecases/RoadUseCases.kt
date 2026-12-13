package ca.maplelane.domain.usecases

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.repositories.CollisionDataRepository
import ca.maplelane.domain.repositories.NearbyDriverRepository
import ca.maplelane.domain.valueobjects.Coordinate
import kotlin.math.abs

/** Nearest first, so the map and Drive mode agree on what matters most. */
class FetchNearbyDriversUseCase(private val repository: NearbyDriverRepository) {
    suspend operator fun invoke(
        near: Coordinate,
        radiusMetres: Double = 1_200.0
    ): List<NearbyDriver> =
        repository.driversNear(near, radiusMetres)
            .sortedBy { abs(it.relativeDistanceMetres) }
}

/**
 * Most dangerous first. Severity leads, then raw collision count, because a
 * list sorted by distance buries the thing you most need to know.
 */
class FetchCollisionHotspotsUseCase(private val repository: CollisionDataRepository) {
    suspend operator fun invoke(): List<CollisionHotspot> =
        repository.allHotspots()
            .sortedWith(
                compareByDescending<CollisionHotspot> { it.severity.ordinal }
                    .thenByDescending { it.totalCollisions }
            )
}

/**
 * Assembles everything Drive mode needs in one call, including which advisory
 * to show — so the glanceable screen never has to work anything out.
 */
class LoadDriveSituationUseCase(
    private val fetchNearbyDrivers: FetchNearbyDriversUseCase,
    private val collisionRepository: CollisionDataRepository
) {
    suspend operator fun invoke(at: Coordinate): DriveSituation {
        // Wide enough to pick up everyone on the road you are on. Narrowing it
        // here would silently hide cars: whether a driver is close enough to
        // act on is decided by relativeDistanceMetres and isImmediate(), which
        // is traffic position, not distance from a point on a map.
        val drivers = fetchNearbyDrivers(near = at, radiusMetres = 1_500.0)
        val hotspots = collisionRepository.hotspotsNear(at, 1_500.0)
        val nearest = hotspots.minByOrNull { at.distanceTo(it.coordinate) }

        return DriveSituation(
            nearbyDrivers = drivers,
            approachingHotspot = nearest,
            distanceToHotspotMetres = nearest?.let { at.distanceTo(it.coordinate) }
        )
    }
}
