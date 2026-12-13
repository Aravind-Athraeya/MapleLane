import XCTest

final class NeighbourhoodSummaryTests: XCTestCase {

    func testSummaryCountsUrgentAlertsAndRecentIncidents() async throws {
        let name = try ResidentName("Aravind")
        let residentRepo = InMemoryResidentRepository(seed: Resident(name: name))

        let alerts = [
            SafetyAlert(title: "A", message: "", severity: .urgent,
                        source: .watchCoordinator, issuedAt: Date()),
            SafetyAlert(title: "B", message: "", severity: .information,
                        source: .watchCoordinator, issuedAt: Date())
        ]

        let here = Coordinate.mountHope
        let incidents = [
            try Incident(kind: .theft, details: "Recent", coordinate: here, reportedAt: Date()),
            try Incident(kind: .theft, details: "Stale", coordinate: here,
                         reportedAt: Date().addingTimeInterval(-30 * 24 * 60 * 60))
        ]

        let useCase = LoadNeighbourhoodSummaryUseCase(
            loadResident: LoadResidentUseCase(repository: residentRepo),
            fetchAlerts: FetchSafetyAlertsUseCase(
                repository: InMemorySafetyAlertRepository(alerts: alerts)),
            fetchIncidents: FetchIncidentsUseCase(
                repository: InMemoryIncidentRepository(incidents: incidents))
        )

        let summary = await useCase()

        XCTAssertEqual(summary.residentName?.value, "Aravind")
        XCTAssertEqual(summary.urgentAlertCount, 1)
        XCTAssertEqual(summary.recentIncidentCount, 1, "Stale incidents are excluded")
        XCTAssertFalse(summary.isQuiet)
    }

    func testQuietNeighbourhood() async {
        let useCase = LoadNeighbourhoodSummaryUseCase(
            loadResident: LoadResidentUseCase(repository: InMemoryResidentRepository()),
            fetchAlerts: FetchSafetyAlertsUseCase(
                repository: InMemorySafetyAlertRepository(alerts: [])),
            fetchIncidents: FetchIncidentsUseCase(
                repository: InMemoryIncidentRepository(incidents: []))
        )

        let summary = await useCase()

        XCTAssertTrue(summary.isQuiet)
        XCTAssertNil(summary.residentName)
    }
}
