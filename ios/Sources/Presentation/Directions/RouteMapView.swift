import MapKit
import SwiftUI

/// Draws a route on whichever map this deployment chose.
///
/// Three of the four renderers are one `MKMapView` with a different tile
/// source, which is the useful discovery: Apple's map and OpenStreetMap
/// differ by a `MKTileOverlay`, not by a rewrite. Google is the one that
/// cannot be done this way — its SDK is a different view class entirely, and
/// it is not linked in this build.
struct RouteMapView: UIViewRepresentable {

    let renderer: MapRenderer
    let route: Route?
    let from: Coordinate
    let to: Coordinate

    func makeUIView(context: Context) -> MKMapView {
        let view = MKMapView()
        view.delegate = context.coordinator
        view.isRotateEnabled = false
        view.isPitchEnabled = false
        return view
    }

    func updateUIView(_ view: MKMapView, context: Context) {
        context.coordinator.renderer = renderer

        view.removeOverlays(view.overlays)
        view.removeAnnotations(view.annotations)

        // OpenStreetMap is Apple's map with Apple's tiles replaced. The
        // base map is hidden underneath rather than left showing through,
        // which would otherwise double every label.
        if renderer == .openStreetMap {
            let tiles = MKTileOverlay(
                urlTemplate: "https://tile.openstreetmap.org/{z}/{x}/{y}.png")
            tiles.canReplaceMapContent = true
            // OSM's tile policy requires an identifiable agent and forbids
            // bulk downloading. A production app uses its own tile server
            // or a paid host; this is a development-scale load.
            view.addOverlay(tiles, level: .aboveLabels)
        }

        if let route, let polyline = Polyline.decode(route.polyline), polyline.count > 1 {
            let line = MKPolyline(coordinates: polyline, count: polyline.count)
            view.addOverlay(line, level: .aboveLabels)

            for hazard in route.hazards {
                let pin = HazardAnnotation(hazard: hazard)
                view.addAnnotation(pin)
            }

            if !context.coordinator.hasFramed {
                context.coordinator.hasFramed = true
                view.setVisibleMapRect(
                    line.boundingMapRect,
                    edgePadding: UIEdgeInsets(top: 60, left: 40, bottom: 60, right: 40),
                    animated: false)
            }
        } else {
            view.setRegion(
                MKCoordinateRegion(
                    center: CLLocationCoordinate2D(
                        latitude: (from.latitude + to.latitude) / 2,
                        longitude: (from.longitude + to.longitude) / 2),
                    latitudinalMeters: 24_000, longitudinalMeters: 24_000),
                animated: false)
        }

        for (coordinate, title) in [(from, "Start"), (to, "Destination")] {
            let pin = MKPointAnnotation()
            pin.coordinate = coordinate.clCoordinate
            pin.title = title
            view.addAnnotation(pin)
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    final class Coordinator: NSObject, MKMapViewDelegate {
        var renderer: MapRenderer = .schematic
        /// The map frames the route once. Re-framing on every update would
        /// yank the camera back while a driver was panning.
        var hasFramed = false

        func mapView(
            _ mapView: MKMapView, rendererFor overlay: MKOverlay
        ) -> MKOverlayRenderer {
            if let tiles = overlay as? MKTileOverlay {
                return MKTileOverlayRenderer(tileOverlay: tiles)
            }
            if let line = overlay as? MKPolyline {
                let line = MKPolylineRenderer(polyline: line)
                line.strokeColor = UIColor(Theme.Palette.brick)
                line.lineWidth = 6
                line.lineCap = .round
                return line
            }
            return MKOverlayRenderer(overlay: overlay)
        }

        func mapView(
            _ mapView: MKMapView, viewFor annotation: MKAnnotation
        ) -> MKAnnotationView? {
            guard let hazard = annotation as? HazardAnnotation else { return nil }
            let view = MKMarkerAnnotationView(annotation: hazard, reuseIdentifier: "hazard")
            view.markerTintColor = hazard.hazard.isInPeakWindow
                ? UIColor(Theme.Palette.brick) : UIColor.systemOrange
            view.glyphImage = UIImage(systemName: "exclamationmark.triangle.fill")
            return view
        }
    }
}

final class HazardAnnotation: NSObject, MKAnnotation {
    let hazard: RouteHazard
    var coordinate: CLLocationCoordinate2D { hazard.coordinate.clCoordinate }
    var title: String? { hazard.name }
    var subtitle: String? {
        hazard.isInPeakWindow
            ? "\(hazard.totalCollisions) collisions — you arrive in the worst window"
            : "\(hazard.totalCollisions) collisions recorded"
    }

    init(hazard: RouteHazard) { self.hazard = hazard }
}

/// Google's encoded polyline format.
///
/// Both providers return it — Google natively, OSRM when asked — so the app
/// decodes one thing whichever answered. Written out rather than taken as a
/// dependency: it is thirty lines, and a map library is not.
enum Polyline {

    static func decode(_ encoded: String) -> [CLLocationCoordinate2D]? {
        guard !encoded.isEmpty else { return nil }

        var coordinates: [CLLocationCoordinate2D] = []
        var index = encoded.startIndex
        var latitude = 0, longitude = 0

        while index < encoded.endIndex {
            guard let latitudeDelta = value(from: encoded, index: &index) else { return nil }
            guard let longitudeDelta = value(from: encoded, index: &index) else { return nil }
            latitude += latitudeDelta
            longitude += longitudeDelta
            coordinates.append(
                CLLocationCoordinate2D(
                    latitude: Double(latitude) / 1e5,
                    longitude: Double(longitude) / 1e5))
        }
        return coordinates
    }

    private static func value(from encoded: String, index: inout String.Index) -> Int? {
        var result = 0, shift = 0
        while index < encoded.endIndex {
            guard let ascii = encoded[index].asciiValue else { return nil }
            index = encoded.index(after: index)
            let chunk = Int(ascii) - 63
            result |= (chunk & 0x1F) << shift
            shift += 5
            if chunk < 0x20 {
                // The low bit is the sign, and the value is inverted when set.
                return (result & 1) != 0 ? ~(result >> 1) : (result >> 1)
            }
        }
        return nil
    }
}
