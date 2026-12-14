import SwiftUI

/// What the app shows before it shows the tabs.
///
/// The gate is `accounts_required` from `/client-config`, OR the build-time
/// `MAPLELANE_AUTH_MODE` — either can turn it on, neither can turn it off
/// once the other has. One deployment therefore gives this app and the
/// Android one the same answer, which is the point: when each decided for
/// itself they disagreed, and a single service drew a sign-in wall on one
/// phone and not the other.
///
/// It is a user-experience gate, not a security boundary. Every protected
/// endpoint answers 401 on its own whatever this says, so a forged
/// configuration buys nothing but a screen somebody did not have to look at.
/// With the service's default — accounts not required — this view resolves to
/// `RootTabView` without a token or a screen, and the app is the app it was
/// before accounts existed.
///
/// `SessionViewModel` is created here and handed down rather than created by
/// each screen, because the sign-in screen has to be able to move the app past
/// itself.
public struct AuthGateView: View {

    private let dependencies: AppDependencies
    @StateObject private var session: SessionViewModel

    public init(dependencies: AppDependencies) {
        self.dependencies = dependencies
        _session = StateObject(wrappedValue: SessionViewModel(dependencies: dependencies))
    }

    public var body: some View {
        Group {
            switch session.state {
            case .checking:
                checking

            case .signedOut:
                SignInView(dependencies: dependencies, session: session)

            case .active:
                RootTabView(dependencies: dependencies)
            }
        }
        .task { await session.start() }
        .environmentObject(session)
    }

    /// Shown while a stored session is being tried. On a cold launch with no
    /// network this lasts the request timeout, which is ten seconds — long
    /// enough to deserve saying what is happening rather than a bare spinner.
    private var checking: some View {
        VStack(spacing: Theme.Spacing.m) {
            ProgressView().tint(Theme.Palette.brick)
            TokenLabel("Checking your session")
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.Palette.asphalt900.ignoresSafeArea())
    }
}
