import Foundation

public struct LoadDriverUseCase {

    private let repository: DriverRepository

    public init(repository: DriverRepository) {
        self.repository = repository
    }

    public func callAsFunction() async -> Driver? {
        await repository.currentDriver()
    }
}
