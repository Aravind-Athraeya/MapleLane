import Foundation

/// Which side of the sign-in wall the app is on.
///
/// One owner for that question, because three screens asking it separately is
/// three chances to disagree. It also owns the launch check and the forced
/// sign-out, which are the two transitions nobody taps a button for.
@MainActor
public final class SessionViewModel: ObservableObject {

    public enum State: Equatable {
        /// Asking the service whether a stored session still works. Shown for
        /// as long as that takes, which on a cold launch with no network is
        /// the request timeout.
        case checking
        case signedOut
        /// Signed in, or not required to be. The account is nil in the second
        /// case: with `MAPLELANE_AUTH_MODE` off there is no account to have,
        /// and the app is expected to work anyway.
        case active(Account?)
    }

    @Published public private(set) var state: State = .checking

    /// Set when the session ended on its own — a refresh the service refused.
    /// The sign-in screen shows it, because otherwise being thrown back to a
    /// blank form looks like the app losing its place.
    @Published public private(set) var endedMessage: String?

    private let dependencies: AppDependencies
    private let restoreSession: RestoreSessionUseCase
    private let signOutUseCase: SignOutUseCase

    public init(dependencies: AppDependencies) {
        self.dependencies = dependencies
        self.restoreSession = dependencies.restoreSession
        self.signOutUseCase = dependencies.signOut
    }

    public var isSignedIn: Bool {
        if case .active = state { return true }
        return false
    }

    public var account: Account? {
        if case .active(let account) = state { return account }
        return nil
    }

    /// Runs once, at launch.
    /// Starts the session, asking the service whether accounts are required.
    ///
    /// Two sources, OR-ed. `dependencies.requiresAuthentication` is the
    /// build-time floor; the service's `accounts_required` is the other half.
    /// Either can turn the gate on and neither can turn it off once the other
    /// has, so a deployment that wants a wall gets one even if the
    /// configuration request fails, and a forged configuration cannot remove
    /// one.
    ///
    /// A configuration that cannot be fetched means no wall: a service this
    /// app cannot reach cannot issue a token either, and a sign-in screen
    /// backed by nothing is worse than the offline app the other screens
    /// already know how to be.
    public func start() async {
        var required = dependencies.requiresAuthentication
        if !required {
            required = (try? await dependencies.routing.clientConfig())?.accountsRequired ?? false
        }

        guard required else {
            // The explicit gate. Not a crash, not a failed request treated as
            // permission: this deployment does not ask for accounts, so there
            // is nothing to check and the app opens on the map as it always
            // has.
            state = .active(nil)
            return
        }

        await dependencies.onSessionEnded { [weak self] in
            await self?.sessionEndedElsewhere()
        }

        state = .checking
        if let account = await restoreSession() {
            state = .active(account)
        } else {
            state = .signedOut
        }
    }

    /// Called by the auth screens when their request succeeded.
    public func began(_ account: Account) {
        endedMessage = nil
        state = .active(account)
    }

    public func signOut() async {
        await signOutUseCase()
        endedMessage = nil
        state = .signedOut
    }

    /// The service refused a refresh. There is nothing to retry — rotation
    /// means the token presented is now revoked either way — so the only
    /// honest thing is to show sign-in and say why.
    private func sessionEndedElsewhere() async {
        endedMessage = TokenStore.sessionEndedMessage
        state = .signedOut
    }
}
