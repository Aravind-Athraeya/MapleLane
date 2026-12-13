import Foundation

/// Stores the resident for the lifetime of the process, as the brief asked.
///
/// It is an `actor` so concurrent reads and writes are serialised by the
/// compiler rather than by a lock we have to remember to take. Replacing this
/// with a Core Data or Keychain implementation means writing a new type that
/// conforms to `ResidentRepository`; nothing else in the app changes.
public actor InMemoryResidentRepository: ResidentRepository {

    private var resident: Resident?

    public init(seed: Resident? = nil) {
        self.resident = seed
    }

    public func currentResident() async -> Resident? {
        resident
    }

    public func save(_ resident: Resident) async {
        self.resident = resident
    }

    public func clear() async {
        resident = nil
    }
}
