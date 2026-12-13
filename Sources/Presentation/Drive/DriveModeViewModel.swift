import Foundation

@MainActor
public final class DriveModeViewModel: ObservableObject {

    @Published public private(set) var state: ViewState<DriveSituation> = .idle

    private let loadSituation: LoadDriveSituationUseCase
    private let position: Coordinate = .mountHope

    public init(dependencies: AppDependencies) {
        self.loadSituation = dependencies.loadDriveSituation
    }

    public var situation: DriveSituation? { state.value }

    public func load() async {
        if state.value == nil { state = .loading }
        state = .loaded(await loadSituation(at: position))
    }

    /// Advisory text is derived in the domain; the view model only turns it
    /// into words, because Drive mode must never pause to think.
    public var advisoryTitle: String {
        switch situation?.advisory {
        case .cautionNearby(let driver):
            let side = driver.lane == .centre ? "in your lane" : "on your \(driver.lane.rawValue)"
            return "\(driver.band.displayName) driver \(side)"
        case .hotspotAhead(let hotspot, let metres):
            return "\(hotspot.name) in \(metres) m"
        case .clear, .none:
            return "Road clear"
        }
    }

    public var advisoryDetail: String {
        switch situation?.advisory {
        case .cautionNearby(let driver):
            return driver.band.guidance
        case .hotspotAhead(let hotspot, _):
            guard let peak = hotspot.peakWindow else {
                return "\(hotspot.totalCollisions) collisions recorded here."
            }
            return "\(hotspot.totalCollisions) collisions in \(hotspot.yearsOfData) years. "
                + "Worst between \(peak.startHour):00 and \(peak.endHour):00."
        case .clear, .none:
            return "No Maple Lane drivers needing extra room nearby."
        }
    }

    public var isAlerting: Bool {
        if case .clear = situation?.advisory { return false }
        return situation?.advisory != nil
    }
}
