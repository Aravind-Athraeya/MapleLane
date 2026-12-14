import SwiftUI

@main
struct MapleLaneApp: App {

    /// Owned here and handed down, so there is exactly one container per run.
    @StateObject private var dependencies = AppDependencies()

    /// Lets a debug build come up without the permission sheet:
    ///
    ///     xcrun simctl launch <device> ca.maplelane.app -skipLocationPrompt
    ///
    /// For screenshots and UI checks, where the modal covers the screen
    /// being captured. Compiled out of release builds, like `-initialTab`.
    static var isSkippingLocationPrompt: Bool {
        #if DEBUG
        return ProcessInfo.processInfo.arguments.contains("-skipLocationPrompt")
        #else
        return false
        #endif
    }

    init() {
        // Must run before any map view exists, and is the only place the
        // key is used on this side.
        GoogleMapsBootstrap.start()
    }

    var body: some Scene {
        WindowGroup {
            // The gate, not the tabs. When this deployment does not require an
            // account it resolves straight to `RootTabView` with no request
            // made, so a development build still comes up on the map.
            AuthGateView(dependencies: dependencies)
                .environmentObject(dependencies)
                .tint(Theme.Palette.brick)
                // Asphalt is the design, not a system preference. This app is
                // looked at behind a windshield, frequently at night.
                .preferredColorScheme(.dark)
                // Ask once, at launch, and start delivering fixes. Here
                // rather than in a view model because permission is a
                // property of the app, not of whichever screen opened first.
                .task {
                    guard !Self.isSkippingLocationPrompt else { return }
                    dependencies.location.requestAuthorization()
                    dependencies.location.start()
                }
        }
    }
}
