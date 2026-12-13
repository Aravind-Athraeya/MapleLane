import Foundation

/// Turns four answers from a form into a saved driver profile.
public struct SaveDrivingHistoryUseCase {

    private let repository: DriverRepository

    public init(repository: DriverRepository) {
        self.repository = repository
    }

    /// - Throws: `ValidationError` when the answers do not describe a real driver.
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

        if let existing = await repository.currentDriver() {
            let updated = existing.updating(history: history)
            await repository.save(updated)
            return updated
        }

        let driver = Driver(history: history)
        await repository.save(driver)
        return driver
    }
}
