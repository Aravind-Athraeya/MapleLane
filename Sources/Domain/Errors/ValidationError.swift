import Foundation

/// Domain-level validation failures.
///
/// These are deliberately domain words, not UI strings. The presentation layer
/// decides how to phrase them for a person; the domain only states what is wrong.
public enum ValidationError: Error, Equatable {
    case nameIsEmpty
    case nameTooLong(max: Int)
    case nameContainsDigits
    case incidentDescriptionIsEmpty
}

extension ValidationError: LocalizedError {
    public var errorDescription: String? {
        switch self {
        case .nameIsEmpty:
            return "Please enter your first name."
        case .nameTooLong(let max):
            return "That name is longer than \(max) characters."
        case .nameContainsDigits:
            return "A first name should not contain numbers."
        case .incidentDescriptionIsEmpty:
            return "Please describe what you saw."
        }
    }
}
