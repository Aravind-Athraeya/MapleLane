import Foundation

public protocol SafetyAlertRepository {
    func allAlerts() async -> [SafetyAlert]
}
