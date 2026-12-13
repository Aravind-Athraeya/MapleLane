import SwiftUI

@main
struct MapleLaneApp: App {

    /// Owned here and handed down, so there is exactly one container per app run.
    @StateObject private var dependencies = AppDependencies()

    var body: some Scene {
        WindowGroup {
            RootTabView(dependencies: dependencies)
                .environmentObject(dependencies)
                .tint(Theme.Palette.maple)
        }
    }
}
