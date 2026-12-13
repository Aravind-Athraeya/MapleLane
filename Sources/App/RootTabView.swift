import SwiftUI

/// The five-tab shell.
///
/// `Tab` is an enum rather than loose integers so adding a tab is a compiler
/// error everywhere it matters, and so other code can select a tab by name.
public struct RootTabView: View {

    public enum Tab: String, Hashable, CaseIterable {
        case home, map, report, alerts, profile

        var title: String {
            switch self {
            case .home:    return "Home"
            case .map:     return "Map"
            case .report:  return "Report"
            case .alerts:  return "Alerts"
            case .profile: return "Profile"
            }
        }

        var icon: String {
            switch self {
            case .home:    return "house.fill"
            case .map:     return "map.fill"
            case .report:  return "plus.circle.fill"
            case .alerts:  return "bell.fill"
            case .profile: return "person.crop.circle.fill"
            }
        }

        /// Lets a debug build open straight onto one tab:
        ///
        ///     xcrun simctl launch <device> ca.maplelane.app -initialTab map
        ///
        /// Used for screenshots and UI tests. Compiled out of release builds.
        static var fromLaunchArguments: Tab {
            #if DEBUG
            let arguments = ProcessInfo.processInfo.arguments
            if let flag = arguments.firstIndex(of: "-initialTab"),
               arguments.index(after: flag) < arguments.endIndex,
               let tab = Tab(rawValue: arguments[arguments.index(after: flag)]) {
                return tab
            }
            #endif
            return .home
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
            HomeView(dependencies: dependencies, selection: $selection)
                .tabItem { Label(Tab.home.title, systemImage: Tab.home.icon) }
                .tag(Tab.home)

            IncidentMapView(dependencies: dependencies)
                .tabItem { Label(Tab.map.title, systemImage: Tab.map.icon) }
                .tag(Tab.map)

            ReportIncidentView(dependencies: dependencies)
                .tabItem { Label(Tab.report.title, systemImage: Tab.report.icon) }
                .tag(Tab.report)

            AlertsView(dependencies: dependencies)
                .tabItem { Label(Tab.alerts.title, systemImage: Tab.alerts.icon) }
                .tag(Tab.alerts)

            ProfileView(dependencies: dependencies)
                .tabItem { Label(Tab.profile.title, systemImage: Tab.profile.icon) }
                .tag(Tab.profile)
        }
    }
}
