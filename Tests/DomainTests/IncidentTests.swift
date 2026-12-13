import XCTest

final class IncidentTests: XCTestCase {

    private let anywhere = Coordinate(latitude: 43.1, longitude: -79.9)

    func testRejectsEmptyDetails() {
        XCTAssertThrowsError(
            try Incident(kind: .theft, details: "  ", coordinate: anywhere)
        ) { error in
            XCTAssertEqual(error as? ValidationError, .incidentDescriptionIsEmpty)
        }
    }

    func testIncidentFromTodayIsRecent() throws {
        let incident = try Incident(
            kind: .theft, details: "Car entered", coordinate: anywhere, reportedAt: Date()
        )
        XCTAssertTrue(incident.isRecent())
    }

    func testIncidentFromTwoWeeksAgoIsNotRecent() throws {
        let old = Date().addingTimeInterval(-14 * 24 * 60 * 60)
        let incident = try Incident(
            kind: .theft, details: "Car entered", coordinate: anywhere, reportedAt: old
        )
        XCTAssertFalse(incident.isRecent())
    }
}
