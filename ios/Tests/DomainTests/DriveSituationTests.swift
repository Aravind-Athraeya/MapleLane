import XCTest

/// Drive mode shows exactly one advisory, so the rule that picks it is worth
/// testing carefully — a wrong choice here is a safety problem, not a cosmetic one.
final class DriveSituationTests: XCTestCase {

    private func driver(
        _ band: ExperienceBand,
        lane: LanePosition = .right,
        metres: Double = 30
    ) -> NearbyDriver {
        NearbyDriver(
            band: band,
            licenceClass: band == .learning ? .g1 : .g,
            coordinate: .mountHope,
            lane: lane,
            relativeDistanceMetres: metres
        )
    }

    func testClearWhenEveryoneNearbyIsExperienced() {
        let situation = DriveSituation(nearbyDrivers: [
            driver(.seasoned), driver(.established, lane: .left)
        ])
        XCTAssertEqual(situation.advisory, .clear)
    }

    func testLearnerNearbyRaisesCaution() {
        let learner = driver(.learning)
        let situation = DriveSituation(nearbyDrivers: [driver(.seasoned), learner])

        guard case .cautionNearby(let flagged) = situation.advisory else {
            return XCTFail("Expected a caution advisory")
        }
        XCTAssertEqual(flagged.id, learner.id)
    }

    func testLeastExperiencedDriverWins() {
        let learner = driver(.learning, metres: 50)
        let builder = driver(.building, metres: 10)
        let situation = DriveSituation(nearbyDrivers: [builder, learner])

        guard case .cautionNearby(let flagged) = situation.advisory else {
            return XCTFail("Expected a caution advisory")
        }
        XCTAssertEqual(flagged.id, learner.id,
                       "Band matters more than which car happens to be closest")
    }

    func testDistantLearnerIsIgnored() {
        let situation = DriveSituation(nearbyDrivers: [driver(.learning, metres: 400)])
        XCTAssertEqual(situation.advisory, .clear,
                       "A learner 400 m away is not a lane decision")
    }

    func testCloseHighSeverityHotspotOutranksALearner() {
        let hotspot = CollisionHotspot(
            name: "Upper James & Rymal", municipality: "Hamilton, ON",
            coordinate: .mountHope, yearsOfData: 3,
            totalCollisions: 60, rearEndCollisions: 40,
            collisionsByHour: Array(repeating: 2, count: 24)
        )
        let situation = DriveSituation(
            nearbyDrivers: [driver(.learning)],
            approachingHotspot: hotspot,
            distanceToHotspotMetres: 300
        )

        guard case .hotspotAhead(_, let metres) = situation.advisory else {
            return XCTFail("A hotspot 300 m ahead should take priority")
        }
        XCTAssertEqual(metres, 300)
    }

    func testDriversAreGroupedByLaneFurthestAheadFirst() {
        let near = driver(.seasoned, lane: .left, metres: 20)
        let far = driver(.seasoned, lane: .left, metres: 200)
        let other = driver(.seasoned, lane: .right, metres: 50)
        let situation = DriveSituation(nearbyDrivers: [near, far, other])

        XCTAssertEqual(situation.drivers(in: .left).map(\.id), [far.id, near.id])
        XCTAssertEqual(situation.drivers(in: .right).count, 1)
        XCTAssertTrue(situation.drivers(in: .centre).isEmpty)
    }

    /// Regression: the drive radius was once 400 m, which quietly dropped four
    /// of the five seeded drivers off the lane view. Drive mode must see
    /// everyone on the road; `isImmediate()` decides who matters.
    func testDriveModeSeesEverySeededDriver() async {
        let useCase = LoadDriveSituationUseCase(
            fetchNearbyDrivers: FetchNearbyDriversUseCase(
                repository: InMemoryNearbyDriverRepository()),
            collisionRepository: InMemoryCollisionDataRepository()
        )

        let situation = await useCase(at: .mountHope)

        XCTAssertEqual(
            situation.nearbyDrivers.count,
            SampleCollisionData.nearbyDrivers().count,
            "Drive mode is hiding drivers that are on the same road"
        )
    }

    func testBehindIsNegativeDistance() {
        XCTAssertFalse(driver(.seasoned, metres: -40).isAhead)
        XCTAssertTrue(driver(.seasoned, metres: 40).isAhead)
        XCTAssertTrue(driver(.seasoned, metres: -40).isImmediate())
    }
}
