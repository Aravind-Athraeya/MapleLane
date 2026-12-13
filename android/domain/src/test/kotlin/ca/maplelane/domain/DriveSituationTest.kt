package ca.maplelane.domain

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.LanePosition
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * Drive mode shows exactly one advisory, so the rule that picks it is worth
 * testing carefully — a wrong choice here is a safety problem, not a cosmetic one.
 */
class DriveSituationTest {

    private fun driver(
        band: ExperienceBand,
        lane: LanePosition = LanePosition.RIGHT,
        metres: Double = 30.0
    ) = NearbyDriver(
        band = band,
        licenceClass = if (band == ExperienceBand.LEARNING) LicenceClass.G1 else LicenceClass.G,
        coordinate = Coordinate.MOUNT_HOPE,
        lane = lane,
        relativeDistanceMetres = metres
    )

    @Test
    fun `clear when everyone nearby is experienced`() {
        val situation = DriveSituation(
            listOf(driver(ExperienceBand.SEASONED), driver(ExperienceBand.ESTABLISHED, LanePosition.LEFT))
        )
        assertEquals(DriveSituation.Advisory.Clear, situation.advisory)
    }

    @Test
    fun `learner nearby raises caution`() {
        val learner = driver(ExperienceBand.LEARNING)
        val situation = DriveSituation(listOf(driver(ExperienceBand.SEASONED), learner))
        val advisory = situation.advisory
        assertTrue(advisory is DriveSituation.Advisory.CautionNearby)
        assertEquals(learner.id, advisory.driver.id)
    }

    @Test
    fun `least experienced driver wins over the closest`() {
        val learner = driver(ExperienceBand.LEARNING, metres = 50.0)
        val builder = driver(ExperienceBand.BUILDING, metres = 10.0)
        val advisory = DriveSituation(listOf(builder, learner)).advisory
        assertTrue(advisory is DriveSituation.Advisory.CautionNearby)
        assertEquals(learner.id, advisory.driver.id)
    }

    @Test
    fun `distant learner is ignored`() {
        val situation = DriveSituation(listOf(driver(ExperienceBand.LEARNING, metres = 400.0)))
        assertEquals(
            DriveSituation.Advisory.Clear, situation.advisory,
            "A learner 400 m away is not a lane decision"
        )
    }

    @Test
    fun `close high severity hotspot outranks a learner`() {
        val hotspot = CollisionHotspot(
            name = "Upper James & Rymal", municipality = "Hamilton, ON",
            coordinate = Coordinate.MOUNT_HOPE, yearsOfData = 3,
            totalCollisions = 60, rearEndCollisions = 40,
            collisionsByHour = List(24) { 2 }
        )
        val advisory = DriveSituation(
            nearbyDrivers = listOf(driver(ExperienceBand.LEARNING)),
            approachingHotspot = hotspot,
            distanceToHotspotMetres = 300.0
        ).advisory

        assertTrue(advisory is DriveSituation.Advisory.HotspotAhead)
        assertEquals(300, advisory.metres)
    }

    @Test
    fun `drivers are grouped by lane furthest ahead first`() {
        val near = driver(ExperienceBand.SEASONED, LanePosition.LEFT, 20.0)
        val far = driver(ExperienceBand.SEASONED, LanePosition.LEFT, 200.0)
        val other = driver(ExperienceBand.SEASONED, LanePosition.RIGHT, 50.0)
        val situation = DriveSituation(listOf(near, far, other))

        assertEquals(listOf(far.id, near.id), situation.driversIn(LanePosition.LEFT).map { it.id })
        assertEquals(1, situation.driversIn(LanePosition.RIGHT).size)
        assertTrue(situation.driversIn(LanePosition.CENTRE).isEmpty())
    }

    @Test
    fun `behind is negative distance`() {
        assertFalse(driver(ExperienceBand.SEASONED, metres = -40.0).isAhead)
        assertTrue(driver(ExperienceBand.SEASONED, metres = 40.0).isAhead)
        assertTrue(driver(ExperienceBand.SEASONED, metres = -40.0).isImmediate())
    }
}
