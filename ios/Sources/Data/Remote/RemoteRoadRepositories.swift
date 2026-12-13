import Foundation

/// Collision history, served by the backend.
///
/// The hotspots arrive already ordered most dangerous first and already
/// carrying their severity and peak window, so this type does no work beyond
/// decoding. That is the point: the ordering and the thresholds are product
/// decisions, and product decisions now live in one place.
public actor RemoteCollisionDataRepository: CollisionDataRepository {

    private let client: APIClient

    public init(client: APIClient) {
        self.client = client
    }

    public func allHotspots() async -> [CollisionHotspot] {
        do {
            let dtos: [API.HotspotDTO] = try await client.get("hotspots")
            return dtos.map(\.domain)
        } catch {
            return []
        }
    }

    public func hotspots(
        near coordinate: Coordinate,
        radiusMetres: Double
    ) async -> [CollisionHotspot] {
        do {
            let dtos: [API.HotspotDTO] = try await client.get(
                "hotspots/near",
                query: [
                    URLQueryItem(name: "lat", value: String(coordinate.latitude)),
                    URLQueryItem(name: "lon", value: String(coordinate.longitude)),
                    URLQueryItem(name: "radius_m", value: String(Int(radiusMetres)))
                ]
            )
            return dtos.map(\.domain)
        } catch {
            return []
        }
    }
}

/// The other Maple Lane drivers around you.
///
/// Returns `NearbyDriver`, so this implementation has no access to anyone
/// else's road score — and now, neither does the wire it reads from. When the
/// in-memory version said "when this becomes a live server client, that
/// property of the port is what keeps the privacy model intact across the
/// wire", this is the client it meant.
public actor RemoteNearbyDriverRepository: NearbyDriverRepository {

    private let client: APIClient

    /// Your own id, so you are not shown to yourself as nearby traffic.
    ///
    /// **Not wired up yet, and harmless until it is.** Nothing in the app
    /// broadcasts a position, so your driver has no row in `driver_positions`
    /// and cannot come back in this list. The parameter exists because the
    /// service already supports and tests `exclude_id`; the day the app starts
    /// broadcasting, `AppDependencies` has to start passing it, and this
    /// comment is the reminder.
    private var excludeID: String?

    public init(client: APIClient, excludeID: String? = nil) {
        self.client = client
        self.excludeID = excludeID
    }

    public func setExcludeID(_ id: String?) {
        excludeID = id
    }

    public func drivers(
        near coordinate: Coordinate,
        radiusMetres: Double
    ) async -> [NearbyDriver] {
        var query = [
            URLQueryItem(name: "lat", value: String(coordinate.latitude)),
            URLQueryItem(name: "lon", value: String(coordinate.longitude)),
            URLQueryItem(name: "radius_m", value: String(Int(radiusMetres)))
        ]
        if let excludeID {
            query.append(URLQueryItem(name: "exclude_id", value: excludeID))
        }

        do {
            let dtos: [API.NearbyDriverDTO] = try await client.get(
                "nearby-drivers", query: query
            )
            return dtos.map(\.domain)
        } catch {
            return []
        }
    }
}

/// Drive mode, assembled by the service.
///
/// One request, one answer, including which advisory wins and how the traffic
/// groups into lanes. The use case that used to fan out to two repositories
/// and apply the priority rule is now a single call.
public protocol DriveSituationRepository {
    func situation(at coordinate: Coordinate) async throws -> DriveSituation
}

public actor RemoteDriveSituationRepository: DriveSituationRepository {

    private let client: APIClient
    /// See the note on `RemoteNearbyDriverRepository.excludeID`: not wired up
    /// yet, because nothing broadcasts a position.
    private var excludeID: String?

    public init(client: APIClient, excludeID: String? = nil) {
        self.client = client
        self.excludeID = excludeID
    }

    public func setExcludeID(_ id: String?) {
        excludeID = id
    }

    public func situation(at coordinate: Coordinate) async throws -> DriveSituation {
        var query = [
            URLQueryItem(name: "lat", value: String(coordinate.latitude)),
            URLQueryItem(name: "lon", value: String(coordinate.longitude))
        ]
        if let excludeID {
            query.append(URLQueryItem(name: "exclude_id", value: excludeID))
        }

        let dto: API.DriveSituationDTO = try await client.get("drive-situation", query: query)
        return dto.domain
    }
}
