import Foundation

public extension AppDependencies {
    /// A container wired to canned answers, for SwiftUI previews.
    ///
    /// Lives in `App/` rather than beside the stubs in `Data/Stub/` because
    /// only `Domain/` and `Data/` compile into the test bundle. The stubs have
    /// to be reachable from tests; the composition root does not.
    static func preview(
        driver: Driver? = .stub,
        situation: DriveSituation? = .stub
    ) -> AppDependencies {
        AppDependencies(
            driverRepository: StubDriverRepository(driver: driver),
            nearbyDriverRepository: StubNearbyDriverRepository(),
            collisionRepository: StubCollisionDataRepository(),
            driveSituationRepository: StubDriveSituationRepository(situation: situation),
            driveSessionRepository: StubDriveSessionRepository(),
            location: LocationService(),
            routing: StubRoutingRepository()
        )
    }
}
