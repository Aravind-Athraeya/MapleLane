import Foundation

/// A read model assembled for the Home screen.
///
/// Not every type in the domain is an entity. This one exists purely to answer
/// a question the Home screen asks, which keeps the view free of aggregation logic.
public struct NeighbourhoodSummary: Equatable {

    public let residentName: ResidentName?
    public let urgentAlertCount: Int
    public let recentIncidentCount: Int
    public let latestAlert: SafetyAlert?
    public let recentIncidents: [Incident]

    public init(
        residentName: ResidentName?,
        urgentAlertCount: Int,
        recentIncidentCount: Int,
        latestAlert: SafetyAlert?,
        recentIncidents: [Incident]
    ) {
        self.residentName = residentName
        self.urgentAlertCount = urgentAlertCount
        self.recentIncidentCount = recentIncidentCount
        self.latestAlert = latestAlert
        self.recentIncidents = recentIncidents
    }

    public var isQuiet: Bool {
        urgentAlertCount == 0 && recentIncidentCount == 0
    }
}
