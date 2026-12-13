import Foundation

/// Nearest first, so the map and Drive mode agree on what matters most.
public struct FetchNearbyDriversUseCase {

    private let repository: NearbyDriverRepository

    public init(repository: NearbyDriverRepository) {
        self.repository = repository
    }

    public func callAsFunction(
        near coordinate: Coordinate,
        radiusMetres: Double = 1_200
    ) async -> [NearbyDriver] {
        let drivers = await repository.drivers(near: coordinate, radiusMetres: radiusMetres)
        return drivers.sorted {
            abs($0.relativeDistanceMetres) < abs($1.relativeDistanceMetres)
        }
    }
}
