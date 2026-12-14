import Foundation

/// An email address that has at least the shape of one.
///
/// Value objects here cannot exist in an invalid state, so the only way to
/// obtain one is through an initialiser that refuses the malformed case. The
/// screen gets instant feedback from the same rule the repository enforces,
/// which is the point: nothing reaches the network that the service would only
/// answer with a `422`.
///
/// The check is deliberately shape-only. A regular expression claiming to
/// implement RFC 5322 is both long and wrong — the grammar permits quoted
/// local parts, comments and domain literals that no sign-up form wants — and
/// a stricter pattern rejects real addresses, which is the worse failure.
/// Whether an address *exists* cannot be decided here at all, and the contract
/// names that gap: there is no email verification, so an unproven address is
/// accepted by design until a link is sent to it.
public struct EmailAddress: Equatable, Hashable {

    /// Trimmed and lowercased, matching the `CITEXT` column the service stores
    /// it in. Normalising on this side means a person who types a capital at
    /// the start of their address signs in rather than being told their
    /// password is wrong.
    public let value: String

    public init(_ raw: String) throws {
        let normalised = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()

        guard !normalised.isEmpty else { throw CredentialError.emailEmpty }
        guard Self.hasAddressShape(normalised) else { throw CredentialError.emailMalformed }

        value = normalised
    }

    /// True when a raw string would be accepted, for a form that wants to
    /// enable a button without throwing on every keystroke.
    public static func isValid(_ raw: String) -> Bool {
        (try? EmailAddress(raw)) != nil
    }

    private static func hasAddressShape(_ candidate: String) -> Bool {
        // No whitespace anywhere, and nothing that would need quoting.
        guard candidate.rangeOfCharacter(from: .whitespacesAndNewlines) == nil else {
            return false
        }
        guard !candidate.contains("\""), !candidate.contains("..") else { return false }

        let halves = candidate.split(separator: "@", omittingEmptySubsequences: false)
        guard halves.count == 2 else { return false }

        let local = halves[0]
        let domain = halves[1]
        guard !local.isEmpty, !domain.isEmpty else { return false }
        guard !local.hasPrefix("."), !local.hasSuffix(".") else { return false }

        // A domain needs at least two labels and a final label that could be a
        // top-level domain. "someone@localhost" is a real address on a mail
        // server and is still refused, because on a sign-up form it is a typo
        // far more often than it is deliberate.
        let labels = domain.split(separator: ".", omittingEmptySubsequences: false)
        guard labels.count >= 2 else { return false }
        guard labels.allSatisfy({ !$0.isEmpty }) else { return false }
        guard let suffix = labels.last, suffix.count >= 2,
              suffix.allSatisfy({ $0.isLetter }) else { return false }

        let permitted = CharacterSet.alphanumerics.union(CharacterSet(charactersIn: ".-_+'"))
        return candidate.unicodeScalars.allSatisfy { permitted.contains($0) || $0 == "@" }
    }
}

/// A password long enough to be worth hashing.
///
/// Twelve characters is the service's rule, repeated here so a short password
/// is refused before it is ever put on the wire. That is not only a round trip
/// saved: a rejected password has still been transmitted, logged by whatever
/// sits in front of the service, and typed into a form that may have offered
/// to remember it.
///
/// Length is the only rule. Composition rules — a digit, a symbol, a capital —
/// are what produce `Passw0rd!`, and NIST SP 800-63B stopped recommending
/// them for that reason. The alternative, a dictionary check or a breach-list
/// lookup, would be a real improvement and is a service-side job; it is not
/// done today and that is a gap rather than a decision.
public struct Password: Equatable {

    public static let minimumLength = 12

    public let value: String

    public init(_ raw: String) throws {
        // Not trimmed. A leading or trailing space is a legitimate character
        // in a password, and silently removing it here would make a password
        // typed into a different client fail to match.
        guard raw.count >= Self.minimumLength else {
            throw CredentialError.passwordTooShort(minimum: Self.minimumLength)
        }
        value = raw
    }

    /// Checks a password and its confirmation together.
    ///
    /// Both halves are checked in one place so a sign-up form cannot report
    /// "too short" and "do not match" in a different order than the rules were
    /// written in. Length is reported first: telling somebody their passwords
    /// differ when neither would be accepted anyway sends them to fix the
    /// wrong field.
    public static func matching(_ raw: String, confirmation: String) throws -> Password {
        let password = try Password(raw)
        guard raw == confirmation else { throw CredentialError.passwordsDoNotMatch }
        return password
    }

    public static func isValid(_ raw: String) -> Bool {
        raw.count >= minimumLength
    }
}

/// Neither type prints its contents.
///
/// The contract's last rule about tokens applies to passwords too: never put
/// one in a log line or a crash report. A `print` or a string interpolation
/// of a value object is how that happens by accident, so the description is
/// redacted at the type rather than relying on everyone remembering.
extension Password: CustomStringConvertible, CustomDebugStringConvertible {
    public var description: String { "Password(redacted)" }
    public var debugDescription: String { "Password(redacted)" }
}
