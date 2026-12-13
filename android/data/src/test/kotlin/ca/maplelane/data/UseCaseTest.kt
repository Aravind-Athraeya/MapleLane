package ca.maplelane.data

import ca.maplelane.data.inmemory.InMemoryCollisionDataRepository
import ca.maplelane.data.seed.SampleCollisionData
import ca.maplelane.data.inmemory.InMemoryDriverRepository
import ca.maplelane.data.inmemory.InMemoryNearbyDriverRepository
import ca.maplelane.domain.ValidationError
import ca.maplelane.domain.usecases.ClearDriverProfileUseCase
import ca.maplelane.domain.usecases.FetchCollisionHotspotsUseCase
import ca.maplelane.domain.usecases.FetchNearbyDriversUseCase
import ca.maplelane.domain.usecases.LoadDriveSituationUseCase
import ca.maplelane.domain.usecases.LoadDriverUseCase
import ca.maplelane.domain.usecases.SaveDrivingHistoryUseCase
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.LicenceClass
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * Use cases exercised against the real in-memory implementations, which is
 * the cheapest honest test: no mocks to drift out of step with the interface.
 */
class UseCaseTest {

    @Test
    fun `saves a valid profile`(): Unit = runBlocking {
        val repository = InMemoryDriverRepository()
        val save = SaveDrivingHistoryUseCase(repository)

        val driver = save(4, LicenceClass.G2, 0, 1)

        assertEquals(62, driver.score.value)
        assertEquals(driver.id, repository.currentDriver()?.id)
    }

    @Test
    fun `updating keeps the same identity`(): Unit = runBlocking {
        val repository = InMemoryDriverRepository()
        val save = SaveDrivingHistoryUseCase(repository)

        val first = save(4, LicenceClass.G2, 0, 0)
        val second = save(5, LicenceClass.G, 0, 0)

        assertEquals(first.id, second.id, "A birthday does not make you a different driver")
        assertEquals(first.joinedAtEpochMillis, second.joinedAtEpochMillis)
    }

    @Test
    fun `an invalid profile is not stored`(): Unit = runBlocking {
        val repository = InMemoryDriverRepository()
        val save = SaveDrivingHistoryUseCase(repository)

        assertFailsWith<ValidationError.HistoryContradictsLicenceClass> {
            save(10, LicenceClass.G1, 0, 0)
        }
        assertNull(repository.currentDriver())
    }

    @Test
    fun `clearing removes the profile`(): Unit = runBlocking {
        val repository = InMemoryDriverRepository()
        SaveDrivingHistoryUseCase(repository)(3, LicenceClass.G2, 0, 0)
        assertNotNull(LoadDriverUseCase(repository)())

        ClearDriverProfileUseCase(repository)()
        assertNull(LoadDriverUseCase(repository)())
    }

    @Test
    fun `hotspots come back most dangerous first`(): Unit = runBlocking {
        val hotspots = FetchCollisionHotspotsUseCase(InMemoryCollisionDataRepository())()
        val severities = hotspots.map { it.severity.ordinal }
        assertEquals(severities.sortedDescending(), severities)
    }

    @Test
    fun `nearby drivers come back closest first`(): Unit = runBlocking {
        val drivers = FetchNearbyDriversUseCase(InMemoryNearbyDriverRepository())(
            near = Coordinate.MOUNT_HOPE
        )
        val distances = drivers.map { kotlin.math.abs(it.relativeDistanceMetres) }
        assertEquals(distances.sorted(), distances)
    }

    @Test
    fun `drive situation assembles drivers and the nearest hotspot`(): Unit = runBlocking {
        val useCase = LoadDriveSituationUseCase(
            fetchNearbyDrivers = FetchNearbyDriversUseCase(InMemoryNearbyDriverRepository()),
            collisionRepository = InMemoryCollisionDataRepository()
        )

        val situation = useCase(Coordinate.MOUNT_HOPE)

        assertNotNull(situation.approachingHotspot)
        assertNotNull(situation.distanceToHotspotMetres)

        // Regression: the drive radius was once 400 m, which quietly dropped
        // four of the five seeded drivers off the lane view. Drive mode must
        // see everyone on the road; isImmediate() decides who matters.
        assertEquals(
            SampleCollisionData.nearbyDrivers().size,
            situation.nearbyDrivers.size,
            "Drive mode is hiding drivers that are on the same road"
        )
    }

    @Test
    fun `the nearby repository cannot return a full driver`(): Unit = runBlocking {
        // Compile-time guarantee, asserted here so the intent is recorded: the
        // port's return type carries a band, never a score.
        val drivers = InMemoryNearbyDriverRepository().driversNear(Coordinate.MOUNT_HOPE, 5_000.0)
        drivers.forEach { driver ->
            val fields = driver::class.java.declaredFields.map { it.name }
            assertTrue("score" !in fields)
        }
    }
}
