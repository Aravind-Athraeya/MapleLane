package ca.maplelane.data.remote

import ca.maplelane.domain.valueobjects.DriveSession
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.time.Instant

@Serializable
data class VehiclePayload(val colour: String, val body: String)

@Serializable
data class StartSessionPayload(
    @SerialName("driver_id") val driverId: String,
    val vehicle: VehiclePayload? = null
)

@Serializable
data class BroadcastPayload(
    val latitude: Double,
    val longitude: Double,
    val lane: String,
    @SerialName("relative_distance_metres") val relativeDistanceMetres: Double
)

@Serializable
data class SessionDto(
    val id: String,
    @SerialName("started_at") val startedAt: String,
    @SerialName("expires_at") val expiresAt: String,
    val describes: String = "a driver near you",
    @SerialName("position_ttl_seconds") val positionTtlSeconds: Int = 120
)

@Serializable
data class VehicleDto(val colour: String, val body: String)

fun SessionDto.toDomain() = DriveSession(
    id = id,
    startedAtEpochSeconds = epochOf(startedAt),
    expiresAtEpochSeconds = epochOf(expiresAt),
    describes = describes,
    positionTtlSeconds = positionTtlSeconds
)

private fun epochOf(timestamp: String): Long =
    runCatching { Instant.parse(timestamp).epochSecond }.getOrDefault(0L)
