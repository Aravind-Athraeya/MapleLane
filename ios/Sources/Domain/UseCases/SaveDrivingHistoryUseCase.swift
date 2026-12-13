import Foundation

/// Turns four answers from a form into a saved driver profile.
///
/// The local `DrivingHistory` construction is a courtesy, not the guard: it
/// gives the form instant feedback without a round trip. The service validates
/// again and authoritatively, and it is the service's refusal that decides.
public struct SaveDrivingHistoryUseCase {

    private let repository: DriverRepository

    public init(repository: DriverRepository) {
        self.repository = repository
    }

    /// - Throws: `ValidationError` when the answers fail the local check, or
    ///   `APIClient.Failure.validation` when the service rejects them.
    @discardableResult
    public func callAsFunction(
        yearsLicensed: Int,
        licenceClass: LicenceClass,
        atFaultCollisions: Int,
        insuranceClaims: Int
    ) async throws -> Driver {
        let history = try DrivingHistory(
            yearsLicensed: yearsLicensed,
            licenceClass: licenceClass,
            atFaultCollisions: atFaultCollisions,
            insuranceClaims: insuranceClaims
        )
        return try await repository.save(history: history)
    }
}
