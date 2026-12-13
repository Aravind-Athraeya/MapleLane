package ca.maplelane.data.inmemory

import ca.maplelane.data.seed.SampleCollisionData
import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.repositories.CollisionDataRepository
import ca.maplelane.domain.repositories.DriverRepository
import ca.maplelane.domain.repositories.NearbyDriverRepository
import ca.maplelane.domain.valueobjects.Coordinate
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Holds the driver profile for the lifetime of the process.
 *
 * A [Mutex] serialises reads and writes — the Kotlin equivalent of the actor
 * the iOS build uses, and the reason the repository interface is `suspend`.
 * Swapping this for DataStore or Room means writing a new class that implements
 * [DriverRepository]; nothing above it changes.
 */
class InMemoryDriverRepository(seed: Driver? = null) : DriverRepository {

    private val mutex = Mutex()
    private var driver: Driver? = seed

    override suspend fun currentDriver(): Driver? = mutex.withLock { driver }

    override suspend fun save(driver: Driver) = mutex.withLock { this.driver = driver }

    override suspend fun clear() = mutex.withLock { driver = null }
}

/**
 * The other Maple Lane drivers around you.
 *
 * Returns [NearbyDriver], so even this implementation has no access to anyone
 * else's road score. When it becomes a live server client, that property of the
 * port is what keeps the privacy model intact across the wire.
 */
class InMemoryNearbyDriverRepository(
    private val seeded: List<NearbyDriver> = SampleCollisionData.nearbyDrivers()
) : NearbyDriverRepository {

    override suspend fun driversNear(
        coordinate: Coordinate,
        radiusMetres: Double
    ): List<NearbyDriver> =
        seeded.filter { coordinate.distanceTo(it.coordinate) <= radiusMetres }
}

/**
 * Collision history, held in memory for now.
 *
 * The half of the product that works on day one with no other users, so the
 * first repository that should be backed by real data.
 */
class InMemoryCollisionDataRepository(
    private val seeded: List<CollisionHotspot> = SampleCollisionData.hotspots()
) : CollisionDataRepository {

    override suspend fun allHotspots(): List<CollisionHotspot> = seeded

    override suspend fun hotspotsNear(
        coordinate: Coordinate,
        radiusMetres: Double
    ): List<CollisionHotspot> =
        seeded.filter { coordinate.distanceTo(it.coordinate) <= radiusMetres }
}
