import Foundation

/// A safety notice issued to the neighbourhood.
public struct SafetyAlert: Identifiable, Equatable {

    public enum Severity: String, CaseIterable, Comparable, Equatable {
        case information
        case caution
        case urgent

        /// Lets the UI sort or filter without hard-coding the order in a view.
        private var rank: Int {
            switch self {
            case .information: return 0
            case .caution:     return 1
            case .urgent:      return 2
            }
        }

        public static func < (lhs: Severity, rhs: Severity) -> Bool {
            lhs.rank < rhs.rank
        }
    }

    public enum Source: Equatable {
        case policeService(name: String)
        case neighbour(name: String)
        case watchCoordinator
    }

    public let id: UUID
    public let title: String
    public let message: String
    public let severity: Severity
    public let source: Source
    public let issuedAt: Date

    public init(
        id: UUID = UUID(),
        title: String,
        message: String,
        severity: Severity,
        source: Source,
        issuedAt: Date
    ) {
        self.id = id
        self.title = title
        self.message = message
        self.severity = severity
        self.source = source
        self.issuedAt = issuedAt
    }

    /// Business rule lives here, not scattered through view code.
    public var requiresImmediateAttention: Bool {
        severity == .urgent
    }
}
