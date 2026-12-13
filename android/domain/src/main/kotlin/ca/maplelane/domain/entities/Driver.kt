package ca.maplelane.domain.entities

import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.RoadScore
import java.util.UUID

/**
 * You.
 *
 * The only place in the app where a road score and a full driving history sit
 * together. Everyone else is a [NearbyDriver], which deliberately cannot carry
 * either.
 */
data class Driver(
    val id: UUID = UUID.randomUUID(),
    val history: DrivingHistory,
    val joinedAtEpochMillis: Long = System.currentTimeMillis()
) {
    /**
     * Derived, never stored. There is no way for a score to drift out of sync
     * with the history it came from.
     */
    val score: RoadScore get() = RoadScore.from(history)

    val band: ExperienceBand get() = score.band

    /**
     * Updating your history keeps the same identity — you are the same driver
     * after a birthday.
     */
    fun updating(newHistory: DrivingHistory): Driver = copy(history = newHistory)
}
