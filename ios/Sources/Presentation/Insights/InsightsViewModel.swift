import Foundation

@MainActor
public final class InsightsViewModel: ObservableObject {

    @Published public private(set) var state: ViewState<[CollisionHotspot]> = .idle
    @Published public var severityFilter: CollisionHotspot.Severity?

    private let fetchHotspots: FetchCollisionHotspotsUseCase

    public init(dependencies: AppDependencies) {
        self.fetchHotspots = dependencies.fetchCollisionHotspots
    }

    /// Filtering is a presentation concern, so it stays here rather than
    /// pushing a filtered query down into the domain.
    public var visibleHotspots: [CollisionHotspot] {
        let all = state.value ?? []
        guard let severityFilter else { return all }
        return all.filter { $0.severity == severityFilter }
    }

    public var totalCollisions: Int {
        (state.value ?? []).reduce(0) { $0 + $1.totalCollisions }
    }

    public func load() async {
        if state.value == nil { state = .loading }
        state = .loaded(await fetchHotspots())
    }
}
