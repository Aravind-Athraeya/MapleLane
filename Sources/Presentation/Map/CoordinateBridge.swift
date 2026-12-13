import CoreLocation
import MapKit

/// The only place the app converts between the domain's `Coordinate` and
/// Apple's map types.
///
/// Keeping this bridge in the Presentation layer is what allows `Coordinate`
/// to stay a plain struct with no framework dependency — and what would let a
/// different map provider be swapped in by rewriting this one file.
extension Coordinate {
    var clCoordinate: CLLocationCoordinate2D {
        CLLocationCoordinate2D(latitude: latitude, longitude: longitude)
    }

    init(_ clCoordinate: CLLocationCoordinate2D) {
        self.init(latitude: clCoordinate.latitude, longitude: clCoordinate.longitude)
    }
}

extension MKCoordinateRegion {
    static func around(_ coordinate: Coordinate, metres: CLLocationDistance = 1_800) -> MKCoordinateRegion {
        MKCoordinateRegion(
            center: coordinate.clCoordinate,
            latitudinalMeters: metres,
            longitudinalMeters: metres
        )
    }
}
