import XCTest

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
}
