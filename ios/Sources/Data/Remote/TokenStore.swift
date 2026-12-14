import Foundation

/// Where a session is kept, and the one place a refresh can happen.
///
/// Two rules out of `AUTH_CONTRACT.md` are enforced here rather than trusted
/// to callers:
///
/// 1. **The access token never leaves memory.** It lasts an hour, so writing it
///    down buys a session that would have had to be refreshed anyway, at the
///    cost of a second secret at rest.
/// 2. **The refresh token goes to the Keychain**, never `UserDefaults`.
///    `UserDefaults` is a plist in the app container: readable from a file
///    backup, from any process that can reach the container, and from the
///    simulator's filesystem with no tooling at all. The Keychain costs a
///    handful of `SecItem` calls and an awkward test story — see
///    `KeychainRefreshTokenStorage` — which is the whole of the price.
///
/// This is also the serialisation point for refreshing. The service rotates
/// the refresh token on every use and revokes the one presented, so two
/// concurrent refreshes mean the second presents a token the first already
/// spent: it is refused, and the person is signed out in the middle of a
/// working session. Making this an `actor` is not enough on its own, because
/// an actor is re-entrant across `await` — so an in-flight `Task` is held and
/// the second caller awaits that same task rather than starting another.
public actor TokenStore {

    /// What the service hands back from sign-up, sign-in and refresh.
    public struct Session: Equatable {
        public let accessToken: String
        public let refreshToken: String
        public let expiresAt: Date?

        public init(accessToken: String, refreshToken: String, expiresAt: Date? = nil) {
            self.accessToken = accessToken
            self.refreshToken = refreshToken
            self.expiresAt = expiresAt
        }
    }

    /// Exchanges a refresh token for a new session.
    ///
    /// Passed in at the point of use rather than stored on this type. Storing
    /// it would mean setting it after construction — the client that makes the
    /// call is the one that holds this store — and a refresh arriving in the
    /// window before it was set would sign somebody out for no reason. A
    /// parameter cannot be unset.
    public typealias Refresher = @Sendable (String) async throws -> Session

    private let storage: RefreshTokenStorage

    /// In memory only, and gone when the process is.
    private var accessToken: String?
    private var expiresAt: Date?

    private var sessionEnded: (@Sendable () async -> Void)?

    /// The refresh currently running, if any. The reason this type exists.
    private var inFlight: Task<Session, Error>?

    /// Counts completed refreshes, so a test can assert that two concurrent
    /// `401`s produced exactly one. Deliberately not the number of *callers*:
    /// the point being measured is how many times the service was asked.
    public private(set) var refreshCount: Int = 0

    public init(storage: RefreshTokenStorage) {
        self.storage = storage
    }

    // MARK: Wiring

    public func onSessionEnded(_ handler: @escaping @Sendable () async -> Void) {
        sessionEnded = handler
    }

    // MARK: State

    public var currentAccessToken: String? { accessToken }

    public var hasStoredSession: Bool { storage.read() != nil }

    /// The refresh token, for the one caller that has to put it in a request
    /// body: sign-out names the session it is ending. Nothing else should read
    /// this, and nothing else does.
    public var storedRefreshToken: String? { storage.read() }

    public func store(_ session: Session) {
        accessToken = session.accessToken
        expiresAt = session.expiresAt
        storage.write(session.refreshToken)
    }

    /// Forgets both halves. Called on sign-out and whenever a refresh is
    /// refused: a refresh token the service has rejected is worth nothing and
    /// keeping it only guarantees the next request fails the same way.
    public func clear() {
        accessToken = nil
        expiresAt = nil
        storage.clear()
    }

    // MARK: Refreshing

    /// Returns an access token that is not the one the caller just had
    /// rejected, refreshing at most once however many callers arrive.
    ///
    /// - Parameter rejected: the access token the caller sent and got a `401`
    ///   for, or nil when it had none. If the stored token has already moved
    ///   on, somebody else's refresh landed first and the caller simply gets
    ///   the new one — this is the case that keeps a burst of `401`s from
    ///   becoming a burst of refreshes once the in-flight task has finished.
    /// - Throws: `APIClient.Failure.unauthorized` when there is nothing to
    ///   present or the service refuses it. The session is ended first, so a
    ///   caller that sees this error can be sure the app is no longer
    ///   pretending to be signed in.
    public func refreshedToken(
        replacing rejected: String?,
        using refresher: @escaping Refresher
    ) async throws -> String {
        if let current = accessToken, current != rejected {
            return current
        }

        if let inFlight {
            // Someone is already asking. Wait for their answer rather than
            // spending a refresh token that their request is about to revoke.
            // The refresher passed in here is simply dropped: one exchange is
            // happening and this caller wants its result, not another.
            return try await inFlight.value.accessToken
        }

        guard let presented = storage.read() else {
            await endSession()
            throw APIClient.Failure.unauthorized(Self.sessionEndedMessage)
        }

        let task = Task<Session, Error> { try await refresher(presented) }
        inFlight = task
        defer { inFlight = nil }

        do {
            let session = try await task.value
            store(session)
            refreshCount += 1
            return session.accessToken
        } catch {
            // One refresh, then sign out. Retrying would present a token the
            // service has already said no to, and a loop of those is how a
            // client gets itself rate-limited out of its own account.
            await endSession()
            throw APIClient.Failure.unauthorized(Self.sessionEndedMessage)
        }
    }

    /// Clears the session and tells whoever is listening, once.
    private func endSession() async {
        clear()
        await sessionEnded?()
    }

    static let sessionEndedMessage = "Your session has ended. Sign in again to continue."
}

/// Where the refresh token is written.
///
/// A protocol with a synchronous shape because `SecItem` is synchronous, and
/// because a test needs a substitute that is not the Keychain. `TokenStore`
/// is the actor, so implementations do not need to be thread-safe on their own
/// account — only reachable from one.
/// Not declared `Sendable`: Swift 5.7 has no way to express "safe because the
/// only reference to it is held by an actor" short of `@unchecked`, and an
/// `@unchecked Sendable` here would be a claim nobody checks. The actor is the
/// guarantee.
public protocol RefreshTokenStorage: AnyObject {
    func read() -> String?
    func write(_ token: String)
    func clear()
}

/// A refresh token held in memory, for tests and previews.
///
/// Not an alternative to the Keychain in a shipping build: it forgets the
/// session when the process ends, which is precisely what the Keychain exists
/// to avoid. It is here so the serialisation behaviour above can be tested
/// without a signed app.
public final class InMemoryRefreshTokenStorage: RefreshTokenStorage {

    /// A lock rather than nothing, because a test may hand the same instance
    /// to the store and then read it from the test's own thread to assert what
    /// was written.
    private let lock = NSLock()
    private var token: String?

    public init(token: String? = nil) {
        self.token = token
    }

    public func read() -> String? {
        lock.lock(); defer { lock.unlock() }
        return token
    }

    public func write(_ token: String) {
        lock.lock(); defer { lock.unlock() }
        self.token = token
    }

    public func clear() {
        lock.lock(); defer { lock.unlock() }
        token = nil
    }
}
