import Foundation

/// Collision history, most dangerous first.
///
/// The sort used to be here: severity leads, then raw collision count, because
/// a list sorted by distance buries the thing you most need to know. That rule
/// has not changed — it moved. The service applies it now, so every client gets
/// the same order and none of them has to know the rule.
public struct FetchCollisionHotspotsUseCase {

    private let repository: CollisionDataRepository

    public init(repository: CollisionDataRepository) {
        self.repository = repository
    }

    public func callAsFunction() async -> [CollisionHotspot] {
        await repository.allHotspots()
    }
}
