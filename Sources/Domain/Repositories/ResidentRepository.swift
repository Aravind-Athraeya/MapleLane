import Foundation

/// A port. The domain declares what it needs; the Data layer decides how.
///
/// Because this is a protocol owned by the Domain layer, the dependency arrow
/// points inward: Data depends on Domain, never the reverse. Swapping the
/// in-memory store for Core Data, Keychain or a server changes nothing above.
public protocol ResidentRepository {
    func currentResident() async -> Resident?
    func save(_ resident: Resident) async
    func clear() async
}
