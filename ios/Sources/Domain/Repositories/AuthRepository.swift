import Foundation

/// Signing up, signing in, and everything that follows from holding a session.
///
/// The port says nothing about tokens. That is not an oversight: the Domain
/// has no business knowing that a session is two strings, that one of them
/// lives in the Keychain, or that one of them is rotated on every use. All of
/// that is `Data/Remote/TokenStore.swift`, and an implementation that kept a
/// session some other way — a cookie, a certificate — would satisfy this
/// protocol unchanged.
///
/// The methods are `async` for the same reason the other ports have been since
/// v0.1.0: it kept the door open for a network implementation without
/// changing a call site, and that is what happened.
public protocol AuthRepository {

    /// Creates an account and leaves the caller signed in.
    ///
    /// - Throws: `APIClient.Failure.conflict` when the address is already
    ///   registered, `.validation` when the service refuses the password.
    func signUp(email: EmailAddress, password: Password) async throws -> Account

    /// - Throws: `APIClient.Failure.unauthorized` carrying the service's single
    ///   message for a wrong address *or* a wrong password. The two are not
    ///   told apart on purpose, so this layer must not try to.
    func signIn(email: EmailAddress, password: Password) async throws -> Account

    /// Exchanges the stored session for a new one.
    ///
    /// Called automatically when an authenticated request comes back `401`;
    /// exposed here so the behaviour can be driven directly by a test rather
    /// than only as a side effect of a failing request.
    ///
    /// - Throws: `APIClient.Failure.unauthorized` when there is nothing to
    ///   exchange, or the service refuses what was presented.
    func refresh() async throws

    /// Ends the session on the service and locally. Never throws: a person
    /// asking to sign out gets signed out even if the service cannot be
    /// reached, because the alternative is a stranded session on a phone the
    /// owner believes they have left.
    func signOut() async

    /// The signed-in account.
    ///
    /// - Throws: `APIClient.Failure.unauthorized` when nobody is signed in.
    ///   Used at launch to find out whether a stored session still works.
    func currentAccount() async throws -> Account

    /// - Throws: `APIClient.Failure.unauthorized` when the current password is
    ///   wrong. Succeeding ends every other session for the account, because
    ///   changing a password is how somebody responds to a suspected
    ///   compromise and it has to actually log the other device out.
    func changePassword(current: Password, new: Password) async throws

    /// Links the signed-in account to a driver profile.
    ///
    /// - Throws: `APIClient.Failure.conflict` when that driver already belongs
    ///   to another account.
    func linkDriver(id: String) async throws

    /// Registers a callback for the session ending without the person asking.
    ///
    /// The one case that matters is a refresh the service refused: the session
    /// is gone, the app has to stop pretending otherwise, and no screen is
    /// mid-request to notice. Phrased as "the session ended" rather than
    /// "the refresh token was rejected" so the port still says nothing about
    /// how a session is kept.
    func onSessionEnded(_ handler: @escaping @Sendable () async -> Void) async
}
