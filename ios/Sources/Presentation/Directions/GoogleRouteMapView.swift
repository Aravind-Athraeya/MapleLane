#if GOOGLE_MAPS
import GoogleMaps
import SwiftUI

/// The route drawn by Google.
///
/// Compiled only when the SDK has been fetched — `Tools/fetch_google_maps.sh`
/// pulls it and the project generator defines `GOOGLE_MAPS` if it is there.
/// A checkout without it builds the same sources untouched and the Directions
/// screen says the renderer is not linked.
///
/// Pinned to SDK 8.3.1, which is the last release that builds with Xcode 14.
/// That pins the *tiles*, not the roads: routes come from the Routes API on
/// the server, which is a web service and does not care how old this
/// framework is.
struct GoogleRouteMapView: UIViewRepresentable {

    let route: Route?
    let from: Coordinate
    let to: Coordinate

    func makeUIView(context: Context) -> GMSMapView {
        let camera = GMSCameraPosition.camera(
            withLatitude: (from.latitude + to.latitude) / 2,
            longitude: (from.longitude + to.longitude) / 2,
            zoom: 10)
        let view = GMSMapView.map(withFrame: .zero, camera: camera)

        // Asphalt is the design — this app is read behind a windshield,
        // often in the dark — so the map matches rather than flashing white
        // at a driver. Points of interest are off in the same style: a
        // restaurant pin is one more thing to look at while moving.
        view.mapStyle = try? GMSMapStyle(jsonString: Self.nightStyle)

        view.settings.rotateGestures = false
        view.settings.tiltGestures = false
        view.settings.indoorPicker = false
        view.isIndoorEnabled = false
        return view
    }

    func updateUIView(_ view: GMSMapView, context: Context) {
        view.clear()

        guard let route, let shape = Polyline.decode(route.polyline), shape.count > 1 else {
            return
        }

        let path = GMSMutablePath()
        for point in shape {
            path.add(point)
        }

        let line = GMSPolyline(path: path)
        line.strokeColor = UIColor(Theme.Palette.brick)
        line.strokeWidth = 6
        line.map = view

        for hazard in route.hazards {
            let marker = GMSMarker(position: hazard.coordinate.clCoordinate)
            marker.title = hazard.name
            marker.snippet = hazard.isInPeakWindow
                ? "\(hazard.totalCollisions) collisions — you arrive in the worst window"
                : "\(hazard.totalCollisions) collisions recorded"
            marker.icon = GMSMarker.markerImage(
                with: hazard.isInPeakWindow
                    ? UIColor(Theme.Palette.brick) : .systemOrange)
            marker.map = view
        }

        for (coordinate, title) in [(from, "Start"), (to, "Destination")] {
            let marker = GMSMarker(position: coordinate.clCoordinate)
            marker.title = title
            marker.map = view
        }

        // Frame the route once. Re-framing on every update would pull the
        // camera back while a driver was panning.
        if !context.coordinator.hasFramed {
            context.coordinator.hasFramed = true
            let bounds = GMSCoordinateBounds(path: path)
            view.animate(with: GMSCameraUpdate.fit(bounds, withPadding: 48))
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    final class Coordinator {
        var hasFramed = false
    }

    /// The same palette as the Android night style, so the two apps look
    /// like one product rather than two.
    private static let nightStyle = """
    [
      {"elementType":"geometry","stylers":[{"color":"#1b1f23"}]},
      {"elementType":"labels.icon","stylers":[{"visibility":"off"}]},
      {"elementType":"labels.text.fill","stylers":[{"color":"#9ba3ab"}]},
      {"elementType":"labels.text.stroke","stylers":[{"color":"#14171a"}]},
      {"featureType":"administrative","elementType":"geometry","stylers":[{"color":"#2e343a"}]},
      {"featureType":"administrative.locality","elementType":"labels.text.fill","stylers":[{"color":"#c9ced3"}]},
      {"featureType":"poi","stylers":[{"visibility":"off"}]},
      {"featureType":"transit","stylers":[{"visibility":"off"}]},
      {"featureType":"landscape.natural","elementType":"geometry","stylers":[{"color":"#1f2529"}]},
      {"featureType":"road","elementType":"geometry","stylers":[{"color":"#2a3035"}]},
      {"featureType":"road","elementType":"labels.text.fill","stylers":[{"color":"#8d949b"}]},
      {"featureType":"road.arterial","elementType":"geometry","stylers":[{"color":"#343b41"}]},
      {"featureType":"road.highway","elementType":"geometry","stylers":[{"color":"#4a4036"}]},
      {"featureType":"road.highway","elementType":"geometry.stroke","stylers":[{"color":"#5c4a33"}]},
      {"featureType":"road.highway","elementType":"labels.text.fill","stylers":[{"color":"#d7a341"}]},
      {"featureType":"road.local","elementType":"geometry","stylers":[{"color":"#23292e"}]},
      {"featureType":"water","elementType":"geometry","stylers":[{"color":"#101c26"}]},
      {"featureType":"water","elementType":"labels.text.fill","stylers":[{"color":"#3d5668"}]}
    ]
    """
}

/// Hands the key to the SDK once, at launch.
///
/// `GMSServices.provideAPIKey` must run before any map view is created, and
/// it is the one place the key is used on this side.
enum GoogleMapsBootstrap {
    static func start() {
        guard MapsAPIKey.isPresent else { return }
        GMSServices.provideAPIKey(MapsAPIKey.value)
    }

    static var isAvailable: Bool { MapsAPIKey.isPresent }
}
#else
/// The SDK was not fetched. `GoogleMapsBootstrap` still exists so the app
/// entry point does not need its own `#if`.
enum GoogleMapsBootstrap {
    static func start() {}
    static var isAvailable: Bool { false }
}
#endif
