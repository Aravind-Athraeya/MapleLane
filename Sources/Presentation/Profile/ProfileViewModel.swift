import Foundation

/// Drives the Profile screen.
///
/// It holds no business rules of its own. Validation lives in `ResidentName`,
/// persistence lives behind `ResidentRepository`, and this class only decides
/// what the screen should currently show. That is why it is testable without
/// launching any UI.
@MainActor
public final class ProfileViewModel: ObservableObject {

    @Published public var nameInput: String = ""
    @Published public private(set) var resident: Resident?
    @Published public private(set) var errorMessage: String?
    @Published public private(set) var isSaving: Bool = false
    @Published public private(set) var didJustSave: Bool = false

    private let saveResidentName: SaveResidentNameUseCase
    private let loadResident: LoadResidentUseCase
    private let signOutResident: SignOutResidentUseCase

    public init(dependencies: AppDependencies) {
        self.saveResidentName = dependencies.saveResidentName
        self.loadResident = dependencies.loadResident
        self.signOutResident = dependencies.signOutResident
    }

    public var canSave: Bool {
        !nameInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !isSaving
    }

    public var greeting: String {
        guard let resident else { return "Welcome to Maple Lane" }
        return "Hello, \(resident.name.value)"
    }

    public func onAppear() async {
        resident = await loadResident()
        if let resident, nameInput.isEmpty {
            nameInput = resident.name.value
        }
    }

    public func save() async {
        errorMessage = nil
        didJustSave = false
        isSaving = true
        defer { isSaving = false }

        do {
            resident = try await saveResidentName(rawName: nameInput)
            didJustSave = true
        } catch {
            // The domain decides what is wrong; the view model decides how to say it.
            errorMessage = (error as? LocalizedError)?.errorDescription
                ?? "That name could not be saved."
        }
    }

    public func signOut() async {
        await signOutResident()
        resident = nil
        nameInput = ""
        didJustSave = false
        errorMessage = nil
    }
}
