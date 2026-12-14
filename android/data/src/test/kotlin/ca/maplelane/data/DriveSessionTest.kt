package ca.maplelane.data

import ca.maplelane.data.stub.StubDriveSessionRepository
import ca.maplelane.domain.usecases.BroadcastPositionUseCase
import ca.maplelane.domain.usecases.EndDriveUseCase
import ca.maplelane.domain.usecases.StartDriveUseCase
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.DrivePosition
import ca.maplelane.domain.valueobjects.DriveSession
import ca.maplelane.domain.valueobjects.Vehicle
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFails
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * The drive session: the pseudonym other drivers see, and the position
 * broadcast while moving. Mirrors DriveSessionTests.swift.
 */
class DriveSessionTest {

    @Test
    fun `starting a drive mints a handle and a description`() = runTest {
        val session = StartDriveUseCase(StubDriveSessionRepository())(
            Vehicle(Vehicle.Colour.SILVER, Vehicle.Body.SEDAN)
        )

        assertEquals("the silver sedan", session.describes)
        assertFalse(session.isExpired(System.currentTimeMillis() / 1000))
    }

    @Test
    fun `a driver who shares nothing still gets a session`() = runTest {
        val session = StartDriveUseCase(StubDriveSessionRepository())(null)

        assertTrue(session.id.isNotEmpty())
        assertEquals("a driver near you", session.describes)
    }

    @Test
    fun `ending a drive drops the handle`() = runTest {
        val repository = StubDriveSessionRepository()
        StartDriveUseCase(repository)()
        assertNotNull(repository.current())

        EndDriveUseCase(repository)()

        assertNull(repository.current(), "the pseudonym must not outlive the drive")
    }

    @Test
    fun `broadcasting without a drive is refused`() = runTest {
        val repository = StubDriveSessionRepository()
        assertFails {
            BroadcastPositionUseCase(repository)(DrivePosition(Coordinate.MOUNT_HOPE))
        }
    }

    @Test
    fun `positions are sent as given`() = runTest {
        val repository = StubDriveSessionRepository()
        StartDriveUseCase(repository)()

        val somewhere = Coordinate(43.2086, -79.8850)
        BroadcastPositionUseCase(repository)(DrivePosition(somewhere))

        assertEquals(1, repository.broadcasts.size)
        assertEquals(
            somewhere, repository.broadcasts.first().coordinate,
            "the app must send the real fix, not a constant"
        )
    }

    @Test
    fun `broadcast interval stays inside the server's TTL`() {
        val session = DriveSession(
            id = "s", startedAtEpochSeconds = 0, expiresAtEpochSeconds = 3600,
            describes = "the silver sedan", positionTtlSeconds = 120
        )

        assertTrue(
            session.broadcastIntervalSeconds < session.positionTtlSeconds,
            "broadcasting slower than the TTL drops you off the map"
        )
        assertTrue(
            session.broadcastIntervalSeconds >= 5,
            "broadcasting faster than this is battery for nothing"
        )
    }

    @Test
    fun `an expired session knows it is expired`() {
        val session = DriveSession(
            id = "s", startedAtEpochSeconds = 0, expiresAtEpochSeconds = 100,
            describes = "x", positionTtlSeconds = 120
        )
        assertTrue(session.isExpired(200))
        assertFalse(session.isExpired(50))
    }

    @Test
    fun `the descriptor is colour and body only`() {
        val fields = Vehicle(Vehicle.Colour.SILVER, Vehicle.Body.SEDAN)::class.java
            .declaredFields
            .filterNot { java.lang.reflect.Modifier.isStatic(it.modifiers) }
            .map { it.name }
            .sorted()

        assertEquals(
            listOf("body", "colour"), fields,
            "a make would be distinctive enough to identify an unusual car"
        )
    }

    @Test
    fun `SUV is capitalised and the rest are not`() {
        assertEquals("the white SUV", Vehicle(Vehicle.Colour.WHITE, Vehicle.Body.SUV).describes)
        assertEquals("the blue pickup", Vehicle(Vehicle.Colour.BLUE, Vehicle.Body.PICKUP).describes)
    }
}
