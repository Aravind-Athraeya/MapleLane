import XCTest

/// Where the session lives, and the one race that can end it by accident.
///
/// The refresh token is rotated on every use and the presented one is revoked
/// in the same transaction, so a second concurrent refresh presents something
/// the first has already spent. The service is right to refuse it; the bug
/// would be the app asking twice. That is what most of this file is about.
final class TokenStoreTests: XCTestCase {

    private func session(
        access: String = "access-1",
        refresh: String = "refresh-1"
    ) -> TokenStore.Session {
        TokenStore.Session(accessToken: access, refreshToken: refresh,
                           expiresAt: Date().addingTimeInterval(3600))
    }

    // MARK: Storage

    func testASessionRoundTrips() async {
        let storage = InMemoryRefreshTokenStorage()
        let store = TokenStore(storage: storage)

        await store.store(session())

        let access = await store.currentAccessToken
        let hasSession = await store.hasStoredSession
        XCTAssertEqual(access, "access-1")
        XCTAssertTrue(hasSession)
        XCTAssertEqual(storage.read(), "refresh-1")
    }

    func testClearingForgetsBothHalves() async {
        let storage = InMemoryRefreshTokenStorage()
        let store = TokenStore(storage: storage)
        await store.store(session())

        await store.clear()

        let access = await store.currentAccessToken
        XCTAssertNil(access)
        XCTAssertNil(storage.read())
    }

    /// The access token is memory-only by design. It lasts an hour, so
    /// writing it down buys a session that would have had to be refreshed
    /// anyway, at the price of a second secret at rest. A fresh store over the
    /// same storage therefore knows the refresh token and not the access one.
    func testTheAccessTokenDoesNotSurviveTheProcess() async {
        let storage = InMemoryRefreshTokenStorage()
        await TokenStore(storage: storage).store(session())

        let relaunched = TokenStore(storage: storage)

        let access = await relaunched.currentAccessToken
        let hasSession = await relaunched.hasStoredSession
        XCTAssertNil(access, "an access token must not outlive the launch that got it")
        XCTAssertTrue(hasSession, "the refresh token is what survives")
    }

    /// `UserDefaults` is a plist in the app container: readable from a file
    /// backup, from anything that can reach the container, and from the
    /// simulator's filesystem with no tooling at all. `DriverCache` keeps a
    /// score there, which is fine; a credential there would not be. This
    /// sweeps the whole defaults domain rather than checking one key, because
    /// the mistake this guards against is somebody adding a *different* key.
    func testNoRefreshTokenIsEverWrittenToUserDefaults() async {
        let secret = "refresh-token-that-must-not-be-in-a-plist"
        let storage = InMemoryRefreshTokenStorage()
        let store = TokenStore(storage: storage)

        await store.store(TokenStore.Session(accessToken: "access-1", refreshToken: secret))

        let defaults = UserDefaults.standard.dictionaryRepresentation()
        for (key, value) in defaults {
            if let string = value as? String {
                XCTAssertNotEqual(string, secret, "found the refresh token under \(key)")
            }
            XCTAssertFalse("\(value)".contains(secret), "found the refresh token under \(key)")
        }
    }

    /// The real thing, when the platform lets us.
    ///
    /// A unit-test bundle with no host application has no keychain access
    /// group, so every `SecItem` call fails with `errSecMissingEntitlement`
    /// (-34018). That is a property of how this suite is run — `Tests/` has no
    /// `TEST_HOST` on purpose, so the tests do not launch a simulator app —
    /// and not of the code under test. Skipping says so out loud; falling back
    /// to something that always passes would not.
    func testTheKeychainRoundTripsWhenThisProcessCanUseIt() throws {
        try XCTSkipUnless(
            KeychainRefreshTokenStorage.isAvailable,
            "this test bundle has no keychain access group, so SecItem refuses every call")

        let storage = KeychainRefreshTokenStorage(account: "refresh-token-test")
        defer { storage.clear() }

        storage.write("refresh-1")
        XCTAssertEqual(storage.read(), "refresh-1")

        // Writing twice replaces rather than accumulating a second item.
        storage.write("refresh-2")
        XCTAssertEqual(storage.read(), "refresh-2")

        storage.clear()
        XCTAssertNil(storage.read())
    }

    // MARK: Refreshing

    func testARefreshReplacesBothTokens() async throws {
        let storage = InMemoryRefreshTokenStorage()
        let store = TokenStore(storage: storage)
        await store.store(session())

        let fresh = try await store.refreshedToken(replacing: "access-1") { presented in
            XCTAssertEqual(presented, "refresh-1", "the stored token is what is presented")
            return TokenStore.Session(accessToken: "access-2", refreshToken: "refresh-2")
        }

        XCTAssertEqual(fresh, "access-2")
        XCTAssertEqual(storage.read(), "refresh-2", "rotation has to be written down")
    }

    /// Two callers that were refused for the same access token must produce
    /// **one** exchange. The second would present a refresh token the first
    /// has already revoked, and the service would be right to refuse it — so
    /// the bug would show up as a person being signed out mid-session, which
    /// is both confusing and hard to reproduce.
    func testTwoConcurrentRefusalsCauseExactlyOneRefresh() async throws {
        let storage = InMemoryRefreshTokenStorage()
        let store = TokenStore(storage: storage)
        await store.store(session())

        let exchanges = Counter()

        // The exchange takes a moment, which is what puts the second caller
        // inside the window rather than after it.
        let refresher: TokenStore.Refresher = { _ in
            await exchanges.increment()
            try await Task.sleep(nanoseconds: 60_000_000)
            return TokenStore.Session(accessToken: "access-2", refreshToken: "refresh-2")
        }

        async let first = store.refreshedToken(replacing: "access-1", using: refresher)
        async let second = store.refreshedToken(replacing: "access-1", using: refresher)
        let results = try await [first, second]

        XCTAssertEqual(results, ["access-2", "access-2"],
                       "both callers get the new token")
        let count = await exchanges.value
        XCTAssertEqual(count, 1, "and the refresh token was spent once")
        let refreshCount = await store.refreshCount
        XCTAssertEqual(refreshCount, 1)
    }

    /// The other half of the same race: a caller arriving *after* somebody
    /// else's refresh landed. It was refused for a token that is no longer the
    /// current one, so it needs no exchange at all — just the token that
    /// replaced it.
    func testACallerHoldingAnAlreadyReplacedTokenDoesNotRefreshAgain() async throws {
        let storage = InMemoryRefreshTokenStorage()
        let store = TokenStore(storage: storage)
        await store.store(session())

        let exchanges = Counter()
        let refresher: TokenStore.Refresher = { _ in
            await exchanges.increment()
            return TokenStore.Session(accessToken: "access-2", refreshToken: "refresh-2")
        }

        _ = try await store.refreshedToken(replacing: "access-1", using: refresher)
        let second = try await store.refreshedToken(replacing: "access-1", using: refresher)

        XCTAssertEqual(second, "access-2")
        let count = await exchanges.value
        XCTAssertEqual(count, 1, "the second caller was already holding a stale token")
    }

    /// One refresh, then sign out. Retrying would present a token the service
    /// has already said no to, and a loop of those is how a client gets itself
    /// rate-limited out of its own account.
    func testARefusedRefreshEndsTheSessionRatherThanLooping() async {
        let storage = InMemoryRefreshTokenStorage()
        let store = TokenStore(storage: storage)
        await store.store(session())

        let exchanges = Counter()
        let ended = Counter()
        await store.onSessionEnded { await ended.increment() }

        let refresher: TokenStore.Refresher = { _ in
            await exchanges.increment()
            throw APIClient.Failure.unauthorized("Session expired.")
        }

        do {
            _ = try await store.refreshedToken(replacing: "access-1", using: refresher)
            XCTFail("a refused refresh must not look like a success")
        } catch {
            XCTAssertEqual(error as? APIClient.Failure,
                           .unauthorized(TokenStore.sessionEndedMessage))
        }

        let attempts = await exchanges.value
        XCTAssertEqual(attempts, 1, "exactly one attempt, not a retry loop")
        XCTAssertNil(storage.read(), "a rejected refresh token is worth nothing")
        let access = await store.currentAccessToken
        XCTAssertNil(access)
        let endings = await ended.value
        XCTAssertEqual(endings, 1, "the app is told to stop pretending to be signed in")
    }

    /// Nothing stored means nothing to present. This is the cold-launch case:
    /// the app asks for the account, gets a 401, and finds it has no session
    /// to spend — which is "show sign-in", not "try forever".
    func testWithNoStoredSessionTheRefreshFailsImmediately() async {
        let store = TokenStore(storage: InMemoryRefreshTokenStorage())
        let exchanges = Counter()

        do {
            _ = try await store.refreshedToken(replacing: nil) { _ in
                await exchanges.increment()
                return TokenStore.Session(accessToken: "x", refreshToken: "y")
            }
            XCTFail("there was nothing to refresh with")
        } catch {
            XCTAssertEqual(error as? APIClient.Failure,
                           .unauthorized(TokenStore.sessionEndedMessage))
        }

        let count = await exchanges.value
        XCTAssertEqual(count, 0, "no request should have been made at all")
    }
}

/// A counter several tasks can increment. An actor rather than a lock because
/// the assertions are about ordering between concurrent tasks, and a lock in a
/// test is one more thing that can itself be wrong.
actor Counter {
    private(set) var value = 0
    func increment() { value += 1 }
}
