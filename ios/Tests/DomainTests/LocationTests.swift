import CoreLocation
import XCTest

/// The screens follow the phone.
///
/// Until v0.4.0 both the map and Drive mode held `Coordinate.mountHope` in a
/// constant, so the app advised every driver in Ontario about one junction in
/// Hamilton. These tests exist to keep that constant from creeping back: the
/// position has to come from the location service, and when there is no fix
/// the app has to say so rather than present the default as a real answer.
@MainActor
final class LocationTests: XCTestCase {

    /// Feeds a fix in through the real delegate callback, so the test exercises
    /// the same path Core Location uses rather than a seam built for testing.
    private func send(_ coordinate: Coordinate, to service: LocationService) async {
        service.locationManager(
            CLLocationManager(),
            didUpdateLocations: [
                CLLocation(latitude: coordinate.latitude, longitude: coordinate.longitude)
            ]
        )
        // The delegate hops to the main actor; let that hop land.
        await Task.yield()
        await Task.yield()
    }

    private func dependencies(_ location: LocationService) -> AppDependencies {
        AppDependencies(
            driverRepository: StubDriverRepository(),
            nearbyDriverRepository: StubNearbyDriverRepository(),
            collisionRepository: StubCollisionDataRepository(),
            driveSituationRepository: StubDriveSituationRepository(),
            driveSessionRepository: StubDriveSessionRepository(),
            location: location,
            routing: StubRoutingRepository()
        )
    }

    // MARK: The service itself

    func testWithNoFixTheServiceSaysItIsGuessing() {
        let service = LocationService()

        XCTAssertTrue(service.isUsingFallback)
        XCTAssertNil(service.current)
        XCTAssertEqual(service.bestEffort, .mountHope, "a screen always has somewhere to centre")
    }

    func testAFixReplacesTheFallback() async {
        let service = LocationService()
        let downtown = Coordinate(latitude: 43.2557, longitude: -79.8711)

        await send(downtown, to: service)

        XCTAssertFalse(service.isUsingFallback)
        XCTAssertEqual(service.bestEffort.latitude, downtown.latitude, accuracy: 0.0001)
        XCTAssertEqual(service.bestEffort.longitude, downtown.longitude, accuracy: 0.0001)
    }

    func testASubscriberIsToldTheFixItMissed() async throws {
        let service = LocationService()
        let downtown = Coordinate(latitude: 43.2557, longitude: -79.8711)
        await send(downtown, to: service)

        var seen: Coordinate?
        service.onUpdate { seen = $0 }

        let latitude = try XCTUnwrap(
            seen?.latitude,
            "a screen opened after the first fix must not start at the fallback"
        )
        XCTAssertEqual(latitude, downtown.latitude, accuracy: 0.0001)
    }

    // MARK: The map

    func testTheMapStartsWhereverTheServiceAlreadyIs() async {
        let service = LocationService()
        let downtown = Coordinate(latitude: 43.2557, longitude: -79.8711)
        await send(downtown, to: service)

        let viewModel = RoadMapViewModel(dependencies: dependencies(service))

        XCTAssertEqual(viewModel.position.latitude, downtown.latitude, accuracy: 0.0001)
        XCTAssertFalse(viewModel.isUsingFallback)
    }

    func testTheMapFollowsTheDriver() async {
        let service = LocationService()
        let viewModel = RoadMapViewModel(dependencies: dependencies(service))
        XCTAssertTrue(viewModel.isUsingFallback, "no fix yet")
        XCTAssertEqual(viewModel.position, .mountHope)

        let downtown = Coordinate(latitude: 43.2557, longitude: -79.8711)
        await send(downtown, to: service)

        XCTAssertEqual(
            viewModel.position.latitude, downtown.latitude, accuracy: 0.0001,
            "the map must move when the phone does"
        )
        XCTAssertEqual(
            viewModel.region.center.latitude, downtown.latitude, accuracy: 0.0001,
            "and so must the region it draws"
        )
        XCTAssertFalse(viewModel.isUsingFallback)
    }

    func testDistancesAreMeasuredFromWhereTheDriverIs() async {
        let service = LocationService()
        let viewModel = RoadMapViewModel(dependencies: dependencies(service))
        let hotspot = CollisionHotspot.stubs[0]

        let fromFallback = viewModel.distanceText(to: hotspot)
        await send(Coordinate(latitude: 43.2557, longitude: -79.8711), to: service)
        let fromDowntown = viewModel.distanceText(to: hotspot)

        XCTAssertNotEqual(
            fromFallback, fromDowntown,
            "a distance that does not change when the driver moves is a constant in disguise"
        )
    }

    // MARK: Drive mode

    func testDriveModeAsksAboutTheJunctionTheDriverIsAt() async {
        let service = LocationService()
        let viewModel = DriveModeViewModel(dependencies: dependencies(service))
        XCTAssertTrue(viewModel.isUsingFallback)

        let downtown = Coordinate(latitude: 43.2557, longitude: -79.8711)
        await send(downtown, to: service)

        XCTAssertEqual(viewModel.position.latitude, downtown.latitude, accuracy: 0.0001)
        XCTAssertFalse(viewModel.isUsingFallback)
    }
}
