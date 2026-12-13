import Foundation

public protocol DriverRepository {
    func currentDriver() async -> Driver?
    func save(_ driver: Driver) async
    func clear() async
}
