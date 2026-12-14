import XCTest

/// What the app will and will not let somebody submit.
///
/// These are the cheapest tests in the suite and they protect the part of the
/// auth flow most likely to be quietly loosened later: a regex "fixed" to
/// accept an address somebody complained about, or a minimum length lowered
/// because twelve characters felt like a lot. Each case below is here because
/// it is a real address or a real mistake, not to exercise a branch.
final class CredentialTests: XCTestCase {

    // MARK: Email

    func testOrdinaryAddressesAreAccepted() throws {
        let accepted = [
            "someone@example.com",
            "first.last@example.ca",
            "driver+maplelane@example.co.uk",
            "a@b.ca",
            "o'brien@example.ca",
            "under_score@sub.domain.example.org",
            "hyphen-ated@mail-server.example.com",
            "4042@numbers.example.net",
        ]

        for raw in accepted {
            XCTAssertNoThrow(try EmailAddress(raw), "\(raw) is a real address")
        }
    }

    func testMalformedAddressesAreRefused() {
        let refused = [
            "someone",                  // no domain at all
            "someone@",                 // nothing after the @
            "@example.com",             // nothing before it
            "someone@example",          // a single label, so no top-level domain
            "someone@.com",             // an empty label
            "someone@example..com",     // two dots running together
            "some one@example.com",     // a space, the commonest paste error
            "someone@@example.com",     // two @s
            "someone@example.c",        // a one-letter suffix is not a TLD
            ".someone@example.com",     // a leading dot in the local part
            "someone@example.123",      // digits where a TLD should be
        ]

        for raw in refused {
            XCTAssertThrowsError(try EmailAddress(raw), "\(raw) should be refused") { error in
                XCTAssertTrue(
                    error as? CredentialError == .emailMalformed
                        || error as? CredentialError == .emailEmpty,
                    "\(raw) should fail as a credential error, got \(error)")
            }
        }
    }

    /// An empty field is its own message. "That does not look like an email
    /// address" in answer to typing nothing is both true and useless.
    func testAnEmptyAddressSaysItIsEmptyRatherThanMalformed() {
        XCTAssertThrowsError(try EmailAddress("   ")) { error in
            XCTAssertEqual(error as? CredentialError, .emailEmpty)
        }
    }

    /// The service stores the address in a case-insensitive column and
    /// compares it trimmed and lowercased. Normalising on this side means
    /// somebody whose keyboard capitalised the first letter signs in rather
    /// than being told their password is wrong.
    func testAddressesAreTrimmedAndLowercased() throws {
        let address = try EmailAddress("  Someone@Example.COM ")
        XCTAssertEqual(address.value, "someone@example.com")
    }

    func testTwoSpellingsOfOneAddressAreTheSameValue() throws {
        XCTAssertEqual(try EmailAddress("Driver@Example.ca"),
                       try EmailAddress("driver@example.ca"))
    }

    // MARK: Password

    func testTwelveCharactersIsTheLine() throws {
        XCTAssertThrowsError(try Password(String(repeating: "a", count: 11))) { error in
            XCTAssertEqual(error as? CredentialError, .passwordTooShort(minimum: 12))
        }
        XCTAssertNoThrow(try Password(String(repeating: "a", count: 12)))
    }

    /// No composition rules, deliberately. A long ordinary phrase is a better
    /// password than a short one with a symbol bolted on, and the service
    /// applies no such rule either.
    func testALongPhraseWithNoSymbolsIsFine() {
        XCTAssertNoThrow(try Password("correct horse battery staple"))
    }

    /// A password is not trimmed. A trailing space is a character somebody
    /// chose, and removing it here would mean the password set on a phone
    /// cannot be used anywhere else.
    func testSurroundingSpacesAreKeptRatherThanTrimmed() throws {
        let password = try Password(" twelve chars ")
        XCTAssertEqual(password.value, " twelve chars ")
    }

    func testTheTwoPasswordsMustMatch() {
        XCTAssertThrowsError(
            try Password.matching("a long enough password",
                                  confirmation: "a long enough passwerd")
        ) { error in
            XCTAssertEqual(error as? CredentialError, .passwordsDoNotMatch)
        }
    }

    /// Order matters in the message. Told "these do not match" about two
    /// passwords that are both too short, somebody fixes the wrong field.
    func testLengthIsReportedBeforeAMismatch() {
        XCTAssertThrowsError(try Password.matching("short", confirmation: "different")) { error in
            XCTAssertEqual(error as? CredentialError, .passwordTooShort(minimum: 12))
        }
    }

    /// Nothing is allowed to print a password. A `print` of a value object, or
    /// an interpolation of one into a log line, is how a password reaches a
    /// crash report by accident.
    func testAPasswordDoesNotPrintItself() throws {
        let password = try Password("a long enough password")
        XCTAssertFalse("\(password)".contains("password"))
        XCTAssertEqual("\(password)", "Password(redacted)")
        XCTAssertFalse(String(reflecting: password).contains("a long enough"))
    }
}
