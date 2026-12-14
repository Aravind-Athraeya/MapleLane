import Foundation

/// Routes and client configuration, from the service.
public protocol RoutingRepository {
    func routes(from: Coordinate, to: Coordinate) async throws -> [Route]
    func clientConfig() async throws -> ClientConfig
}

public struct RemoteRoutingRepository: RoutingRepository {

    private let client: APIClient

    public init(client: APIClient) {
        self.client = client
    }

    public func routes(from: Coordinate, to: Coordinate) async throws -> [Route] {
        let response: RoutesDTO = try await client.get(
            "routes",
            query: [
                URLQueryItem(name: "from_lat", value: String(from.latitude)),
                URLQueryItem(name: "from_lon", value: String(from.longitude)),
                URLQueryItem(name: "to_lat", value: String(to.latitude)),
                URLQueryItem(name: "to_lon", value: String(to.longitude)),
            ])
        return response.routes.enumerated().map { $0.element.asDomain(id: "\($0.offset)") }
    }

    public func clientConfig() async throws -> ClientConfig {
        // The platform is sent because the answer differs by platform:
        // MapKit exists here and not on Android, so one setting could not
        // serve both apps.
        let response: ClientConfigDTO = try await client.get(
            "client-config",
            query: [URLQueryItem(name: "platform", value: "ios")])
        return ClientConfig(
            mapRenderer: MapRenderer(wireName: response.mapRenderer),
            routingProvider: response.routingProvider,
            routesAreApproximate: response.routesAreApproximate,
            accountsRequired: response.accountsRequired ?? false)
    }
}

// MARK: Wire types

struct ClientConfigDTO: Decodable {
    let mapRenderer: String
    let routingProvider: String
    let routesAreApproximate: Bool
    /// Defaulted, so an older service that does not publish it still decodes.
    let accountsRequired: Bool?
}

struct RoutesDTO: Decodable {
    let routes: [RouteDTO]
}

struct RouteDTO: Decodable {
    let summary: String
    let distanceMetres: Double
    let durationSeconds: Int
    let polyline: String?
    let steps: [StepDTO]
    let hazards: [HazardDTO]


    func asDomain(id: String) -> Route {
        Route(
            id: id,
            summary: summary,
            distanceMetres: distanceMetres,
            duration: TimeInterval(durationSeconds),
            polyline: polyline ?? "",
            steps: steps.enumerated().map { $0.element.asDomain(id: $0.offset) },
            hazards: hazards.enumerated().map { $0.element.asDomain(id: "\(id)-\($0.offset)") })
    }
}

struct StepDTO: Decodable {
    let instruction: String
    let distanceMetres: Double
    let durationSeconds: Int
    let start: CoordinateDTO
    let end: CoordinateDTO


    func asDomain(id: Int) -> RouteStep {
        RouteStep(
            id: id, instruction: instruction, distanceMetres: distanceMetres,
            duration: TimeInterval(durationSeconds),
            start: start.asDomain, end: end.asDomain)
    }
}

struct CoordinateDTO: Decodable {
    let latitude: Double
    let longitude: Double
    var asDomain: Coordinate { Coordinate(latitude: latitude, longitude: longitude) }
}

struct HazardDTO: Decodable {
    let name: String
    let coordinate: CoordinateDTO
    let severity: String
    let severityDisplayName: String
    let distanceAlongRouteMetres: Double
    let inPeakWindow: Bool
    let peakWindowLabel: String?
    let totalCollisions: Int
    let isPlaceholder: Bool


    func asDomain(id: String) -> RouteHazard {
        RouteHazard(
            id: id, name: name, coordinate: coordinate.asDomain, severity: severity,
            severityDisplayName: severityDisplayName,
            distanceAlongRouteMetres: distanceAlongRouteMetres,
            isInPeakWindow: inPeakWindow, peakWindowLabel: peakWindowLabel,
            totalCollisions: totalCollisions, isPlaceholder: isPlaceholder)
    }
}
