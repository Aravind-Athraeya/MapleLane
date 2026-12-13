import Foundation

/// The driver profile, held by the service.
///
/// Conforms to the same `DriverRepository` the in-memory store did. Nothing
/// above this file changed to accommodate it, which is the dependency rule
/// paying for itself.
public actor RemoteDriverRepository: DriverRepository {

    private let client: APIClient
    private let cache: DriverCache

    /// The service assigns the id; this remembers which driver we are between
    /// launches. Without it, every launch would look like a new driver.
    private var currentID: String?

    public init(client: APIClient, cache: DriverCache = UserDefaultsDriverCache()) {
        self.client = client
        self.cache = cache
        self.currentID = cache.savedDriverID()
    }

    public func currentDriver() async -> Driver? {
        guard let id = currentID else { return nil }

        do {
            let dto: API.DriverDTO = try await client.get("drivers/\(id)")
            let driver = try dto.domain()
            cache.save(driver)
            return driver
        } catch APIClient.Failure.notFound {
            // The service forgot us — a reset database during development, or
            // a profile cleared on another device. Forget the id rather than
            // retrying it forever.
            cache.clear()
            currentID = nil
            return nil
        } catch {
            // Unreachable, or something we could not parse. Fall back to the
            // last score the server gave us rather than showing nothing.
            return cache.cachedDriver()
        }
    }

    /// The last known profile and whether it came from the network.
    ///
    /// Profile uses this to label a cached score honestly instead of
    /// presenting a stale number as current.
    public func currentDriverWithFreshness() async -> (driver: Driver?, isCached: Bool) {
        guard let id = currentID else { return (nil, false) }

        do {
            let dto: API.DriverDTO = try await client.get("drivers/\(id)")
            let driver = try dto.domain()
            cache.save(driver)
            return (driver, false)
        } catch APIClient.Failure.notFound {
            cache.clear()
            currentID = nil
            return (nil, false)
        } catch {
            return (cache.cachedDriver(), true)
        }
    }

    /// Sends the four answers and returns the driver the service computed.
    ///
    /// - Throws: `APIClient.Failure.validation` when the service rejects the
    ///   answers, carrying the sentence to show.
    public func save(history: DrivingHistory) async throws -> Driver {
        let payload = API.HistoryPayload(
            yearsLicensed: history.yearsLicensed,
            licenceClass: history.licenceClass.rawValue,
            atFaultCollisions: history.atFaultCollisions,
            insuranceClaims: history.insuranceClaims
        )

        let dto: API.DriverDTO
        if let id = currentID {
            // You are the same driver after a birthday: update, keep the id.
            do {
                dto = try await client.put("drivers/\(id)", body: payload)
            } catch APIClient.Failure.notFound {
                // The service lost the profile; create a fresh one rather than
                // failing the save.
                cache.clear()
                currentID = nil
                dto = try await client.post("drivers", body: payload)
            }
        } else {
            dto = try await client.post("drivers", body: payload)
        }

        let driver = try dto.domain()
        currentID = driver.id
        cache.save(driver)
        return driver
    }

    /// Scores a history without storing it.
    public func previewScore(history: DrivingHistory) async throws -> RoadScore {
        let payload = API.HistoryPayload(
            yearsLicensed: history.yearsLicensed,
            licenceClass: history.licenceClass.rawValue,
            atFaultCollisions: history.atFaultCollisions,
            insuranceClaims: history.insuranceClaims
        )
        let dto: API.ScoreDTO = try await client.post("score-preview", body: payload)
        return dto.domain
    }

    /// The weighting currently in use.
    public func scoringModel() async throws -> ScoringModel {
        let dto: API.ScoringModelDTO = try await client.get("scoring-model")
        return dto.domain
    }

    public func clear() async {
        if let id = currentID {
            // Best effort. A failure here must not leave the app believing it
            // still has a profile it has already forgotten locally.
            try? await client.delete("drivers/\(id)")
        }
        cache.clear()
        currentID = nil
    }
}
