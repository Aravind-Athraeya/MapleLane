import Foundation

/// Hamilton Airport to West Harbour GO: the comparison trip.
///
/// Hard-coded as a starting pair because this screen exists to be looked at
/// side by side across renderers, and a fixed route is what makes two
/// screenshots comparable. A real from/to search is the next step and needs
/// a geocoder, which is its own vendor decision.
public enum SampleTrip {
    public static let hamiltonAirport = Coordinate(latitude: 43.1708488, longitude: -79.9275372)
    public static let westHarbourGO = Coordinate(latitude: 43.2660636, longitude: -79.8656289)
}

@MainActor
public final class DirectionsViewModel: ObservableObject {

    @Published public private(set) var routes: [Route] = []
    @Published public private(set) var state: ViewState<[Route]> = .idle
    @Published public var selectedRouteID: String?
    /// Which map is drawn. Starts as whatever the service says and can be
    /// changed on screen, so the four options can be compared without a
    /// redeploy between each.
    @Published public var renderer: MapRenderer = .schematic
    @Published public private(set) var config: ClientConfig = .fallback

    public let from: Coordinate
    public let to: Coordinate

    private let repository: RoutingRepository

    public init(
        dependencies: AppDependencies,
        from: Coordinate = SampleTrip.hamiltonAirport,
        to: Coordinate = SampleTrip.westHarbourGO
    ) {
        self.repository = dependencies.routing
        self.from = from
        self.to = to
    }

    /// Lets a debug build open on a chosen route:
    ///
    ///     xcrun simctl launch <device> ca.maplelane.app -selectRoute 1
    ///
    /// For screenshots of the hazard rows, which only appear on a route that
    /// has hazards. Compiled out of release builds, like `-initialTab`.
    static var preselectedRouteID: String? {
        #if DEBUG
        let arguments = ProcessInfo.processInfo.arguments
        if let flag = arguments.firstIndex(of: "-selectRoute"),
           arguments.index(after: flag) < arguments.endIndex {
            return arguments[arguments.index(after: flag)]
        }
        #endif
        return nil
    }

    public var selectedRoute: Route? {
        routes.first { $0.id == selectedRouteID } ?? routes.first
    }

    public func load() async {
        if routes.isEmpty { state = .loading }

        // The configuration first, so the map is drawn the way this
        // deployment intends rather than redrawn a moment later.
        if let served = try? await repository.clientConfig() {
            config = served
            renderer = served.mapRenderer
        }

        do {
            let found = try await repository.routes(from: from, to: to)
            routes = found
            selectedRouteID = Self.preselectedRouteID ?? found.first?.id
            state = .loaded(found)
        } catch {
            state = .failed("Could not reach Maple Lane for directions.")
        }
    }

    /// The sentence under the route options.
    ///
    /// Says plainly when the geometry is not roads. A straight line
    /// presented as directions is the one failure here that could put
    /// somebody somewhere they did not mean to be.
    public var provenance: String {
        if config.routesAreApproximate {
            return "Straight-line estimates — not road directions. "
                + "Set routing.mode to osrm or google for real roads."
        }
        return "Roads via \(config.routingProvider == "osrm" ? "OpenStreetMap" : "Google")."
    }
}
