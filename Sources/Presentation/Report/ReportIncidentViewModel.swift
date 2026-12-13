import Foundation

@MainActor
public final class ReportIncidentViewModel: ObservableObject {

    @Published public var kind: Incident.Kind = .suspiciousActivity
    @Published public var details: String = ""
    @Published public var useMyName: Bool = true
    @Published public private(set) var errorMessage: String?
    @Published public private(set) var isSubmitting: Bool = false
    @Published public private(set) var lastSubmitted: Incident?

    private let reportIncident: ReportIncidentUseCase
    private let loadResident: LoadResidentUseCase

    public init(dependencies: AppDependencies) {
        self.reportIncident = dependencies.reportIncident
        self.loadResident = dependencies.loadResident
    }

    public var canSubmit: Bool {
        !details.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !isSubmitting
    }

    public func submit() async {
        errorMessage = nil
        isSubmitting = true
        defer { isSubmitting = false }

        let resident = useMyName ? await loadResident() : nil

        do {
            lastSubmitted = try await reportIncident(
                kind: kind,
                details: details,
                coordinate: .mountHope,
                reportedBy: resident
            )
            details = ""
        } catch {
            errorMessage = (error as? LocalizedError)?.errorDescription
                ?? "That report could not be saved."
        }
    }

    public func dismissConfirmation() {
        lastSubmitted = nil
    }
}
