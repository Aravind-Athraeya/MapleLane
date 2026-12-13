import Foundation

/// Scores a history without saving it.
///
/// Profile shows the number moving as the driver answers. That used to be
/// local arithmetic. With the scoring model server-side, the alternative was
/// showing no number until Save, which is a worse screen — so the service
/// offers the same calculation without the side effect.
public struct PreviewScoreUseCase {

    private let repository: DriverRepository

    public init(repository: DriverRepository) {
        self.repository = repository
    }

    /// - Throws: when the service cannot be reached.
    public func callAsFunction(history: DrivingHistory) async throws -> RoadScore {
        try await repository.previewScore(history: history)
    }
}
