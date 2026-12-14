package ca.maplelane.domain.usecases

import ca.maplelane.domain.repositories.DriveSessionRepository
import ca.maplelane.domain.valueobjects.DrivePosition
import ca.maplelane.domain.valueobjects.DriveSession
import ca.maplelane.domain.valueobjects.Vehicle

/** Begins a drive, minting the pseudonym other drivers will see. */
class StartDriveUseCase(private val repository: DriveSessionRepository) {
    suspend operator fun invoke(vehicle: Vehicle? = null): DriveSession =
        repository.start(vehicle)
}

/**
 * Tells the service where you are.
 *
 * Called on a timer while a drive is in progress. Failing is not fatal: the
 * position goes stale and you drop off other drivers' screens, which is the
 * correct outcome for a phone that has lost its connection.
 */
class BroadcastPositionUseCase(private val repository: DriveSessionRepository) {
    suspend operator fun invoke(position: DrivePosition) = repository.broadcast(position)
}

/** Ends a drive and retires the pseudonym. */
class EndDriveUseCase(private val repository: DriveSessionRepository) {
    suspend operator fun invoke() = repository.end()
}
