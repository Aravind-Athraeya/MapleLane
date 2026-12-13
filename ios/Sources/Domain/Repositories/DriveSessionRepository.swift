import Foundation

/// One drive: the pseudonym other drivers see, and the position broadcast
/// while moving.
///
/// `start` returns a `DriveSession` whose id is **not** your driver id. That
/// separation is the point: the handle is stable for one drive so a car can be
/// addressed at a junction, and retired when the drive ends so the same car
/// cannot be recognised tomorrow.
public protocol DriveSessionRepository {
    /// Mints a pseudonym for this drive.
    ///
    /// - Parameter vehicle: the opt-in descriptor, or nil to appear as
    ///   "the driver on your left".
    func start(vehicle: Vehicle?) async throws -> DriveSession

    /// Records where you are now.
    ///
    /// - Throws: `APIClient.Failure.notFound` when the session has been
    ///   retired, which a caller should treat as "start a new drive".
    func broadcast(_ position: DrivePosition) async throws

    /// Retires the pseudonym and stops the broadcast.
    func end() async

    /// The session currently in progress, if any.
    var current: DriveSession? { get async }
}

/// Where you are, as broadcast to drivers around you.
public struct DrivePosition: Equatable {
    public let coordinate: Coordinate
    public let lane: LanePosition
    /// Your position in traffic relative to an observer. Negative is behind.
    public let relativeDistanceMetres: Double

    public init(
        coordinate: Coordinate,
        lane: LanePosition = .centre,
        relativeDistanceMetres: Double = 0
    ) {
        self.coordinate = coordinate
        self.lane = lane
        self.relativeDistanceMetres = relativeDistanceMetres
    }
}
