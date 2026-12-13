import Foundation

public struct LoadDriverUseCase {

    private let repository: DriverRepository

    public init(repository: DriverRepository) {
        self.repository = repository
    }

    public func callAsFunction() async -> Driver? {
        await repository.currentDriver()
    }

    /// The driver together with whether the answer is a cached one.
    public func withFreshness() async -> (driver: Driver?, isCached: Bool) {
        await repository.currentDriverWithFreshness()
    }
}
