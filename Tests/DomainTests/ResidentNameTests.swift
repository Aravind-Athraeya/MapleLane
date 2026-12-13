import XCTest

/// These tests need no simulator, no UI and no mocks, because `ResidentName`
/// is a plain value type with its rules built in. That is the practical
/// argument for keeping validation in the domain.
final class ResidentNameTests: XCTestCase {

    func testTrimsSurroundingWhitespace() throws {
        let name = try ResidentName("  Aravind  ")
        XCTAssertEqual(name.value, "Aravind")
    }

    func testRejectsEmptyInput() {
        XCTAssertThrowsError(try ResidentName("   ")) { error in
            XCTAssertEqual(error as? ValidationError, .nameIsEmpty)
        }
    }

    func testRejectsDigits() {
        XCTAssertThrowsError(try ResidentName("Aravind2")) { error in
            XCTAssertEqual(error as? ValidationError, .nameContainsDigits)
        }
    }

    func testRejectsOverlyLongNames() {
        let long = String(repeating: "a", count: ResidentName.maxLength + 1)
        XCTAssertThrowsError(try ResidentName(long)) { error in
            XCTAssertEqual(error as? ValidationError, .nameTooLong(max: ResidentName.maxLength))
        }
    }

    func testAcceptsNameAtExactlyMaxLength() throws {
        let name = try ResidentName(String(repeating: "a", count: ResidentName.maxLength))
        XCTAssertEqual(name.value.count, ResidentName.maxLength)
    }
}
