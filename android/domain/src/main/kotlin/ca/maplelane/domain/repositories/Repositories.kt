package ca.maplelane.domain.repositories

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate

/**
 * Ports. The domain declares what it needs; the data layer decides how.
 *
 * Because these interfaces are owned by the domain module, the dependency arrow
 * points inward: :data depends on :domain, never the reverse, and Gradle
 * enforces it.
 */
interface DriverRepository {
    suspend fun currentDriver(): Driver?
    suspend fun save(driver: Driver)
    suspend fun clear()
}

/**
 * Supplies the other Maple Lane drivers around you.
 *
 * Returns [NearbyDriver], never [Driver], so no implementation of this port —
 * in-memory today, a live server later — is even able to hand back another
 * person's score.
 */
interface NearbyDriverRepository {
    suspend fun driversNear(coordinate: Coordinate, radiusMetres: Double): List<NearbyDriver>
}

interface CollisionDataRepository {
    suspend fun allHotspots(): List<CollisionHotspot>
    suspend fun hotspotsNear(coordinate: Coordinate, radiusMetres: Double): List<CollisionHotspot>
}
