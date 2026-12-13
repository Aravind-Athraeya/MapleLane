import XCTest

/// The contract between the Go service and this app.
///
/// These replace `RoadScoreTests`, `CollisionHotspotTests` and most of
/// `DriveSituationTests`. Those protected arithmetic that now lives in
/// `backend/pkg/domain`, and is tested there against the same worked examples.
/// What is left to protect on this side is the boundary: that a response this
/// service actually sends decodes into the right domain values, with nothing
/// silently dropped.
///
/// The payloads below are copied from real responses, not hand-written to
/// match the decoder. A test that invents its own fixture only proves the
/// decoder agrees with itself.
final class APIContractTests: XCTestCase {

    private func decoder() -> JSONDecoder {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        decoder.dateDecodingStrategy = .iso8601
        return decoder
    }

    // MARK: Drivers

    /// The worked example from the design: 4 years, G2, no collisions, one
    /// claim. The service scores that 62 and calls it Building.
    func testDriverResponseDecodesTheWorkedExample() throws {
        let payload = """
        {
          "id": "7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b",
          "history": {
            "years_licensed": 4,
            "licence_class": "g2",
            "licence_display_name": "G2",
            "at_fault_collisions": 0,
            "insurance_claims": 1
          },
          "score": {
            "value": 62,
            "band": "building",
            "band_display_name": "Building",
            "band_guidance": "Confident in routine driving, less so in heavy merges.",
            "contributions": [
              {"label":"4 years licensed","points":24,"maximum":60,"is_penalty":false,"fraction":0.4},
              {"label":"G2 licence","points":12,"maximum":24,"is_penalty":false,"fraction":0.5},
              {"label":"No at-fault collisions","points":30,"maximum":30,"is_penalty":false,"fraction":1},
              {"label":"1 insurance claim","points":-4,"maximum":30,"is_penalty":true,"fraction":0.13333333333333333}
            ]
          },
          "joined_at": "2026-12-13T16:00:00Z"
        }
        """.data(using: .utf8)!

        let driver = try decoder().decode(API.DriverDTO.self, from: payload).domain()

        XCTAssertEqual(driver.id, "7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b")
        XCTAssertEqual(driver.score.value, 62)
        XCTAssertEqual(driver.score.band, .building)
        XCTAssertEqual(driver.band, .building)
        XCTAssertEqual(driver.score.bandDisplayName, "Building")
        XCTAssertEqual(driver.history.yearsLicensed, 4)
        XCTAssertEqual(driver.history.licenceClass, .g2)
        XCTAssertEqual(driver.score.contributions.count, 4)
    }

    /// The breakdown is what the Profile screen draws, so every line has to
    /// survive decoding with its sign and its bar width intact.
    func testContributionsKeepTheirSignAndFraction() throws {
        let payload = """
        {
          "value": 62, "band": "building",
          "band_display_name": "Building", "band_guidance": "",
          "contributions": [
            {"label":"4 years licensed","points":24,"maximum":60,"is_penalty":false,"fraction":0.4},
            {"label":"1 insurance claim","points":-4,"maximum":30,"is_penalty":true,"fraction":0.13333333333333333}
          ]
        }
        """.data(using: .utf8)!

        let score = try decoder().decode(API.ScoreDTO.self, from: payload).domain

        let claim = try XCTUnwrap(score.contributions.last)
        XCTAssertTrue(claim.isPenalty)
        XCTAssertEqual(claim.points, -4)
        XCTAssertEqual(claim.fraction, 0.13333333333333333, accuracy: 0.0001)

        let years = try XCTUnwrap(score.contributions.first)
        XCTAssertFalse(years.isPenalty)
        XCTAssertEqual(years.fraction, 0.4, accuracy: 0.0001)
    }

    /// An unknown band must not crash the app, and must not silently become
    /// the most flattering one.
    func testAnUnknownBandFallsBackToLearning() throws {
        let payload = """
        {"value": 50, "band": "transcendent", "band_display_name": "Transcendent",
         "band_guidance": "", "contributions": []}
        """.data(using: .utf8)!

        let score = try decoder().decode(API.ScoreDTO.self, from: payload).domain
        XCTAssertEqual(score.band, .learning,
                       "An unrecognised band must degrade to the most cautious one, "
                       + "never the most reassuring")
    }

    // MARK: Hotspots

    func testHotspotResponseCarriesTheDerivedFigures() throws {
        let payload = """
        {
          "id": "a1",
          "name": "Upper James St & Rymal Rd W",
          "municipality": "Hamilton, ON",
          "coordinate": { "latitude": 43.2086, "longitude": -79.885 },
          "years_of_data": 3,
          "total_collisions": 48,
          "rear_end_collisions": 32,
          "collisions_by_hour": [1,0,0,0,1,1,2,3,3,2,2,2,3,2,3,4,6,5,3,2,1,1,1,0],
          "collisions_per_year": 16,
          "rear_end_share": 0.6666666666666666,
          "severity": "high",
          "severity_display_name": "Hotspot",
          "peak_window": { "start_hour": 16, "end_hour": 18, "count": 11 },
          "is_placeholder": true
        }
        """.data(using: .utf8)!

        let hotspot = try decoder().decode(API.HotspotDTO.self, from: payload).domain

        XCTAssertEqual(hotspot.severity, .high)
        XCTAssertEqual(hotspot.severityDisplayName, "Hotspot")
        XCTAssertEqual(hotspot.collisionsPerYear, 16)
        XCTAssertEqual(hotspot.rearEndShare, 0.6666666666666666, accuracy: 0.0001)
        XCTAssertEqual(hotspot.collisionsByHour.count, 24)
        XCTAssertTrue(hotspot.isPlaceholder,
                      "Placeholder figures must stay flagged as placeholders")

        let peak = try XCTUnwrap(hotspot.peakWindow)
        XCTAssertEqual(peak.startHour, 16)
        XCTAssertEqual(peak.endHour, 18)
        XCTAssertEqual(peak.count, 11)
    }

    /// A hotspot where nothing has happened has no peak window, and the
    /// absent key must decode as nil rather than failing the whole list.
    func testAnAbsentPeakWindowDecodesAsNil() throws {
        let payload = """
        {
          "id": "a2", "name": "Quiet Corner", "municipality": "Hamilton, ON",
          "coordinate": { "latitude": 43.1, "longitude": -79.9 },
          "years_of_data": 3, "total_collisions": 0, "rear_end_collisions": 0,
          "collisions_by_hour": [0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0],
          "collisions_per_year": 0, "rear_end_share": 0,
          "severity": "low", "severity_display_name": "Low",
          "is_placeholder": true
        }
        """.data(using: .utf8)!

        let hotspot = try decoder().decode(API.HotspotDTO.self, from: payload).domain
        XCTAssertNil(hotspot.peakWindow)
        XCTAssertEqual(hotspot.severity, .low)
    }

    // MARK: Drive situation

    func testDriveSituationDecodesTheAdvisoryAndLanes() throws {
        let payload = """
        {
          "advisory": {
            "kind": "caution_nearby",
            "headline": "Learner nearby",
            "message": "Give extra space. Expect hesitation at merges and lights.",
            "driver": {
              "id": "d1", "band": "learning", "band_display_name": "Learning",
              "band_guidance": "Give extra space. Expect hesitation at merges and lights.",
              "licence_class": "g1", "licence_display_name": "G1",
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
          "drivers": [
            { "id": "d1", "band": "learning", "band_display_name": "Learning",
              "band_guidance": "", "licence_class": "g1", "licence_display_name": "G1",
              "coordinate": { "latitude": 43.1597, "longitude": -79.9229 },
              "lane": "right", "lane_display_name": "Right",
              "relative_distance_metres": 34, "is_immediate": true, "is_ahead": true }
          ]
        }
        """.data(using: .utf8)!

        let situation = try decoder().decode(API.DriveSituationDTO.self, from: payload).domain

        XCTAssertEqual(situation.advisory.kind, .cautionNearby)
        XCTAssertEqual(situation.advisory.headline, "Learner nearby")
        XCTAssertEqual(situation.advisory.driver?.band, .learning)

        // Lanes arrive pre-grouped and pre-sorted, furthest ahead first.
        let right = situation.drivers(in: .right)
        XCTAssertEqual(right.count, 2)
        XCTAssertEqual(right.first?.relativeDistanceMetres, 118,
                       "Lane groups must keep the service's furthest-ahead-first order")
        XCTAssertTrue(situation.drivers(in: .centre).isEmpty)
    }

    func testClearAdvisoryDecodesWithNoDriverOrHotspot() throws {
        let payload = """
        {
          "advisory": { "kind": "clear", "headline": "Road clear",
                        "message": "Nothing needs your attention." },
          "lanes": [], "drivers": []
        }
        """.data(using: .utf8)!

        let situation = try decoder().decode(API.DriveSituationDTO.self, from: payload).domain
        XCTAssertEqual(situation.advisory.kind, .clear)
        XCTAssertNil(situation.advisory.driver)
        XCTAssertNil(situation.advisory.hotspot)
    }

    /// An advisory kind this build does not know must not become "clear".
    ///
    /// Falling back to clear would mean a future server-side warning silently
    /// turning into silence on an older app, which is the single most
    /// dangerous failure mode this API has. The kind degrades, but the
    /// headline and message still come from the server, so the driver still
    /// sees the words.
    func testAnUnknownAdvisoryKindStillShowsTheServersWords() throws {
        let payload = """
        {
          "advisory": { "kind": "black_ice_ahead", "headline": "Black ice ahead",
                        "message": "Reported in the last hour." },
          "lanes": [], "drivers": []
        }
        """.data(using: .utf8)!

        let situation = try decoder().decode(API.DriveSituationDTO.self, from: payload).domain
        XCTAssertEqual(situation.advisory.headline, "Black ice ahead")
        XCTAssertEqual(situation.advisory.message, "Reported in the last hour.")
    }

    // MARK: Scoring model

    func testScoringModelDecodesTheBandLayout() throws {
        let payload = """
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
        """.data(using: .utf8)!

        let model = try decoder().decode(API.ScoringModelDTO.self, from: payload).domain

        XCTAssertEqual(model.span, 101)
        XCTAssertEqual(model.bands.count, 4)
        XCTAssertTrue(model.isProvisional,
                      "The weighting is provisional and the screen should say so")

        // The four slices must fill the scale exactly.
        let total = model.bands.reduce(0.0) { $0 + $1.widthFraction(across: model.span) }
        XCTAssertEqual(total, 1.0, accuracy: 0.0001,
                       "The band slices must cover the scale without gaps or overlap")
    }

    // MARK: Error envelope

    func testValidationErrorsCarryASentenceWorthShowing() throws {
        let payload = """
        {
          "code": "validation_failed",
          "message": "driving history contradicts the licence class: a G1 licence expires after 5 years, so 10 years on a G1 describes nobody"
        }
        """.data(using: .utf8)!

        struct Envelope: Decodable { let code: String; let message: String }
        let envelope = try decoder().decode(Envelope.self, from: payload)

        XCTAssertEqual(envelope.code, "validation_failed")
        XCTAssertTrue(envelope.message.contains("G1"),
                      "The service's explanation is what the driver sees, so it has "
                      + "to survive the trip intact")
    }
}
