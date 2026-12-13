import Foundation

public actor InMemoryIncidentRepository: IncidentRepository {

    private var incidents: [Incident]

    public init(incidents: [Incident] = SampleData.incidents()) {
        self.incidents = incidents
    }

    public func allIncidents() async -> [Incident] {
        incidents
    }

    public func add(_ incident: Incident) async {
        incidents.append(incident)
    }
}
