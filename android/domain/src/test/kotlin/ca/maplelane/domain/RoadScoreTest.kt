package ca.maplelane.domain

import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import ca.maplelane.domain.valueobjects.RoadScore
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * The scoring model is the central business rule of the product, so it gets the
 * most coverage. None of these need an emulator.
 */
class RoadScoreTest {

    private fun history(
        years: Int = 0,
        licence: LicenceClass = LicenceClass.G,
        collisions: Int = 0,
        claims: Int = 0
    ) = DrivingHistory(years, licence, collisions, claims)

    @Test
    fun `the worked example from the design`() {
        // 4 years (24) + G2 (12) + collision-free (30) - 1 claim (4) = 62
        val score = RoadScore.from(history(years = 4, licence = LicenceClass.G2, claims = 1))
        assertEquals(62, score.value)
        assertEquals(ExperienceBand.BUILDING, score.band)
    }

    @Test
    fun `brand new learner lands in learning`() {
        val score = RoadScore.from(history(years = 0, licence = LicenceClass.G1))
        assertEquals(30, score.value)
        assertEquals(ExperienceBand.LEARNING, score.band)
    }

    @Test
    fun `long clean record is seasoned and clamped at one hundred`() {
        val score = RoadScore.from(history(years = 20, licence = LicenceClass.G))
        assertEquals(100, score.value)
        assertEquals(ExperienceBand.SEASONED, score.band)
    }

    @Test
    fun `experience stops accruing after ten years`() {
        val ten = RoadScore.from(history(years = 10, licence = LicenceClass.G2))
        val twenty = RoadScore.from(history(years = 20, licence = LicenceClass.G2))
        assertEquals(ten.value, twenty.value)
    }

    @Test
    fun `score never falls below zero`() {
        val score = RoadScore.from(
            history(years = 0, licence = LicenceClass.G1, collisions = 3, claims = 9)
        )
        assertEquals(0, score.value)
    }

    @Test
    fun `every band is reachable`() {
        ExperienceBand.values().forEach { band ->
            assertEquals(band, RoadScore.of(band.scoreRange.first).band)
            assertEquals(band, RoadScore.of(band.scoreRange.last).band)
        }
    }

    @Test
    fun `band ranges cover zero to one hundred without gaps`() {
        val covered = ExperienceBand.values().flatMap { it.scoreRange.toList() }.sorted()
        assertEquals((0..100).toList(), covered)
    }

    @Test
    fun `breakdown sums to the score`() {
        val subject = history(years = 4, licence = LicenceClass.G2, claims = 1)
        val score = RoadScore.from(subject)
        assertEquals(score.value, score.contributions(subject).sumOf { it.points })
    }

    @Test
    fun `claim is shown as a penalty`() {
        val subject = history(years = 4, licence = LicenceClass.G2, claims = 1)
        val claim = RoadScore.from(subject).contributions(subject)
            .firstOrNull { it.label.contains("claim") }
        assertTrue(claim != null && claim.isPenalty)
    }
}
