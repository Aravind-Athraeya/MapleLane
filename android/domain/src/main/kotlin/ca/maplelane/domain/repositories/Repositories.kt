package ca.maplelane.domain.repositories

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.DrivePosition
import ca.maplelane.domain.valueobjects.DriveSession
import ca.maplelane.domain.valueobjects.Vehicle
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.RoadScore
import ca.maplelane.domain.valueobjects.ScoringModel

/**
 * Ports. The domain declares what it needs; the data layer decides how.
 *
 * Because these interfaces are owned by the domain module, the dependency arrow
 * points inward: :data depends on :domain, never the reverse, and Gradle
 * enforces it. In v0.3.0 the implementations behind them became HTTP clients,
 * and not one of these signatures had to mention that.
 */
interface DriverRepository {
    suspend fun currentDriver(): Driver?

    /**
     * The current driver plus whether that answer came from the cache rather
     * than the network, so a screen can label a stale score honestly.
     */
    suspend fun currentDriverWithFreshness(): CachedDriver

    /**
     * Saves the volunteered history and returns the driver as the service
     * computed them, score included.
     *
     * There is deliberately no `save(driver)`: this app has no scoring model,
     * so it has no business authoring a score and sending one back.
     */
    suspend fun save(history: DrivingHistory): Driver

    /**
     * Scores a history without storing it, so a form can show a live number.
     *
     * There is no local fallback on purpose: a number this app invented would
     * look identical on screen to one the service stands behind.
     */
    suspend fun previewScore(history: DrivingHistory): RoadScore

    /**
     * The weighting currently in use, so a screen can draw the band scale and
     * explain the number without hardcoding either.
     */
    suspend fun scoringModel(): ScoringModel

    suspend fun clear()
}

/** A driver and whether they came from the cache. */
data class CachedDriver(val driver: Driver?, val isCached: Boolean)

/**
 * Supplies the other Maple Lane drivers around you.
 *
 * Returns [NearbyDriver], never [Driver], so no implementation of this port is
 * even able to hand back another person's score — and as of v0.3.0, neither is
 * the wire it reads from.
 */
interface NearbyDriverRepository {
    suspend fun driversNear(coordinate: Coordinate, radiusMetres: Double): List<NearbyDriver>
}

interface CollisionDataRepository {
    suspend fun allHotspots(): List<CollisionHotspot>
    suspend fun hotspotsNear(coordinate: Coordinate, radiusMetres: Double): List<CollisionHotspot>
}

/**
 * Drive mode, assembled by the service: one request, one answer, including
 * which advisory wins and how the traffic groups into lanes.
 */
interface DriveSituationRepository {
    suspend fun situationAt(coordinate: Coordinate): DriveSituation
}

/**
 * One drive: the pseudonym other drivers see, and the position broadcast
 * while moving.
 *
 * [start] returns a session whose id is **not** your driver id. That
 * separation is the point: the handle is stable for one drive so a car can be
 * addressed at a junction, and retired when the drive ends so the same car
 * cannot be recognised tomorrow.
 */
interface DriveSessionRepository {
    /** Mints a pseudonym for this drive. Pass null to stay positional. */
    suspend fun start(vehicle: Vehicle?): DriveSession

    /** Records where you are now. */
    suspend fun broadcast(position: DrivePosition)

    /** Retires the pseudonym and stops the broadcast. */
    suspend fun end()

    /** The session currently in progress, if any. */
    suspend fun current(): DriveSession?
}

/** Where the deployment's client configuration comes from. */
interface ClientConfigRepository {
    suspend fun current(): ca.maplelane.domain.valueobjects.ClientConfig
}
