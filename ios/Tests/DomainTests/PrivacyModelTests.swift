import XCTest

/// Guards the one rule the whole product rests on: you never learn another
/// driver's exact score.
///
/// As of v0.3.0 this is guarded in two places, and the second one is new. The
/// type still cannot carry a score — that is the test below that reflects over
/// `NearbyDriver`. But the *wire format* cannot carry one either, which is the
/// stronger guarantee: a type-system rule only binds this build of this app,
/// whereas a field the server never sends cannot be rendered by any client at
/// all. The service-side half of this lives in
/// `backend/pkg/nearby/privacy_test.go`.
final class PrivacyModelTests: XCTestCase {

    private let sample = NearbyDriver.stub(band: .building, licenceClass: .g2)

    // MARK: The domain type

    func testNearbyDriverExposesNoScore() {
        let properties = Mirror(reflecting: sample).children.compactMap(\.label)
        XCTAssertFalse(properties.contains("score"),
                       "NearbyDriver must never carry another driver's road score")
        XCTAssertFalse(properties.contains("history"),
                       "NearbyDriver must never carry another driver's answers")
    }

    func testNearbyDriverExposesNoIdentifyingDetail() {
        // Note "vehicle" is absent from this list and present in the profile
        // one below. That single word is the whole design: a descriptor
        // attached to one drive and discarded with it helps a stranger point
        // at a car at a junction; the same descriptor attached to a person is
        // a durable identifier.
        let properties = Mirror(reflecting: sample).children.compactMap(\.label)
        for forbidden in ["name", "firstName", "lastName", "plate",
                          "licenceNumber", "driverId", "driverID"] {
            XCTAssertFalse(properties.contains(forbidden),
                           "NearbyDriver must never carry \(forbidden)")
        }
    }

    func testTheOnlyPublicSignalIsTheBandAndLicenceClass() {
        XCTAssertEqual(sample.band, .building)
        XCTAssertEqual(sample.licenceClass, .g2)
    }

    func testDrivingHistoryCollectsNothingIdentifying() throws {
        let history = try DrivingHistory(
            yearsLicensed: 4, licenceClass: .g2,
            atFaultCollisions: 0, insuranceClaims: 1
        )
        let properties = Mirror(reflecting: history).children.compactMap(\.label).sorted()
        XCTAssertEqual(properties,
                       ["atFaultCollisions", "insuranceClaims", "licenceClass", "yearsLicensed"],
                       "The app must never collect a field it does not need")
    }

    // MARK: The wire format

    /// The decoder must not even have a place to put a score.
    ///
    /// If someone adds `score` to `NearbyDriverDTO`, this fails — and it is
    /// right to, because the next step after decoding a number is rendering it.
    func testNearbyDriverDTOHasNoPlaceToPutAScore() {
        let properties = Mirror(reflecting: API.NearbyDriverDTO(
            id: "x", band: "learning", bandDisplayName: "Learning",
            bandGuidance: "", licenceClass: "g1", licenceDisplayName: "G1",
            coordinate: .init(latitude: 0, longitude: 0),
            lane: "right", laneDisplayName: "Right",
            relativeDistanceMetres: 0, isImmediate: true, isAhead: true,
            vehicle: nil, describes: "the driver on your left"
        )).children.compactMap(\.label)

        for forbidden in ["score", "history", "yearsLicensed",
                          "atFaultCollisions", "insuranceClaims",
                          "name", "plate", "licenceNumber",
                          // A durable identifier is a tracking vector even
                          // when nobody can decode it. The public id is a
                          // per-drive pseudonym; a driverId here would be the
                          // leak this release closed.
                          "driverId"] {
            XCTAssertFalse(properties.contains(forbidden),
                           "NearbyDriverDTO gained \(forbidden). Another driver's "
                           + "record must never cross the wire.")
        }
    }

    /// A score arriving in the payload must not survive decoding.
    ///
    /// This is the test that would catch a server mistake rather than a client
    /// one. If a future backend change started serialising a score, the app
    /// still must not carry it anywhere.
    func testAScoreInThePayloadIsDiscarded() throws {
        let payload = """
        {
          "id": "11111111-1111-1111-1111-111111111111",
          "band": "seasoned",
          "band_display_name": "Seasoned",
          "band_guidance": "A decade or more without a claim.",
          "licence_class": "g",
          "licence_display_name": "G",
          "coordinate": { "latitude": 43.1566, "longitude": -79.9242 },
          "lane": "left",
          "lane_display_name": "Left",
          "relative_distance_metres": -22,
          "is_immediate": true,
          "is_ahead": false,
          "score": 100,
          "history": { "years_licensed": 25 }
        }
        """.data(using: .utf8)!

        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        let dto = try decoder.decode(API.NearbyDriverDTO.self, from: payload)
        let driver = dto.domain

        // Decoding succeeded and ignored the extra keys, which is what we want:
        // the app is tolerant of a server that says too much, but incapable of
        // repeating it.
        XCTAssertEqual(driver.band, .seasoned)

        let dtoProperties = Mirror(reflecting: dto).children.compactMap(\.label)
        XCTAssertFalse(dtoProperties.contains("score"))

        let domainProperties = Mirror(reflecting: driver).children.compactMap(\.label)
        XCTAssertFalse(domainProperties.contains("score"))
        XCTAssertFalse(domainProperties.contains("history"))
    }

    /// Two drivers with different scores in the same band must be
    /// indistinguishable once they reach this app.
    func testTwoDriversInTheSameBandAreIndistinguishable() {
        let a = NearbyDriver.stub(id: "a", band: .building, licenceClass: .g2)
        let b = NearbyDriver.stub(id: "b", band: .building, licenceClass: .g2)

        XCTAssertEqual(a.band, b.band)
        XCTAssertEqual(a.licenceClass, b.licenceClass)
        XCTAssertEqual(a.bandGuidance, b.bandGuidance)
    }

    /// The app no longer owns a scoring model, so it cannot reconstruct a
    /// number from a band even if it wanted to.
    func testTheAppHasNoScoringModelOfItsOwn() {
        // RoadScore has no initialiser taking a DrivingHistory any more: the
        // only way to get one is for the service to send it. Asserted here as
        // intent — the compiler is what actually enforces it, and this test
        // exists so that a future change restoring local scoring has to delete
        // a test with a reason written on it.
        let properties = Mirror(reflecting: RoadScore(
            value: 62, band: .building, bandDisplayName: "Building",
            bandGuidance: "", contributions: []
        )).children.compactMap(\.label).sorted()

        XCTAssertEqual(
            properties,
            ["band", "bandDisplayName", "bandGuidance", "contributions", "value"],
            "RoadScore is a carrier for the service's answer. If it gains the "
            + "inputs to a calculation, local scoring has come back."
        )
    }
}


// MARK: - The pseudonym

extension PrivacyModelTests {

    /// The leak this release closed: `/nearby-drivers` served a permanent
    /// driver UUID, so anyone in range could recognise the same driver
    /// tomorrow.
    ///
    /// The rotation itself is the service's job and is tested there. What
    /// this pins is that the app treats the id as disposable — nothing here
    /// should be built on it meaning anything after the drive.
    func testTheNearbyIdIsDocumentedAsDisposable() {
        let driver = NearbyDriver.stub(id: "a-drive-session")

        // No property on this type carries a durable identity.
        let properties = Mirror(reflecting: driver).children.compactMap(\.label)
        for forbidden in ["driverId", "driverID", "accountId", "deviceId"] {
            XCTAssertFalse(properties.contains(forbidden),
                           "NearbyDriver gained \(forbidden), which outlives the drive")
        }
    }

    /// A vehicle belongs to a drive, never to a person.
    func testTheVehicleDescriptorIsOnTheDriveNotTheProfile() {
        let nearby = NearbyDriver.stub(vehicle: Vehicle(colour: .silver, body: .sedan))
        XCTAssertEqual(nearby.describes, "the silver sedan")

        for field in Mirror(reflecting: Driver.stub).children.compactMap(\.label) {
            XCTAssertFalse(field.lowercased().contains("vehicle"),
                           "a vehicle on a profile outlives the drive it belongs to")
        }
    }
}
