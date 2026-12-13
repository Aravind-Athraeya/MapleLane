package ca.maplelane.data

import ca.maplelane.data.seed.SampleCollisionData
import ca.maplelane.domain.valueobjects.Coordinate
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class SeedDataTest {

    @Test
    fun `hotspot totals match their hourly buckets`() {
        SampleCollisionData.hotspots().forEach { spot ->
            assertEquals(24, spot.collisionsByHour.size, "${spot.name} needs 24 buckets")
            assertEquals(
                spot.collisionsByHour.sum(), spot.totalCollisions,
                "${spot.name} total disagrees with its hourly data"
            )
        }
    }

    @Test
    fun `every seeded hotspot is actually in greater Hamilton`() {
        SampleCollisionData.hotspots().forEach { spot ->
            val km = Coordinate.MOUNT_HOPE.distanceTo(spot.coordinate) / 1_000
            assertTrue(km < 25, "${spot.name} is ${km.toInt()} km from Mount Hope")
        }
    }

    @Test
    fun `seeded drivers are spread out rather than stacked on one pin`() {
        val drivers = SampleCollisionData.nearbyDrivers()
        drivers.forEachIndexed { index, driver ->
            drivers.drop(index + 1).forEach { other ->
                val metres = driver.coordinate.distanceTo(other.coordinate)
                assertTrue(metres > 50, "Two seeded drivers are only ${metres.toInt()} m apart")
            }
        }
    }
}
