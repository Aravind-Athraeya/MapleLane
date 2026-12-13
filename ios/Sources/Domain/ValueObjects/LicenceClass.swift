import Foundation

/// Ontario's graduated licensing levels.
///
/// This is the single most useful thing one driver can know about another, and
/// it is the thing the UK's L plate communicates with a sticker. Maple Lane
/// communicates it digitally and in both directions.
public enum LicenceClass: String, CaseIterable, Equatable, Comparable {
    case g1
    case g2
    case g

    public var displayName: String {
        switch self {
        case .g1: return "G1"
        case .g2: return "G2"
        case .g:  return "G"
        }
    }

    public var longDescription: String {
        switch self {
        case .g1: return "Learner. Must drive with a fully licensed driver."
        case .g2: return "Can drive alone. Restrictions still apply."
        case .g:  return "Full licence."
        }
    }

    /// Contribution to the road score. Experience with a full licence is worth
    /// more than the same number of years under supervision.
    var scoreContribution: Int {
        switch self {
        case .g1: return 0
        case .g2: return 12
        case .g:  return 24
        }
    }

    private var rank: Int {
        switch self {
        case .g1: return 0
        case .g2: return 1
        case .g:  return 2
        }
    }

    public static func < (lhs: LicenceClass, rhs: LicenceClass) -> Bool {
        lhs.rank < rhs.rank
    }
}
