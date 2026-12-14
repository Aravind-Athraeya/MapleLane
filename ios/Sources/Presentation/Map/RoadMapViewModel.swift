import Foundation
import MapKit

@MainActor
public final class RoadMapViewModel: ObservableObject {

    @Published public var region: MKCoordinateRegion
    @Published public private(set) var nearbyDrivers: [NearbyDriver] = []
    @Published public private(set) var hotspots: [CollisionHotspot] = []
    @Published public private(set) var isLoading: Bool = false
    @Published public var selectedHotspot: CollisionHotspot?
    @Published public var showsDrivers: Bool = true

    private let fetchNearbyDrivers: FetchNearbyDriversUseCase
    private let fetchHotspots: FetchCollisionHotspotsUseCase
    private let location: LocationService

    /// Where the phone is, as last reported by Core Location.
    ///
    /// Published rather than read on demand: the map has to move when the
    /// first fix lands, and a stored constant never moves.
    @Published public private(set) var position: Coordinate

    /// True while `position` is the Mount Hope default rather than a real fix.
    ///
    /// The map says so. Silently centring on the wrong city is the failure
    /// mode worth being loud about — a driver trusts a map that shows their
    /// own street, and cannot tell a stale centre from a real one.
    public var isUsingFallback: Bool { location.isUsingFallback }

    public init(dependencies: AppDependencies) {
        self.fetchNearbyDrivers = dependencies.fetchNearbyDrivers
        self.fetchHotspots = dependencies.fetchCollisionHotspots
        self.location = dependencies.location
        self.position = dependencies.location.bestEffort
        self.region = .around(dependencies.location.bestEffort)

        // Re-centre and re-ask when the phone moves. Weakly, because the
        // service outlives any one screen.
        location.onUpdate { [weak self] coordinate in
            guard let self else { return }
            self.positionChanged(to: coordinate)
        }
    }

    /// Follows the phone: re-centres the map and re-asks the service.
    ///
    /// Only when the move is big enough to change an answer. The service
    /// filters at ten metres already; this guards against a screen that
    /// re-queries for GPS jitter at a red light.
    private func positionChanged(to coordinate: Coordinate) {
        let moved = position.distance(to: coordinate)
        position = coordinate
        region = .around(coordinate)
        guard moved >= Self.refetchDistanceMetres || nearbyDrivers.isEmpty else { return }
        Task { await load() }
    }

    /// How far the phone must move before the drivers around it are re-asked.
    static let refetchDistanceMetres: Double = 100

    public var learnerCount: Int {
        nearbyDrivers.filter { $0.band == .learning }.count
    }

    public var nearestHotspot: CollisionHotspot? {
        hotspots.min {
            position.distance(to: $0.coordinate)
                < position.distance(to: $1.coordinate)
        }
    }

    public func distanceText(to hotspot: CollisionHotspot) -> String {
        let metres = position.distance(to: hotspot.coordinate)
        if metres < 1_000 {
            return "\(Int(metres.rounded(.toNearestOrAwayFromZero) / 10) * 10) m away"
        }
        return String(format: "%.1f km away", metres / 1_000)
    }

    public func load() async {
        isLoading = true
        defer { isLoading = false }

        async let driversTask = fetchNearbyDrivers(near: position)
        async let hotspotsTask = fetchHotspots()
        let (drivers, spots) = await (driversTask, hotspotsTask)

        nearbyDrivers = drivers
        hotspots = spots
    }

    public func recentre() {
        region = .around(position)
    }
}
