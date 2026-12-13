import XCTest

final class FetchSafetyAlertsUseCaseTests: XCTestCase {

    func testUrgentAlertsComeFirstThenMostRecent() async {
        let now = Date()
        let alerts = [
            SafetyAlert(title: "Old info", message: "", severity: .information,
                        source: .watchCoordinator, issuedAt: now.addingTimeInterval(-9_000)),
            SafetyAlert(title: "Fresh info", message: "", severity: .information,
                        source: .watchCoordinator, issuedAt: now),
            SafetyAlert(title: "Urgent", message: "", severity: .urgent,
                        source: .watchCoordinator, issuedAt: now.addingTimeInterval(-50_000)),
            SafetyAlert(title: "Caution", message: "", severity: .caution,
                        source: .watchCoordinator, issuedAt: now)
        ]

        let fetch = FetchSafetyAlertsUseCase(
            repository: InMemorySafetyAlertRepository(alerts: alerts)
        )

        let sorted = await fetch()

        XCTAssertEqual(sorted.map(\.title), ["Urgent", "Caution", "Fresh info", "Old info"])
    }
}
