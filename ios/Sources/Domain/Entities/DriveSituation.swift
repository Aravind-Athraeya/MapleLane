import Foundation

/// A read model for Drive mode: what is around you, and the one thing worth
/// saying about it.
///
/// Drive mode is glanced at, not read, so one party picks the single most
/// important advisory rather than handing a list to the UI and hoping it
/// chooses well. In v0.3.0 that party became the server.
///
/// The priority rule — a high-severity hotspot within 600 metres outranks a
/// nearby learner, and band matters more than which car is closest — is in
/// `backend/pkg/domain/situation.go`, with the tests that protect it. It used
/// to be here *and* in Kotlin, which is two implementations of one safety
/// judgement.
public struct DriveSituation: Equatable {

    public let nearbyDrivers: [NearbyDriver]
    /// Traffic already grouped into lanes, furthest ahead first, so the
    /// glanceable screen never has to work anything out.
    public let lanes: [LanePosition: [NearbyDriver]]
    public let advisory: Advisory
    public let approachingHotspot: CollisionHotspot?
    public let distanceToHotspotMetres: Double?

    public init(
        nearbyDrivers: [NearbyDriver],
        lanes: [LanePosition: [NearbyDriver]],
        advisory: Advisory,
        approachingHotspot: CollisionHotspot? = nil,
        distanceToHotspotMetres: Double? = nil
    ) {
        self.nearbyDrivers = nearbyDrivers
        self.lanes = lanes
        self.advisory = advisory
        self.approachingHotspot = approachingHotspot
        self.distanceToHotspotMetres = distanceToHotspotMetres
    }

    public func drivers(in lane: LanePosition) -> [NearbyDriver] {
        lanes[lane] ?? []
    }

    /// The one thing worth saying, as decided and phrased by the service.
    ///
    /// `headline` and `message` are carried rather than switched over locally
    /// because getting the words right on a screen someone glances at while
    /// driving is a copy problem, and copy should be fixable without an App
    /// Store review.
    public struct Advisory: Equatable {
        public let kind: Kind
        public let headline: String
        public let message: String
        public let driver: NearbyDriver?
        public let hotspot: CollisionHotspot?
        public let distanceMetres: Int?

        public init(
            kind: Kind,
            headline: String,
            message: String,
            driver: NearbyDriver? = nil,
            hotspot: CollisionHotspot? = nil,
            distanceMetres: Int? = nil
        ) {
            self.kind = kind
            self.headline = headline
            self.message = message
            self.driver = driver
            self.hotspot = hotspot
            self.distanceMetres = distanceMetres
        }

        public enum Kind: String, Equatable {
            case clear
            case cautionNearby = "caution_nearby"
            case hotspotAhead = "hotspot_ahead"
        }

        /// Shown when the service cannot be reached. Deliberately says nothing
        /// reassuring: an advisory the app invented must never be mistaken for
        /// one the road actually warranted.
        public static let unavailable = Advisory(
            kind: .clear,
            headline: "Not connected",
            message: "Drive mode needs a connection to see other drivers."
        )
    }
}
