import XCTest

/// The drive session: the pseudonym other drivers see, and the position
/// broadcast while moving.
///
/// These test the app's half of the rotation the backend enforces. The
/// property worth protecting here is that the handle is treated as disposable
/// — nothing caches it, nothing expects it to mean anything after the drive.
final class DriveSessionTests: XCTestCase {

    func testStartingADriveMintsAHandleAndADescription() async throws {
        let repository = StubDriveSessionRepository()
        let start = StartDriveUseCase(repository: repository)

        let session = try await start(vehicle: Vehicle(colour: .silver, body: .sedan))

        XCTAssertEqual(session.describes, "the silver sedan")
        XCTAssertFalse(session.isExpired())
    }

    func testADriverWhoSharesNothingStillGetsASession() async throws {
        let repository = StubDriveSessionRepository()
        let start = StartDriveUseCase(repository: repository)

        let session = try await start(vehicle: nil)

        XCTAssertFalse(session.id.isEmpty)
        XCTAssertEqual(session.describes, "a driver near you")
    }

    func testEndingADriveDropsTheHandle() async throws {
        let repository = StubDriveSessionRepository()
        _ = try await StartDriveUseCase(repository: repository)()
        let currentBefore = await repository.current
        XCTAssertNotNil(currentBefore)

        await EndDriveUseCase(repository: repository)()

        let currentAfter = await repository.current
        XCTAssertNil(currentAfter, "the pseudonym must not outlive the drive")
    }

    func testBroadcastingWithoutADriveIsRefused() async {
        let repository = StubDriveSessionRepository()
        let broadcast = BroadcastPositionUseCase(repository: repository)

        do {
            try await broadcast(DrivePosition(coordinate: .mountHope))
            XCTFail("broadcasting outside a drive should fail")
        } catch {
            // Correct: there is no handle to broadcast under.
        }
    }

    func testPositionsAreSentAsGiven() async throws {
        let repository = StubDriveSessionRepository()
        _ = try await StartDriveUseCase(repository: repository)()
        let broadcast = BroadcastPositionUseCase(repository: repository)

        let somewhere = Coordinate(latitude: 43.2086, longitude: -79.8850)
        try await broadcast(DrivePosition(
            coordinate: somewhere, lane: .right, relativeDistanceMetres: 18
        ))

        let sent = await repository.broadcasts
        XCTAssertEqual(sent.count, 1)
        XCTAssertEqual(sent.first?.coordinate, somewhere,
                       "the app must send the real fix, not a constant")
        XCTAssertEqual(sent.first?.lane, .right)
    }

    /// The whole reason the handle exists: it is not supposed to mean anything
    /// tomorrow, so nothing in the app should be built on it persisting.
    func testTheHandleIsNotCachedAcrossDrives() async throws {
        let repository = StubDriveSessionRepository()

        let first = try await StartDriveUseCase(repository: repository)()
        await EndDriveUseCase(repository: repository)()
        let afterEnd = await repository.current
        XCTAssertNil(afterEnd)

        let second = try await StartDriveUseCase(repository: repository)()

        // The stub returns a fixed id, so this asserts the lifecycle rather
        // than the randomness — the rotation itself is the service's job and
        // is tested in backend/pkg/domain/privacy_test.go.
        XCTAssertFalse(second.isExpired())
        XCTAssertEqual(first.describes, second.describes)
    }

    func testBroadcastIntervalStaysInsideTheServersTTL() {
        let session = DriveSession(
            id: "s", startedAt: Date(), expiresAt: Date().addingTimeInterval(3600),
            describes: "the silver sedan", positionTTL: 120
        )

        XCTAssertLessThan(session.broadcastInterval, session.positionTTL,
                          "broadcasting slower than the TTL drops you off the map")
        XCTAssertGreaterThanOrEqual(session.broadcastInterval, 5,
                                    "broadcasting faster than this is battery for nothing")
    }

    func testAnExpiredSessionKnowsItIsExpired() {
        let session = DriveSession(
            id: "s",
            startedAt: Date().addingTimeInterval(-7200),
            expiresAt: Date().addingTimeInterval(-60),
            describes: "a driver near you",
            positionTTL: 120
        )

        XCTAssertTrue(session.isExpired())
    }

    // MARK: The vehicle descriptor

    func testTheDescriptorIsColourAndBodyOnly() {
        let vehicle = Vehicle(colour: .silver, body: .sedan)
        let properties = Mirror(reflecting: vehicle).children.compactMap(\.label).sorted()

        XCTAssertEqual(properties, ["body", "colour"],
                       "a make would be distinctive enough to identify an unusual car")
    }

    func testSUVIsCapitalisedAndTheRestAreNot() {
        XCTAssertEqual(Vehicle(colour: .white, body: .suv).describes, "the white SUV")
        XCTAssertEqual(Vehicle(colour: .blue, body: .pickup).describes, "the blue pickup")
    }

    /// A vehicle belongs to a drive, never to a person. If it ever appears on
    /// `Driver`, it has become a durable identifier again.
    func testTheDescriptorNeverReachesTheProfile() throws {
        let properties = Mirror(reflecting: Driver.stub)
            .children.compactMap(\.label)

        for field in properties {
            XCTAssertFalse(field.lowercased().contains("vehicle"),
                           "Driver gained \(field): a vehicle on a profile outlives the drive")
        }

        let history = try DrivingHistory(
            yearsLicensed: 4, licenceClass: .g2,
            atFaultCollisions: 0, insuranceClaims: 1
        )
        for field in Mirror(reflecting: history).children.compactMap(\.label) {
            XCTAssertFalse(field.lowercased().contains("vehicle"))
        }
    }
}
