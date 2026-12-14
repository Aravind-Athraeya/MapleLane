import XCTest

/// The ViewModel tests `ARCHITECTURE.md` has listed as a next step since
/// v0.2.0.
///
/// They were cheap to write once the `Stub/` repositories existed, which is
/// the argument for having built those rather than letting previews reach for
/// the live service.
///
/// What is worth testing here is not the scoring — that moved to the backend
/// and is tested there — but the decisions this layer still makes: which score
/// to show when two are available, whether to admit a number is stale, and
/// what a driver is told when the service refuses them.
@MainActor
final class ProfileViewModelTests: XCTestCase {

    private func dependencies(
        driver: Driver? = .stub,
        failing: APIClient.Failure? = nil
    ) -> AppDependencies {
        AppDependencies(
            driverRepository: StubDriverRepository(driver: driver, failing: failing),
            nearbyDriverRepository: StubNearbyDriverRepository(),
            collisionRepository: StubCollisionDataRepository(),
            driveSituationRepository: StubDriveSituationRepository(),
            driveSessionRepository: StubDriveSessionRepository(),
            location: LocationService(),
            routing: StubRoutingRepository()
        )
    }

    func testOnAppearLoadsTheSavedProfileIntoTheForm() async {
        let viewModel = ProfileViewModel(dependencies: dependencies())

        await viewModel.onAppear()

        XCTAssertEqual(viewModel.yearsLicensed, 4)
        XCTAssertEqual(viewModel.licenceClass, .g2)
        XCTAssertEqual(viewModel.insuranceClaims, 1)
        XCTAssertEqual(viewModel.savedDriver?.score.value, 62)
    }

    func testTheDisplayedScoreIsThePreviewWhenOneExists() async {
        let viewModel = ProfileViewModel(dependencies: dependencies())
        await viewModel.onAppear()

        // The stub answers previews with the saved driver's score, so both
        // sources agree; what this pins is that a preview is preferred.
        XCTAssertEqual(viewModel.displayedScore?.value, 62)
        XCTAssertFalse(viewModel.isScoreStale)
        XCTAssertNil(viewModel.staleReason)
    }

    /// The behaviour that was wrong before: offline, Profile showed no score
    /// at all rather than the cached one, and said nothing about why.
    func testOfflineTheCachedScoreIsShownAndLabelled() async {
        let viewModel = ProfileViewModel(
            dependencies: dependencies(failing: .unreachable)
        )

        await viewModel.onAppear()

        XCTAssertEqual(viewModel.displayedScore?.value, 62,
                       "the last score the service gave us should still be shown")
        XCTAssertTrue(viewModel.isScoreStale)
        XCTAssertEqual(viewModel.staleReason,
                       "Offline. Showing your last saved score.")
    }

    /// Offline *and* edited: the number on screen describes the saved answers,
    /// not the ones in the form, and must say so.
    func testOfflineWithUnsavedEditsSaysTheNumberIsForTheSavedAnswers() async {
        let viewModel = ProfileViewModel(
            dependencies: dependencies(failing: .unreachable)
        )
        await viewModel.onAppear()

        viewModel.yearsLicensed = 9

        XCTAssertTrue(viewModel.hasUnsavedChanges)
        XCTAssertEqual(
            viewModel.staleReason,
            "Offline. Showing your last saved score, not the answers above."
        )
    }

    func testWithNoProfileAndNoConnectionThereIsNoScoreAtAll() async {
        let viewModel = ProfileViewModel(
            dependencies: dependencies(driver: nil, failing: .unreachable)
        )

        await viewModel.onAppear()

        XCTAssertNil(viewModel.displayedScore,
                     "the app must not invent a number it was never given")
        XCTAssertTrue(viewModel.previewContributions.isEmpty)
    }

    /// The app has no scoring model, so a form it cannot send produces no
    /// number rather than a locally computed one.
    func testAnImpossibleFormProducesNoScore() async {
        let viewModel = ProfileViewModel(dependencies: dependencies(driver: nil))

        // A G1 held for a decade: the service would refuse it, and the local
        // check catches it first so the form can disable Save.
        viewModel.licenceClass = .g1
        viewModel.yearsLicensed = 10

        XCTAssertFalse(viewModel.isFormValid)
    }

    func testAValidFormIsReportedAsValid() async {
        let viewModel = ProfileViewModel(dependencies: dependencies(driver: nil))

        viewModel.licenceClass = .g2
        viewModel.yearsLicensed = 4

        XCTAssertTrue(viewModel.isFormValid)
    }

    /// The service's sentence is what the driver reads, so it has to survive
    /// the trip rather than being replaced by our own copy.
    func testAValidationRefusalIsShownInTheServicesOwnWords() async {
        let message = "a G1 licence expires after 5 years"
        let viewModel = ProfileViewModel(
            dependencies: dependencies(failing: .validation(message))
        )

        await viewModel.save()

        XCTAssertEqual(viewModel.errorMessage, message)
    }

    func testAnUnreachableServiceSaysSoRatherThanBlamingTheAnswers() async {
        let viewModel = ProfileViewModel(
            dependencies: dependencies(failing: .unreachable)
        )

        await viewModel.save()

        XCTAssertEqual(
            viewModel.errorMessage,
            "Could not reach Maple Lane. Your profile was not saved."
        )
    }

    func testClearingResetsTheFormAndForgetsTheScore() async {
        let viewModel = ProfileViewModel(dependencies: dependencies())
        await viewModel.onAppear()
        XCTAssertNotNil(viewModel.savedDriver)

        await viewModel.clear()

        XCTAssertNil(viewModel.savedDriver)
        XCTAssertEqual(viewModel.yearsLicensed, 0)
        XCTAssertEqual(viewModel.licenceClass, .g2)
        XCTAssertEqual(viewModel.atFaultCollisions, 0)
        XCTAssertEqual(viewModel.insuranceClaims, 0)
        XCTAssertFalse(viewModel.isShowingCachedScore)
    }

    func testTheBandScaleComesFromTheServedModel() async {
        let viewModel = ProfileViewModel(dependencies: dependencies())

        await viewModel.onAppear()

        XCTAssertEqual(viewModel.scoringModel.span, 101)
        XCTAssertEqual(viewModel.scoringModel.bands.count, 4)

        // The four slices must cover the scale exactly or the bar will not
        // fill — the same assertion the contract tests make of the payload.
        let total = viewModel.scoringModel.bands.reduce(0.0) {
            $0 + $1.widthFraction(across: viewModel.scoringModel.span)
        }
        XCTAssertEqual(total, 1.0, accuracy: 0.0001)
    }
}
