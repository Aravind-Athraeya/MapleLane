package ca.maplelane.domain

import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.entities.LanePosition
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import ca.maplelane.domain.valueobjects.RoadScore
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/**
 * Guards the one rule the whole product rests on: you never learn another
 * driver's exact score.
 *
 * As of v0.3.0 this is guarded in two places. The type still cannot carry a
 * score — that is the reflection below. But the *wire format* cannot carry one
 * either, which is the stronger guarantee: a type-system rule only binds this
 * build of this app, whereas a field the server never sends cannot be rendered
 * by any client at all. The service-side half lives in
 * `backend/pkg/nearby/privacy_test.go`, and the DTO half in `ApiContractTest`.
 */
class PrivacyModelTest {

    private val sample = NearbyDriver(
        id = "sample",
        band = ExperienceBand.BUILDING,
        bandGuidance = "Confident in routine driving, less so in heavy merges.",
        licenceClass = LicenceClass.G2,
        coordinate = Coordinate.MOUNT_HOPE,
        lane = LanePosition.RIGHT,
        relativeDistanceMetres = 40.0,
        isImmediate = true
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
    fun `the whole public surface of another driver is pinned`() {
        // Adding to this list is a product decision and should be argued for,
        // not slipped in.
        assertEquals(
            listOf(
                "band", "bandGuidance", "coordinate", "id", "isImmediate",
                "lane", "licenceClass", "relativeDistanceMetres"
            ),
            fieldNames(sample).sorted(),
            "NearbyDriver gained or lost a field. Re-review the privacy model."
        )
    }

    @Test
    fun `the only public signal is the band and licence class`() {
        assertEquals(ExperienceBand.BUILDING, sample.band)
        assertEquals(LicenceClass.G2, sample.licenceClass)
    }

    @Test
    fun `two drivers in the same band are indistinguishable`() {
        val a = sample.copy(id = "a")
        val b = sample.copy(id = "b")

        assertEquals(a.band, b.band)
        assertEquals(a.licenceClass, b.licenceClass)
        assertEquals(a.copy(id = ""), b.copy(id = ""))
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

    /**
     * The app no longer owns a scoring model, so it cannot reconstruct a number
     * from a band even if it wanted to.
     */
    @Test
    fun `the app has no scoring model of its own`() {
        val score = RoadScore(
            value = 62,
            band = ExperienceBand.BUILDING,
            bandDisplayName = "Building",
            bandGuidance = "",
            contributions = emptyList()
        )

        assertEquals(
            listOf("band", "bandDisplayName", "bandGuidance", "contributions", "value"),
            fieldNames(score).sorted(),
            "RoadScore is a carrier for the service's answer. If it gains the " +
                "inputs to a calculation, local scoring has come back."
        )
    }

    /**
     * The one supported way to describe yourself still keeps the score, and
     * the one way to describe anybody else still cannot.
     */
    @Test
    fun `your own profile keeps its score and nobody else's does`() {
        val you = Driver(
            id = "you",
            history = DrivingHistory(4, LicenceClass.G2, 0, 1),
            score = RoadScore(62, ExperienceBand.BUILDING, "Building", "", emptyList()),
            joinedAtEpochSeconds = 0
        )

        assertTrue("score" in fieldNames(you), "You can always see your own number")
        assertFalse("score" in fieldNames(sample), "Nobody else can")
    }
}
