package ca.maplelane.domain

import ca.maplelane.domain.entities.LanePosition
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse

/**
 * Guards the one rule the whole product rests on: you never learn another
 * driver's exact score.
 *
 * NearbyDriver is designed so that number simply does not exist on this side of
 * the wire. These tests fail loudly if someone later adds it back, which is a
 * mistake that would otherwise slip through review because it would look like a
 * harmless convenience.
 */
class PrivacyModelTest {

    private val sample = NearbyDriver(
        band = ExperienceBand.BUILDING,
        licenceClass = LicenceClass.G2,
        coordinate = Coordinate.MOUNT_HOPE,
        lane = LanePosition.RIGHT,
        relativeDistanceMetres = 40.0
    )

    /**
     * Instance fields only. Kotlin puts companion objects and their constants
     * in `declaredFields` as statics, and those are not per-driver state.
     */
    private fun fieldNames(instance: Any): List<String> =
        instance::class.java.declaredFields
            .filterNot { java.lang.reflect.Modifier.isStatic(it.modifiers) }
            .map { it.name }

    @Test
    fun `nearby driver exposes no score`() {
        val fields = fieldNames(sample)
        assertFalse("score" in fields, "NearbyDriver must never carry another driver's score")
        assertFalse("history" in fields, "NearbyDriver must never carry another driver's answers")
    }

    @Test
    fun `nearby driver exposes no identifying detail`() {
        val fields = fieldNames(sample)
        listOf("name", "firstName", "lastName", "plate", "licenceNumber", "vehicle")
            .forEach { assertFalse(it in fields, "NearbyDriver must never carry $it") }
    }

    @Test
    fun `the only public signal is the band and licence class`() {
        assertEquals(ExperienceBand.BUILDING, sample.band)
        assertEquals(LicenceClass.G2, sample.licenceClass)
    }

    @Test
    fun `driving history collects nothing identifying`() {
        val history = DrivingHistory(4, LicenceClass.G2, 0, 1)
        assertEquals(
            listOf("atFaultCollisions", "insuranceClaims", "licenceClass", "yearsLicensed"),
            fieldNames(history).sorted(),
            "The app must never collect a field it does not need"
        )
    }
}
