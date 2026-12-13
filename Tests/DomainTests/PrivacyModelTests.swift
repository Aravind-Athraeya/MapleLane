import XCTest

/// Guards the one rule the whole product rests on: you never learn another
/// driver's exact score.
///
/// `NearbyDriver` is designed so that number simply does not exist on this
/// side of the wire. These tests fail loudly if someone later adds it back,
/// which is a mistake that would otherwise slip through review easily because
/// it would look like a harmless convenience.
final class PrivacyModelTests: XCTestCase {

    private let sample = NearbyDriver(
        band: .building,
        licenceClass: .g2,
        coordinate: .mountHope,
        lane: .right,
        relativeDistanceMetres: 40
    )

    func testNearbyDriverExposesNoScore() {
        let properties = Mirror(reflecting: sample).children.compactMap(\.label)
        XCTAssertFalse(properties.contains("score"),
                       "NearbyDriver must never carry another driver's road score")
        XCTAssertFalse(properties.contains("history"),
                       "NearbyDriver must never carry another driver's answers")
    }

    func testNearbyDriverExposesNoIdentifyingDetail() {
        let properties = Mirror(reflecting: sample).children.compactMap(\.label)
        for forbidden in ["name", "firstName", "lastName", "plate", "licenceNumber", "vehicle"] {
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
}
