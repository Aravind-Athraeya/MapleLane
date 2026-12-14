package ca.maplelane.data.remote

import ca.maplelane.domain.repositories.DriveSessionRepository
import ca.maplelane.domain.valueobjects.DrivePosition
import ca.maplelane.domain.valueobjects.DriveSession
import ca.maplelane.domain.valueobjects.Vehicle
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.encodeToString

/**
 * The drive session, held by the service.
 *
 * Holds the pseudonym for the length of a drive and throws it away at the
 * end. Deliberately **not** persisted: a handle that survived a relaunch
 * would outlive the drive it belongs to, which is the property the rotation
 * exists to remove.
 */
class RemoteDriveSessionRepository(
    private val client: ApiClient,
    /**
     * Reads the driver id the service assigned. Asked for each time rather
     * than cached, so this class never holds both halves of the pairing the
     * pseudonym exists to keep apart.
     */
    private val driverId: suspend () -> String?
) : DriveSessionRepository {

    private val mutex = Mutex()
    private var session: DriveSession? = null

    override suspend fun current(): DriveSession? = mutex.withLock {
        session?.takeIf { !it.isExpired(System.currentTimeMillis() / 1000) }
    }

    override suspend fun start(vehicle: Vehicle?): DriveSession = mutex.withLock {
        val id = driverId() ?: throw ApiClient.Failure.Validation(
            "Fill in your profile before you start a drive."
        )

        val payload = ApiClient.defaultJson.encodeToString(
            StartSessionPayload(
                driverId = id,
                vehicle = vehicle?.let { VehiclePayload(it.colour.wireName, it.body.wireName) }
            )
        )

        val started = client.decode<SessionDto>(client.post("drive-sessions", payload)).toDomain()
        session = started
        started
    }

    override suspend fun broadcast(position: DrivePosition) {
        val live = current() ?: throw ApiClient.Failure.NotFound

        val payload = ApiClient.defaultJson.encodeToString(
            BroadcastPayload(
                latitude = position.coordinate.latitude,
                longitude = position.coordinate.longitude,
                lane = position.lane.wireName,
                relativeDistanceMetres = position.relativeDistanceMetres
            )
        )
        client.put("drive-sessions/${live.id}/position", payload)
    }

    override suspend fun end() = mutex.withLock {
        session?.let {
            // Best effort. The handle expires on its own, so a failure here
            // delays the rotation rather than defeating it.
            runCatching { client.delete("drive-sessions/${it.id}") }
        }
        session = null
    }
}
