import XCTest

final class SaveResidentNameUseCaseTests: XCTestCase {

    func testSavesAValidName() async throws {
        let repository = InMemoryResidentRepository()
        let save = SaveResidentNameUseCase(repository: repository)

        let resident = try await save(rawName: "Aravind")

        XCTAssertEqual(resident.name.value, "Aravind")
        let stored = await repository.currentResident()
        XCTAssertEqual(stored?.id, resident.id)
    }

    func testRenamingKeepsTheSameIdentity() async throws {
        let repository = InMemoryResidentRepository()
        let save = SaveResidentNameUseCase(repository: repository)

        let first = try await save(rawName: "Aravind")
        let second = try await save(rawName: "Ravi")

        XCTAssertEqual(first.id, second.id, "Renaming must not create a new person")
        XCTAssertEqual(second.name.value, "Ravi")
        XCTAssertEqual(first.joinedAt, second.joinedAt)
    }

    func testInvalidNameIsNotStored() async {
        let repository = InMemoryResidentRepository()
        let save = SaveResidentNameUseCase(repository: repository)

        do {
            _ = try await save(rawName: "")
            XCTFail("Expected validation to fail")
        } catch {
            let stored = await repository.currentResident()
            XCTAssertNil(stored)
        }
    }
}
