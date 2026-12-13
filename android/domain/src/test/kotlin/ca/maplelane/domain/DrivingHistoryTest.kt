package ca.maplelane.domain

import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.LicenceClass
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class DrivingHistoryTest {

    @Test
    fun `accepts a plausible profile`() {
        val history = DrivingHistory(4, LicenceClass.G2, 0, 1)
        assertEquals(4, history.yearsLicensed)
        assertEquals(LicenceClass.G2, history.licenceClass)
    }

    @Test
    fun `rejects negative counts`() {
        assertFailsWith<ValidationError.NegativeCount> {
            DrivingHistory(2, LicenceClass.G2, -1, 0)
        }
    }

    @Test
    fun `rejects impossible years`() {
        val error = assertFailsWith<ValidationError.YearsOutOfRange> {
            DrivingHistory(99, LicenceClass.G, 0, 0)
        }
        assertEquals(DrivingHistory.MAX_YEARS, error.max)
    }

    @Test
    fun `rejects a learner licensed for a decade`() {
        // A G1 expires after five years, so this combination cannot be real.
        assertFailsWith<ValidationError.HistoryContradictsLicenceClass> {
            DrivingHistory(10, LicenceClass.G1, 0, 0)
        }
    }

    @Test
    fun `allows a G1 within the five year window`() {
        assertEquals(LicenceClass.G1, DrivingHistory(2, LicenceClass.G1, 0, 0).licenceClass)
    }

    @Test
    fun `licence classes are ordered`() {
        assertTrue(LicenceClass.G1.ordinal < LicenceClass.G2.ordinal)
        assertTrue(LicenceClass.G2.ordinal < LicenceClass.G.ordinal)
    }
}
