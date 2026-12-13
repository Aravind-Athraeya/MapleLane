import Foundation

public struct LoadResidentUseCase {

    private let repository: ResidentRepository

    public init(repository: ResidentRepository) {
        self.repository = repository
    }

    public func callAsFunction() async -> Resident? {
        await repository.currentResident()
    }
}
