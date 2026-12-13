import Foundation

public actor InMemorySafetyAlertRepository: SafetyAlertRepository {

    private var alerts: [SafetyAlert]

    public init(alerts: [SafetyAlert] = SampleData.alerts()) {
        self.alerts = alerts
    }

    public func allAlerts() async -> [SafetyAlert] {
        alerts
    }
}
