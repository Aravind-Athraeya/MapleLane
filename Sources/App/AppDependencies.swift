import Foundation

/// The composition root: the one place that knows which concrete types exist.
///
/// Every other file depends on protocols only. Swapping the in-memory stores
/// for a database or an API means editing this file and nothing else — which
/// is the practical payoff of the dependency rule.
///
/// Pattern reference: `AppDIContainer` in kudoleh/iOS-Clean-Architecture-MVVM
/// and the environment-injected `DIContainer` in nalexn/clean-architecture-swiftui.
@MainActor
public final class AppDependencies: ObservableObject {

    // MARK: Repositories (the only place concrete types are named)

    private let residentRepository: ResidentRepository
    private let alertRepository: SafetyAlertRepository
    private let incidentRepository: IncidentRepository

    public init(
        residentRepository: ResidentRepository = InMemoryResidentRepository(),
        alertRepository: SafetyAlertRepository = InMemorySafetyAlertRepository(),
        incidentRepository: IncidentRepository = InMemoryIncidentRepository()
    ) {
        self.residentRepository = residentRepository
        self.alertRepository = alertRepository
        self.incidentRepository = incidentRepository
    }

    // MARK: Use cases

    public var saveResidentName: SaveResidentNameUseCase {
        SaveResidentNameUseCase(repository: residentRepository)
    }

    public var loadResident: LoadResidentUseCase {
        LoadResidentUseCase(repository: residentRepository)
    }

    public var signOutResident: SignOutResidentUseCase {
        SignOutResidentUseCase(repository: residentRepository)
    }

    public var fetchSafetyAlerts: FetchSafetyAlertsUseCase {
        FetchSafetyAlertsUseCase(repository: alertRepository)
    }

    public var fetchIncidents: FetchIncidentsUseCase {
        FetchIncidentsUseCase(repository: incidentRepository)
    }

    public var reportIncident: ReportIncidentUseCase {
        ReportIncidentUseCase(repository: incidentRepository)
    }

    public var loadNeighbourhoodSummary: LoadNeighbourhoodSummaryUseCase {
        LoadNeighbourhoodSummaryUseCase(
            loadResident: loadResident,
            fetchAlerts: fetchSafetyAlerts,
            fetchIncidents: fetchIncidents
        )
    }
}

public extension AppDependencies {
    /// A container wired with predictable data, for SwiftUI previews and tests.
    static func preview() -> AppDependencies {
        AppDependencies(
            residentRepository: InMemoryResidentRepository(
                seed: (try? ResidentName("Aravind")).map { Resident(name: $0) }
            )
        )
    }
}
