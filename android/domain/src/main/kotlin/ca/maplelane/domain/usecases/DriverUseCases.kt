package ca.maplelane.domain.usecases

import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.repositories.CachedDriver
import ca.maplelane.domain.repositories.DriverRepository
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.LicenceClass
import ca.maplelane.domain.valueobjects.RoadScore
import ca.maplelane.domain.valueobjects.ScoringModel

/**
 * Turns four answers from a form into a saved driver profile.
 *
 * The local [DrivingHistory] construction is a courtesy, not the guard: it
 * gives the form instant feedback without a round trip. The service validates
 * again and authoritatively, and it is the service's refusal that decides.
 */
class SaveDrivingHistoryUseCase(private val repository: DriverRepository) {

    /** @throws ca.maplelane.domain.ValidationError when the local check fails. */
    suspend operator fun invoke(
        yearsLicensed: Int,
        licenceClass: LicenceClass,
        atFaultCollisions: Int,
        insuranceClaims: Int
    ): Driver = repository.save(
        DrivingHistory(
            yearsLicensed = yearsLicensed,
            licenceClass = licenceClass,
            atFaultCollisions = atFaultCollisions,
            insuranceClaims = insuranceClaims
        )
    )
}

class LoadDriverUseCase(private val repository: DriverRepository) {
    suspend operator fun invoke(): Driver? = repository.currentDriver()

    /** The driver together with whether the answer is a cached one. */
    suspend fun withFreshness(): CachedDriver = repository.currentDriverWithFreshness()
}

class ClearDriverProfileUseCase(private val repository: DriverRepository) {
    suspend operator fun invoke() = repository.clear()
}

/**
 * Scores a history without saving it.
 *
 * Profile shows the number moving as the driver answers. That used to be local
 * arithmetic. With the scoring model server-side, the alternative was showing
 * no number until Save, which is a worse screen — so the service offers the
 * same calculation without the side effect.
 */
class PreviewScoreUseCase(private val repository: DriverRepository) {
    suspend operator fun invoke(history: DrivingHistory): RoadScore =
        repository.previewScore(history)
}

/** Fetches the weighting so screens can explain a score without hardcoding it. */
class LoadScoringModelUseCase(private val repository: DriverRepository) {
    /**
     * Falls back to the last published layout when the service is unreachable,
     * so the band scale still draws.
     */
    suspend operator fun invoke(): ScoringModel = runCatching {
        repository.scoringModel()
    }.getOrDefault(ScoringModel.FALLBACK)
}
