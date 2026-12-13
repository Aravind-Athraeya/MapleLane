import Foundation

/// A validated first name.
///
/// This is a Value Object: it cannot exist in an invalid state. Anywhere the
/// app holds a `ResidentName`, the name is already known to be trimmed,
/// non-empty and within length limits — so no other layer needs to re-check.
public struct ResidentName: Equatable, Hashable {

    public static let maxLength = 40

    public let value: String

    /// Fails rather than silently correcting, so callers must handle bad input.
    public init(_ raw: String) throws {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)

        guard !trimmed.isEmpty else {
            throw ValidationError.nameIsEmpty
        }
        guard trimmed.count <= Self.maxLength else {
            throw ValidationError.nameTooLong(max: Self.maxLength)
        }
        guard trimmed.rangeOfCharacter(from: .decimalDigits) == nil else {
            throw ValidationError.nameContainsDigits
        }

        self.value = trimmed
    }
}

extension ResidentName: CustomStringConvertible {
    public var description: String { value }
}
