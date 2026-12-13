import Foundation

/// Something a neighbour reported seeing.
public struct Incident: Identifiable, Equatable {

    public enum Kind: String, CaseIterable, Equatable {
        case theft
        case vandalism
        case suspiciousActivity
        case packageTheft
        case other

        public var displayName: String {
            switch self {
            case .theft:              return "Theft"
            case .vandalism:          return "Vandalism"
            case .suspiciousActivity: return "Suspicious activity"
            case .packageTheft:       return "Package theft"
            case .other:              return "Other"
            }
        }
    }

    public let id: UUID
    public let kind: Kind
    public let details: String
    public let coordinate: Coordinate
    public let reportedAt: Date
    public let reportedByName: String?

    public init(
        id: UUID = UUID(),
        kind: Kind,
        details: String,
        coordinate: Coordinate,
        reportedAt: Date = Date(),
        reportedByName: String? = nil
    ) throws {
        let trimmed = details.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            throw ValidationError.incidentDescriptionIsEmpty
        }

        self.id = id
        self.kind = kind
        self.details = trimmed
        self.coordinate = coordinate
        self.reportedAt = reportedAt
        self.reportedByName = reportedByName
    }

    /// Incidents within the last 7 days are treated as current.
    public func isRecent(asOf now: Date = Date()) -> Bool {
        now.timeIntervalSince(reportedAt) <= 7 * 24 * 60 * 60
    }
}
