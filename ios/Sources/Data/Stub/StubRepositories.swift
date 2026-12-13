import Foundation

/// Fixed answers standing in for the service.
///
/// These are *not* a second implementation of the business rules. They return
/// canned responses — scores, bands, severities and advisories that the real
/// service computed once and that are now hardcoded — so SwiftUI previews
/// render and view model tests run without a server on localhost.
///
/// The distinction matters. The old `InMemory*` repositories held seed data
/// and let the Domain compute over it, which is exactly the duplication this
/// migration removed. A stub that computes nothing cannot drift from the
/// service, because it has no opinion to drift with. If a stub's canned score
/// is wrong, the test that cares should be a backend test.
public struct StubDriverRepository: DriverRepository {

    private let driver: Driver?
    private let failure: APIClient.Failure?

    public init(driver: Driver? = .stub, failing failure: APIClient.Failure? = nil) {
        self.driver = driver
        self.failure = failure
    }

    public func currentDriver() async -> Driver? { driver }

    public func currentDriverWithFreshness() async -> (driver: Driver?, isCached: Bool) {
        (driver, failure != nil)
    }

    public func save(history: DrivingHistory) async throws -> Driver {
        if let failure { throw failure }
        return driver ?? .stub
    }

    public func previewScore(history: DrivingHistory) async throws -> RoadScore {
        if let failure { throw failure }
        return (driver ?? .stub).score
    }

    public func scoringModel() async throws -> ScoringModel {
        if let failure { throw failure }
        return .fallback
    }

    public func clear() async {}
}

public struct StubNearbyDriverRepository: NearbyDriverRepository {

    private let drivers: [NearbyDriver]

    public init(drivers: [NearbyDriver] = NearbyDriver.stubs) {
        self.drivers = drivers
    }

    public func drivers(near coordinate: Coordinate, radiusMetres: Double) async -> [NearbyDriver] {
        drivers
    }
}

public struct StubCollisionDataRepository: CollisionDataRepository {

    private let hotspots: [CollisionHotspot]

    public init(hotspots: [CollisionHotspot] = CollisionHotspot.stubs) {
        self.hotspots = hotspots
    }

    public func allHotspots() async -> [CollisionHotspot] { hotspots }

    public func hotspots(
        near coordinate: Coordinate, radiusMetres: Double
    ) async -> [CollisionHotspot] {
        hotspots
    }
}

public struct StubDriveSituationRepository: DriveSituationRepository {

    private let situation: DriveSituation?

    public init(situation: DriveSituation? = .stub) {
        self.situation = situation
    }

    public func situation(at coordinate: Coordinate) async throws -> DriveSituation {
        guard let situation else { throw APIClient.Failure.unreachable }
        return situation
    }
}

/// A drive session that starts instantly and records what it was told.
public actor StubDriveSessionRepository: DriveSessionRepository {

    private var session: DriveSession?
    private let failing: APIClient.Failure?
    /// Positions this stub was asked to broadcast, so a test can assert on
    /// what the app actually sent.
    public private(set) var broadcasts: [DrivePosition] = []

    public init(failing: APIClient.Failure? = nil) {
        self.failing = failing
    }

    public var current: DriveSession? { session }

    public func start(vehicle: Vehicle?) async throws -> DriveSession {
        if let failing { throw failing }
        let started = DriveSession(
            id: "stub-session",
            startedAt: Date(),
            expiresAt: Date().addingTimeInterval(4 * 3600),
            describes: vehicle?.describes ?? "a driver near you",
            positionTTL: 120
        )
        session = started
        return started
    }

    public func broadcast(_ position: DrivePosition) async throws {
        if let failing { throw failing }
        guard session != nil else { throw APIClient.Failure.notFound }
        broadcasts.append(position)
    }

    public func end() async {
        session = nil
    }
}

// MARK: - Canned values

public extension Driver {
    /// 4 years, G2, no collisions, one claim. The service scores that 62,
    /// which is Building. Taken from a real response, not computed here.
    static let stub: Driver = {
        let history = try! DrivingHistory(
            yearsLicensed: 4, licenceClass: .g2,
            atFaultCollisions: 0, insuranceClaims: 1
        )
        return Driver(
            id: "00000000-0000-0000-0000-00000000da7a",
            history: history,
            score: RoadScore(
                value: 62,
                band: .building,
                bandDisplayName: "Building",
                bandGuidance: "Confident in routine driving, less so in heavy merges.",
                contributions: [
                    .init(label: "4 years licensed", points: 24, maximum: 60, fraction: 0.4),
                    .init(label: "G2 licence", points: 12, maximum: 24, fraction: 0.5),
                    .init(label: "No at-fault collisions", points: 30, maximum: 30, fraction: 1),
                    .init(label: "1 insurance claim", points: -4, maximum: 30, fraction: 0.133)
                ]
            ),
            joinedAt: Date(timeIntervalSince1970: 1_765_000_000)
        )
    }()
}

public extension NearbyDriver {
    static func stub(
        id: String = "stub",
        band: ExperienceBand = .learning,
        licenceClass: LicenceClass = .g1,
        lane: LanePosition = .right,
        metres: Double = 34,
        isImmediate: Bool = true,
        vehicle: Vehicle? = nil
    ) -> NearbyDriver {
        NearbyDriver(
            id: id,
            band: band,
            bandGuidance: "Give extra space. Expect hesitation at merges and lights.",
            licenceClass: licenceClass,
            coordinate: Coordinate(latitude: 43.1597, longitude: -79.9229),
            lane: lane,
            relativeDistanceMetres: metres,
            isImmediate: isImmediate,
            vehicle: vehicle,
            describes: vehicle?.describes ?? "a driver near you"
        )
    }

    /// The five drivers the seed migration creates, as the service returns
    /// them: nearest first, bands derived from stored histories.
    static let stubs: [NearbyDriver] = [
        .stub(id: "seed-1", band: .seasoned, licenceClass: .g, lane: .left, metres: -22),
        .stub(id: "seed-2", band: .learning, licenceClass: .g1, lane: .right, metres: 34),
        .stub(id: "seed-3", band: .building, licenceClass: .g2, lane: .centre, metres: -75,
              isImmediate: false),
        .stub(id: "seed-4", band: .building, licenceClass: .g2, lane: .right, metres: 118,
              isImmediate: false),
        .stub(id: "seed-5", band: .established, licenceClass: .g, lane: .left, metres: 205,
              isImmediate: false)
    ]
}

public extension CollisionHotspot {
    static func stub(
        id: String = "stub",
        name: String = "Upper James St & Rymal Rd W",
        total: Int = 48,
        perYear: Double = 16,
        severity: Severity = .high,
        hours: [Int] = [1, 0, 0, 0, 1, 1, 2, 3, 3, 2, 2, 2,
                        3, 2, 3, 4, 6, 5, 3, 2, 1, 1, 1, 0]
    ) -> CollisionHotspot {
        CollisionHotspot(
            id: id,
            name: name,
            municipality: "Hamilton, ON",
            coordinate: Coordinate(latitude: 43.2086, longitude: -79.8850),
            yearsOfData: 3,
            totalCollisions: total,
            rearEndCollisions: Int(Double(total) * 0.66),
            collisionsByHour: hours,
            collisionsPerYear: perYear,
            rearEndShare: 0.66,
            severity: severity,
            severityDisplayName: severity.displayName,
            peakWindow: PeakWindow(startHour: 16, endHour: 18, count: 11),
            isPlaceholder: true
        )
    }

    static let stubs: [CollisionHotspot] = [
        .stub(id: "h1"),
        .stub(id: "h2", name: "Upper James St & Mohawk Rd", total: 40, perYear: 13.3),
        .stub(id: "h3", name: "Main St W & Dundurn St S", total: 30, perYear: 10,
              severity: .moderate),
        .stub(id: "h4", name: "Airport Rd W & Upper James St", total: 20, perYear: 6.7,
              severity: .moderate)
    ]
}

public extension DriveSituation {
    static let stub: DriveSituation = {
        let drivers = NearbyDriver.stubs
        let learner = drivers.first { $0.band == .learning }!
        return DriveSituation(
            nearbyDrivers: drivers,
            lanes: Dictionary(grouping: drivers, by: \.lane),
            advisory: Advisory(
                kind: .cautionNearby,
                headline: "Learner nearby",
                message: "Give extra space. Expect hesitation at merges and lights.",
                driver: learner
            ),
            approachingHotspot: .stub(),
            distanceToHotspotMetres: 420
        )
    }()
}
