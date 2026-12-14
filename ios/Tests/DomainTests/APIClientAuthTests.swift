import XCTest

/// The retry policy, exercised through real `URLSession` machinery.
///
/// `TokenStoreTests` proves the serialisation in isolation; this proves the
/// thing that is actually shipped — that a `401` from any endpoint turns into
/// one refresh and one retry, that the retried request carries the new token,
/// and that two requests failing at once still spend the refresh token once.
///
/// The transport is a `URLProtocol` subclass rather than a fake `URLSession`,
/// because the behaviour under test lives in how `APIClient` sequences real
/// requests. A substituted session would let the test agree with itself.
final class APIClientAuthTests: XCTestCase {

    private struct Pong: Decodable, Equatable {
        let ok: Bool
    }

    override func tearDown() {
        StubTransport.reset()
        super.tearDown()
    }

    private func client(tokens: TokenStore?) -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [StubTransport.self]
        return APIClient(
            baseURL: URL(string: "http://localhost:8080/api/v1")!,
            session: URLSession(configuration: configuration),
            tokens: tokens)
    }

    /// An authenticated request carries the access token. Nothing else in the
    /// app sets this header, so if it is not added here it is not added.
    func testAnAuthenticatedRequestCarriesTheAccessToken() async throws {
        let tokens = TokenStore(storage: InMemoryRefreshTokenStorage())
        await tokens.store(.init(accessToken: "access-1", refreshToken: "refresh-1"))

        StubTransport.respond { request in
            XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"),
                           "Bearer access-1")
            return (200, #"{"ok":true}"#)
        }

        let pong: Pong = try await client(tokens: tokens).get("ping")
        XCTAssertEqual(pong, Pong(ok: true))
    }

    /// With no session store — the `MAPLELANE_AUTH_MODE=off` case — no header
    /// is sent at all. A service built without accounts is not expecting one,
    /// and the app has to keep working against it.
    func testWithNoSessionStoreNoAuthorizationHeaderIsSent() async throws {
        StubTransport.respond { request in
            XCTAssertNil(request.value(forHTTPHeaderField: "Authorization"))
            return (200, #"{"ok":true}"#)
        }

        let pong: Pong = try await client(tokens: nil).get("ping")
        XCTAssertEqual(pong, Pong(ok: true))
    }

    /// A `401`, then one refresh, then the same request again with the new
    /// token. Three requests in total and no more.
    func testARefusedRequestIsRetriedOnceWithARefreshedToken() async throws {
        let tokens = TokenStore(storage: InMemoryRefreshTokenStorage())
        await tokens.store(.init(accessToken: "access-1", refreshToken: "refresh-1"))

        StubTransport.respond { request in
            if request.url?.path.hasSuffix("sessions/refresh") == true {
                return (200, #"{"access_token":"access-2","refresh_token":"refresh-2"}"#)
            }
            if request.value(forHTTPHeaderField: "Authorization") == "Bearer access-2" {
                return (200, #"{"ok":true}"#)
            }
            return (401, #"{"code":"unauthorized","message":"Session expired."}"#)
        }

        let pong: Pong = try await client(tokens: tokens).get("accounts/me")

        XCTAssertEqual(pong, Pong(ok: true))
        XCTAssertEqual(StubTransport.paths, [
            "/api/v1/accounts/me",
            "/api/v1/sessions/refresh",
            "/api/v1/accounts/me",
        ])
        let access = await tokens.currentAccessToken
        XCTAssertEqual(access, "access-2", "the rotated token is kept")
    }

    /// The structural guarantee: the retry calls the transport directly rather
    /// than re-entering the retrying path, so a second `401` cannot become a
    /// second refresh. Without that, a service that answers `401` to
    /// everything — a misconfigured deployment, say — would be answered by an
    /// unbounded stream of refreshes.
    func testASecondRefusalGivesUpRatherThanRefreshingAgain() async throws {
        let tokens = TokenStore(storage: InMemoryRefreshTokenStorage())
        await tokens.store(.init(accessToken: "access-1", refreshToken: "refresh-1"))

        StubTransport.respond { request in
            if request.url?.path.hasSuffix("sessions/refresh") == true {
                return (200, #"{"access_token":"access-2","refresh_token":"refresh-2"}"#)
            }
            return (401, #"{"code":"unauthorized","message":"Still no."}"#)
        }

        do {
            let _: Pong = try await client(tokens: tokens).get("accounts/me")
            XCTFail("a request refused twice must fail rather than loop")
        } catch {
            XCTAssertEqual(error as? APIClient.Failure, .unauthorized("Still no."))
        }

        XCTAssertEqual(StubTransport.count(of: "/api/v1/sessions/refresh"), 1,
                       "one refresh, however many 401s came back")
        XCTAssertEqual(StubTransport.paths.count, 3)
    }

    /// Two screens, both refused, both refreshing: the second would present a
    /// token the first has already revoked, and the person would be signed out
    /// in the middle of a working session.
    func testTwoConcurrentRefusalsSpendTheRefreshTokenOnce() async throws {
        let tokens = TokenStore(storage: InMemoryRefreshTokenStorage())
        await tokens.store(.init(accessToken: "access-1", refreshToken: "refresh-1"))
        let client = client(tokens: tokens)

        StubTransport.respond { request in
            if request.url?.path.hasSuffix("sessions/refresh") == true {
                // Slow, so the second caller is inside the window rather than
                // after it. The real exchange is a round trip and a password
                // hash lookup, so this is the realistic case, not the corner.
                Thread.sleep(forTimeInterval: 0.08)
                return (200, #"{"access_token":"access-2","refresh_token":"refresh-2"}"#)
            }
            if request.value(forHTTPHeaderField: "Authorization") == "Bearer access-2" {
                return (200, #"{"ok":true}"#)
            }
            return (401, #"{"code":"unauthorized","message":"Session expired."}"#)
        }

        async let first: Pong = client.get("accounts/me")
        async let second: Pong = client.get("drivers/7")
        let results = try await [first, second]

        XCTAssertEqual(results, [Pong(ok: true), Pong(ok: true)],
                       "both screens get their answer")
        XCTAssertEqual(StubTransport.count(of: "/api/v1/sessions/refresh"), 1,
                       "and the refresh token was spent exactly once")
        let refreshes = await tokens.refreshCount
        XCTAssertEqual(refreshes, 1)
    }

    /// A refresh the service refuses is the end of the session. The stored
    /// token goes, because it is worth nothing, and whoever is watching is
    /// told so the app can show sign-in rather than failing every request from
    /// then on.
    func testARefusedRefreshSignsTheUserOut() async throws {
        let storage = InMemoryRefreshTokenStorage()
        let tokens = TokenStore(storage: storage)
        await tokens.store(.init(accessToken: "access-1", refreshToken: "refresh-1"))

        let ended = Counter()
        await tokens.onSessionEnded { await ended.increment() }

        StubTransport.respond { _ in
            (401, #"{"code":"unauthorized","message":"Session expired."}"#)
        }

        do {
            let _: Pong = try await client(tokens: tokens).get("accounts/me")
            XCTFail("the request cannot succeed once the session is gone")
        } catch {
            XCTAssertEqual(error as? APIClient.Failure,
                           .unauthorized(TokenStore.sessionEndedMessage))
        }

        XCTAssertNil(storage.read(), "a rejected refresh token is not kept")
        let endings = await ended.value
        XCTAssertEqual(endings, 1)
        XCTAssertEqual(StubTransport.count(of: "/api/v1/sessions/refresh"), 1)
    }

    // MARK: Status mapping

    /// The statuses the contract adds, each carrying the service's own
    /// sentence. The app shows these verbatim, so losing the message here
    /// would quietly replace every account error with generic copy.
    func testTheNewStatusesCarryTheServicesMessage() async {
        let cases: [(Int, APIClient.Failure)] = [
            (401, .unauthorized("That email and password do not match.")),
            (409, .conflict("That email and password do not match.")),
            (429, .rateLimited("That email and password do not match.")),
            (422, .validation("That email and password do not match.")),
        ]

        for (status, expected) in cases {
            StubTransport.respond { _ in
                (status, #"{"code":"x","message":"That email and password do not match."}"#)
            }

            do {
                let _: Pong = try await client(tokens: nil).get("ping")
                XCTFail("\(status) is not a success")
            } catch {
                XCTAssertEqual(error as? APIClient.Failure, expected)
            }
            StubTransport.reset()
        }
    }
}

/// A `URLProtocol` that answers from a closure and records what it was asked.
///
/// Static state because `URLSession` instantiates these itself, so there is
/// nowhere to inject anything. A lock rather than an actor because
/// `startLoading()` is not async and cannot await one.
final class StubTransport: URLProtocol {

    typealias Responder = (URLRequest) -> (status: Int, body: String)

    private static let lock = NSLock()
    private static var responder: Responder?
    private static var requested: [String] = []

    static func respond(_ responder: @escaping Responder) {
        lock.lock(); defer { lock.unlock() }
        self.responder = responder
        requested = []
    }

    static func reset() {
        lock.lock(); defer { lock.unlock() }
        responder = nil
        requested = []
    }

    /// Every path asked for, in the order the requests were made.
    static var paths: [String] {
        lock.lock(); defer { lock.unlock() }
        return requested
    }

    static func count(of path: String) -> Int {
        paths.filter { $0 == path }.count
    }

    override class func canInit(with request: URLRequest) -> Bool { true }

    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        Self.lock.lock()
        let responder = Self.responder
        Self.requested.append(request.url?.path ?? "")
        Self.lock.unlock()

        guard let responder else {
            client?.urlProtocol(self, didFailWithError: URLError(.unsupportedURL))
            return
        }

        let (status, body) = responder(request)
        let response = HTTPURLResponse(
            url: request.url!,
            statusCode: status,
            httpVersion: "HTTP/1.1",
            headerFields: ["Content-Type": "application/json"])!

        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
