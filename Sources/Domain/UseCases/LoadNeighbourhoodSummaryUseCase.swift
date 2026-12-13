import Foundation

/// Composes other use cases into the read model the Home screen needs.
///
/// The Home view model asks one question and gets one answer, instead of
/// fetching three things and doing arithmetic in the UI layer.
public struct LoadNeighbourhoodSummaryUseCase {

    private let loadResident: LoadResidentUseCase
    private let fetchAlerts: FetchSafetyAlertsUseCase
    private let fetchIncidents: FetchIncidentsUseCase

    public init(
        loadResident: LoadResidentUseCase,
        fetchAlerts: FetchSafetyAlertsUseCase,
        fetchIncidents: FetchIncidentsUseCase
    ) {
        self.loadResident = loadResident
        self.fetchAlerts = fetchAlerts
        self.fetchIncidents = fetchIncidents
    }

    public func callAsFunction(asOf now: Date = Date()) async -> NeighbourhoodSummary {
        async let residentTask = loadResident()
        async let alertsTask = fetchAlerts()
        async let incidentsTask = fetchIncidents()

        let (resident, alerts, incidents) = await (residentTask, alertsTask, incidentsTask)
        let recent = incidents.filter { $0.isRecent(asOf: now) }

        return NeighbourhoodSummary(
            residentName: resident?.name,
            urgentAlertCount: alerts.filter(\.requiresImmediateAttention).count,
            recentIncidentCount: recent.count,
            latestAlert: alerts.first,
            recentIncidents: Array(recent.prefix(3))
        )
    }
}
