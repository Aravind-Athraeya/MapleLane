import Foundation

/// Another Maple Lane driver on the road around you.
///
/// This type is the privacy model, written as code. It carries a band and a
/// licence class and **no score**, so there is no way to render another
/// driver's exact number anywhere in the app.
///
/// As of v0.3.0 that guarantee is stronger than it was. It used to rest on
/// this type's shape, which is only ever as strong as the app build — a
/// modified client could have displayed any field the server chose to send.
/// Now the server does not send one: `NearbyDriverResponse` has no score
/// field, and `backend/pkg/nearby/privacy_test.go` serialises the response and
/// fails if the number appears anywhere in the JSON. The promise is kept at
/// the boundary, not by this struct's good manners.
///
/// As of v0.4.0 `id` is a per-drive pseudonym rather than a durable identity.
/// A stable opaque id was itself a tracking vector — a follower never needed
/// to know who you were, only that today's car was yesterday's car. Storing
/// it to recognise somebody later will not work, which is the point.
///
/// If a future change adds a `score` property here, that change is the bug.
public struct NearbyDriver: Identifiable, Equatable {

    public let id: String
    public let band: ExperienceBand
    /// What to actually do about this driver, phrased by the service.
    public let bandGuidance: String
    public let licenceClass: LicenceClass
    public let coordinate: Coordinate
    public let lane: LanePosition
    /// Metres ahead of you. Negative means behind.
    public let relativeDistanceMetres: Double
    /// Close enough to matter for a lane decision. Decided by the service, so
    /// all three clients agree on the threshold.
    public let isImmediate: Bool
    /// The opt-in descriptor for this driver's current drive, or nil.
    ///
    /// Belongs to their drive, not to them: it is discarded when that drive
    /// ends, same as the id above.
    public let vehicle: Vehicle?
    /// How to refer to them out loud: "the silver sedan", or "the driver on
    /// your left" when they shared nothing. Phrased by the service.
    public let describes: String

    public init(
        id: String,
        band: ExperienceBand,
        bandGuidance: String,
        licenceClass: LicenceClass,
        coordinate: Coordinate,
        lane: LanePosition,
        relativeDistanceMetres: Double,
        isImmediate: Bool,
        vehicle: Vehicle? = nil,
        describes: String = "a driver near you"
    ) {
        self.id = id
        self.band = band
        self.bandGuidance = bandGuidance
        self.licenceClass = licenceClass
        self.coordinate = coordinate
        self.lane = lane
        self.relativeDistanceMetres = relativeDistanceMetres
        self.isImmediate = isImmediate
        self.vehicle = vehicle
        self.describes = describes
    }

    public var isAhead: Bool { relativeDistanceMetres > 0 }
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
