import Foundation

/// Drives the sign-in screen.
///
/// Validation here is the same rule the use case enforces, asked a different
/// way: `canSubmit` for the button, `problem(for:)` for what to put under a
/// field. The use case is still the one that refuses — a view model that was
/// the only guard would be a guard one `return` away from being bypassed —
/// but asking twice is what lets the form stay quiet until a field has
/// actually been filled in badly.
@MainActor
public final class SignInViewModel: ObservableObject {

    @Published public var email: String = ""
    @Published public var password: String = ""

    /// Idle, in flight, signed in, or refused. One enum rather than an
    /// `isLoading` and an `errorMessage`, so the screen cannot be both.
    @Published public private(set) var state: ViewState<Account> = .idle

    private let signIn: SignInUseCase

    public init(dependencies: AppDependencies) {
        self.signIn = dependencies.signIn
    }

    public var isSubmitting: Bool { state.isLoading }

    /// What went wrong, whether that came from this app or from the service.
    public var errorMessage: String? {
        if case .failed(let message) = state { return message }
        return nil
    }

    /// The button is disabled until both fields could plausibly be right, and
    /// while a request is in flight. The second half is not cosmetic: a double
    /// tap on sign-in is two failed attempts against an account that locks
    /// after ten of them.
    public var canSubmit: Bool {
        !isSubmitting
            && EmailAddress.isValid(email)
            && Password.isValid(password)
    }

    /// Field-level problems, shown only once there is something to complain
    /// about. An empty field is not yet a mistake.
    public var emailProblem: String? {
        guard !email.isEmpty, !EmailAddress.isValid(email) else { return nil }
        return CredentialError.emailMalformed.errorDescription
    }

    public var passwordProblem: String? {
        guard !password.isEmpty, !Password.isValid(password) else { return nil }
        return CredentialError.passwordTooShort(minimum: Password.minimumLength).errorDescription
    }

    /// - Returns: the account on success, so the caller can move the app on to
    ///   the signed-in state. Nil on failure, with `errorMessage` set.
    @discardableResult
    public func submit() async -> Account? {
        guard !isSubmitting else { return nil }
        state = .loading

        do {
            let account = try await signIn(email: email, password: password)
            state = .loaded(account)
            // The password is not kept a moment longer than the request needs
            // it. It is in a `@Published` string, which means it is in a value
            // SwiftUI may have copied; clearing is not a guarantee, and
            // keeping it is a guarantee of the opposite.
            password = ""
            return account
        } catch {
            state = .failed(AuthMessage.text(for: error))
            return nil
        }
    }
}
