package ca.maplelane.domain.usecases

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.repositories.CollisionDataRepository
import ca.maplelane.domain.repositories.DriveSituationRepository
import ca.maplelane.domain.repositories.NearbyDriverRepository
import ca.maplelane.domain.valueobjects.Coordinate

/**
 * Collision history, most dangerous first.
 *
 * The sort used to be here: severity leads, then raw collision count, because a
 * list sorted by distance buries the thing you most need to know. That rule has
 * not changed — it moved. The service applies it now, so every client gets the
 * same order and none of them has to know the rule.
 */
class FetchCollisionHotspotsUseCase(private val repository: CollisionDataRepository) {
    suspend operator fun invoke(): List<CollisionHotspot> = repository.allHotspots()
}

/**
 * The other Maple Lane drivers around you, nearest first.
 *
 * The ordering is applied by the service, so the map and Drive mode agree on
 * what matters most without each working it out.
 */
class FetchNearbyDriversUseCase(private val repository: NearbyDriverRepository) {
    suspend operator fun invoke(
        coordinate: Coordinate,
        radiusMetres: Double = DEFAULT_RADIUS_METRES
    ): List<NearbyDriver> = repository.driversNear(coordinate, radiusMetres)

    companion object {
        const val DEFAULT_RADIUS_METRES = 1_500.0
    }
}

/**
 * Assembles everything Drive mode needs in one call.
 *
 * This use case used to fan out to two repositories, find the nearest hotspot,
 * and let [DriveSituation] apply the priority rule. All of that is one request
 * now: the service decides which advisory wins and groups the traffic into
 * lanes, because a screen glanced at from behind a wheel should not be doing
 * arithmetic.
 *
 * Throws when the service cannot be reached. Drive mode shows
 * [DriveSituation.Advisory.UNAVAILABLE] rather than inventing a reassuring
 * "road clear", which would be the single most dangerous thing this app could
 * get wrong.
 */
class LoadDriveSituationUseCase(private val repository: DriveSituationRepository) {
    suspend operator fun invoke(coordinate: Coordinate): DriveSituation =
        repository.situationAt(coordinate)
}
