import Foundation

/// A way of getting there, and what it costs you in risk.
///
/// Every value here is computed by the service. The app does not route, does
/// not score and does not decide which option is best — it draws the answer.
/// That is the same rule the score follows, and for the same reason: a number
/// this app invented would be indistinguishable on screen from one the
/// service stands behind.
public struct Route: Equatable, Identifiable {

    public let id: String
    /// The road the route is known by: "via Highway 403". A driver refers to
    /// a route by its longest road, not its step count.
    public let summary: String
    public let distanceMetres: Double
    public let duration: TimeInterval
    /// The encoded shape, drawn by whichever renderer is configured.
    public let polyline: String
    public let steps: [RouteStep]
    public let hazards: [RouteHazard]

    public init(
        id: String, summary: String, distanceMetres: Double, duration: TimeInterval,
        polyline: String, steps: [RouteStep], hazards: [RouteHazard]
    ) {
        self.id = id
        self.summary = summary
        self.distanceMetres = distanceMetres
        self.duration = duration
        self.polyline = polyline
        self.steps = steps
        self.hazards = hazards
    }

    public var distanceText: String {
        distanceMetres < 1_000
            ? "\(Int(distanceMetres.rounded())) m"
            : String(format: "%.1f km", distanceMetres / 1_000)
    }

    public var durationText: String {
        let minutes = Int((duration / 60).rounded())
        if minutes < 60 { return "\(minutes) min" }
        return "\(minutes / 60) h \(minutes % 60) min"
    }

    /// Hazards reached during the two hours that junction is at its worst.
    ///
    /// The whole reason this feature routes through the service. A junction
    /// passed at 06:00 is a different proposition from the same junction at
    /// 17:00, and no map app knows the difference.
    public var peakWindowHazards: [RouteHazard] { hazards.filter(\.isInPeakWindow) }
}

public struct RouteStep: Equatable, Identifiable {
    public let id: Int
    /// Phrased by the service so all three clients say the same words, and
    /// so a bad phrasing read aloud to a driver can be fixed without a
    /// release.
    public let instruction: String
    public let distanceMetres: Double
    public let duration: TimeInterval
    public let start: Coordinate
    public let end: Coordinate

    public init(
        id: Int, instruction: String, distanceMetres: Double,
        duration: TimeInterval, start: Coordinate, end: Coordinate
    ) {
        self.id = id
        self.instruction = instruction
        self.distanceMetres = distanceMetres
        self.duration = duration
        self.start = start
        self.end = end
    }

    public var distanceText: String {
        distanceMetres < 1_000
            ? "\(Int((distanceMetres / 10).rounded()) * 10) m"
            : String(format: "%.1f km", distanceMetres / 1_000)
    }
}

/// A collision hotspot on the route, and when you would reach it.
public struct RouteHazard: Equatable, Identifiable {
    public let id: String
    public let name: String
    public let coordinate: Coordinate
    public let severity: String
    public let severityDisplayName: String
    public let distanceAlongRouteMetres: Double
    public let isInPeakWindow: Bool
    public let peakWindowLabel: String?
    public let totalCollisions: Int
    public let isPlaceholder: Bool

    public init(
        id: String, name: String, coordinate: Coordinate, severity: String,
        severityDisplayName: String, distanceAlongRouteMetres: Double,
        isInPeakWindow: Bool, peakWindowLabel: String?,
        totalCollisions: Int, isPlaceholder: Bool
    ) {
        self.id = id
        self.name = name
        self.coordinate = coordinate
        self.severity = severity
        self.severityDisplayName = severityDisplayName
        self.distanceAlongRouteMetres = distanceAlongRouteMetres
        self.isInPeakWindow = isInPeakWindow
        self.peakWindowLabel = peakWindowLabel
        self.totalCollisions = totalCollisions
        self.isPlaceholder = isPlaceholder
    }
}

/// How the app should draw a map, decided by the service.
///
/// A client that hardcodes its map vendor can only be changed through two
/// app stores, and the two apps drift in the gap. The licensing makes this
/// worse than a style choice: route data from one vendor generally may not
/// be drawn on another vendor's tiles, so the renderer and the router have
/// to be chosen together, by one party, at deploy time.
public enum MapRenderer: String, Equatable, CaseIterable {
    /// The app's own drawing. No vendor, no key, works with no network.
    case schematic
    /// Apple MapKit. Free and keyless, and already linked on iOS.
    case apple
    /// OpenStreetMap tiles, drawn through MapKit's tile overlay.
    case openStreetMap = "osm"
    /// Google Maps SDK. Billable per map load, and not linked in this build.
    case google

    /// An unrecognised value falls back to the one that always works, rather
    /// than failing: the service may be newer than the app.
    public init(wireName: String) {
        self = MapRenderer(rawValue: wireName) ?? .schematic
    }

    public var displayName: String {
        switch self {
        case .schematic: return "Schematic"
        case .apple: return "Apple Maps"
        case .openStreetMap: return "OpenStreetMap"
        case .google: return "Google Maps"
        }
    }

    /// Whether the vendor's terms require their logo and notice on screen.
    public var requiresAttribution: Bool { self != .schematic }

    /// The notice this renderer must show. MapKit draws its own, so it is
    /// the one case with nothing to add.
    public var attribution: String? {
        switch self {
        case .schematic: return nil
        case .apple: return nil
        case .openStreetMap: return "© OpenStreetMap contributors"
        case .google: return "Map data ©2026 Google"
        }
    }
}

/// What this deployment expects of the app.
public struct ClientConfig: Equatable {
    public let mapRenderer: MapRenderer
    public let routingProvider: String
    /// True when routes are straight lines rather than roads, so the screen
    /// can say so instead of presenting geometry as directions.
    public let routesAreApproximate: Bool
    /// Whether to put sign-in in front of the product.
    ///
    /// A user-experience gate, not a security boundary. Every protected
    /// endpoint answers 401 on its own whatever this says, so a client that
    /// ignored it would gain nothing but a screen it did not have to look at.
    /// It is served rather than compiled in so this app and the Android one
    /// cannot disagree about a single deployment — which they did, briefly,
    /// when each decided for itself.
    public let accountsRequired: Bool

    public init(
        mapRenderer: MapRenderer, routingProvider: String,
        routesAreApproximate: Bool, accountsRequired: Bool = false
    ) {
        self.mapRenderer = mapRenderer
        self.routingProvider = routingProvider
        self.routesAreApproximate = routesAreApproximate
        self.accountsRequired = accountsRequired
    }

    /// Used before the service answers, and if it never does.
    /// Used before the service answers, and if it never does.
    ///
    /// `accountsRequired` is false here deliberately: a service this app
    /// cannot reach cannot issue a token either, so a sign-in wall would be
    /// a door with nothing behind it. The offline app the other screens
    /// already know how to be is the better failure.
    public static let fallback = ClientConfig(
        mapRenderer: .schematic, routingProvider: "local",
        routesAreApproximate: true, accountsRequired: false)
}
