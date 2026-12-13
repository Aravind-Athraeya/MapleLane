import Foundation

/// Most dangerous first. Severity leads, then raw collision count, because a
/// list sorted by distance buries the thing you most need to know.
public struct FetchCollisionHotspotsUseCase {

    private let repository: CollisionDataRepository

    public init(repository: CollisionDataRepository) {
        self.repository = repository
    }

    public func callAsFunction() async -> [CollisionHotspot] {
        let hotspots = await repository.allHotspots()
        return hotspots.sorted { lhs, rhs in
            if lhs.severity != rhs.severity { return lhs.severity > rhs.severity }
            return lhs.totalCollisions > rhs.totalCollisions
        }
    }
}
