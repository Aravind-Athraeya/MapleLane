import Foundation

/// Another Maple Lane driver on the road around you.
///
/// This type is the privacy model, written as code. It carries a band and a
/// licence class and **no score**, so there is no way to render another
/// driver's exact number anywhere in the app — not because a view chooses not
/// to, but because the value does not exist on this side of the wire.
///
/// If a future change adds a `score` property here, that change is the bug.
public struct NearbyDriver: Identifiable, Equatable {

    public let id: UUID
    public let band: ExperienceBand
    public let licenceClass: LicenceClass
    public let coordinate: Coordinate
    public let lane: LanePosition
    /// Metres ahead of you. Negative means behind.
    public let relativeDistanceMetres: Double

    public init(
        id: UUID = UUID(),
        band: ExperienceBand,
        licenceClass: LicenceClass,
        coordinate: Coordinate,
        lane: LanePosition,
        relativeDistanceMetres: Double
    ) {
        self.id = id
        self.band = band
        self.licenceClass = licenceClass
        self.coordinate = coordinate
        self.lane = lane
        self.relativeDistanceMetres = relativeDistanceMetres
    }

    public var isAhead: Bool { relativeDistanceMetres > 0 }

    /// Close enough to matter for a lane decision.
    public func isImmediate(withinMetres threshold: Double = 60) -> Bool {
        abs(relativeDistanceMetres) <= threshold
    }
}

/// Lane relative to your own, not absolute carriageway position.
public enum LanePosition: String, CaseIterable, Equatable {
    case left
    case centre
    case right

    public var displayName: String {
        switch self {
        case .left:   return "Left"
        case .centre: return "Your lane"
        case .right:  return "Right"
        }
    }
}
