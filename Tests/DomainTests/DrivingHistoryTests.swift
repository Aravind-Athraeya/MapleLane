import XCTest

final class DrivingHistoryTests: XCTestCase {

    func testAcceptsAPlausibleProfile() throws {
        let history = try DrivingHistory(
            yearsLicensed: 4, licenceClass: .g2,
            atFaultCollisions: 0, insuranceClaims: 1
        )
        XCTAssertEqual(history.yearsLicensed, 4)
        XCTAssertEqual(history.licenceClass, .g2)
    }

    func testRejectsNegativeCounts() {
        XCTAssertThrowsError(
            try DrivingHistory(yearsLicensed: 2, licenceClass: .g2,
                               atFaultCollisions: -1, insuranceClaims: 0)
        ) { XCTAssertEqual($0 as? ValidationError, .negativeCount) }
    }

    func testRejectsImpossibleYears() {
        XCTAssertThrowsError(
            try DrivingHistory(yearsLicensed: 99, licenceClass: .g,
                               atFaultCollisions: 0, insuranceClaims: 0)
        ) { XCTAssertEqual($0 as? ValidationError,
                           .yearsOutOfRange(max: DrivingHistory.maxYears)) }
    }

    func testRejectsALearnerLicensedForADecade() {
        // A G1 expires after five years, so this combination cannot be real.
        XCTAssertThrowsError(
            try DrivingHistory(yearsLicensed: 10, licenceClass: .g1,
                               atFaultCollisions: 0, insuranceClaims: 0)
        ) { XCTAssertEqual($0 as? ValidationError, .historyContradictsLicenceClass) }
    }

    func testAllowsAG1WithinTheFiveYearWindow() throws {
        let history = try DrivingHistory(yearsLicensed: 2, licenceClass: .g1,
                                         atFaultCollisions: 0, insuranceClaims: 0)
        XCTAssertEqual(history.licenceClass, .g1)
    }

    func testLicenceClassesAreOrdered() {
        XCTAssertTrue(LicenceClass.g1 < LicenceClass.g2)
        XCTAssertTrue(LicenceClass.g2 < LicenceClass.g)
    }
}
