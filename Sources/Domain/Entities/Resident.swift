import Foundation

/// A person who uses the app.
///
/// An Entity in DDD terms: it has an identity (`id`) that stays the same even
/// when its attributes change. Two residents with the same name are still two
/// different people.
public struct Resident: Identifiable, Equatable {

    public let id: UUID
    public private(set) var name: ResidentName
    public let joinedAt: Date

    public init(id: UUID = UUID(), name: ResidentName, joinedAt: Date = Date()) {
        self.id = id
        self.name = name
        self.joinedAt = joinedAt
    }

    /// Renaming is a behaviour of the entity, not something callers do by
    /// reaching in and mutating a field.
    public func renamed(to newName: ResidentName) -> Resident {
        Resident(id: id, name: newName, joinedAt: joinedAt)
    }
}
