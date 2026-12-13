import XCTest

final class CollisionHotspotTests: XCTestCase {

    /// Afternoon-peaked, which is the real-world shape.
    private func hotspot(hours: [Int], years: Int = 3) -> CollisionHotspot {
        CollisionHotspot(
            name: "Test & Test",
            municipality: "Hamilton, ON",
            coordinate: .mountHope,
            yearsOfData: years,
            totalCollisions: hours.reduce(0, +),
            rearEndCollisions: 10,
            collisionsByHour: hours
        )
    }

    func testPeakWindowFindsTheWorstTwoHours() {
        var hours = Array(repeating: 1, count: 24)
        hours[16] = 6
        hours[17] = 5
        let peak = hotspot(hours: hours).peakWindow
        XCTAssertEqual(peak?.startHour, 16)
        XCTAssertEqual(peak?.endHour, 18)
        XCTAssertEqual(peak?.count, 11)
    }

    func testPeakWindowIsNilWhenNothingHasHappened() {
        let peak = hotspot(hours: Array(repeating: 0, count: 24)).peakWindow
        XCTAssertNil(peak)
    }

    func testPeakWindowIsNilWithoutTwentyFourBuckets() {
        let peak = hotspot(hours: [1, 2, 3]).peakWindow
        XCTAssertNil(peak)
    }

    func testSeverityRisesWithCollisionsPerYear() {
        let quiet = hotspot(hours: Array(repeating: 0, count: 24).enumerated().map { $0.offset < 6 ? 1 : 0 })
        XCTAssertEqual(quiet.severity, .low, "6 over 3 years is 2 per year")

        var busy = Array(repeating: 0, count: 24)
        busy[16] = 45
        XCTAssertEqual(hotspot(hours: busy).severity, .high, "45 over 3 years is 15 per year")
    }

    func testRearEndShareIsAFraction() {
        let spot = CollisionHotspot(
            name: "x", municipality: "y", coordinate: .mountHope,
            yearsOfData: 3, totalCollisions: 40, rearEndCollisions: 10,
            collisionsByHour: Array(repeating: 0, count: 24)
        )
        XCTAssertEqual(spot.rearEndShare, 0.25, accuracy: 0.0001)
    }

    func testDivisionByZeroIsHandled() {
        let empty = CollisionHotspot(
            name: "x", municipality: "y", coordinate: .mountHope,
            yearsOfData: 0, totalCollisions: 0, rearEndCollisions: 0,
            collisionsByHour: Array(repeating: 0, count: 24)
        )
        XCTAssertEqual(empty.collisionsPerYear, 0)
        XCTAssertEqual(empty.rearEndShare, 0)
    }

    func testSeedDataTotalsMatchTheirHourlyBuckets() {
        for spot in SampleCollisionData.hotspots() {
            XCTAssertEqual(spot.collisionsByHour.count, 24, "\(spot.name) needs 24 buckets")
            XCTAssertEqual(spot.totalCollisions, spot.collisionsByHour.reduce(0, +),
                           "\(spot.name) total disagrees with its hourly data")
        }
    }
}
