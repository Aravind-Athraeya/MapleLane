import Foundation

/// What is wrong with an email address or a password, in domain words.
///
/// The same arrangement as `ValidationError`: the Domain states the problem,
/// the Presentation layer phrases it. The sentences on `LocalizedError` are
/// the default phrasing, and they are written to be actionable — "at least 12
/// characters" rather than "invalid password", because the second tells a
/// person nothing they can do about it.
public enum CredentialError: Error, Equatable {
    case emailEmpty
    case emailMalformed
    case passwordTooShort(minimum: Int)
    case passwordsDoNotMatch
}

extension CredentialError: LocalizedError {
    public var errorDescription: String? {
        switch self {
        case .emailEmpty:
            return "Enter the email address you want to use."
        case .emailMalformed:
            return "That does not look like an email address. Check for a missing @ or a typo in the domain."
        case .passwordTooShort(let minimum):
            return "Use at least \(minimum) characters. Length is what makes a password hard to guess."
        case .passwordsDoNotMatch:
            return "The two passwords are different. There is no password reset yet, so this is worth getting right."
        }
    }
}
