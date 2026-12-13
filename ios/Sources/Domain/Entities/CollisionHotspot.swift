import Foundation

/// A place where collisions keep happening.
///
/// This is the half of the product that works with zero other users, which is
/// why it is modelled as carefully as the social half — and why it was the
/// clearest candidate to move server-side in v0.3.0.
///
/// Severity, collisions per year, rear-end share and the peak two-hour window
/// used to be computed here and again in Kotlin. They now arrive computed.
/// The payoff is the thing the roadmap has always led with: when real Ontario
/// collision data replaces the placeholders, it lands in one service and every
/// installed app sees it, with no release and no waiting for users to update.
public struct CollisionHotspot: Identifiable, Equatable {

    public let id: String
    public let name: String
    public let municipality: String
    public let coordinate: Coordinate
    public let yearsOfData: Int
    public let totalCollisions: Int
    public let rearEndCollisions: Int
    /// Collision counts in 24 buckets, index 0 is midnight. Still carried in
    /// full because the Insights histogram draws every bar.
    public let collisionsByHour: [Int]

    // MARK: Decided by the service

    public let collisionsPerYear: Double
    public let rearEndShare: Double
    public let severity: Severity
    /// The severity's label as the service phrased it.
    public let severityDisplayName: String
    /// The two-hour window with the most collisions: the single most
    /// actionable fact about a hotspot. Absent when nothing has happened here.
    public let peakWindow: PeakWindow?

    /// True while this hotspot's figures are invented placeholders.
    ///
    /// Previously a blanket assumption documented in the README. Now a fact
    /// per row, so a partial import of real data can flip these one at a time
    /// and the disclaimer disappears exactly where it stops being true.
    public let isPlaceholder: Bool

    public init(
        id: String,
        name: String,
        municipality: String,
        coordinate: Coordinate,
        yearsOfData: Int,
        totalCollisions: Int,
        rearEndCollisions: Int,
        collisionsByHour: [Int],
        collisionsPerYear: Double,
        rearEndShare: Double,
        severity: Severity,
        severityDisplayName: String,
        peakWindow: PeakWindow?,
        isPlaceholder: Bool
    ) {
        self.id = id
        self.name = name
        self.municipality = municipality
        self.coordinate = coordinate
        self.yearsOfData = yearsOfData
        self.totalCollisions = totalCollisions
        self.rearEndCollisions = rearEndCollisions
        self.collisionsByHour = collisionsByHour
        self.collisionsPerYear = collisionsPerYear
        self.rearEndShare = rearEndShare
        self.severity = severity
        self.severityDisplayName = severityDisplayName
        self.peakWindow = peakWindow
        self.isPlaceholder = isPlaceholder
    }

    public struct PeakWindow: Equatable {
        public let startHour: Int
        public let endHour: Int
        public let count: Int

        public init(startHour: Int, endHour: Int, count: Int) {
            self.startHour = startHour
            self.endHour = endHour
            self.count = count
        }
    }

    /// How alarming this place is, used to size the marker on the map.
    ///
    /// The thresholds that decide which case applies live in the service now;
    /// these cases are the app's vocabulary for the answer.
    public enum Severity: String, Comparable, CaseIterable {
        case low, moderate, high

        private var rank: Int {
            switch self {
            case .low:      return 0
            case .moderate: return 1
            case .high:     return 2
            }
        }

        /// A fallback label. The authoritative one travels with the hotspot.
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
