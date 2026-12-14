import XCTest

/// Directions: the decoding, the fallbacks, and the wording.
///
/// The polyline decoder is the piece worth pinning hardest. It is the only
/// hand-written binary format in the app, both routing providers emit it,
/// and a wrong sign bit draws a route through the wrong hemisphere without
/// throwing anything.
final class DirectionsTests: XCTestCase {

    // MARK: Polyline

    /// Google's own worked example from the format's documentation.
    func testTheDocumentedExampleDecodes() throws {
        let decoded = try XCTUnwrap(Polyline.decode("_p~iF~ps|U_ulLnnqC_mqNvxq`@"))

        XCTAssertEqual(decoded.count, 3)
        XCTAssertEqual(decoded[0].latitude, 38.5, accuracy: 0.00001)
        XCTAssertEqual(decoded[0].longitude, -120.2, accuracy: 0.00001)
        XCTAssertEqual(decoded[1].latitude, 40.7, accuracy: 0.00001)
        XCTAssertEqual(decoded[1].longitude, -120.95, accuracy: 0.00001)
        XCTAssertEqual(decoded[2].latitude, 43.252, accuracy: 0.00001)
        XCTAssertEqual(decoded[2].longitude, -126.453, accuracy: 0.00001)
    }

    /// Negative deltas are the inverted-sign case. Hamilton is north and
    /// west, so a route here moves positive in latitude and negative in
    /// longitude on nearly every step: get the sign wrong and the line
    /// leaves Ontario.
    func testASouthWestLegKeepsItsSigns() throws {
        let decoded = try XCTUnwrap(Polyline.decode("_p~iF~ps|U~ulLnnqC"))
        XCTAssertLessThan(decoded[1].latitude, decoded[0].latitude)
        XCTAssertLessThan(decoded[1].longitude, decoded[0].longitude)
    }

    func testAnEmptyPolylineIsNothingRatherThanACrash() {
        XCTAssertNil(Polyline.decode(""))
    }

    /// A truncated value runs off the end of the string mid-number. It must
    /// return nil rather than a coordinate built from whatever was read.
    func testATruncatedPolylineIsRejected() {
        XCTAssertNil(Polyline.decode("_p~iF~ps|U_ulL"))
    }

    // MARK: Renderer

    /// The service may be newer than the app, so an unknown renderer falls
    /// back to the one that always works rather than failing.
    func testAnUnknownRendererFallsBackToSchematic() {
        XCTAssertEqual(MapRenderer(wireName: "mapbox"), .schematic)
        XCTAssertEqual(MapRenderer(wireName: ""), .schematic)
        XCTAssertEqual(MapRenderer(wireName: "osm"), .openStreetMap)
        XCTAssertEqual(MapRenderer(wireName: "apple"), .apple)
        XCTAssertEqual(MapRenderer(wireName: "google"), .google)
    }

    /// Both vendors require their notice on screen. MapKit draws its own,
    /// which is why it is the one case with nothing for the app to add.
    func testAttributionIsShownWhereItIsRequired() {
        XCTAssertNil(MapRenderer.schematic.attribution)
        XCTAssertNil(MapRenderer.apple.attribution, "MapKit draws its own logo")
        XCTAssertEqual(MapRenderer.openStreetMap.attribution, "© OpenStreetMap contributors")
        XCTAssertNotNil(MapRenderer.google.attribution)

        XCTAssertFalse(MapRenderer.schematic.requiresAttribution)
        for vendor: MapRenderer in [.apple, .openStreetMap, .google] {
            XCTAssertTrue(vendor.requiresAttribution, "\(vendor) has terms")
        }
    }

    // MARK: The view model

    @MainActor
    func testTheRendererComesFromTheService() async {
        let viewModel = DirectionsViewModel(
            dependencies: dependencies(
                ClientConfig(mapRenderer: .openStreetMap, routingProvider: "osrm",
                             routesAreApproximate: false)))

        await viewModel.load()

        XCTAssertEqual(viewModel.renderer, .openStreetMap,
                       "the deployment decides which map a phone draws")
    }

    /// A straight line presented as directions is the one failure here that
    /// could put somebody somewhere they did not mean to be.
    @MainActor
    func testApproximateRoutesSayTheyAreApproximate() async {
        let viewModel = DirectionsViewModel(dependencies: dependencies(.fallback))
        await viewModel.load()

        XCTAssertTrue(viewModel.provenance.contains("not road directions"))
    }

    @MainActor
    func testRealRoadsAreNamedByTheirSource() async {
        let viewModel = DirectionsViewModel(
            dependencies: dependencies(
                ClientConfig(mapRenderer: .apple, routingProvider: "osrm",
                             routesAreApproximate: false)))
        await viewModel.load()

        XCTAssertTrue(viewModel.provenance.contains("OpenStreetMap"))
        XCTAssertFalse(viewModel.provenance.contains("not road directions"))
    }

    @MainActor
    func testAnUnreachableServiceSaysSo() async {
        let viewModel = DirectionsViewModel(
            dependencies: dependencies(.fallback, failing: .unreachable))
        await viewModel.load()

        XCTAssertNil(viewModel.selectedRoute)
        if case .failed = viewModel.state {} else {
            XCTFail("a failed lookup must not look like an empty route list")
        }
    }

    /// The comparison the whole feature exists for: the shorter route is the
    /// one with the hotspot, so distance alone would pick the worse road.
    @MainActor
    func testTheShorterRouteIsNotAutomaticallyTheBetterOne() async {
        let viewModel = DirectionsViewModel(dependencies: dependencies(.fallback))
        await viewModel.load()

        let byDistance = viewModel.routes.min { $0.distanceMetres < $1.distanceMetres }
        XCTAssertEqual(byDistance?.summary, "via Upper James Street")
        XCTAssertEqual(byDistance?.hazards.count, 1,
                       "the shortest route passes a recorded hotspot")
        XCTAssertTrue(viewModel.routes.first?.hazards.isEmpty ?? false,
                      "the service puts the clear route first")
    }

    func testDistanceAndDurationAreReadable() {
        let route = Route.stubs[0]
        XCTAssertEqual(route.distanceText, "21.3 km")
        XCTAssertEqual(route.durationText, "22 min")

        let shortStep = RouteStep(
            id: 0, instruction: "x", distanceMetres: 94, duration: 20,
            start: SampleTrip.hamiltonAirport, end: SampleTrip.hamiltonAirport)
        XCTAssertEqual(shortStep.distanceText, "90 m", "step distances round to 10 m")
    }

    @MainActor
    private func dependencies(
        _ config: ClientConfig, failing failure: APIClient.Failure? = nil
    ) -> AppDependencies {
        AppDependencies(
            driverRepository: StubDriverRepository(),
            nearbyDriverRepository: StubNearbyDriverRepository(),
            collisionRepository: StubCollisionDataRepository(),
            driveSituationRepository: StubDriveSituationRepository(),
            driveSessionRepository: StubDriveSessionRepository(),
            location: LocationService(),
            routing: StubRoutingRepository(config: config, failing: failure))
    }
}
