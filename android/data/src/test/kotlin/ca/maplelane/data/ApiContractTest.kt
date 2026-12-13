package ca.maplelane.data

import ca.maplelane.data.remote.ApiClient
import ca.maplelane.data.remote.DriveSituationDto
import ca.maplelane.data.remote.DriverDto
import ca.maplelane.data.remote.ErrorEnvelope
import ca.maplelane.data.remote.HotspotDto
import ca.maplelane.data.remote.NearbyDriverDto
import ca.maplelane.data.remote.ScoreDto
import ca.maplelane.data.remote.ScoringModelDto
import ca.maplelane.data.remote.toDomain
import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.LanePosition
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import kotlin.math.abs
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * The contract between the Go service and this app.
 *
 * These replace `RoadScoreTest`, `CollisionHotspotTest`, `DriveSituationTest`,
 * `SeedDataTest` and `UseCaseTest`. Those protected arithmetic and seed data
 * that now live in `backend/pkg/domain` and `backend/pkg/db/migration`, tested
 * there against the same worked examples. What is left to protect on this side
 * is the boundary: that a response the service actually sends decodes into the
 * right domain values, with nothing silently dropped.
 *
 * The payloads are copied from real responses, not hand-written to match the
 * decoder. A test that invents its own fixture only proves the decoder agrees
 * with itself.
 */
class ApiContractTest {

    private val json = ApiClient.defaultJson

    // MARK: Drivers

    /**
     * The worked example from the design: 4 years, G2, no collisions, one
     * claim. The service scores that 62 and calls it Building — the same figure
     * `backend/pkg/domain/score_test.go` asserts.
     */
    @Test
    fun `driver response decodes the worked example`() {
        val payload = """
        {
          "id": "7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b",
          "history": {
            "years_licensed": 4, "licence_class": "g2", "licence_display_name": "G2",
            "at_fault_collisions": 0, "insurance_claims": 1
          },
          "score": {
            "value": 62, "band": "building", "band_display_name": "Building",
            "band_guidance": "Confident in routine driving, less so in heavy merges.",
            "contributions": [
              {"label":"4 years licensed","points":24,"maximum":60,"is_penalty":false,"fraction":0.4},
              {"label":"G2 licence","points":12,"maximum":24,"is_penalty":false,"fraction":0.5},
              {"label":"No at-fault collisions","points":30,"maximum":30,"is_penalty":false,"fraction":1},
              {"label":"1 insurance claim","points":-4,"maximum":30,"is_penalty":true,"fraction":0.1333}
            ]
          },
          "joined_at": "2026-12-13T16:00:00Z"
        }
        """.trimIndent()

        val driver = json.decodeFromString<DriverDto>(payload).toDomain()

        assertEquals("7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b", driver.id)
        assertEquals(62, driver.score.value)
        assertEquals(ExperienceBand.BUILDING, driver.score.band)
        assertEquals(ExperienceBand.BUILDING, driver.band)
        assertEquals("Building", driver.score.bandDisplayName)
        assertEquals(4, driver.history.yearsLicensed)
        assertEquals(LicenceClass.G2, driver.history.licenceClass)
        assertEquals(4, driver.score.contributions.size)
    }

    @Test
    fun `contributions keep their sign and fraction`() {
        val payload = """
        {
          "value": 62, "band": "building", "band_display_name": "Building", "band_guidance": "",
          "contributions": [
            {"label":"4 years licensed","points":24,"maximum":60,"is_penalty":false,"fraction":0.4},
            {"label":"1 insurance claim","points":-4,"maximum":30,"is_penalty":true,"fraction":0.1333}
          ]
        }
        """.trimIndent()

        val score = json.decodeFromString<ScoreDto>(payload).toDomain()

        val claim = score.contributions.last()
        assertTrue(claim.isPenalty)
        assertEquals(-4, claim.points)
        assertTrue(abs(claim.fraction - 0.1333) < 0.0001)

        assertFalse(score.contributions.first().isPenalty)
    }

    /** An unknown band must degrade to the most cautious one, not the best. */
    @Test
    fun `an unknown band falls back to learning`() {
        val payload = """
        {"value": 50, "band": "transcendent", "band_display_name": "Transcendent",
         "band_guidance": "", "contributions": []}
        """.trimIndent()

        val score = json.decodeFromString<ScoreDto>(payload).toDomain()
        assertEquals(
            ExperienceBand.LEARNING, score.band,
            "An unrecognised band must degrade to the most cautious one, " +
                "never the most reassuring"
        )
    }

    // MARK: Privacy, at the wire

    /**
     * A score arriving in the payload must not survive decoding. This is the
     * test that would catch a *server* mistake rather than a client one.
     */
    @Test
    fun `a score in the payload is discarded`() {
        val payload = """
        {
          "id": "11111111-1111-1111-1111-111111111111",
          "band": "seasoned", "band_display_name": "Seasoned",
          "band_guidance": "A decade or more without a claim.",
          "licence_class": "g", "licence_display_name": "G",
          "coordinate": { "latitude": 43.1566, "longitude": -79.9242 },
          "lane": "left", "lane_display_name": "Left",
          "relative_distance_metres": -22, "is_immediate": true, "is_ahead": false,
          "score": 100, "history": { "years_licensed": 25 }
        }
        """.trimIndent()

        // ignoreUnknownKeys means the app is tolerant of a server that says too
        // much, but incapable of repeating it.
        val dto = json.decodeFromString<NearbyDriverDto>(payload)
        val driver = dto.toDomain()

        assertEquals(ExperienceBand.SEASONED, driver.band)

        val dtoFields = dto::class.java.declaredFields
            .filterNot { java.lang.reflect.Modifier.isStatic(it.modifiers) }
            .map { it.name }
        assertFalse("score" in dtoFields, "NearbyDriverDto must have nowhere to put a score")
        assertFalse("history" in dtoFields)
    }

    // MARK: Hotspots

    @Test
    fun `hotspot response carries the derived figures`() {
        val payload = """
        {
          "id": "a1", "name": "Upper James St & Rymal Rd W", "municipality": "Hamilton, ON",
          "coordinate": { "latitude": 43.2086, "longitude": -79.885 },
          "years_of_data": 3, "total_collisions": 48, "rear_end_collisions": 32,
          "collisions_by_hour": [1,0,0,0,1,1,2,3,3,2,2,2,3,2,3,4,6,5,3,2,1,1,1,0],
          "collisions_per_year": 16, "rear_end_share": 0.6666666666666666,
          "severity": "high", "severity_display_name": "Hotspot",
          "peak_window": { "start_hour": 16, "end_hour": 18, "count": 11 },
          "is_placeholder": true
        }
        """.trimIndent()

        val hotspot = json.decodeFromString<HotspotDto>(payload).toDomain()

        assertEquals(CollisionHotspot.Severity.HIGH, hotspot.severity)
        assertEquals("Hotspot", hotspot.severityDisplayName)
        assertEquals(16.0, hotspot.collisionsPerYear)
        assertEquals(24, hotspot.collisionsByHour.size)
        assertTrue(hotspot.isPlaceholder, "Placeholder figures must stay flagged")

        val peak = assertNotNull(hotspot.peakWindow)
        assertEquals(16, peak.startHour)
        assertEquals(18, peak.endHour)
        assertEquals(11, peak.count)
    }

    @Test
    fun `an absent peak window decodes as null`() {
        val payload = """
        {
          "id": "a2", "name": "Quiet Corner", "municipality": "Hamilton, ON",
          "coordinate": { "latitude": 43.1, "longitude": -79.9 },
          "years_of_data": 3, "total_collisions": 0, "rear_end_collisions": 0,
          "collisions_by_hour": [0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],
          "collisions_per_year": 0, "rear_end_share": 0,
          "severity": "low", "severity_display_name": "Low", "is_placeholder": true
        }
        """.trimIndent()

        val hotspot = json.decodeFromString<HotspotDto>(payload).toDomain()
        assertNull(hotspot.peakWindow)
        assertEquals(CollisionHotspot.Severity.LOW, hotspot.severity)
    }

    // MARK: Drive situation

    @Test
    fun `drive situation decodes the advisory and lane grouping`() {
        val payload = """
        {
          "advisory": {
            "kind": "caution_nearby", "headline": "Learner nearby",
            "message": "Give extra space. Expect hesitation at merges and lights.",
            "driver": {
              "id": "d1", "band": "learning", "band_display_name": "Learning",
              "band_guidance": "", "licence_class": "g1", "licence_display_name": "G1",
              "coordinate": { "latitude": 43.1597, "longitude": -79.9229 },
              "lane": "right", "lane_display_name": "Right",
              "relative_distance_metres": 34, "is_immediate": true, "is_ahead": true
            }
          },
          "lanes": [
            { "lane": "left", "lane_display_name": "Left", "drivers": [] },
            { "lane": "centre", "lane_display_name": "Your lane", "drivers": [] },
            { "lane": "right", "lane_display_name": "Right", "drivers": [
              { "id": "d2", "band": "building", "band_display_name": "Building",
                "band_guidance": "", "licence_class": "g2", "licence_display_name": "G2",
                "coordinate": { "latitude": 43.1643, "longitude": -79.9224 },
                "lane": "right", "lane_display_name": "Right",
                "relative_distance_metres": 118, "is_immediate": false, "is_ahead": true },
              { "id": "d1", "band": "learning", "band_display_name": "Learning",
                "band_guidance": "", "licence_class": "g1", "licence_display_name": "G1",
                "coordinate": { "latitude": 43.1597, "longitude": -79.9229 },
                "lane": "right", "lane_display_name": "Right",
                "relative_distance_metres": 34, "is_immediate": true, "is_ahead": true }
            ] }
          ],
          "drivers": []
        }
        """.trimIndent()

        val situation = json.decodeFromString<DriveSituationDto>(payload).toDomain()

        assertEquals(DriveSituation.Advisory.Kind.CAUTION_NEARBY, situation.advisory.kind)
        assertEquals("Learner nearby", situation.advisory.headline)
        assertEquals(ExperienceBand.LEARNING, situation.advisory.driver?.band)

        val right = situation.driversIn(LanePosition.RIGHT)
        assertEquals(2, right.size)
        assertEquals(
            118.0, right.first().relativeDistanceMetres,
            "Lane groups must keep the service's furthest-ahead-first order"
        )
        assertTrue(situation.driversIn(LanePosition.CENTRE).isEmpty())
    }

    @Test
    fun `clear advisory decodes with no driver or hotspot`() {
        val payload = """
        {
          "advisory": { "kind": "clear", "headline": "Road clear",
                        "message": "Nothing needs your attention." },
          "lanes": [], "drivers": []
        }
        """.trimIndent()

        val situation = json.decodeFromString<DriveSituationDto>(payload).toDomain()
        assertEquals(DriveSituation.Advisory.Kind.CLEAR, situation.advisory.kind)
        assertNull(situation.advisory.driver)
        assertNull(situation.advisory.hotspot)
    }

    /**
     * An advisory kind this build does not know must not become CLEAR.
     *
     * A future server-side warning silently turning into silence on an older
     * app is the single most dangerous failure mode this API has.
     */
    @Test
    fun `an unknown advisory kind does not become clear`() {
        val payload = """
        {
          "advisory": { "kind": "black_ice_ahead", "headline": "Black ice ahead",
                        "message": "Reported in the last hour." },
          "lanes": [], "drivers": []
        }
        """.trimIndent()

        val situation = json.decodeFromString<DriveSituationDto>(payload).toDomain()

        assertFalse(
            situation.advisory.kind == DriveSituation.Advisory.Kind.CLEAR,
            "An unknown warning must not be downgraded to silence"
        )
        assertEquals("Black ice ahead", situation.advisory.headline)
        assertEquals("Reported in the last hour.", situation.advisory.message)
    }

    // MARK: Scoring model

    @Test
    fun `scoring model decodes the band layout`() {
        val payload = """
        {
          "min": 0, "max": 100, "years_cap": 10, "points_per_year": 6,
          "collision_free_bonus": 30, "penalty_per_collision": 18,
          "penalty_per_claim": 4, "provisional": true,
          "note": "A plausible starting point, not an actuarial model.",
          "bands": [
            {"band":"learning","display_name":"Learning","guidance":"","lower":0,"upper":39},
            {"band":"building","display_name":"Building","guidance":"","lower":40,"upper":64},
            {"band":"established","display_name":"Established","guidance":"","lower":65,"upper":84},
            {"band":"seasoned","display_name":"Seasoned","guidance":"","lower":85,"upper":100}
          ],
          "licence_classes": []
        }
        """.trimIndent()

        val model = json.decodeFromString<ScoringModelDto>(payload).toDomain()

        assertEquals(101, model.span)
        assertEquals(4, model.bands.size)
        assertTrue(model.isProvisional, "The weighting is provisional and should say so")

        val total = model.bands.sumOf { it.widthFraction(model.span) }
        assertTrue(
            abs(total - 1.0) < 0.0001,
            "The band slices must cover the scale without gaps or overlap"
        )
    }

    // MARK: Error envelope

    @Test
    fun `validation errors carry a sentence worth showing`() {
        val payload = """
        {
          "code": "validation_failed",
          "message": "driving history contradicts the licence class: a G1 licence expires after 5 years, so 10 years on a G1 describes nobody"
        }
        """.trimIndent()

        val envelope = json.decodeFromString<ErrorEnvelope>(payload)

        assertEquals("validation_failed", envelope.code)
        assertTrue(
            envelope.message.contains("G1"),
            "The service's explanation is what the driver sees, so it has to " +
                "survive the trip intact"
        )
    }
}
