import Foundation

/// Fetches the weighting so screens can explain a score without hardcoding it.
public struct LoadScoringModelUseCase {

    private let repository: DriverRepository

    public init(repository: DriverRepository) {
        self.repository = repository
    }

    /// Falls back to the last published layout when the service is
    /// unreachable, so the band scale still draws.
    public func callAsFunction() async -> ScoringModel {
        (try? await repository.scoringModel()) ?? .fallback
    }
}
