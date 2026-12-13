import Foundation

/// Holds the driver profile for the lifetime of the process.
///
/// An `actor`, so concurrent reads and writes are serialised by the compiler
/// rather than by a lock someone has to remember to take. Swapping this for a
/// Keychain or Core Data implementation means writing a new type that conforms
/// to `DriverRepository`; nothing above it changes.
public actor InMemoryDriverRepository: DriverRepository {

    private var driver: Driver?

    public init(seed: Driver? = nil) {
        self.driver = seed
    }

    public func currentDriver() async -> Driver? {
        driver
    }

    public func save(_ driver: Driver) async {
        self.driver = driver
    }

    public func clear() async {
        driver = nil
    }
}
