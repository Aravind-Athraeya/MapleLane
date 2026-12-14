import XCTest

/// Distance maths stays on the client because the map uses it for display —
/// the "420 m away" label under the nearest hotspot. Whether something is
/// *near enough to matter* is the service's call; how far away it is to the
/// nearest ten metres is this screen's.
final class CoordinateTests: XCTestCase {

    func testDistanceToItselfIsZero() {
        let point = Coordinate.mountHope
        XCTAssertEqual(point.distance(to: point), 0, accuracy: 0.001)
    }

    func testOneDegreeOfLatitudeIsRoughly111Kilometres() {
        let a = Coordinate(latitude: 43.0, longitude: -79.0)
        let b = Coordinate(latitude: 44.0, longitude: -79.0)
        XCTAssertEqual(a.distance(to: b), 111_000, accuracy: 2_000)
    }

    func testDistanceIsSymmetric() {
        let a = Coordinate.mountHope
        let b = Coordinate(latitude: 43.2026, longitude: -79.8933)
        XCTAssertEqual(a.distance(to: b), b.distance(to: a), accuracy: 0.001)
    }

    /// The service and this app must agree on distance, or the map will label
    /// a hotspot 420 m away that Drive mode has already decided is out of
    /// range. Both implement the same haversine; this pins one worked value so
    /// a change to either is caught. The Go side asserts the same figure in
    /// `backend/pkg/domain/coordinate_test.go`.
    func testMountHopeToUpperJamesAndRymalMatchesTheService() {
        let hotspot = Coordinate(latitude: 43.2026, longitude: -79.8933)
        XCTAssertEqual(
            Coordinate.mountHope.distance(to: hotspot),
            5_696,
            accuracy: 5,
            "If this drifts, the apps and the service disagree about what is nearby"
        )
    }
}
