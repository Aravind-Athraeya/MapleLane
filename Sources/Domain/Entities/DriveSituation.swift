import Foundation

/// A read model for Drive mode: what is around you, and the one thing worth
/// saying about it.
///
/// Drive mode is glanced at, not read, so the domain picks the single most
/// important advisory rather than handing a list to the UI and hoping it
/// chooses well.
public struct DriveSituation: Equatable {

    public let nearbyDrivers: [NearbyDriver]
    public let approachingHotspot: CollisionHotspot?
    public let distanceToHotspotMetres: Double?

    public init(
        nearbyDrivers: [NearbyDriver],
        approachingHotspot: CollisionHotspot? = nil,
        distanceToHotspotMetres: Double? = nil
    ) {
        self.nearbyDrivers = nearbyDrivers
        self.approachingHotspot = approachingHotspot
        self.distanceToHotspotMetres = distanceToHotspotMetres
    }

    public func drivers(in lane: LanePosition) -> [NearbyDriver] {
        nearbyDrivers
            .filter { $0.lane == lane }
            .sorted { $0.relativeDistanceMetres > $1.relativeDistanceMetres }
    }

    /// The least experienced driver close enough to act on.
    public var mostCautionWorthy: NearbyDriver? {
        nearbyDrivers
            .filter { $0.isImmediate() }
            .min { $0.band < $1.band }
    }

    public var advisory: Advisory {
        if let hotspot = approachingHotspot,
           let distance = distanceToHotspotMetres,
           distance < 600,
           hotspot.severity == .high {
            return .hotspotAhead(hotspot, metres: Int(distance))
        }

        if let driver = mostCautionWorthy, driver.band <= .building {
            return .cautionNearby(driver)
        }

        return .clear
    }

    public enum Advisory: Equatable {
        case clear
        case cautionNearby(NearbyDriver)
        case hotspotAhead(CollisionHotspot, metres: Int)
    }
}
