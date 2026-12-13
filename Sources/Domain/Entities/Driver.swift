import Foundation

/// You.
///
/// The only place in the app where a road score and a full driving history sit
/// together. Everyone else is a `NearbyDriver`, which deliberately cannot carry
/// either.
public struct Driver: Identifiable, Equatable {

    public let id: UUID
    public private(set) var history: DrivingHistory
    public let joinedAt: Date

    public init(id: UUID = UUID(), history: DrivingHistory, joinedAt: Date = Date()) {
        self.id = id
        self.history = history
        self.joinedAt = joinedAt
    }

    /// Derived, never stored. There is no way for a score to drift out of sync
    /// with the history it came from.
    public var score: RoadScore {
        RoadScore(history: history)
    }

    public var band: ExperienceBand {
        score.band
    }

    /// Updating your history is a behaviour of the entity, and it keeps the
    /// same identity — you are the same driver after a birthday.
    public func updating(history newHistory: DrivingHistory) -> Driver {
        Driver(id: id, history: newHistory, joinedAt: joinedAt)
    }
}
