import XCTest

/// The scoring model is the central business rule of the product, so it gets
/// the most test coverage. None of these need a simulator.
final class RoadScoreTests: XCTestCase {

    private func history(
        years: Int = 0,
        licence: LicenceClass = .g,
        collisions: Int = 0,
        claims: Int = 0
    ) throws -> DrivingHistory {
        try DrivingHistory(
            yearsLicensed: years,
            licenceClass: licence,
            atFaultCollisions: collisions,
            insuranceClaims: claims
        )
    }

    func testTheWorkedExampleFromTheDesign() throws {
        // 4 years (24) + G2 (12) + collision-free (30) − 1 claim (4) = 62
        let score = RoadScore(history: try history(years: 4, licence: .g2, claims: 1))
        XCTAssertEqual(score.value, 62)
        XCTAssertEqual(score.band, .building)
    }

    func testBrandNewLearnerLandsInLearning() throws {
        let score = RoadScore(history: try history(years: 0, licence: .g1))
        XCTAssertEqual(score.value, 30)
        XCTAssertEqual(score.band, .learning)
    }

    func testLongCleanRecordIsSeasoned() throws {
        let score = RoadScore(history: try history(years: 20, licence: .g))
        XCTAssertEqual(score.value, 100, "Score is clamped at 100")
        XCTAssertEqual(score.band, .seasoned)
    }

    func testExperienceStopsAccruingAfterTenYears() throws {
        let ten = RoadScore(history: try history(years: 10, licence: .g2))
        let twenty = RoadScore(history: try history(years: 20, licence: .g2))
        XCTAssertEqual(ten.value, twenty.value,
                       "The gap between 10 and 20 years should not move the score")
    }

    func testScoreNeverFallsBelowZero() throws {
        let score = RoadScore(history: try history(years: 0, licence: .g1, collisions: 3, claims: 9))
        XCTAssertEqual(score.value, 0)
        XCTAssertEqual(score.band, .learning)
    }

    func testEveryBandIsReachable() {
        for band in ExperienceBand.allCases {
            let lower = RoadScore(value: band.scoreRange.lowerBound)
            let upper = RoadScore(value: band.scoreRange.upperBound)
            XCTAssertEqual(lower.band, band)
            XCTAssertEqual(upper.band, band)
        }
    }

    func testBandRangesCoverZeroToOneHundredWithoutGaps() {
        let covered = ExperienceBand.allCases.flatMap { Array($0.scoreRange) }.sorted()
        XCTAssertEqual(covered, Array(0...100))
    }

    func testBreakdownSumsToTheScore() throws {
        let subject = try history(years: 4, licence: .g2, claims: 1)
        let score = RoadScore(history: subject)
        let total = score.contributions(for: subject).reduce(0) { $0 + $1.points }
        XCTAssertEqual(total, score.value)
    }

    func testClaimIsShownAsAPenalty() throws {
        let subject = try history(years: 4, licence: .g2, claims: 1)
        let items = RoadScore(history: subject).contributions(for: subject)
        let claim = items.first { $0.label.contains("claim") }
        XCTAssertNotNil(claim)
        XCTAssertTrue(claim?.isPenalty == true)
    }
}
