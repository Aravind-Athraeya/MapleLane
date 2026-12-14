import Foundation

/// One job per type, as elsewhere. Several of these are a single call through
/// to the repository and are still worth having: a view model that holds a
/// `SignInUseCase` cannot accidentally reach for `changePassword`, and the
/// composition root stays the only file that knows what the repository is.

/// Creates an account from raw form text.
///
/// The validation lives here rather than in the view model because it is the
/// same rule on both screens and on both platforms. Crucially it happens
/// *before* the repository is touched, so a short password never reaches the
/// network.
public struct SignUpUseCase {

    private let repository: AuthRepository

    public init(repository: AuthRepository) {
        self.repository = repository
    }

    /// - Throws: `CredentialError` for anything the form got wrong, before any
    ///   request is made; `APIClient.Failure` for anything the service
    ///   objected to afterwards.
    public func callAsFunction(
        email: String,
        password: String,
        confirmation: String
    ) async throws -> Account {
        let address = try EmailAddress(email)
        let secret = try Password.matching(password, confirmation: confirmation)
        return try await repository.signUp(email: address, password: secret)
    }
}

public struct SignInUseCase {

    private let repository: AuthRepository

    public init(repository: AuthRepository) {
        self.repository = repository
    }

    /// - Throws: `CredentialError` before any request; `APIClient.Failure`
    ///   after one.
    ///
    /// The length rule is applied on sign-in as well as sign-up. That is a
    /// judgement call: it means an account created before the rule existed
    /// could not sign in. There are no such accounts — the rule and the
    /// endpoints shipped together — and the alternative is a form that
    /// accepts three characters and spends a round trip learning they are
    /// wrong, which also hands a guesser a free attempt.
    public func callAsFunction(email: String, password: String) async throws -> Account {
        let address = try EmailAddress(email)
        let secret = try Password(password)
        return try await repository.signIn(email: address, password: secret)
    }
}

/// Whether a stored session still works, asked once at launch.
///
/// There is no "is there a token" question to ask: the authenticated request
/// either succeeds, or comes back `401` and the client spends the stored
/// session trying to replace it. Both outcomes are answered by asking for the
/// account, so that is all this does.
public struct RestoreSessionUseCase {

    private let repository: AuthRepository

    public init(repository: AuthRepository) {
        self.repository = repository
    }

    /// - Returns: the account, or nil when nobody is signed in. Nil covers an
    ///   unreachable service too, which is the honest answer for "we cannot
    ///   tell": the app shows sign-in rather than letting somebody past a wall
    ///   it failed to check.
    public func callAsFunction() async -> Account? {
        try? await repository.currentAccount()
    }
}

public struct SignOutUseCase {

    private let repository: AuthRepository

    public init(repository: AuthRepository) {
        self.repository = repository
    }

    public func callAsFunction() async {
        await repository.signOut()
    }
}

public struct ChangePasswordUseCase {

    private let repository: AuthRepository

    public init(repository: AuthRepository) {
        self.repository = repository
    }

    public func callAsFunction(
        current: String,
        new: String,
        confirmation: String
    ) async throws {
        let existing = try Password(current)
        let replacement = try Password.matching(new, confirmation: confirmation)
        try await repository.changePassword(current: existing, new: replacement)
    }
}

/// Attaches this account to the driver profile already on the phone.
public struct LinkDriverUseCase {

    private let repository: AuthRepository

    public init(repository: AuthRepository) {
        self.repository = repository
    }

    public func callAsFunction(driverID: String) async throws {
        try await repository.linkDriver(id: driverID)
    }
}
