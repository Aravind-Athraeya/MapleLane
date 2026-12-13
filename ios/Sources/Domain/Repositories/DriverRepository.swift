import Foundation

/// Your own profile.
///
/// `save(history:)` takes a history and returns a `Driver`, because the score
/// on that driver is the service's to assign. There is deliberately no
/// `save(_ driver:)`: this app has no scoring model, so it has no business
/// authoring a score and sending one back.
public protocol DriverRepository {
    func currentDriver() async -> Driver?

    /// The current driver plus whether that answer came from the cache rather
    /// than the network, so a screen can label a stale score honestly.
    func currentDriverWithFreshness() async -> (driver: Driver?, isCached: Bool)

    /// - Returns: the driver as the service computed them, score included.
    /// - Throws: `APIClient.Failure.validation` when the answers are rejected.
    @discardableResult
    func save(history: DrivingHistory) async throws -> Driver

    /// Scores a history without storing it, so a form can show a live number.
    ///
    /// - Throws: when the service cannot be reached. There is no local
    ///   fallback on purpose: a number this app invented would look identical
    ///   on screen to one the service stands behind.
    func previewScore(history: DrivingHistory) async throws -> RoadScore

    /// The weighting currently in use, so a screen can draw the band scale
    /// and explain the number without hardcoding either.
    func scoringModel() async throws -> ScoringModel

    func clear() async
}
