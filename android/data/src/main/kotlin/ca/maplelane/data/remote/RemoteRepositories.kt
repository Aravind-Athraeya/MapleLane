package ca.maplelane.data.remote

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.repositories.CachedDriver
import ca.maplelane.domain.repositories.CollisionDataRepository
import ca.maplelane.domain.repositories.DriveSituationRepository
import ca.maplelane.domain.repositories.DriverRepository
import ca.maplelane.domain.repositories.NearbyDriverRepository
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.RoadScore
import ca.maplelane.domain.valueobjects.ScoringModel
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.encodeToString

/**
 * Remembers the last profile the service returned.
 *
 * The app does not compute scores any more, so without this a bad connection
 * means an empty Profile screen. Caching the server's last answer keeps a
 * single source of truth — the number still only ever comes from the service —
 * while giving the screen something honest to show, labelled as cached.
 *
 * An interface so `:data` stays free of Android: the app module supplies a
 * SharedPreferences-backed one, tests supply an in-memory one.
 */
interface DriverCache {
    fun savedDriverId(): String?
    fun cachedDriver(): Driver?
    fun save(driver: Driver)
    fun clear()
}

/** For tests and previews. */
class InMemoryDriverCache(private var stored: Driver? = null) : DriverCache {
    override fun savedDriverId(): String? = stored?.id
    override fun cachedDriver(): Driver? = stored
    override fun save(driver: Driver) { stored = driver }
    override fun clear() { stored = null }
}

/**
 * The driver profile, held by the service.
 *
 * Implements the same [DriverRepository] the in-memory store did. The `Mutex`
 * behind the suspend functions is the Android answer to iOS's `actor`: one
 * writer at a time, enforced rather than remembered.
 */
class RemoteDriverRepository(
    private val client: ApiClient,
    private val cache: DriverCache = InMemoryDriverCache()
) : DriverRepository {

    private val mutex = Mutex()
    private var currentId: String? = cache.savedDriverId()

    override suspend fun currentDriver(): Driver? = currentDriverWithFreshness().driver

    override suspend fun currentDriverWithFreshness(): CachedDriver = mutex.withLock {
        val id = currentId ?: return CachedDriver(null, isCached = false)

        try {
            val driver = client.decode<DriverDto>(client.get("drivers/$id")).toDomain()
            cache.save(driver)
            CachedDriver(driver, isCached = false)
        } catch (error: ApiClient.Failure.NotFound) {
            // The service forgot us — a reset database during development, or a
            // profile cleared on another device. Forget the id rather than
            // retrying it forever.
            cache.clear()
            currentId = null
            CachedDriver(null, isCached = false)
        } catch (error: ApiClient.Failure) {
            // Unreachable, or something we could not parse. Fall back to the
            // last score the server gave us rather than showing nothing.
            CachedDriver(cache.cachedDriver(), isCached = true)
        }
    }

    override suspend fun save(history: DrivingHistory): Driver = mutex.withLock {
        val payload = ApiClient.defaultJson.encodeToString(history.toPayload())
        val id = currentId

        val response = if (id != null) {
            // You are the same driver after a birthday: update, keep the id.
            try {
                client.put("drivers/$id", payload)
            } catch (error: ApiClient.Failure.NotFound) {
                // The service lost the profile; create a fresh one rather than
                // failing the save.
                cache.clear()
                currentId = null
                client.post("drivers", payload)
            }
        } else {
            client.post("drivers", payload)
        }

        val driver = client.decode<DriverDto>(response).toDomain()
        currentId = driver.id
        cache.save(driver)
        driver
    }

    override suspend fun previewScore(history: DrivingHistory): RoadScore {
        val payload = ApiClient.defaultJson.encodeToString(history.toPayload())
        return client.decode<ScoreDto>(client.post("score-preview", payload)).toDomain()
    }

    override suspend fun scoringModel(): ScoringModel =
        client.decode<ScoringModelDto>(client.get("scoring-model")).toDomain()

    /**
     * Removes the driver and any broadcast position. "No identity, ever" means
     * clearing a profile leaves nothing behind, locally or on the server.
     */
    override suspend fun clear() = mutex.withLock {
        currentId?.let {
            // Best effort. A failure here must not leave the app believing it
            // still has a profile it has already forgotten locally.
            runCatching { client.delete("drivers/$it") }
        }
        cache.clear()
        currentId = null
    }

    private fun DrivingHistory.toPayload() = HistoryPayload(
        yearsLicensed = yearsLicensed,
        licenceClass = licenceClass.wireName,
        atFaultCollisions = atFaultCollisions,
        insuranceClaims = insuranceClaims
    )
}

/**
 * Collision history, served by the backend.
 *
 * The hotspots arrive already ordered most dangerous first and already carrying
 * their severity and peak window, so this class does no work beyond decoding.
 * That is the point: the ordering and the thresholds are product decisions, and
 * product decisions now live in one place.
 */
class RemoteCollisionDataRepository(
    private val client: ApiClient
) : CollisionDataRepository {

    override suspend fun allHotspots(): List<CollisionHotspot> = try {
        client.decode<List<HotspotDto>>(client.get("hotspots")).map { it.toDomain() }
    } catch (error: ApiClient.Failure) {
        emptyList()
    }

    override suspend fun hotspotsNear(
        coordinate: Coordinate,
        radiusMetres: Double
    ): List<CollisionHotspot> = try {
        client.decode<List<HotspotDto>>(
            client.get("hotspots/near", coordinate.asQuery(radiusMetres))
        ).map { it.toDomain() }
    } catch (error: ApiClient.Failure) {
        emptyList()
    }
}

/**
 * The other Maple Lane drivers around you.
 *
 * Returns [NearbyDriver], so this implementation has no access to anyone else's
 * road score — and now, neither does the wire it reads from. When the in-memory
 * version said "a live server later", this is the client it meant.
 */
class RemoteNearbyDriverRepository(
    private val client: ApiClient,
    /**
     * Your own id, so you are not shown to yourself as nearby traffic.
     *
     * **Not wired up yet, and harmless until it is.** Nothing in the app
     * broadcasts a position, so your driver has no row in `driver_positions`
     * and cannot come back in this list. The parameter exists because the
     * service already supports and tests `exclude_id`; the day the app starts
     * broadcasting, `AppDependencies` has to start passing it, and this
     * comment is the reminder.
     */
    var excludeId: String? = null
) : NearbyDriverRepository {

    override suspend fun driversNear(
        coordinate: Coordinate,
        radiusMetres: Double
    ): List<NearbyDriver> = try {
        client.decode<List<NearbyDriverDto>>(
            client.get("nearby-drivers", coordinate.asQuery(radiusMetres, excludeId))
        ).map { it.toDomain() }
    } catch (error: ApiClient.Failure) {
        emptyList()
    }
}

/** Drive mode, assembled by the service: one request, one answer. */
class RemoteDriveSituationRepository(
    private val client: ApiClient,
    /** See [RemoteNearbyDriverRepository.excludeId]: not wired up yet. */
    var excludeId: String? = null
) : DriveSituationRepository {

    override suspend fun situationAt(coordinate: Coordinate): DriveSituation {
        val query = buildMap {
            put("lat", coordinate.latitude.toString())
            put("lon", coordinate.longitude.toString())
            excludeId?.let { put("exclude_id", it) }
        }
        return client.decode<DriveSituationDto>(
            client.get("drive-situation", query)
        ).toDomain()
    }
}

private fun Coordinate.asQuery(
    radiusMetres: Double,
    excludeId: String? = null
): Map<String, String> = buildMap {
    put("lat", latitude.toString())
    put("lon", longitude.toString())
    put("radius_m", radiusMetres.toInt().toString())
    excludeId?.let { put("exclude_id", it) }
}
