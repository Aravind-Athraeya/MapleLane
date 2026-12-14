package ca.maplelane.app.presentation.profile

import ca.maplelane.app.AppDependencies
import ca.maplelane.data.remote.ApiClient
import ca.maplelane.data.stub.StubData
import ca.maplelane.data.stub.StubDriverRepository
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * What the Profile screen puts on the glass, and what it refuses to.
 *
 * The rule under test is the one the v0.3.0 migration exists to protect: this
 * layer never invents a score. When the service cannot be reached it shows the
 * last number the service gave, labelled as stale, or it shows nothing — never
 * a number computed here. Mirrors ProfileViewModelTests.swift.
 */
class ProfileStateTest {

    private fun state(
        driver: ca.maplelane.domain.entities.Driver? = StubData.driver,
        failure: ApiClient.Failure? = null
    ) = ProfileState(
        AppDependencies.stubbed(driverRepository = StubDriverRepository(driver, failure))
    )

    @Test
    fun `load fills the form from the saved profile`() = runTest {
        val state = state()

        state.load()

        assertEquals(4, state.yearsLicensed)
        assertEquals(LicenceClass.G2, state.licenceClass)
        assertEquals(0, state.atFaultCollisions)
        assertEquals(1, state.insuranceClaims)
        assertFalse(state.hasUnsavedChanges, "a freshly loaded form has no edits")
    }

    @Test
    fun `the displayed score is the live preview when there is one`() = runTest {
        val state = state()

        state.load()

        assertEquals(62, state.displayedScore?.value)
        assertFalse(state.isScoreStale)
        assertNull(state.staleReason)
        assertEquals(4, state.contributions.size)
    }

    @Test
    fun `offline the cached score is shown and labelled`() = runTest {
        val state = state(failure = ApiClient.Failure.Unreachable)

        state.load()

        assertEquals(
            62, state.displayedScore?.value,
            "the last number the service gave is better than a blank card"
        )
        assertTrue(state.isScoreStale)
        assertEquals("Offline. Showing your last saved score.", state.staleReason)
    }

    @Test
    fun `offline with unsaved edits the label says the number is for the saved answers`() =
        runTest {
            val state = state(failure = ApiClient.Failure.Unreachable)
            state.load()

            state.yearsLicensed = 9

            assertTrue(state.hasUnsavedChanges)
            assertEquals(
                "Offline. Showing your last saved score, not the answers above.",
                state.staleReason,
                "62 describes four years, and the form now says nine"
            )
        }

    @Test
    fun `with no profile and no connection there is no score at all`() = runTest {
        val state = state(driver = null, failure = ApiClient.Failure.Unreachable)

        state.load()

        assertNull(
            state.displayedScore,
            "never asked successfully means no number, not a guess"
        )
        assertFalse(state.isScoreStale, "nothing stale when there is nothing")
        assertNull(state.staleReason)
        assertTrue(state.contributions.isEmpty())
    }

    @Test
    fun `an impossible form produces no score`() = runTest {
        val state = state()
        state.load()

        // More at-fault collisions than a four-year licence could hold.
        state.atFaultCollisions = -1

        state.refreshScorePreview()

        assertFalse(state.isFormValid)
        assertNull(
            state.previewScore,
            "the service is not asked to score something it would reject"
        )
    }

    @Test
    fun `a valid form is reported as valid`() = runTest {
        val state = state()
        state.load()

        state.yearsLicensed = 12
        state.licenceClass = LicenceClass.G

        assertTrue(state.isFormValid)
    }

    @Test
    fun `a validation refusal is shown in the service's own words`() = runTest {
        val state = state(
            failure = ApiClient.Failure.Validation("Years licensed cannot exceed your age.")
        )

        state.save()

        assertEquals(
            "Years licensed cannot exceed your age.", state.errorMessage,
            "the service decides the wording; this layer only displays it"
        )
    }

    @Test
    fun `an unreachable service says so rather than blaming the answers`() = runTest {
        val state = state(failure = ApiClient.Failure.Unreachable)

        state.save()

        assertEquals("could not reach Maple Lane", state.errorMessage)
    }

    @Test
    fun `clearing resets the form and forgets the score`() = runTest {
        val state = state()
        state.load()
        assertNotNull(state.displayedScore)

        state.clear()

        assertEquals(0, state.yearsLicensed)
        assertEquals(LicenceClass.G2, state.licenceClass)
        assertEquals(0, state.atFaultCollisions)
        assertEquals(0, state.insuranceClaims)
        assertNull(state.displayedScore, "a cleared profile leaves no score behind")
        assertNull(state.errorMessage)
    }

    @Test
    fun `the band scale comes from the served model`() = runTest {
        val state = state()

        state.load()

        assertEquals(
            ExperienceBand.BUILDING, state.displayedScore?.band,
            "the band is the service's, not re-derived from the number here"
        )
        assertTrue(
            state.scoringModel.bands.isNotEmpty(),
            "the scale the card draws comes from the service"
        )
    }
}
