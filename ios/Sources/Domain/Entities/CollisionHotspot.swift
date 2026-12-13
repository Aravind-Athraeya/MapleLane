import Foundation

/// A place where collisions keep happening.
///
/// This is the half of the product that works with zero other users, which is
/// why it is modelled as carefully as the social half.
public struct CollisionHotspot: Identifiable, Equatable {

    public let id: UUID
    public let name: String
    public let municipality: String
    public let coordinate: Coordinate
    public let yearsOfData: Int
    public let totalCollisions: Int
    public let rearEndCollisions: Int
    /// Collision counts in 24 buckets, index 0 is midnight.
    public let collisionsByHour: [Int]

    public init(
        id: UUID = UUID(),
        name: String,
        municipality: String,
        coordinate: Coordinate,
        yearsOfData: Int,
        totalCollisions: Int,
        rearEndCollisions: Int,
        collisionsByHour: [Int]
    ) {
        self.id = id
        self.name = name
        self.municipality = municipality
        self.coordinate = coordinate
        self.yearsOfData = yearsOfData
        self.totalCollisions = totalCollisions
        self.rearEndCollisions = rearEndCollisions
        self.collisionsByHour = collisionsByHour
    }

    public var collisionsPerYear: Double {
        guard yearsOfData > 0 else { return 0 }
        return Double(totalCollisions) / Double(yearsOfData)
    }

    public var rearEndShare: Double {
        guard totalCollisions > 0 else { return 0 }
        return Double(rearEndCollisions) / Double(totalCollisions)
    }

    /// The two-hour window with the most collisions. This is the single most
    /// actionable fact about a hotspot, so the domain computes it rather than
    /// leaving each screen to work it out.
    public var peakWindow: (startHour: Int, endHour: Int, count: Int)? {
        guard collisionsByHour.count == 24 else { return nil }
        var best = (start: 0, total: -1)
        for hour in 0..<24 {
            let total = collisionsByHour[hour] + collisionsByHour[(hour + 1) % 24]
            if total > best.total { best = (hour, total) }
        }
        guard best.total > 0 else { return nil }
        return (best.start, (best.start + 2) % 24, best.total)
    }

    /// How alarming this place is, used to size the marker on the map.
    public var severity: Severity {
        switch collisionsPerYear {
        case ..<5:   return .low
        case ..<12:  return .moderate
        default:     return .high
        }
    }

    public enum Severity: String, Comparable, CaseIterable {
        case low, moderate, high

        private var rank: Int {
            switch self {
            case .low: return 0
            case .moderate: return 1
            case .high: return 2
            }
        }

        public var displayName: String {
            switch self {
            case .low:      return "Low"
            case .moderate: return "Elevated"
            case .high:     return "Hotspot"
            }
        }

        public static func < (lhs: Severity, rhs: Severity) -> Bool {
            lhs.rank < rhs.rank
        }
    }
}
