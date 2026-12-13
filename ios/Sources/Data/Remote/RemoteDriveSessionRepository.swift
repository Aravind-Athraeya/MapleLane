import Foundation

/// The drive session, held by the service.
///
/// Holds the pseudonym for the length of a drive and throws it away at the
/// end. Deliberately **not** cached to disk: a handle that survived a relaunch
/// would survive longer than the drive it belongs to, which is the property
/// the rotation exists to remove.
public actor RemoteDriveSessionRepository: DriveSessionRepository {

    private let client: APIClient
    /// Reads the driver id the service assigned. The session repository never
    /// stores it, so there is one place that knows both halves and it is the
    /// one that must.
    private let driverID: () async -> String?

    private var session: DriveSession?

    public init(client: APIClient, driverID: @escaping () async -> String?) {
        self.client = client
        self.driverID = driverID
    }

    public var current: DriveSession? {
        get async {
            guard let session, !session.isExpired() else { return nil }
            return session
        }
    }

    public func start(vehicle: Vehicle?) async throws -> DriveSession {
        guard let id = await driverID() else {
            throw APIClient.Failure.validation(
                "Fill in your profile before you start a drive."
            )
        }

        let payload = API.StartSessionPayload(
            driverID: id,
            vehicle: vehicle.map {
                API.VehiclePayload(colour: $0.colour.rawValue, body: $0.body.rawValue)
            }
        )

        let dto: API.SessionDTO = try await client.post("drive-sessions", body: payload)
        let started = dto.domain
        session = started
        return started
    }

    public func broadcast(_ position: DrivePosition) async throws {
        guard let session, !session.isExpired() else {
            throw APIClient.Failure.notFound
        }

        try await client.putNoContent(
            "drive-sessions/\(session.id)/position",
            body: API.BroadcastPayload(
                latitude: position.coordinate.latitude,
                longitude: position.coordinate.longitude,
                lane: position.lane.rawValue,
                relativeDistanceMetres: position.relativeDistanceMetres
            )
        )
    }

    public func end() async {
        guard let session else { return }
        // Best effort. The handle expires on its own, so a failure here
        // delays the rotation rather than defeating it.
        try? await client.delete("drive-sessions/\(session.id)")
        self.session = nil
    }
}
