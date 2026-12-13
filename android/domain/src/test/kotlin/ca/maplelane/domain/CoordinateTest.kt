package ca.maplelane.domain

import ca.maplelane.domain.valueobjects.Coordinate
import kotlin.test.Test
import kotlin.test.assertEquals

class CoordinateTest {

    @Test
    fun `distance to itself is zero`() {
        val point = Coordinate.MOUNT_HOPE
        assertEquals(0.0, point.distanceTo(point), 0.001)
    }

    @Test
    fun `one degree of latitude is roughly one hundred and eleven kilometres`() {
        val a = Coordinate(43.0, -79.0)
        val b = Coordinate(44.0, -79.0)
        assertEquals(111_000.0, a.distanceTo(b), 2_000.0)
    }
}
