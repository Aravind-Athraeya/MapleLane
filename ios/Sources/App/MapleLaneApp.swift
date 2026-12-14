import SwiftUI

@main
struct MapleLaneApp: App {

    /// Owned here and handed down, so there is exactly one container per run.
    @StateObject private var dependencies = AppDependencies()

    var body: some Scene {
        WindowGroup {
            RootTabView(dependencies: dependencies)
                .environmentObject(dependencies)
                .tint(Theme.Palette.brick)
                // Asphalt is the design, not a system preference. This app is
                // looked at behind a windshield, frequently at night.
                .preferredColorScheme(.dark)
                // Ask once, at launch, and start delivering fixes. Here
                // rather than in a view model because permission is a
                // property of the app, not of whichever screen opened first.
                .task {
                    dependencies.location.requestAuthorization()
                    dependencies.location.start()
                }
        }
    }
}
