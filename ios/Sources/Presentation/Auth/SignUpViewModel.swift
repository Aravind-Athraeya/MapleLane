import Foundation

/// Drives the sign-up screen.
///
/// The same shape as `SignInViewModel` with one more field and one more rule.
/// The confirmation field earns its place here more than it usually does: the
/// contract is explicit that there is **no password reset**, because there is
/// no mail sender, so a password typed wrong twice in the same way is an
/// account nobody can get back into.
@MainActor
public final class SignUpViewModel: ObservableObject {

    @Published public var email: String = ""
    @Published public var password: String = ""
    @Published public var confirmation: String = ""

    @Published public private(set) var state: ViewState<Account> = .idle

    private let signUp: SignUpUseCase

    public init(dependencies: AppDependencies) {
        self.signUp = dependencies.signUp
    }

    public var isSubmitting: Bool { state.isLoading }

    public var errorMessage: String? {
        if case .failed(let message) = state { return message }
        return nil
    }

    public var canSubmit: Bool {
        !isSubmitting
            && EmailAddress.isValid(email)
            && Password.isValid(password)
            && password == confirmation
    }

    public var emailProblem: String? {
        guard !email.isEmpty, !EmailAddress.isValid(email) else { return nil }
        return CredentialError.emailMalformed.errorDescription
    }

    public var passwordProblem: String? {
        guard !password.isEmpty, !Password.isValid(password) else { return nil }
        return CredentialError.passwordTooShort(minimum: Password.minimumLength).errorDescription
    }

    /// Only complained about once the confirmation has been started, so the
    /// screen does not announce a mismatch against an empty field while
    /// somebody is still typing the first one.
    public var confirmationProblem: String? {
        guard !confirmation.isEmpty, password != confirmation else { return nil }
        return CredentialError.passwordsDoNotMatch.errorDescription
    }

    /// How many characters short the password is, for a live counter. Nil once
    /// it is long enough.
    public var charactersRemaining: Int? {
        let remaining = Password.minimumLength - password.count
        return remaining > 0 ? remaining : nil
    }

    @discardableResult
    public func submit() async -> Account? {
        guard !isSubmitting else { return nil }
        state = .loading

        do {
            let account = try await signUp(
                email: email,
                password: password,
                confirmation: confirmation)
            state = .loaded(account)
            password = ""
            confirmation = ""
            return account
        } catch {
            state = .failed(AuthMessage.text(for: error))
            return nil
        }
    }
}
