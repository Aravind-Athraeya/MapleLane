import Foundation

/// Drives the glanceable screen.
///
/// As of v0.3.0 this view model picks nothing. The service decides which
/// advisory wins and phrases it, and this type renders the answer. Drive mode
/// must never pause to think, and the surest way to guarantee that is to leave
/// it nothing to think about.
@MainActor
public final class DriveModeViewModel: ObservableObject {

    @Published public private(set) var state: ViewState<DriveSituation> = .idle

    private let loadSituation: LoadDriveSituationUseCase
    private let location: LocationService

    /// Where the phone is. Drive mode asks the service about *this* junction,
    /// so a constant here would advise the driver about a road they are not on.
    @Published public private(set) var position: Coordinate

    /// True while `position` is the Mount Hope default rather than a real fix.
    public var isUsingFallback: Bool { location.isUsingFallback }

    public init(dependencies: AppDependencies) {
        self.loadSituation = dependencies.loadDriveSituation
        self.location = dependencies.location
        self.position = dependencies.location.bestEffort

        location.onUpdate { [weak self] coordinate in
            guard let self else { return }
            let moved = self.position.distance(to: coordinate)
            self.position = coordinate
            // Fifty metres, half the map's threshold: an advisory about the
            // junction behind you is worse than a redundant request.
            guard moved >= 50 || self.state.value == nil else { return }
            Task { await self.load() }
        }
    }

    public var situation: DriveSituation? { state.value }

    public func load() async {
        if state.value == nil { state = .loading }
        do {
            state = .loaded(try await loadSituation(at: position))
        } catch {
            // Deliberately not a "road clear" advisory. An app that invents
            // reassurance when it cannot see the road is worse than one that
            // admits it cannot see the road.
            state = .failed("Drive mode needs a connection to see other drivers.")
        }
    }

    /// The headline, as the service phrased it.
    public var advisoryTitle: String {
        guard let advisory = situation?.advisory else {
            return DriveSituation.Advisory.unavailable.headline
        }

        // The one piece of phrasing left on the client: which side a driver is
        // on is a property of this screen's layout, not of the road.
        if advisory.kind == .cautionNearby, let driver = advisory.driver {
            let side = driver.lane == .centre ? "in your lane" : "on your \(driver.lane.rawValue)"
            return "\(driver.band.displayName) driver \(side)"
        }

        if advisory.kind == .hotspotAhead,
           let hotspot = advisory.hotspot,
           let metres = advisory.distanceMetres {
            return "\(hotspot.name) in \(metres) m"
        }

        return advisory.headline
    }

    /// The supporting sentence, as the service phrased it.
    public var advisoryDetail: String {
        guard let advisory = situation?.advisory else {
            return DriveSituation.Advisory.unavailable.message
        }

        if advisory.kind == .hotspotAhead, let hotspot = advisory.hotspot {
            guard let peak = hotspot.peakWindow else {
                return "\(hotspot.totalCollisions) collisions recorded here."
            }
            return "\(hotspot.totalCollisions) collisions in \(hotspot.yearsOfData) years. "
                + "Worst between \(peak.startHour):00 and \(peak.endHour):00."
        }

        return advisory.message
    }

    public var isAlerting: Bool {
        guard let advisory = situation?.advisory else { return false }
        return advisory.kind != .clear
    }

    /// True while any hotspot on screen is still carrying invented figures.
    public var isShowingPlaceholderData: Bool {
        situation?.approachingHotspot?.isPlaceholder ?? false
    }
}
