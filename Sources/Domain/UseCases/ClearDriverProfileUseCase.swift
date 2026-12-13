import Foundation

public struct ClearDriverProfileUseCase {

    private let repository: DriverRepository

    public init(repository: DriverRepository) {
        self.repository = repository
    }

    public func callAsFunction() async {
        await repository.clear()
    }
}
