import Foundation

public struct FetchIncidentsUseCase {

    private let repository: IncidentRepository

    public init(repository: IncidentRepository) {
        self.repository = repository
    }

    public func callAsFunction() async -> [Incident] {
        await repository.allIncidents().sorted { $0.reportedAt > $1.reportedAt }
    }
}
