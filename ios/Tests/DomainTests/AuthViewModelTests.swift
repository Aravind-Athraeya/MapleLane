import XCTest

/// The two auth screens: what they refuse, what they send, and whose words a
/// person reads when it goes wrong.
///
/// The recurring assertion is `signInAttempts.isEmpty`. A validation rule that
/// only disables a button is not a rule — it is a suggestion, and the next
/// screen to call the use case directly will not know about it. These check
/// that the request genuinely did not happen.
@MainActor
final class AuthViewModelTests: XCTestCase {

    private func dependencies(auth: AuthRepository) -> AppDependencies {
        AppDependencies(
            driverRepository: StubDriverRepository(),
            nearbyDriverRepository: StubNearbyDriverRepository(),
            collisionRepository: StubCollisionDataRepository(),
            driveSituationRepository: StubDriveSituationRepository(),
            driveSessionRepository: StubDriveSessionRepository(),
            location: LocationService(),
            routing: StubRoutingRepository(),
            authRepository: auth,
            requiresAuthentication: true
        )
    }

    // MARK: Sign in

    func testSigningInHandsBackTheAccount() async {
        let auth = StubAuthRepository(account: nil)
        let viewModel = SignInViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "driver@example.ca"
        viewModel.password = "a long enough password"

        let account = await viewModel.submit()

        XCTAssertEqual(account?.email, "driver@example.ca")
        XCTAssertNil(viewModel.errorMessage)
        let attempts = await auth.signInAttempts
        XCTAssertEqual(attempts.count, 1)
        XCTAssertEqual(attempts.first?.email, "driver@example.ca",
                       "the normalised address is what goes on the wire")
    }

    /// The point of the whole exercise: a short password is refused here, so
    /// it is never transmitted, never logged by whatever sits in front of the
    /// service, and never counted as a failed attempt against the account.
    func testAShortPasswordIsRefusedBeforeAnyNetworkCall() async {
        let auth = StubAuthRepository(account: nil)
        let viewModel = SignInViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "driver@example.ca"
        viewModel.password = "short"

        XCTAssertFalse(viewModel.canSubmit, "the button is disabled as well")

        let account = await viewModel.submit()

        XCTAssertNil(account)
        let attempts = await auth.signInAttempts
        XCTAssertTrue(attempts.isEmpty, "nothing should have reached the service")
        XCTAssertEqual(viewModel.errorMessage,
                       CredentialError.passwordTooShort(minimum: 12).errorDescription)
    }

    func testAMalformedAddressIsRefusedBeforeAnyNetworkCall() async {
        let auth = StubAuthRepository(account: nil)
        let viewModel = SignInViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "driver@example"
        viewModel.password = "a long enough password"

        XCTAssertFalse(viewModel.canSubmit)
        XCTAssertNotNil(viewModel.emailProblem)

        _ = await viewModel.submit()

        let attempts = await auth.signInAttempts
        XCTAssertTrue(attempts.isEmpty)
    }

    /// An untouched form complains about nothing. A screen that opens already
    /// in red teaches people to ignore red.
    func testAnEmptyFormIsNotYetAMistake() {
        let viewModel = SignInViewModel(
            dependencies: dependencies(auth: StubAuthRepository(account: nil)))

        XCTAssertNil(viewModel.emailProblem)
        XCTAssertNil(viewModel.passwordProblem)
        XCTAssertFalse(viewModel.canSubmit)
    }

    /// The contract gives one message for a wrong address and a wrong
    /// password, so that a guesser cannot learn which half was right. The app
    /// shows that sentence rather than authoring its own, which would either
    /// leak the distinction back or contradict the service.
    func testARefusedSignInIsShownInTheServicesOwnWords() async {
        let message = "That email and password do not match."
        let auth = StubAuthRepository(account: nil, failing: .unauthorized(message))
        let viewModel = SignInViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "driver@example.ca"
        viewModel.password = "a long enough password"

        let account = await viewModel.submit()

        XCTAssertNil(account)
        XCTAssertEqual(viewModel.errorMessage, message)
    }

    /// A locked account is a different situation and says so, in the
    /// service's words again — a correct password during the lock still
    /// fails, and being told it does not match would send somebody to change
    /// a password that is fine.
    func testALockedAccountSaysSoRatherThanBlamingThePassword() async {
        let message = "Too many attempts. This account is locked until 10:15."
        let auth = StubAuthRepository(account: nil, failing: .rateLimited(message))
        let viewModel = SignInViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "driver@example.ca"
        viewModel.password = "a long enough password"

        _ = await viewModel.submit()

        XCTAssertEqual(viewModel.errorMessage, message)
    }

    func testAnUnreachableServiceSaysSoRatherThanBlamingTheCredentials() async {
        let auth = StubAuthRepository(account: nil, failing: .unreachable)
        let viewModel = SignInViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "driver@example.ca"
        viewModel.password = "a long enough password"

        _ = await viewModel.submit()

        XCTAssertEqual(viewModel.errorMessage,
                       "Could not reach Maple Lane. Check your connection and try again.")
    }

    /// A double tap on Sign in is two failed attempts against an account that
    /// locks after ten, so the button has to be genuinely disabled while a
    /// request is in flight rather than merely look it.
    func testTheFormIsLockedWhileARequestIsInFlight() async {
        let auth = SuspendedAuthRepository()
        let viewModel = SignInViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "driver@example.ca"
        viewModel.password = "a long enough password"
        XCTAssertTrue(viewModel.canSubmit)

        let inFlight = Task { await viewModel.submit() }
        await auth.waitUntilCalled()

        XCTAssertTrue(viewModel.isSubmitting, "the screen has to show it is working")
        XCTAssertFalse(viewModel.canSubmit)

        // A second tap while the first is in flight must not become a second
        // attempt.
        let ignored = await viewModel.submit()
        XCTAssertNil(ignored)

        await auth.release()
        _ = await inFlight.value

        XCTAssertFalse(viewModel.isSubmitting)
        let count = await auth.callCount
        XCTAssertEqual(count, 1, "exactly one attempt reached the service")
    }

    /// Nothing holds the password after the request that needed it.
    func testThePasswordIsNotKeptAfterASuccessfulSignIn() async {
        let viewModel = SignInViewModel(
            dependencies: dependencies(auth: StubAuthRepository(account: nil)))
        viewModel.email = "driver@example.ca"
        viewModel.password = "a long enough password"

        _ = await viewModel.submit()

        XCTAssertTrue(viewModel.password.isEmpty)
    }

    // MARK: Sign up

    func testSigningUpCreatesAnAccount() async {
        let auth = StubAuthRepository(account: nil)
        let viewModel = SignUpViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "new@example.ca"
        viewModel.password = "a long enough password"
        viewModel.confirmation = "a long enough password"

        let account = await viewModel.submit()

        XCTAssertEqual(account?.email, "new@example.ca")
        let attempts = await auth.signUpAttempts
        XCTAssertEqual(attempts.count, 1)
        XCTAssertEqual(attempts.first?.password, "a long enough password",
                       "the password must arrive exactly as typed, not trimmed")
    }

    /// There is no password reset, so a password typed wrong twice in the same
    /// way is an account nobody can get back into. The confirmation field is
    /// load-bearing here rather than a formality.
    func testTheTwoPasswordsMustMatchBeforeAnythingIsSent() async {
        let auth = StubAuthRepository(account: nil)
        let viewModel = SignUpViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "new@example.ca"
        viewModel.password = "a long enough password"
        viewModel.confirmation = "a long enough passwerd"

        XCTAssertFalse(viewModel.canSubmit)
        XCTAssertEqual(viewModel.confirmationProblem,
                       CredentialError.passwordsDoNotMatch.errorDescription)

        let account = await viewModel.submit()

        XCTAssertNil(account)
        let attempts = await auth.signUpAttempts
        XCTAssertTrue(attempts.isEmpty, "a mismatch must not become an account")
    }

    func testAMismatchIsNotAnnouncedUntilTheConfirmationIsStarted() {
        let viewModel = SignUpViewModel(
            dependencies: dependencies(auth: StubAuthRepository(account: nil)))
        viewModel.password = "a long enough password"

        XCTAssertNil(viewModel.confirmationProblem,
                     "an empty confirmation field is not yet a mismatch")
    }

    func testTheRemainingCharacterCountCountsDown() {
        let viewModel = SignUpViewModel(
            dependencies: dependencies(auth: StubAuthRepository(account: nil)))

        viewModel.password = "abcdefghij"
        XCTAssertEqual(viewModel.charactersRemaining, 2)

        viewModel.password = "abcdefghijkl"
        XCTAssertNil(viewModel.charactersRemaining)
    }

    /// An address somebody already registered is its own answer, and the
    /// service's wording is the one that knows why.
    func testAnAlreadyRegisteredAddressSaysSo() async {
        let message = "That email is already registered. Try signing in."
        let auth = StubAuthRepository(account: nil, failing: .conflict(message))
        let viewModel = SignUpViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "taken@example.ca"
        viewModel.password = "a long enough password"
        viewModel.confirmation = "a long enough password"

        _ = await viewModel.submit()

        XCTAssertEqual(viewModel.errorMessage, message)
    }

    /// A service built without accounts answers these paths with a 404. Saying
    /// "that email and password do not match" there would send somebody to
    /// reset a password they cannot reset.
    func testAServiceWithoutAccountsIsNotReportedAsABadPassword() async {
        let auth = StubAuthRepository(account: nil, failing: .notFound)
        let viewModel = SignInViewModel(dependencies: dependencies(auth: auth))
        viewModel.email = "driver@example.ca"
        viewModel.password = "a long enough password"

        _ = await viewModel.submit()

        XCTAssertEqual(viewModel.errorMessage,
                       "This Maple Lane service is not offering accounts.")
    }

    // MARK: The gate

    /// `MAPLELANE_AUTH_MODE=off` is how this app is developed, and it has to
    /// keep working: no sign-in screen, no request, straight to the tabs.
    func testWithAuthenticationOffTheAppOpensWithoutAskingAnything() async {
        let auth = StubAuthRepository(account: nil, failing: .unreachable)
        let dependencies = AppDependencies(
            driverRepository: StubDriverRepository(),
            nearbyDriverRepository: StubNearbyDriverRepository(),
            collisionRepository: StubCollisionDataRepository(),
            driveSituationRepository: StubDriveSituationRepository(),
            driveSessionRepository: StubDriveSessionRepository(),
            location: LocationService(),
            routing: StubRoutingRepository(),
            authRepository: auth,
            requiresAuthentication: false)
        let session = SessionViewModel(dependencies: dependencies)

        await session.start()

        XCTAssertTrue(session.isSignedIn,
                      "a deployment without accounts must still open the app")
        XCTAssertNil(session.account, "and there is no account to show")
        XCTAssertEqual(session.state, .active(nil))
    }

    /// With authentication on and no stored session, the wall is up. An
    /// unreachable service counts as "we could not check", which must not be
    /// read as permission.
    func testWithAuthenticationOnAnUncheckableSessionShowsSignIn() async {
        let auth = StubAuthRepository(account: nil, failing: .unreachable)
        let session = SessionViewModel(dependencies: dependencies(auth: auth))

        await session.start()

        XCTAssertEqual(session.state, .signedOut)
    }

    func testAStoredSessionOpensTheAppWithoutSigningInAgain() async {
        let auth = StubAuthRepository(account: .stub)
        let session = SessionViewModel(dependencies: dependencies(auth: auth))

        await session.start()

        XCTAssertEqual(session.account?.id, Account.stub.id)
        XCTAssertTrue(session.isSignedIn)
    }

    /// The forced sign-out, from the app's side: the service refused a
    /// refresh, and the screen says why rather than silently showing a blank
    /// form, which looks like the app losing its place.
    func testASessionEndingUnderneathTheAppExplainsItself() async {
        let auth = StubAuthRepository(account: .stub)
        let session = SessionViewModel(dependencies: dependencies(auth: auth))
        await session.start()
        XCTAssertTrue(session.isSignedIn)

        await auth.endSession()

        XCTAssertEqual(session.state, .signedOut)
        XCTAssertEqual(session.endedMessage, TokenStore.sessionEndedMessage)
    }

    func testSigningOutClearsTheExplanationAsWellAsTheSession() async {
        let auth = StubAuthRepository(account: .stub)
        let session = SessionViewModel(dependencies: dependencies(auth: auth))
        await session.start()

        await session.signOut()

        XCTAssertEqual(session.state, .signedOut)
        XCTAssertNil(session.endedMessage, "signing out on purpose needs no explanation")
        let count = await auth.signOutCount
        XCTAssertEqual(count, 1)
    }
}

/// An auth repository that stops inside `signIn` until a test lets it go.
///
/// Needed because the in-flight assertions are about the window between the
/// request starting and finishing, and every stub elsewhere in this suite
/// answers instantly — a window of zero width cannot be observed.
actor SuspendedAuthRepository: AuthRepository {

    private(set) var callCount = 0
    private var called: CheckedContinuation<Void, Never>?
    private var proceed: CheckedContinuation<Void, Never>?

    func signIn(email: EmailAddress, password: Password) async throws -> Account {
        callCount += 1
        called?.resume()
        called = nil
        await withCheckedContinuation { continuation in
            proceed = continuation
        }
        return Account(id: Account.stub.id, email: email.value)
    }

    /// Returns once `signIn` has been entered.
    func waitUntilCalled() async {
        guard callCount == 0 else { return }
        await withCheckedContinuation { continuation in
            called = continuation
        }
    }

    func release() {
        proceed?.resume()
        proceed = nil
    }

    // The rest of the port, unused here.
    func signUp(email: EmailAddress, password: Password) async throws -> Account {
        throw APIClient.Failure.unreachable
    }
    func refresh() async throws {}
    func signOut() async {}
    func currentAccount() async throws -> Account {
        throw APIClient.Failure.unauthorized(TokenStore.sessionEndedMessage)
    }
    func changePassword(current: Password, new: Password) async throws {}
    func linkDriver(id: String) async throws {}
    func onSessionEnded(_ handler: @escaping @Sendable () async -> Void) async {}
}
