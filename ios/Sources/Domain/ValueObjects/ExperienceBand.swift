import Foundation

/// The four words other drivers are allowed to see.
///
/// Deliberately coarse. A precise number invites ranking and comparison; a band
/// invites people to leave more room. The band is the entire public surface of
/// a driver's record.
///
/// Since v0.3.0 the band is assigned by the backend rather than derived here.
/// The cases remain because they are the app's vocabulary — a view switches on
/// them to pick a colour — but the score ranges and the copy now come from the
/// service, so recalibrating the bands does not need an app release. See
/// `GET /api/v1/scoring-model`.
public enum ExperienceBand: String, CaseIterable, Equatable, Comparable {
    case learning
    case building
    case established
    case seasoned

    /// A fallback name for previews and for the unlikely case of a band
    /// arriving without one. The authoritative display name travels with the
    /// score as `bandDisplayName`.
    public var displayName: String {
        switch self {
        case .learning:    return "Learning"
        case .building:    return "Building"
        case .established: return "Established"
        case .seasoned:    return "Seasoned"
        }
    }

    /// Ordering, least to most experienced. Kept on the client because Drive
    /// mode sorts by it; the *assignment* of a band is the server's job, the
    /// ordering of the four words is simply what they mean.
    private var rank: Int {
        switch self {
        case .learning:    return 0
        case .building:    return 1
        case .established: return 2
        case .seasoned:    return 3
        }
    }

    public static func < (lhs: ExperienceBand, rhs: ExperienceBand) -> Bool {
        lhs.rank < rhs.rank
    }
}
