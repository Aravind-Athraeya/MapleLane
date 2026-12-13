import Foundation

/// The four words other drivers are allowed to see.
///
/// Deliberately coarse. A precise number invites ranking and comparison; a band
/// invites people to leave more room. The band is the entire public surface of
/// a driver's record.
public enum ExperienceBand: String, CaseIterable, Equatable, Comparable {
    case learning
    case building
    case established
    case seasoned

    public var displayName: String {
        switch self {
        case .learning:    return "Learning"
        case .building:    return "Building"
        case .established: return "Established"
        case .seasoned:    return "Seasoned"
        }
    }

    /// What a nearby driver should actually do about it.
    public var guidance: String {
        switch self {
        case .learning:
            return "Give extra space. Expect hesitation at merges and lights."
        case .building:
            return "Confident in routine driving, less so in heavy merges."
        case .established:
            return "Full licence, clean record. No special handling needed."
        case .seasoned:
            return "A decade or more without a claim."
        }
    }

    public var scoreRange: ClosedRange<Int> {
        switch self {
        case .learning:    return 0...39
        case .building:    return 40...64
        case .established: return 65...84
        case .seasoned:    return 85...100
        }
    }

    public static func < (lhs: ExperienceBand, rhs: ExperienceBand) -> Bool {
        lhs.scoreRange.lowerBound < rhs.scoreRange.lowerBound
    }
}
