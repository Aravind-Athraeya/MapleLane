import Foundation

/// Begins a drive, minting the pseudonym other drivers will see.
public struct StartDriveUseCase {

    private let repository: DriveSessionRepository

    public init(repository: DriveSessionRepository) {
        self.repository = repository
    }

    /// - Parameter vehicle: the opt-in descriptor, or nil to stay positional.
    @discardableResult
    public func callAsFunction(vehicle: Vehicle? = nil) async throws -> DriveSession {
        try await repository.start(vehicle: vehicle)
    }
}

/// Tells the service where you are.
///
/// Called on a timer while a drive is in progress. Failing is not fatal: the
/// position simply goes stale and you drop off other drivers' screens, which
/// is the correct outcome for a phone that has lost its connection.
public struct BroadcastPositionUseCase {

    private let repository: DriveSessionRepository

    public init(repository: DriveSessionRepository) {
        self.repository = repository
    }

    public func callAsFunction(_ position: DrivePosition) async throws {
        try await repository.broadcast(position)
    }
}

/// Ends a drive and retires the pseudonym.
public struct EndDriveUseCase {

    private let repository: DriveSessionRepository

    public init(repository: DriveSessionRepository) {
        self.repository = repository
    }

    public func callAsFunction() async {
        await repository.end()
    }
}
