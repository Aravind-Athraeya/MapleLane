import Foundation

/// Supplies the other Maple Lane drivers around you.
///
/// Returns `NearbyDriver`, never `Driver`, so no implementation of this port
/// — in-memory today, a live server later — is even able to hand back another
/// person's score.
public protocol NearbyDriverRepository {
    func drivers(near coordinate: Coordinate, radiusMetres: Double) async -> [NearbyDriver]
}
