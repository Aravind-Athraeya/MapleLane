import Foundation
import MapKit

@MainActor
public final class RoadMapViewModel: ObservableObject {

    @Published public var region: MKCoordinateRegion = .around(.mountHope)
    @Published public private(set) var nearbyDrivers: [NearbyDriver] = []
    @Published public private(set) var hotspots: [CollisionHotspot] = []
    @Published public private(set) var isLoading: Bool = false
    @Published public var selectedHotspot: CollisionHotspot?
    @Published public var showsDrivers: Bool = true

    private let fetchNearbyDrivers: FetchNearbyDriversUseCase
    private let fetchHotspots: FetchCollisionHotspotsUseCase

    /// Stands in for GPS until Core Location is wired up.
    private let currentPosition: Coordinate = .mountHope

    public init(dependencies: AppDependencies) {
        self.fetchNearbyDrivers = dependencies.fetchNearbyDrivers
        self.fetchHotspots = dependencies.fetchCollisionHotspots
    }

    public var position: Coordinate { currentPosition }

    public var learnerCount: Int {
        nearbyDrivers.filter { $0.band == .learning }.count
    }

    public var nearestHotspot: CollisionHotspot? {
        hotspots.min {
            currentPosition.distance(to: $0.coordinate)
                < currentPosition.distance(to: $1.coordinate)
        }
    }

    public func distanceText(to hotspot: CollisionHotspot) -> String {
        let metres = currentPosition.distance(to: hotspot.coordinate)
        if metres < 1_000 {
            return "\(Int(metres.rounded(.toNearestOrAwayFromZero) / 10) * 10) m away"
        }
        return String(format: "%.1f km away", metres / 1_000)
    }

    public func load() async {
        isLoading = true
        defer { isLoading = false }

        async let driversTask = fetchNearbyDrivers(near: currentPosition)
        async let hotspotsTask = fetchHotspots()
        let (drivers, spots) = await (driversTask, hotspotsTask)

        nearbyDrivers = drivers
        hotspots = spots
    }

    public func recentre() {
        region = .around(currentPosition)
    }
}
