package ca.maplelane.domain

import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.valueobjects.Coordinate
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class CollisionHotspotTest {

    private fun hotspot(hours: List<Int>, years: Int = 3) = CollisionHotspot(
        name = "Test & Test",
        municipality = "Hamilton, ON",
        coordinate = Coordinate.MOUNT_HOPE,
        yearsOfData = years,
        totalCollisions = hours.sum(),
        rearEndCollisions = 10,
        collisionsByHour = hours
    )

    @Test
    fun `peak window finds the worst two hours`() {
        val hours = MutableList(24) { 1 }
        hours[16] = 6
        hours[17] = 5
        val peak = hotspot(hours).peakWindow
        assertEquals(16, peak?.startHour)
        assertEquals(18, peak?.endHour)
        assertEquals(11, peak?.count)
    }

    @Test
    fun `peak window is null when nothing has happened`() {
        assertNull(hotspot(List(24) { 0 }).peakWindow)
    }

    @Test
    fun `peak window is null without twenty four buckets`() {
        assertNull(hotspot(listOf(1, 2, 3)).peakWindow)
    }

    @Test
    fun `severity rises with collisions per year`() {
        val quiet = hotspot(List(24) { if (it < 6) 1 else 0 })
        assertEquals(CollisionHotspot.Severity.LOW, quiet.severity, "6 over 3 years is 2 a year")

        val busy = MutableList(24) { 0 }
        busy[16] = 45
        assertEquals(
            CollisionHotspot.Severity.HIGH, hotspot(busy).severity,
            "45 over 3 years is 15 a year"
        )
    }

    @Test
    fun `rear end share is a fraction`() {
        val spot = CollisionHotspot(
            name = "x", municipality = "y", coordinate = Coordinate.MOUNT_HOPE,
            yearsOfData = 3, totalCollisions = 40, rearEndCollisions = 10,
            collisionsByHour = List(24) { 0 }
        )
        assertEquals(0.25, spot.rearEndShare, 0.0001)
    }

    @Test
    fun `division by zero is handled`() {
        val empty = CollisionHotspot(
            name = "x", municipality = "y", coordinate = Coordinate.MOUNT_HOPE,
            yearsOfData = 0, totalCollisions = 0, rearEndCollisions = 0,
            collisionsByHour = List(24) { 0 }
        )
        assertEquals(0.0, empty.collisionsPerYear)
        assertEquals(0.0, empty.rearEndShare)
    }
}
