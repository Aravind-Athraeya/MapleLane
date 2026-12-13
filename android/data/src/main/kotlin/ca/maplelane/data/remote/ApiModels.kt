package ca.maplelane.data.remote

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.entities.LanePosition
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import ca.maplelane.domain.valueobjects.RoadScore
import ca.maplelane.domain.valueobjects.ScoringModel
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.time.Instant

/**
 * The wire format, mirroring the service's OpenAPI document.
 *
 * Deliberately separate from the domain types rather than making the domain
 * `@Serializable`. Two reasons: `:domain` must not know a wire format exists —
 * it has no serialization dependency and Gradle keeps it that way — and a DTO
 * can change shape when the API version does without dragging every screen
 * with it.
 */

@Serializable
data class ErrorEnvelope(val code: String, val message: String)

// MARK: Drivers

@Serializable
data class HistoryPayload(
    @SerialName("years_licensed") val yearsLicensed: Int,
    @SerialName("licence_class") val licenceClass: String,
    @SerialName("at_fault_collisions") val atFaultCollisions: Int,
    @SerialName("insurance_claims") val insuranceClaims: Int
)

@Serializable
data class HistoryDto(
    @SerialName("years_licensed") val yearsLicensed: Int,
    @SerialName("licence_class") val licenceClass: String,
    @SerialName("licence_display_name") val licenceDisplayName: String = "",
    @SerialName("at_fault_collisions") val atFaultCollisions: Int,
    @SerialName("insurance_claims") val insuranceClaims: Int
)

@Serializable
data class ContributionDto(
    val label: String,
    val points: Int,
    val maximum: Int,
    @SerialName("is_penalty") val isPenalty: Boolean = false,
    val fraction: Double
)

@Serializable
data class ScoreDto(
    val value: Int,
    val band: String,
    @SerialName("band_display_name") val bandDisplayName: String = "",
    @SerialName("band_guidance") val bandGuidance: String = "",
    val contributions: List<ContributionDto> = emptyList()
)

@Serializable
data class DriverDto(
    val id: String,
    val history: HistoryDto,
    val score: ScoreDto,
    @SerialName("joined_at") val joinedAt: String
)

@Serializable
data class ScoringBandDto(
    val band: String,
    @SerialName("display_name") val displayName: String = "",
    val guidance: String = "",
    val lower: Int,
    val upper: Int
)

@Serializable
data class ScoringModelDto(
    val min: Int,
    val max: Int,
    val provisional: Boolean = true,
    val note: String = "",
    val bands: List<ScoringBandDto> = emptyList()
)

// MARK: Nearby drivers

@Serializable
data class CoordinateDto(val latitude: Double, val longitude: Double)

/**
 * Another driver, as the service describes them.
 *
 * There is no `score` property here, and there is no `score` key in the JSON
 * either. The privacy promise is no longer a rule this app follows; it is a
 * thing the app is unable to break, because the number is not in the response.
 * `PrivacyModelTest` fails if anyone adds one.
 */
@Serializable
data class NearbyDriverDto(
    val id: String,
    val band: String,
    @SerialName("band_display_name") val bandDisplayName: String = "",
    @SerialName("band_guidance") val bandGuidance: String = "",
    @SerialName("licence_class") val licenceClass: String,
    @SerialName("licence_display_name") val licenceDisplayName: String = "",
    val coordinate: CoordinateDto,
    val lane: String,
    @SerialName("lane_display_name") val laneDisplayName: String = "",
    @SerialName("relative_distance_metres") val relativeDistanceMetres: Double,
    @SerialName("is_immediate") val isImmediate: Boolean = false,
    @SerialName("is_ahead") val isAhead: Boolean = false
)

// MARK: Hotspots

@Serializable
data class PeakWindowDto(
    @SerialName("start_hour") val startHour: Int,
    @SerialName("end_hour") val endHour: Int,
    val count: Int
)

@Serializable
data class HotspotDto(
    val id: String,
    val name: String,
    val municipality: String,
    val coordinate: CoordinateDto,
    @SerialName("years_of_data") val yearsOfData: Int,
    @SerialName("total_collisions") val totalCollisions: Int,
    @SerialName("rear_end_collisions") val rearEndCollisions: Int,
    @SerialName("collisions_by_hour") val collisionsByHour: List<Int> = emptyList(),
    @SerialName("collisions_per_year") val collisionsPerYear: Double = 0.0,
    @SerialName("rear_end_share") val rearEndShare: Double = 0.0,
    val severity: String,
    @SerialName("severity_display_name") val severityDisplayName: String = "",
    @SerialName("peak_window") val peakWindow: PeakWindowDto? = null,
    @SerialName("is_placeholder") val isPlaceholder: Boolean = true,
    @SerialName("distance_metres") val distanceMetres: Double? = null
)

// MARK: Drive

@Serializable
data class AdvisoryDto(
    val kind: String,
    val headline: String = "",
    val message: String = "",
    val driver: NearbyDriverDto? = null,
    val hotspot: HotspotDto? = null,
    @SerialName("distance_metres") val distanceMetres: Int? = null
)

@Serializable
data class LaneGroupDto(
    val lane: String,
    @SerialName("lane_display_name") val laneDisplayName: String = "",
    val drivers: List<NearbyDriverDto> = emptyList()
)

@Serializable
data class DriveSituationDto(
    val advisory: AdvisoryDto,
    val lanes: List<LaneGroupDto> = emptyList(),
    val drivers: List<NearbyDriverDto> = emptyList(),
    @SerialName("approaching_hotspot") val approachingHotspot: HotspotDto? = null,
    @SerialName("distance_to_hotspot_metres") val distanceToHotspotMetres: Double? = null
)

// MARK: - Mapping to the domain

fun CoordinateDto.toDomain() = Coordinate(latitude = latitude, longitude = longitude)

fun ContributionDto.toDomain() = RoadScore.Contribution(
    label = label,
    points = points,
    maximum = maximum,
    fraction = fraction
)

fun ScoreDto.toDomain() = RoadScore(
    value = value,
    band = ExperienceBand.fromWire(band),
    bandDisplayName = bandDisplayName,
    bandGuidance = bandGuidance,
    contributions = contributions.map { it.toDomain() }
)

fun HistoryDto.toDomain() = DrivingHistory(
    yearsLicensed = yearsLicensed,
    licenceClass = LicenceClass.fromWire(licenceClass),
    atFaultCollisions = atFaultCollisions,
    insuranceClaims = insuranceClaims
)

fun DriverDto.toDomain() = Driver(
    id = id,
    history = history.toDomain(),
    score = score.toDomain(),
    joinedAtEpochSeconds = runCatching { Instant.parse(joinedAt).epochSecond }.getOrDefault(0L)
)

fun ScoringModelDto.toDomain() = ScoringModel(
    minimum = min,
    maximum = max,
    isProvisional = provisional,
    note = note,
    bands = bands.map {
        ScoringModel.Band(
            band = ExperienceBand.fromWire(it.band),
            displayName = it.displayName,
            guidance = it.guidance,
            lower = it.lower,
            upper = it.upper
        )
    }
)

fun NearbyDriverDto.toDomain() = NearbyDriver(
    id = id,
    band = ExperienceBand.fromWire(band),
    bandGuidance = bandGuidance,
    licenceClass = LicenceClass.fromWire(licenceClass),
    coordinate = coordinate.toDomain(),
    lane = LanePosition.fromWire(lane),
    relativeDistanceMetres = relativeDistanceMetres,
    isImmediate = isImmediate
)

fun HotspotDto.toDomain() = CollisionHotspot(
    id = id,
    name = name,
    municipality = municipality,
    coordinate = coordinate.toDomain(),
    yearsOfData = yearsOfData,
    totalCollisions = totalCollisions,
    rearEndCollisions = rearEndCollisions,
    collisionsByHour = collisionsByHour,
    collisionsPerYear = collisionsPerYear,
    rearEndShare = rearEndShare,
    severity = CollisionHotspot.Severity.fromWire(severity),
    severityDisplayName = severityDisplayName,
    peakWindow = peakWindow?.let {
        CollisionHotspot.PeakWindow(it.startHour, it.endHour, it.count)
    },
    isPlaceholder = isPlaceholder
)

fun AdvisoryDto.toDomain() = DriveSituation.Advisory(
    kind = DriveSituation.Advisory.Kind.fromWire(kind),
    headline = headline,
    message = message,
    driver = driver?.toDomain(),
    hotspot = hotspot?.toDomain(),
    distanceMetres = distanceMetres
)

fun DriveSituationDto.toDomain() = DriveSituation(
    nearbyDrivers = drivers.map { it.toDomain() },
    lanes = lanes.associate { group ->
        LanePosition.fromWire(group.lane) to group.drivers.map { it.toDomain() }
    },
    advisory = advisory.toDomain(),
    approachingHotspot = approachingHotspot?.toDomain(),
    distanceToHotspotMetres = distanceToHotspotMetres
)
