import Foundation

@MainActor
public final class HomeViewModel: ObservableObject {

    @Published public private(set) var state: ViewState<NeighbourhoodSummary> = .idle

    private let loadSummary: LoadNeighbourhoodSummaryUseCase

    public init(dependencies: AppDependencies) {
        self.loadSummary = dependencies.loadNeighbourhoodSummary
    }

    /// Reloaded on every appearance so the Home screen reflects a name saved on
    /// the Profile tab or an incident added on the Report tab.
    public func load() async {
        if state.value == nil { state = .loading }
        let summary = await loadSummary()
        state = .loaded(summary)
    }
}
