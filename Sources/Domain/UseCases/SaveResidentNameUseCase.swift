import Foundation

/// One job: take raw text from a text field and turn it into a saved resident.
///
/// Use cases are where application behaviour lives. A view model calls this and
/// does no business thinking of its own, which is what keeps view models thin
/// and makes this logic testable without a single SwiftUI import.
public struct SaveResidentNameUseCase {

    private let repository: ResidentRepository

    public init(repository: ResidentRepository) {
        self.repository = repository
    }

    /// - Throws: `ValidationError` when the text is not a usable first name.
    @discardableResult
    public func callAsFunction(rawName: String) async throws -> Resident {
        let name = try ResidentName(rawName)

        if let existing = await repository.currentResident() {
            let updated = existing.renamed(to: name)
            await repository.save(updated)
            return updated
        }

        let resident = Resident(name: name)
        await repository.save(resident)
        return resident
    }
}
