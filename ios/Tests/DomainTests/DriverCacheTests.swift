import XCTest

/// The offline cache.
///
/// The app no longer computes scores, so without this a bad connection means
/// an empty Profile tab. These tests cover the round trip and, more
/// importantly, that a cached score is still recognisable as the service's
/// answer rather than something the app made up.
final class DriverCacheTests: XCTestCase {

    private var defaults: UserDefaults!
    private var suiteName: String!

    override func setUp() {
        super.setUp()
        suiteName = "ca.maplelane.tests.\(UUID().uuidString)"
        defaults = UserDefaults(suiteName: suiteName)
    }

    override func tearDown() {
        defaults.removePersistentDomain(forName: suiteName)
        defaults = nil
        super.tearDown()
    }

    func testAProfileSurvivesARelaunch() throws {
        let cache = UserDefaultsDriverCache(defaults: defaults)
        cache.save(.stub)

        // A second instance is what a relaunch looks like.
        let reopened = UserDefaultsDriverCache(defaults: defaults)
        let restored = try XCTUnwrap(reopened.cachedDriver())

        XCTAssertEqual(restored.id, Driver.stub.id)
        XCTAssertEqual(restored.score.value, 62)
        XCTAssertEqual(restored.score.band, .building)
        XCTAssertEqual(restored.history.yearsLicensed, 4)
        XCTAssertEqual(restored.history.licenceClass, .g2)
        XCTAssertEqual(reopened.savedDriverID(), Driver.stub.id,
                       "The driver id has to persist, or every launch looks like a new driver")
    }

    func testTheBreakdownSurvivesTheRoundTrip() throws {
        let cache = UserDefaultsDriverCache(defaults: defaults)
        cache.save(.stub)

        let restored = try XCTUnwrap(cache.cachedDriver())
        XCTAssertEqual(restored.score.contributions.count,
                       Driver.stub.score.contributions.count)

        let claim = try XCTUnwrap(restored.score.contributions.last)
        XCTAssertTrue(claim.isPenalty)
        XCTAssertEqual(claim.points, -4)
    }

    func testClearingLeavesNothingBehind() {
        let cache = UserDefaultsDriverCache(defaults: defaults)
        cache.save(.stub)
        cache.clear()

        XCTAssertNil(cache.cachedDriver())
        XCTAssertNil(cache.savedDriverID(),
                     "\"No identity, ever\" means clearing a profile leaves no id either")
    }

    func testAnEmptyCacheReturnsNothingRatherThanADefault() {
        let cache = UserDefaultsDriverCache(defaults: defaults)
        XCTAssertNil(cache.cachedDriver())
        XCTAssertNil(cache.savedDriverID())
    }

    /// A cached score is never recomputed, only replayed. If the service
    /// changes its weighting, the cached number is stale — and the screen says
    /// so rather than the cache quietly recalculating.
    func testTheCacheReplaysTheScoreAndDoesNotRecomputeIt() throws {
        let cache = InMemoryDriverCache()

        // A deliberately impossible pairing: this history would not score 99
        // under any published weighting. The cache must hand back exactly what
        // it was given.
        let odd = Driver(
            id: "odd",
            history: try DrivingHistory(
                yearsLicensed: 0, licenceClass: .g1,
                atFaultCollisions: 0, insuranceClaims: 0
            ),
            score: RoadScore(value: 99, band: .seasoned,
                             bandDisplayName: "Seasoned", bandGuidance: "",
                             contributions: []),
            joinedAt: Date()
        )
        cache.save(odd)

        let restored = try XCTUnwrap(cache.cachedDriver())
        XCTAssertEqual(restored.score.value, 99,
                       "The cache stores the service's answer verbatim. If it "
                       + "ever 'corrects' a score, local scoring has come back.")
        XCTAssertEqual(restored.score.band, .seasoned)
    }
}
