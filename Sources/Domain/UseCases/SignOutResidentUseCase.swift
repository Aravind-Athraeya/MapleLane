import Foundation

public struct SignOutResidentUseCase {

    private let repository: ResidentRepository

    public init(repository: ResidentRepository) {
        self.repository = repository
    }

    public func callAsFunction() async {
        await repository.clear()
    }
}
