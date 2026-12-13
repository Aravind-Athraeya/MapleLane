import Foundation

/// Domain-level validation failures.
///
/// These are domain words, not UI strings. The presentation layer decides how
/// to phrase them for a person; the domain only states what is wrong.
public enum ValidationError: Error, Equatable {
    case yearsOutOfRange(max: Int)
    case negativeCount
    case historyContradictsLicenceClass
}

extension ValidationError: LocalizedError {
    public var errorDescription: String? {
        switch self {
        case .yearsOutOfRange(let max):
            return "Years licensed must be between 0 and \(max)."
        case .negativeCount:
            return "That number cannot be negative."
        case .historyContradictsLicenceClass:
            return "A G1 licence expires after five years. Check the years or the class."
        }
    }
}
