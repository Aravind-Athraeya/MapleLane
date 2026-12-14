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

    /**
     * The figure pinned identically in Go, Swift and Kotlin, so a drift
     * between a client and the service fails in whichever suite runs first.
     *
     * It moved in v0.4.1: the seeded junction coordinates were hand-estimated
     * and wrong by up to 973 m, and Upper James & Rymal W moved 940 m when
     * they were geocoded properly. The number changing is the point — it is
     * derived from the data, not chosen.
     */
    @Test
    fun `Mount Hope to Upper James and Rymal is 5696 metres`() {
        val mountHope = Coordinate(43.1566, -79.9242)
        val rymal = Coordinate(43.2026, -79.8933)

        assertEquals(5_696.0, mountHope.distanceTo(rymal), 5.0)
    }
}
