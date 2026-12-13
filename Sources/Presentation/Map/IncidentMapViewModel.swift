import Foundation
import MapKit

@MainActor
public final class IncidentMapViewModel: ObservableObject {

    @Published public var region: MKCoordinateRegion = .around(.mountHope)
    @Published public private(set) var incidents: [Incident] = []
    @Published public private(set) var isLoading: Bool = false
    @Published public var selectedIncident: Incident?
    @Published public var kindFilter: Incident.Kind?

    private let fetchIncidents: FetchIncidentsUseCase

    public init(dependencies: AppDependencies) {
        self.fetchIncidents = dependencies.fetchIncidents
    }

    public var visibleIncidents: [Incident] {
        guard let kindFilter else { return incidents }
        return incidents.filter { $0.kind == kindFilter }
    }

    public func load() async {
        isLoading = true
        defer { isLoading = false }
        incidents = await fetchIncidents()
    }

    public func recentre() {
        region = .around(.mountHope)
    }
}
