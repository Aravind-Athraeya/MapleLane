package ca.maplelane.domain.entities

import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.RoadScore

/**
 * You.
 *
 * The only place in the app where a road score and a full driving history sit
 * together. Everyone else is a [NearbyDriver], which deliberately cannot carry
 * either.
 *
 * Since v0.3.0 the score is no longer derived here — it arrives from the
 * service alongside the history it was computed from. That removes the last
 * place a client could disagree with the server about what a driver's number
 * is. [id] is the identity the service assigned, so the profile survives a
 * reinstall if that id is kept.
 */
data class Driver(
    val id: String,
    val history: DrivingHistory,
    /**
     * Computed by the backend from [history]. Never recomputed locally: the app
     * has no scoring model to recompute it with.
     */
    val score: RoadScore,
    val joinedAtEpochSeconds: Long
) {
    val band: ExperienceBand get() = score.band
}
