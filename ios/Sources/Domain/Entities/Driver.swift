import Foundation

/// You.
///
/// The only place in the app where a road score and a full driving history sit
/// together. Everyone else is a `NearbyDriver`, which deliberately cannot
/// carry either.
///
/// Since v0.3.0 the score is no longer derived here — it arrives from the
/// service alongside the history it was computed from. That removes the last
/// place a client could disagree with the server about what a driver's number
/// is. `id` is the identity the service assigned, so the profile survives a
/// reinstall if that id is kept.
public struct Driver: Identifiable, Equatable {

    public let id: String
    public let history: DrivingHistory
    /// Computed by the backend from `history`. Never recomputed locally: the
    /// app has no scoring model to recompute it with.
    public let score: RoadScore
    public let joinedAt: Date

    public init(id: String, history: DrivingHistory, score: RoadScore, joinedAt: Date) {
        self.id = id
        self.history = history
        self.score = score
        self.joinedAt = joinedAt
    }

    public var band: ExperienceBand { score.band }
}
