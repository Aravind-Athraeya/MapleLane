import Foundation

/// Drives the Profile screen.
///
/// It holds no business rules of its own, and as of v0.3.0 neither does the
/// Domain: the scoring model lives in the backend. Validation is still
/// attempted locally through `DrivingHistory` for instant form feedback, but
/// the service's answer is the one that counts.
@MainActor
public final class ProfileViewModel: ObservableObject {

    @Published public var yearsLicensed: Int = 0 { didSet { scheduleScorePreview() } }
    @Published public var licenceClass: LicenceClass = .g2 { didSet { scheduleScorePreview() } }
    @Published public var atFaultCollisions: Int = 0 { didSet { scheduleScorePreview() } }
    @Published public var insuranceClaims: Int = 0 { didSet { scheduleScorePreview() } }

    @Published public private(set) var savedDriver: Driver?
    @Published public private(set) var errorMessage: String?
    @Published public private(set) var isSaving: Bool = false
    @Published public private(set) var didJustSave: Bool = false

    /// The score for whatever is currently in the form, as computed by the
    /// service. Nil until the first preview lands, or while the form does not
    /// describe a real driver.
    @Published public private(set) var previewScore: RoadScore?

    /// True when `savedDriver` came from the cache rather than the network.
    ///
    /// The screen says so. A stale score presented as current would be a
    /// quieter version of the drift this migration exists to remove.
    @Published public private(set) var isShowingCachedScore: Bool = false

    /// True when the service could not be reached for a live preview.
    @Published public private(set) var isOffline: Bool = false

    /// The weighting the service is currently using, so the band scale is
    /// drawn from the live model rather than from constants in this binary.
    @Published public private(set) var scoringModel: ScoringModel = .fallback

    private let saveDrivingHistory: SaveDrivingHistoryUseCase
    private let loadDriver: LoadDriverUseCase
    private let clearProfile: ClearDriverProfileUseCase
    private let previewScoreUseCase: PreviewScoreUseCase
    private let loadScoringModel: LoadScoringModelUseCase

    private var previewTask: Task<Void, Never>?

    public init(dependencies: AppDependencies) {
        self.saveDrivingHistory = dependencies.saveDrivingHistory
        self.loadDriver = dependencies.loadDriver
        self.clearProfile = dependencies.clearDriverProfile
        self.previewScoreUseCase = dependencies.previewScore
        self.loadScoringModel = dependencies.loadScoringModel
    }

    /// The score to put on screen: the live preview when the service answered,
    /// otherwise the last one it gave us.
    ///
    /// Never a locally computed number — there is no local scoring model. When
    /// both are absent the card simply does not appear, which is the honest
    /// outcome for "we have never managed to ask".
    public var displayedScore: RoadScore? {
        previewScore ?? savedDriver?.score
    }

    /// The breakdown for whichever score is on screen.
    public var previewContributions: [RoadScore.Contribution] {
        displayedScore?.contributions ?? []
    }

    /// True when the number on screen came from the cache rather than this
    /// session's network call, so the screen can say so.
    public var isScoreStale: Bool {
        (isOffline || isShowingCachedScore) && previewScore == nil && savedDriver != nil
    }

    /// Set when the form has been edited but the service could not be reached
    /// to score it, so the number on screen describes the *saved* answers
    /// rather than the ones currently in the form.
    public var staleReason: String? {
        guard isScoreStale else { return nil }
        return hasUnsavedChanges
            ? "Offline. Showing your last saved score, not the answers above."
            : "Offline. Showing your last saved score."
    }

    /// Whether the form describes a driver the service would accept. A local
    /// check only, so the form can disable Save without a round trip.
    public var isFormValid: Bool {
        (try? DrivingHistory(
            yearsLicensed: yearsLicensed,
            licenceClass: licenceClass,
            atFaultCollisions: atFaultCollisions,
            insuranceClaims: insuranceClaims
        )) != nil
    }

    public var hasUnsavedChanges: Bool {
        guard let saved = savedDriver else { return true }
        return saved.history.yearsLicensed != yearsLicensed
            || saved.history.licenceClass != licenceClass
            || saved.history.atFaultCollisions != atFaultCollisions
            || saved.history.insuranceClaims != insuranceClaims
    }

    public func onAppear() async {
        async let model = loadScoringModel()
        scoringModel = await model

        let (driver, isCached) = await loadDriver.withFreshness()
        isShowingCachedScore = isCached

        guard let driver else {
            await refreshScorePreview()
            return
        }

        savedDriver = driver
        // Assigning these fires didSet four times; the preview is debounced, so
        // that collapses into one request.
        yearsLicensed = driver.history.yearsLicensed
        licenceClass = driver.history.licenceClass
        atFaultCollisions = driver.history.atFaultCollisions
        insuranceClaims = driver.history.insuranceClaims
    }

    public func save() async {
        errorMessage = nil
        didJustSave = false
        isSaving = true
        defer { isSaving = false }

        do {
            savedDriver = try await saveDrivingHistory(
                yearsLicensed: yearsLicensed,
                licenceClass: licenceClass,
                atFaultCollisions: atFaultCollisions,
                insuranceClaims: insuranceClaims
            )
            isShowingCachedScore = false
            isOffline = false
            didJustSave = true
        } catch let failure as APIClient.Failure {
            errorMessage = Self.message(for: failure)
        } catch {
            // The domain decides what is wrong; the view model decides how to say it.
            errorMessage = (error as? LocalizedError)?.errorDescription
                ?? "That profile could not be saved."
        }
    }

    public func clear() async {
        await clearProfile()
        savedDriver = nil
        yearsLicensed = 0
        licenceClass = .g2
        atFaultCollisions = 0
        insuranceClaims = 0
        didJustSave = false
        errorMessage = nil
        isShowingCachedScore = false
    }

    // MARK: Score preview

    /// Debounced, because every tap on a stepper would otherwise be a request.
    private func scheduleScorePreview() {
        previewTask?.cancel()
        previewTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 250_000_000)
            guard !Task.isCancelled else { return }
            await self?.refreshScorePreview()
        }
    }

    private func refreshScorePreview() async {
        guard let history = try? DrivingHistory(
            yearsLicensed: yearsLicensed,
            licenceClass: licenceClass,
            atFaultCollisions: atFaultCollisions,
            insuranceClaims: insuranceClaims
        ) else {
            previewScore = nil
            return
        }

        do {
            previewScore = try await previewScoreUseCase(history: history)
            isOffline = false
        } catch {
            // No local fallback by design: a number this app made up would be
            // indistinguishable on screen from one the service stands behind.
            previewScore = nil
            isOffline = true
        }
    }

    private static func message(for failure: APIClient.Failure) -> String {
        switch failure {
        case .validation(let message):
            return message
        case .unreachable:
            return "Could not reach Maple Lane. Your profile was not saved."
        case .notFound:
            return "That profile no longer exists."
        case .unauthorized(let message), .conflict(let message), .rateLimited(let message):
            // Account-shaped refusals. Profile does not create them, but a
            // deployment with accounts can answer any request this way — a
            // session that ended between screens, most likely — and the
            // service's own sentence beats "could not be saved".
            return message
        case .server, .decoding:
            return "That profile could not be saved."
        }
    }
}
