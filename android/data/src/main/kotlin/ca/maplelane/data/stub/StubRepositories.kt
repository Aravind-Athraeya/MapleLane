package ca.maplelane.data.stub

import ca.maplelane.domain.entities.Account
import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.entities.LanePosition
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.repositories.AuthRepository
import ca.maplelane.domain.repositories.CachedDriver
import ca.maplelane.domain.repositories.CollisionDataRepository
import ca.maplelane.domain.repositories.DriveSituationRepository
import ca.maplelane.domain.repositories.DriveSessionRepository
import ca.maplelane.domain.repositories.DriverRepository
import ca.maplelane.domain.repositories.NearbyDriverRepository
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.Credentials
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import ca.maplelane.domain.valueobjects.RoadScore
import ca.maplelane.domain.valueobjects.DrivePosition
import ca.maplelane.domain.valueobjects.DriveSession
import ca.maplelane.domain.valueobjects.ScoringModel
import ca.maplelane.domain.valueobjects.Vehicle
import ca.maplelane.data.remote.ApiClient

/**
 * Fixed answers standing in for the service.
 *
 * These are *not* a second implementation of the business rules. They return
 * canned responses — scores, bands, severities and advisories that the real
 * service computed once and that are now hardcoded — so Compose previews render
 * and tests run without a server.
 *
 * The distinction matters. The old `InMemory*` repositories held seed data and
 * let the domain compute over it, which is exactly the duplication this
 * migration removed. A stub that computes nothing cannot drift from the
 * service, because it has no opinion to drift with. If a stub's canned score is
 * wrong, the test that cares should be a backend test.
 */
class StubDriverRepository(
    private val driver: Driver? = StubData.driver,
    /**
     * The failure every network-backed call raises. Null is a reachable
     * service; a value stands in for the whole offline path, including the
     * cache being the only thing left to show.
     */
    private val failure: ApiClient.Failure? = null
) : DriverRepository {

    override suspend fun currentDriver(): Driver? = driver

    // A stub that is failing is, by construction, serving from cache: there is
    // nowhere else the driver could have come from.
    override suspend fun currentDriverWithFreshness() =
        CachedDriver(driver, isCached = failure != null)

    override suspend fun save(history: DrivingHistory): Driver {
        failure?.let { throw it }
        return driver ?: StubData.driver
    }

    override suspend fun previewScore(history: DrivingHistory): RoadScore {
        failure?.let { throw it }
        return (driver ?: StubData.driver).score
    }

    override suspend fun scoringModel(): ScoringModel {
        failure?.let { throw it }
        return ScoringModel.FALLBACK
    }

    override suspend fun clear() = Unit
}

class StubNearbyDriverRepository(
    private val drivers: List<NearbyDriver> = StubData.nearbyDrivers
) : NearbyDriverRepository {
    override suspend fun driversNear(coordinate: Coordinate, radiusMetres: Double) = drivers
}

class StubCollisionDataRepository(
    private val hotspots: List<CollisionHotspot> = StubData.hotspots
) : CollisionDataRepository {
    override suspend fun allHotspots() = hotspots
    override suspend fun hotspotsNear(coordinate: Coordinate, radiusMetres: Double) = hotspots
}

class StubDriveSituationRepository(
    private val situation: DriveSituation? = StubData.situation
) : DriveSituationRepository {
    override suspend fun situationAt(coordinate: Coordinate) =
        situation ?: throw ApiClient.Failure.Unreachable
}

/**
 * A drive session that starts instantly and records what it was told.
 */
class StubDriveSessionRepository(
    private val failure: ApiClient.Failure? = null
) : DriveSessionRepository {

    private var session: DriveSession? = null

    /** Positions this stub was asked to broadcast, for a test to assert on. */
    val broadcasts = mutableListOf<DrivePosition>()

    override suspend fun current() = session

    override suspend fun start(vehicle: Vehicle?): DriveSession {
        failure?.let { throw it }
        val now = System.currentTimeMillis() / 1000
        val started = DriveSession(
            id = "stub-session",
            startedAtEpochSeconds = now,
            expiresAtEpochSeconds = now + 4 * 3600,
            describes = vehicle?.describes ?: "a driver near you",
            positionTtlSeconds = 120
        )
        session = started
        return started
    }

    override suspend fun broadcast(position: DrivePosition) {
        failure?.let { throw it }
        session ?: throw ApiClient.Failure.NotFound
        broadcasts += position
    }

    override suspend fun end() {
        session = null
    }
}

/**
 * An account service that always says yes, unless told to say no.
 *
 * Records what it was asked so a test can assert the *absence* of a call —
 * "a password shorter than twelve characters never reaches the network" is a
 * claim about something not happening, and the only way to check it is to count.
 */
class StubAuthRepository(
    private val account: Account? = StubData.account,
    /**
     * What every call raises. A [ApiClient.Failure.Unauthorized] carrying the
     * service's own sentence is the interesting one: the screens must show that
     * wording rather than inventing their own.
     */
    private val failure: ApiClient.Failure? = null,
    /** Whether a stored refresh token is waiting to be spent. */
    private var hasStoredSession: Boolean = false
) : AuthRepository {

    /** Every credential this stub was asked to send, in order. */
    val attempts = mutableListOf<Credentials>()

    /** How many times a refresh was actually attempted. */
    var refreshCount = 0
        private set

    var signedOut = false
        private set

    private var signedIn: Account? = null
    private val listeners = mutableListOf<() -> Unit>()

    override suspend fun signUp(credentials: Credentials): Account {
        attempts += credentials
        failure?.let { throw it }
        return (account ?: StubData.account).also { signedIn = it }
    }

    override suspend fun signIn(credentials: Credentials): Account {
        attempts += credentials
        failure?.let { throw it }
        return (account ?: StubData.account).also { signedIn = it }
    }

    override suspend fun refresh(): Boolean {
        refreshCount++
        if (!hasStoredSession || failure != null) {
            // A refused refresh signs out rather than retrying. Looping here
            // is the failure mode the real implementation is arranged to
            // prevent, so the stub must not quietly behave better than it.
            hasStoredSession = false
            signOut()
            return false
        }
        signedIn = account ?: StubData.account
        return true
    }

    override suspend fun signOut() {
        signedIn = null
        signedOut = true
        listeners.forEach { it() }
    }

    override suspend fun currentAccount(): Account? = signedIn

    override suspend fun changePassword(currentPassword: String, newPassword: String) {
        failure?.let { throw it }
    }

    override suspend fun linkDriver(driverId: String) {
        failure?.let { throw it }
        signedIn = signedIn?.copy(driverId = driverId)
    }

    override fun onSessionEnded(listener: () -> Unit) {
        listeners += listener
    }
}

/** The deployment's choices, fixed. */
class StubClientConfigRepository(
    private val config: ca.maplelane.domain.valueobjects.ClientConfig =
        ca.maplelane.domain.valueobjects.ClientConfig.FALLBACK
) : ca.maplelane.domain.repositories.ClientConfigRepository {
    override suspend fun current() = config
}

/** Canned values, copied from real responses rather than computed here. */
object StubData {

    /**
     * 4 years, G2, no collisions, one claim. The service scores that 62, which
     * is Building.
     */
    val driver = Driver(
        id = "00000000-0000-0000-0000-00000000da7a",
        history = DrivingHistory(
            yearsLicensed = 4,
            licenceClass = LicenceClass.G2,
            atFaultCollisions = 0,
            insuranceClaims = 1
        ),
        score = RoadScore(
            value = 62,
            band = ExperienceBand.BUILDING,
            bandDisplayName = "Building",
            bandGuidance = "Confident in routine driving, less so in heavy merges.",
            contributions = listOf(
                RoadScore.Contribution("4 years licensed", 24, 60, 0.4),
                RoadScore.Contribution("G2 licence", 12, 24, 0.5),
                RoadScore.Contribution("No at-fault collisions", 30, 30, 1.0),
                RoadScore.Contribution("1 insurance claim", -4, 30, 0.133)
            )
        ),
        joinedAtEpochSeconds = 1_765_000_000L
    )

    /**
     * An account with no driver attached, which is the state a new sign-up is
     * in: the two tables are separate and the link is nullable, so "signed in
     * with no profile" is a normal thing to be rather than an edge case.
     */
    val account = Account(
        id = "00000000-0000-0000-0000-0000000acc07",
        email = "someone@example.com",
        driverId = null
    )

    fun nearbyDriver(
        id: String = "stub",
        band: ExperienceBand = ExperienceBand.LEARNING,
        licenceClass: LicenceClass = LicenceClass.G1,
        lane: LanePosition = LanePosition.RIGHT,
        metres: Double = 34.0,
        isImmediate: Boolean = true
    ) = NearbyDriver(
        id = id,
        band = band,
        bandGuidance = "Give extra space. Expect hesitation at merges and lights.",
        licenceClass = licenceClass,
        coordinate = Coordinate(43.1597, -79.9229),
        lane = lane,
        relativeDistanceMetres = metres,
        isImmediate = isImmediate
    )

    /**
     * The five drivers the seed migration creates, as the service returns
     * them: nearest first, bands derived from stored histories.
     */
    val nearbyDrivers = listOf(
        nearbyDriver("seed-1", ExperienceBand.SEASONED, LicenceClass.G, LanePosition.LEFT, -22.0),
        nearbyDriver("seed-2", ExperienceBand.LEARNING, LicenceClass.G1, LanePosition.RIGHT, 34.0),
        nearbyDriver("seed-3", ExperienceBand.BUILDING, LicenceClass.G2, LanePosition.CENTRE,
            -75.0, isImmediate = false),
        nearbyDriver("seed-4", ExperienceBand.BUILDING, LicenceClass.G2, LanePosition.RIGHT,
            118.0, isImmediate = false),
        nearbyDriver("seed-5", ExperienceBand.ESTABLISHED, LicenceClass.G, LanePosition.LEFT,
            205.0, isImmediate = false)
    )

    fun hotspot(
        id: String = "stub",
        name: String = "Upper James St & Rymal Rd W",
        total: Int = 48,
        perYear: Double = 16.0,
        severity: CollisionHotspot.Severity = CollisionHotspot.Severity.HIGH
    ) = CollisionHotspot(
        id = id,
        name = name,
        municipality = "Hamilton, ON",
        coordinate = Coordinate(43.2086, -79.8850),
        yearsOfData = 3,
        totalCollisions = total,
        rearEndCollisions = (total * 0.66).toInt(),
        collisionsByHour = listOf(
            1, 0, 0, 0, 1, 1, 2, 3, 3, 2, 2, 2,
            3, 2, 3, 4, 6, 5, 3, 2, 1, 1, 1, 0
        ),
        collisionsPerYear = perYear,
        rearEndShare = 0.66,
        severity = severity,
        severityDisplayName = severity.displayName,
        peakWindow = CollisionHotspot.PeakWindow(16, 18, 11),
        isPlaceholder = true
    )

    val hotspots = listOf(
        hotspot("h1"),
        hotspot("h2", "Upper James St & Mohawk Rd", 40, 13.3),
        hotspot("h3", "Main St W & Dundurn St S", 30, 10.0,
            CollisionHotspot.Severity.MODERATE),
        hotspot("h4", "Airport Rd W & Upper James St", 20, 6.7,
            CollisionHotspot.Severity.MODERATE)
    )

    val situation = DriveSituation(
        nearbyDrivers = nearbyDrivers,
        lanes = nearbyDrivers.groupBy { it.lane },
        advisory = DriveSituation.Advisory(
            kind = DriveSituation.Advisory.Kind.CAUTION_NEARBY,
            headline = "Learner nearby",
            message = "Give extra space. Expect hesitation at merges and lights.",
            driver = nearbyDrivers.first { it.band == ExperienceBand.LEARNING }
        ),
        approachingHotspot = hotspot(),
        distanceToHotspotMetres = 420.0
    )
}
