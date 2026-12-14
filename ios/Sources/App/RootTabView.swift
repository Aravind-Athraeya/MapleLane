import SwiftUI

/// The four-tab shell.
///
/// `Tab` is an enum rather than loose integers so adding a tab is a compiler
/// error everywhere it matters, and so other code can select a tab by name.
public struct RootTabView: View {

    public enum Tab: String, Hashable, CaseIterable {
        case profile, map, directions, drive, insights

        var title: String {
            switch self {
            case .profile:  return "Profile"
            case .map:      return "Map"
            case .directions: return "Directions"
            case .drive:    return "Drive"
            case .insights: return "Insights"
            }
        }

        var icon: String {
            switch self {
            case .profile:  return "person.crop.circle.fill"
            case .map:      return "map.fill"
            case .directions: return "arrow.triangle.turn.up.right.diamond.fill"
            case .drive:    return "car.fill"
            case .insights: return "chart.bar.fill"
            }
        }

        /// Lets a debug build open straight onto one tab:
        ///
        ///     xcrun simctl launch <device> ca.maplelane.app -initialTab drive
        ///
        /// Used for screenshots and UI checks. Compiled out of release builds.
        static var fromLaunchArguments: Tab {
            #if DEBUG
            let arguments = ProcessInfo.processInfo.arguments
            if let flag = arguments.firstIndex(of: "-initialTab"),
               arguments.index(after: flag) < arguments.endIndex,
               let tab = Tab(rawValue: arguments[arguments.index(after: flag)]) {
                return tab
            }
            #endif
            return .map
        }
    }

    private let dependencies: AppDependencies
    @State private var selection: Tab

    public init(dependencies: AppDependencies) {
        self.dependencies = dependencies
        _selection = State(initialValue: Tab.fromLaunchArguments)
    }

    public var body: some View {
        TabView(selection: $selection) {
            ProfileView(dependencies: dependencies)
                .tabItem { Label(Tab.profile.title, systemImage: Tab.profile.icon) }
                .tag(Tab.profile)

            RoadMapView(dependencies: dependencies, selection: $selection)
                .tabItem { Label(Tab.map.title, systemImage: Tab.map.icon) }
                .tag(Tab.map)

            DriveModeView(dependencies: dependencies)
                .tabItem { Label(Tab.drive.title, systemImage: Tab.drive.icon) }

            DirectionsView(dependencies: dependencies)
                .tag(Tab.directions)
                .tabItem { Label(Tab.directions.title, systemImage: Tab.directions.icon) }
                .tag(Tab.drive)

            InsightsView(dependencies: dependencies)
                .tabItem { Label(Tab.insights.title, systemImage: Tab.insights.icon) }
                .tag(Tab.insights)
        }
    }
}
