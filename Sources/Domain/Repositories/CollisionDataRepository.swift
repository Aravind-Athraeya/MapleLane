import Foundation

public protocol CollisionDataRepository {
    func allHotspots() async -> [CollisionHotspot]
    func hotspots(near coordinate: Coordinate, radiusMetres: Double) async -> [CollisionHotspot]
}
