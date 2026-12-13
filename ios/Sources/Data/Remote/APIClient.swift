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

    public init(baseURL: URL, session: URLSession = .shared) {
        self.baseURL = baseURL
        self.session = session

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

    private func data(for request: URLRequest) async throws -> Data {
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

        case 404:
            throw Failure.notFound

        case 422:
            // The service explains validation failures in a sentence meant for
            // a driver. Pass it through rather than inventing our own copy.
            throw Failure.validation(Self.message(from: payload, decoder: decoder))

        default:
            throw Failure.server(status: http.statusCode)
        }
    }

    private static func message(from payload: Data, decoder: JSONDecoder) -> String {
        struct ErrorEnvelope: Decodable {
            let code: String
            let message: String
        }
        guard let envelope = try? decoder.decode(ErrorEnvelope.self, from: payload) else {
            return "Those answers do not describe a real driver."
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
