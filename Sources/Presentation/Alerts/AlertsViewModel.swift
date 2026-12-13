import Foundation

@MainActor
public final class AlertsViewModel: ObservableObject {

    @Published public private(set) var state: ViewState<[SafetyAlert]> = .idle
    @Published public var severityFilter: SafetyAlert.Severity?

    private let fetchAlerts: FetchSafetyAlertsUseCase

    public init(dependencies: AppDependencies) {
        self.fetchAlerts = dependencies.fetchSafetyAlerts
    }

    /// Filtering is a presentation concern, so it stays here rather than
    /// pushing a filtered query down into the domain.
    public var visibleAlerts: [SafetyAlert] {
        let all = state.value ?? []
        guard let severityFilter else { return all }
        return all.filter { $0.severity == severityFilter }
    }

    public func load() async {
        if state.value == nil { state = .loading }
        state = .loaded(await fetchAlerts())
    }
}
