import Foundation

public protocol IncidentRepository {
    func allIncidents() async -> [Incident]
    func add(_ incident: Incident) async
}
