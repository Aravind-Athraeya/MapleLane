import Foundation

/// Assembles everything Drive mode needs in one call.
///
/// This use case used to fan out to two repositories, find the nearest
/// hotspot, and let `DriveSituation` apply the priority rule. All of that is
/// one request now: the service decides which advisory wins and groups the
/// traffic into lanes, because a screen glanced at from behind a wheel should
/// not be doing arithmetic.
///
/// - Throws: when the service cannot be reached. Drive mode shows
///   `Advisory.unavailable` rather than inventing a reassuring "road clear",
///   which would be the single most dangerous thing this app could get wrong.
public struct LoadDriveSituationUseCase {

    private let repository: DriveSituationRepository

    public init(repository: DriveSituationRepository) {
        self.repository = repository
    }

    public func callAsFunction(at coordinate: Coordinate) async throws -> DriveSituation {
        try await repository.situation(at: coordinate)
    }
}
