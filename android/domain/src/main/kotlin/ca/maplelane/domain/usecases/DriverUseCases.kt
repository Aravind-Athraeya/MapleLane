package ca.maplelane.domain.usecases

import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.repositories.DriverRepository
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.LicenceClass

/**
 * Turns four answers from a form into a saved driver profile.
 *
 * Use cases are where application behaviour lives. A view model calls this and
 * does no business thinking of its own, which keeps view models thin and makes
 * this logic testable without a single Compose import.
 */
class SaveDrivingHistoryUseCase(private val repository: DriverRepository) {

    /** @throws ca.maplelane.domain.ValidationError when the answers describe nobody real. */
    suspend operator fun invoke(
        yearsLicensed: Int,
        licenceClass: LicenceClass,
        atFaultCollisions: Int,
        insuranceClaims: Int
    ): Driver {
        val history = DrivingHistory(
            yearsLicensed = yearsLicensed,
            licenceClass = licenceClass,
            atFaultCollisions = atFaultCollisions,
            insuranceClaims = insuranceClaims
        )

        val existing = repository.currentDriver()
        val driver = existing?.updating(history) ?: Driver(history = history)
        repository.save(driver)
        return driver
    }
}

class LoadDriverUseCase(private val repository: DriverRepository) {
    suspend operator fun invoke(): Driver? = repository.currentDriver()
}

class ClearDriverProfileUseCase(private val repository: DriverRepository) {
    suspend operator fun invoke() = repository.clear()
}
