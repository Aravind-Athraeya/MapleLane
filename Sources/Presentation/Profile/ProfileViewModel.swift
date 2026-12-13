import Foundation

/// Drives the Profile screen.
///
/// It holds no business rules of its own. Validation lives in `DrivingHistory`,
/// the scoring model lives in `RoadScore`, and persistence lives behind
/// `DriverRepository`. This class only decides what the screen should show.
@MainActor
public final class ProfileViewModel: ObservableObject {

    @Published public var yearsLicensed: Int = 0
    @Published public var licenceClass: LicenceClass = .g2
    @Published public var atFaultCollisions: Int = 0
    @Published public var insuranceClaims: Int = 0

    @Published public private(set) var savedDriver: Driver?
    @Published public private(set) var errorMessage: String?
    @Published public private(set) var isSaving: Bool = false
    @Published public private(set) var didJustSave: Bool = false

    private let saveDrivingHistory: SaveDrivingHistoryUseCase
    private let loadDriver: LoadDriverUseCase
    private let clearProfile: ClearDriverProfileUseCase

    public init(dependencies: AppDependencies) {
        self.saveDrivingHistory = dependencies.saveDrivingHistory
        self.loadDriver = dependencies.loadDriver
        self.clearProfile = dependencies.clearDriverProfile
    }

    /// A live score for whatever is currently in the form, so the number moves
    /// as the driver answers rather than only after saving.
    public var previewScore: RoadScore? {
        guard let history = try? DrivingHistory(
            yearsLicensed: yearsLicensed,
            licenceClass: licenceClass,
            atFaultCollisions: atFaultCollisions,
            insuranceClaims: insuranceClaims
        ) else { return nil }
        return RoadScore(history: history)
    }

    public var previewContributions: [RoadScore.Contribution] {
        guard let history = try? DrivingHistory(
            yearsLicensed: yearsLicensed,
            licenceClass: licenceClass,
            atFaultCollisions: atFaultCollisions,
            insuranceClaims: insuranceClaims
        ), let score = previewScore else { return [] }
        return score.contributions(for: history)
    }

    public var hasUnsavedChanges: Bool {
        guard let saved = savedDriver else { return true }
        return saved.history.yearsLicensed != yearsLicensed
            || saved.history.licenceClass != licenceClass
            || saved.history.atFaultCollisions != atFaultCollisions
            || saved.history.insuranceClaims != insuranceClaims
    }

    public func onAppear() async {
        guard let driver = await loadDriver() else { return }
        savedDriver = driver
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
            didJustSave = true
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
    }
}
