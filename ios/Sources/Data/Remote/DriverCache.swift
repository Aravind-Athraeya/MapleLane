import Foundation

/// Remembers the last profile the service returned.
///
/// The app does not compute scores any more, so without this a bad connection
/// would mean an empty Profile tab. Caching the server's last answer keeps a
/// single source of truth — the number still only ever comes from the service —
/// while giving the screen something honest to show, labelled as cached.
///
/// It is a protocol so tests can substitute an in-memory one.
public protocol DriverCache {
    func savedDriverID() -> String?
    func cachedDriver() -> Driver?
    func save(_ driver: Driver)
    func clear()
}

/// The default: `UserDefaults`, which also finally makes the profile survive a
/// relaunch. "Nothing persists" was a listed limitation of v0.2.0.
public struct UserDefaultsDriverCache: DriverCache {

    private enum Key {
        static let driverID = "ca.maplelane.driverID"
        static let driver = "ca.maplelane.cachedDriver"
    }

    private let defaults: UserDefaults

    public init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
    }

    public func savedDriverID() -> String? {
        defaults.string(forKey: Key.driverID)
    }

    public func cachedDriver() -> Driver? {
        guard let data = defaults.data(forKey: Key.driver) else { return nil }
        guard let stored = try? JSONDecoder().decode(StoredDriver.self, from: data) else {
            return nil
        }
        return stored.driver
    }

    public func save(_ driver: Driver) {
        defaults.set(driver.id, forKey: Key.driverID)
        if let data = try? JSONEncoder().encode(StoredDriver(driver: driver)) {
            defaults.set(data, forKey: Key.driver)
        }
    }

    public func clear() {
        defaults.removeObject(forKey: Key.driverID)
        defaults.removeObject(forKey: Key.driver)
    }
}

/// A `Codable` mirror of `Driver`.
///
/// The Domain types are not `Codable` on purpose — the Domain should not know
/// that a wire format or a cache file exists — so the translation lives here,
/// next to the thing doing the storing.
private struct StoredDriver: Codable {

    let id: String
    let yearsLicensed: Int
    let licenceClass: String
    let atFaultCollisions: Int
    let insuranceClaims: Int
    let scoreValue: Int
    let band: String
    let bandDisplayName: String
    let bandGuidance: String
    let contributions: [StoredContribution]
    let joinedAt: Date

    struct StoredContribution: Codable {
        let label: String
        let points: Int
        let maximum: Int
        let fraction: Double
    }

    init(driver: Driver) {
        self.id = driver.id
        self.yearsLicensed = driver.history.yearsLicensed
        self.licenceClass = driver.history.licenceClass.rawValue
        self.atFaultCollisions = driver.history.atFaultCollisions
        self.insuranceClaims = driver.history.insuranceClaims
        self.scoreValue = driver.score.value
        self.band = driver.score.band.rawValue
        self.bandDisplayName = driver.score.bandDisplayName
        self.bandGuidance = driver.score.bandGuidance
        self.contributions = driver.score.contributions.map {
            StoredContribution(
                label: $0.label, points: $0.points,
                maximum: $0.maximum, fraction: $0.fraction
            )
        }
        self.joinedAt = driver.joinedAt
    }

    var driver: Driver? {
        guard
            let licence = LicenceClass(rawValue: licenceClass),
            let history = try? DrivingHistory(
                yearsLicensed: yearsLicensed,
                licenceClass: licence,
                atFaultCollisions: atFaultCollisions,
                insuranceClaims: insuranceClaims
            )
        else { return nil }

        return Driver(
            id: id,
            history: history,
            score: RoadScore(
                value: scoreValue,
                band: ExperienceBand(rawValue: band) ?? .learning,
                bandDisplayName: bandDisplayName,
                bandGuidance: bandGuidance,
                contributions: contributions.map {
                    RoadScore.Contribution(
                        label: $0.label, points: $0.points,
                        maximum: $0.maximum, fraction: $0.fraction
                    )
                }
            ),
            joinedAt: joinedAt
        )
    }
}

/// For tests and previews.
public final class InMemoryDriverCache: DriverCache {

    private var stored: Driver?

    public init(seed: Driver? = nil) {
        self.stored = seed
    }

    public func savedDriverID() -> String? { stored?.id }
    public func cachedDriver() -> Driver? { stored }
    public func save(_ driver: Driver) { stored = driver }
    public func clear() { stored = nil }
}
