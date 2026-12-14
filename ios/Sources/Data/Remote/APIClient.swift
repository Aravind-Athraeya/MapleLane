import Foundation

/// The one place this app talks HTTP.
///
/// Everything above it sees repository protocols, exactly as before. This is
/// the type the Domain's ports were always waiting for: `ARCHITECTURE.md` said
/// replacing in-memory storage with a live server "means writing types that
/// conform to existing protocols", and this file is that claim being cashed in.
public actor APIClient {

    public enum Failure: Error, Equatable {
        /// The server said no, and said why in a way worth showing a driver.
        case validation(String)
        case notFound
        /// Wrong credentials, or a session that is no longer good. Carries the
        /// service's own sentence: for sign-in that is one message covering a
        /// wrong address *and* a wrong password, because telling the two apart
        /// tells a guesser which half to keep.
        case unauthorized(String)
        /// The thing already exists, or belongs to somebody else: a registered
        /// email, a driver already linked.
        case conflict(String)
        /// Too many failures. The service locks an account for 15 minutes
        /// after ten, and a correct password during the lock still fails.
        case rateLimited(String)
        /// Any other non-2xx, with the status for the log.
        case server(status: Int)
        /// Could not reach the server at all.
        case unreachable
        /// Reached it, could not understand it.
        case decoding(String)
    }

    private let baseURL: URL
    private let session: URLSession
    private let decoder: JSONDecoder
    private let encoder: JSONEncoder

    /// The session, when this deployment has accounts. Nil when it does not —
    /// see `AuthMode`: with `MAPLELANE_AUTH_MODE=off` the service wants no
    /// `Authorization` header, so there is nothing to attach and nothing to
    /// refresh, and every request below behaves exactly as it did before
    /// accounts existed.
    private var tokens: TokenStore?

    public init(baseURL: URL, session: URLSession = .shared, tokens: TokenStore? = nil) {
        self.baseURL = baseURL
        self.session = session
        self.tokens = tokens

        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        decoder.dateDecodingStrategy = .iso8601
        self.decoder = decoder

        let encoder = JSONEncoder()
        encoder.keyEncodingStrategy = .convertToSnakeCase
        self.encoder = encoder
    }

    // MARK: Requests

    public func get<Response: Decodable>(
        _ path: String,
        query: [URLQueryItem] = [],
        as type: Response.Type = Response.self
    ) async throws -> Response {
        try await send(request(method: "GET", path: path, query: query))
    }

    public func post<Body: Encodable, Response: Decodable>(
        _ path: String,
        body: Body,
        as type: Response.Type = Response.self
    ) async throws -> Response {
        var request = request(method: "POST", path: path)
        request.httpBody = try encoder.encode(body)
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        return try await send(request)
    }

    public func put<Body: Encodable, Response: Decodable>(
        _ path: String,
        body: Body,
        as type: Response.Type = Response.self
    ) async throws -> Response {
        var request = request(method: "PUT", path: path)
        request.httpBody = try encoder.encode(body)
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        return try await send(request)
    }

    /// For endpoints that accept a body and return 204.
    public func putNoContent<Body: Encodable>(_ path: String, body: Body) async throws {
        var request = request(method: "PUT", path: path)
        request.httpBody = try encoder.encode(body)
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        _ = try await data(for: request)
    }

    /// For endpoints that return 204 and no body.
    public func delete(_ path: String) async throws {
        _ = try await data(for: request(method: "DELETE", path: path))
    }

    /// `DELETE` with a body. The contract's sign-out takes one: a token to
    /// revoke, or nothing at all to revoke every session the account has.
    public func delete<Body: Encodable>(_ path: String, body: Body) async throws {
        var request = request(method: "DELETE", path: path)
        request.httpBody = try encoder.encode(body)
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        _ = try await data(for: request)
    }

    // MARK: Authentication

    /// Hands this client the session store, after construction.
    ///
    /// Late because the two know about each other: the client needs the store
    /// to attach a token, and the store needs the client to exchange one. The
    /// alternative — a separate client used only for refreshing — means two
    /// base URLs and two `URLSession`s to keep in step, which is a worse
    /// coupling than this one line.
    public func attach(tokens: TokenStore) {
        self.tokens = tokens
    }

    /// Exchanges a refresh token for a new session.
    ///
    /// The endpoint lives here, on the client, rather than in the auth
    /// repository, because two callers need it — the repository's explicit
    /// `refresh()` and this client's automatic retry — and two copies of one
    /// endpoint is how the two come to disagree. It is `public` so
    /// `TokenStore` can be handed it as a closure at the point of use.
    public func refreshSession(presenting refreshToken: String) async throws -> TokenStore.Session {
        let dto: SessionDTO = try await postUnauthenticated(
            "sessions/refresh",
            body: RefreshPayload(refreshToken: refreshToken))
        return dto.session
    }

    /// A request that deliberately carries no `Authorization` header and is
    /// never retried. Sign-up, sign-in and refresh itself use it: refreshing
    /// through the retrying path would be a request that, on a `401`, tried to
    /// refresh in order to refresh.
    public func postUnauthenticated<Body: Encodable, Response: Decodable>(
        _ path: String,
        body: Body,
        as type: Response.Type = Response.self
    ) async throws -> Response {
        var request = request(method: "POST", path: path)
        request.httpBody = try encoder.encode(body)
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")

        let payload = try await perform(request)
        do {
            return try decoder.decode(Response.self, from: payload)
        } catch {
            throw Failure.decoding("\(Response.self): \(error)")
        }
    }

    // MARK: Plumbing

    private func request(
        method: String,
        path: String,
        query: [URLQueryItem] = []
    ) -> URLRequest {
        var components = URLComponents(
            url: baseURL.appendingPathComponent(path),
            resolvingAgainstBaseURL: false
        )
        if !query.isEmpty {
            components?.queryItems = query
        }

        var request = URLRequest(url: components?.url ?? baseURL)
        request.httpMethod = method
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        request.timeoutInterval = 10
        return request
    }

    private func send<Response: Decodable>(_ request: URLRequest) async throws -> Response {
        let payload = try await data(for: request)
        do {
            return try decoder.decode(Response.self, from: payload)
        } catch {
            throw Failure.decoding("\(Response.self): \(error)")
        }
    }

    /// Sends a request with the current access token attached, and on a `401`
    /// refreshes **once** before trying again.
    ///
    /// The structure is the whole safety argument, so it is worth stating:
    /// the retry calls `perform` directly rather than calling back into this
    /// method, so there is no path on which a second `401` produces a second
    /// refresh. One refresh, one retry, and after that the `401` stands and
    /// `TokenStore` has already ended the session.
    ///
    /// Two concurrent `401`s are handled a layer down, in `TokenStore`, not
    /// here: this method can be running many times over on the same actor,
    /// because an actor yields at every `await`.
    private func data(for request: URLRequest) async throws -> Data {
        // Read the token once and remember it. On the way back it is what tells
        // `TokenStore` whether the session it holds has already moved past the
        // one this request was refused for.
        let presented = await tokens?.currentAccessToken

        var attempt = request
        if let presented {
            attempt.setValue("Bearer \(presented)", forHTTPHeaderField: "Authorization")
        }

        do {
            return try await perform(attempt)
        } catch Failure.unauthorized(let message) {
            guard let tokens else { throw Failure.unauthorized(message) }

            let fresh = try await tokens.refreshedToken(replacing: presented) { presentedRefresh in
                try await self.refreshSession(presenting: presentedRefresh)
            }
            var retry = request
            retry.setValue("Bearer \(fresh)", forHTTPHeaderField: "Authorization")
            return try await perform(retry)
        }
    }

    /// One round trip, and the status mapping. No retrying, no token.
    private func perform(_ request: URLRequest) async throws -> Data {
        let payload: Data
        let response: URLResponse
        do {
            (payload, response) = try await session.data(for: request)
        } catch {
            throw Failure.unreachable
        }

        guard let http = response as? HTTPURLResponse else {
            throw Failure.server(status: -1)
        }

        switch http.statusCode {
        case 200...299:
            return payload

        case 401:
            throw Failure.unauthorized(
                Self.message(from: payload, decoder: decoder,
                             fallback: TokenStore.sessionEndedMessage))

        case 404:
            throw Failure.notFound

        case 409:
            throw Failure.conflict(
                Self.message(from: payload, decoder: decoder,
                             fallback: "That is already taken."))

        case 422:
            // The service explains validation failures in a sentence meant for
            // a driver. Pass it through rather than inventing our own copy.
            throw Failure.validation(Self.message(from: payload, decoder: decoder))

        case 429:
            throw Failure.rateLimited(
                Self.message(from: payload, decoder: decoder,
                             fallback: "Too many attempts. Try again in a few minutes."))

        default:
            throw Failure.server(status: http.statusCode)
        }
    }

    private static func message(
        from payload: Data,
        decoder: JSONDecoder,
        fallback: String = "Those answers do not describe a real driver."
    ) -> String {
        struct ErrorEnvelope: Decodable {
            let code: String
            let message: String
        }
        guard let envelope = try? decoder.decode(ErrorEnvelope.self, from: payload),
              !envelope.message.isEmpty
        else {
            return fallback
        }
        return envelope.message
    }
}

public extension APIClient {
    /// Where the service lives during development.
    ///
    /// The simulator shares the Mac's network stack, so localhost is the Mac.
    /// On a device this has to become the Mac's LAN address, which is one more
    /// reason it is a single constant and not sprinkled through the app.
    static let localBaseURL = URL(string: "http://localhost:8080/api/v1")!

    static func local() -> APIClient {
        APIClient(baseURL: localBaseURL)
    }
}
