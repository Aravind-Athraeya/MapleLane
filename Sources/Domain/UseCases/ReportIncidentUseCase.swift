import Foundation

/// Creates and stores a neighbour's report.
///
/// Note it takes the reporter as a `Resident?` — the brief says no logins, so
/// an anonymous report is valid and the domain says so explicitly rather than
/// leaving each caller to guess.
public struct ReportIncidentUseCase {

    private let repository: IncidentRepository

    public init(repository: IncidentRepository) {
        self.repository = repository
    }

    @discardableResult
    public func callAsFunction(
        kind: Incident.Kind,
        details: String,
        coordinate: Coordinate,
        reportedBy resident: Resident?
    ) async throws -> Incident {
        let incident = try Incident(
            kind: kind,
            details: details,
            coordinate: coordinate,
            reportedByName: resident?.name.value
        )
        await repository.add(incident)
        return incident
    }
}
