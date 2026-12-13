import Foundation

/// Returns alerts most urgent first, then most recent first.
///
/// That ordering is a product decision, so it belongs here rather than in a
/// SwiftUI `List`. Change it once and every screen agrees.
public struct FetchSafetyAlertsUseCase {

    private let repository: SafetyAlertRepository

    public init(repository: SafetyAlertRepository) {
        self.repository = repository
    }

    public func callAsFunction() async -> [SafetyAlert] {
        let alerts = await repository.allAlerts()
        return alerts.sorted { lhs, rhs in
            if lhs.severity != rhs.severity {
                return lhs.severity > rhs.severity
            }
            return lhs.issuedAt > rhs.issuedAt
        }
    }
}
