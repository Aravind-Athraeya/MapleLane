import SwiftUI

/// The route with no map vendor at all.
///
/// Not a degraded fallback. It draws the route's real shape — the same
/// decoded polyline the other renderers draw — and the junctions on it,
/// without tiles, without a key, without a network request for imagery and
/// without anybody's terms of service. What it cannot show is context: which
/// street is which, what is around you, where the lake is.
///
/// That makes it right for exactly one thing, which happens to be this app's
/// main screen: a glance at the shape of the drive and where the trouble is.
/// It is wrong for navigation, which is why selecting it also hides the
/// step list's map affordances rather than pretending.
struct SchematicRouteView: View {

    let route: Route?
    let from: Coordinate
    let to: Coordinate

    var body: some View {
        Canvas { context, size in
            let points = shapePoints()
            guard points.count > 1 else { return }

            let box = bounds(of: points)
            let projected = points.map { project($0, in: box, size: size) }

            // The grid is deliberate: it reads as a diagram rather than as a
            // map that failed to load.
            var grid = Path()
            for column in 1..<6 {
                let x = size.width * CGFloat(column) / 6
                grid.move(to: CGPoint(x: x, y: 0))
                grid.addLine(to: CGPoint(x: x, y: size.height))
            }
            for row in 1..<9 {
                let y = size.height * CGFloat(row) / 9
                grid.move(to: CGPoint(x: 0, y: y))
                grid.addLine(to: CGPoint(x: size.width, y: y))
            }
            context.stroke(grid, with: .color(Theme.Palette.asphalt700), lineWidth: 0.5)

            var line = Path()
            line.move(to: projected[0])
            for point in projected.dropFirst() { line.addLine(to: point) }
            context.stroke(
                line,
                with: .color(Theme.Palette.brick),
                style: StrokeStyle(lineWidth: 5, lineCap: .round, lineJoin: .round))

            for hazard in route?.hazards ?? [] {
                let point = project(hazard.coordinate, in: box, size: size)
                let dot = Path(
                    ellipseIn: CGRect(x: point.x - 9, y: point.y - 9, width: 18, height: 18))
                context.fill(
                    dot,
                    with: .color(hazard.isInPeakWindow ? Theme.Palette.brick : .orange))
                context.stroke(dot, with: .color(.white), lineWidth: 2)
            }

            for (coordinate, colour) in [(from, Color.white), (to, Theme.Palette.brick)] {
                let point = project(coordinate, in: box, size: size)
                let dot = Path(
                    ellipseIn: CGRect(x: point.x - 7, y: point.y - 7, width: 14, height: 14))
                context.fill(dot, with: .color(colour))
                context.stroke(dot, with: .color(Theme.Palette.asphalt900), lineWidth: 2.5)
            }
        }
        .background(Theme.Palette.asphalt800)
    }

    private func shapePoints() -> [Coordinate] {
        if let route, let decoded = Polyline.decode(route.polyline), decoded.count > 1 {
            return decoded.map(Coordinate.init)
        }
        return [from, to]
    }

    private func bounds(of points: [Coordinate]) -> (
        minLat: Double, maxLat: Double, minLon: Double, maxLon: Double
    ) {
        let latitudes = points.map(\.latitude)
        let longitudes = points.map(\.longitude)
        // A floor on the span, so a short route does not fill the canvas
        // with one magnified wiggle.
        let padLat = max((latitudes.max()! - latitudes.min()!) * 0.12, 0.002)
        let padLon = max((longitudes.max()! - longitudes.min()!) * 0.12, 0.002)
        return (
            latitudes.min()! - padLat, latitudes.max()! + padLat,
            longitudes.min()! - padLon, longitudes.max()! + padLon
        )
    }

    private func project(
        _ coordinate: Coordinate,
        in box: (minLat: Double, maxLat: Double, minLon: Double, maxLon: Double),
        size: CGSize
    ) -> CGPoint {
        let x = (coordinate.longitude - box.minLon) / max(box.maxLon - box.minLon, 1e-9)
        // Latitude runs the other way from screen y.
        let y = 1 - (coordinate.latitude - box.minLat) / max(box.maxLat - box.minLat, 1e-9)
        return CGPoint(x: CGFloat(x) * size.width, y: CGFloat(y) * size.height)
    }
}
