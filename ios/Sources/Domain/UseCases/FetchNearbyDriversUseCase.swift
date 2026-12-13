import Foundation

/// The other Maple Lane drivers around you, nearest first.
///
/// The ordering is applied by the service, so the map and Drive mode agree on
/// what matters most without each working it out.
public struct FetchNearbyDriversUseCase {

    private let repository: NearbyDriverRepository

    public init(repository: NearbyDriverRepository) {
        self.repository = repository
    }

    public func callAsFunction(
        near coordinate: Coordinate,
        radiusMetres: Double = 1_500
    ) async -> [NearbyDriver] {
        await repository.drivers(near: coordinate, radiusMetres: radiusMetres)
    }
}
