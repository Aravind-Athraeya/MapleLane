import SwiftUI
import UIKit

public struct SignInView: View {

    @StateObject private var viewModel: SignInViewModel
    @State private var isShowingSignUp = false

    private let dependencies: AppDependencies
    /// Observed rather than held, because `endedMessage` is shown on this
    /// screen and arrives after it is already on screen.
    @ObservedObject private var session: SessionViewModel

    public init(dependencies: AppDependencies, session: SessionViewModel) {
        self.dependencies = dependencies
        self.session = session
        _viewModel = StateObject(wrappedValue: SignInViewModel(dependencies: dependencies))
    }

    public var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: Theme.Spacing.m) {
                    header
                    form
                    submitButton
                    footer
                }
                .padding(Theme.Spacing.m)
            }
            .background(Theme.Palette.asphalt900.ignoresSafeArea())
            .navigationTitle("Sign in")
            .navigationDestination(isPresented: $isShowingSignUp) {
                SignUpView(dependencies: dependencies, session: session)
            }
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.s) {
            TokenLabel("Maple Lane")
            Text("Your profile, on any phone")
                .font(.title2.weight(.semibold))
                .foregroundColor(Theme.Palette.paint)
            Text("An account keeps your driving history when a phone is lost or replaced. It is never shown to other drivers.")
                .font(.footnote)
                .foregroundColor(Theme.Palette.paintDim)

            // Why somebody is looking at this screen when they did not ask to
            // be. Without it, a revoked session looks like a bug.
            if let ended = session.endedMessage {
                Label(ended, systemImage: "clock.arrow.circlepath")
                    .font(.footnote)
                    .foregroundColor(Theme.Palette.brick)
                    .padding(.top, Theme.Spacing.xs)
            }
        }
        .padding(.bottom, Theme.Spacing.s)
    }

    private var form: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.m) {
            AuthField(
                title: "Email",
                text: $viewModel.email,
                problem: viewModel.emailProblem,
                contentType: .username,
                keyboard: .emailAddress)

            AuthField(
                title: "Password",
                text: $viewModel.password,
                problem: viewModel.passwordProblem,
                contentType: .password,
                isSecure: true)

            if let message = viewModel.errorMessage {
                // The service's own sentence, verbatim. For a wrong address or
                // a wrong password it is deliberately the same one.
                Label(message, systemImage: "exclamationmark.triangle.fill")
                    .font(.footnote)
                    .foregroundColor(Theme.Palette.mapleRed)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .cardStyle()
    }

    private var submitButton: some View {
        Button {
            Task {
                if let account = await viewModel.submit() {
                    session.began(account)
                }
            }
        } label: {
            HStack(spacing: Theme.Spacing.s) {
                if viewModel.isSubmitting {
                    ProgressView().tint(Theme.Palette.asphalt900)
                }
                Text(viewModel.isSubmitting ? "Signing in" : "Sign in")
                    .font(.headline)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, Theme.Spacing.s + 2)
        }
        .buttonStyle(.borderedProminent)
        .tint(Theme.Palette.brick)
        .foregroundColor(Theme.Palette.asphalt900)
        .disabled(!viewModel.canSubmit)
    }

    private var footer: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.s) {
            Button("Create an account") { isShowingSignUp = true }
                .font(.footnote.weight(.semibold))
                .tint(Theme.Palette.brick)
                .disabled(viewModel.isSubmitting)

            // Stated rather than discovered. There is no mail sender, so a
            // forgotten password is an unrecoverable account today, and
            // somebody deserves to know that before they choose one.
            Text("There is no password reset yet. Choose something you will not lose.")
                .font(.caption2)
                .foregroundColor(Theme.Palette.paintFaint)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// One labelled field, with room for what is wrong with it.
///
/// Shared by both auth screens so that a problem under a field looks the same
/// on each, and so the content types are set in one place: `.username` and
/// `.password` are what let the keychain and a password manager offer to fill
/// and to save, and getting them wrong is a silent loss of that.
struct AuthField: View {

    let title: String
    @Binding var text: String
    var problem: String?
    var contentType: UITextContentType?
    var keyboard: UIKeyboardType = .default
    var isSecure: Bool = false

    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.xs) {
            TokenLabel(title)

            Group {
                if isSecure {
                    SecureField("", text: $text)
                } else {
                    TextField("", text: $text)
                }
            }
            .textContentType(contentType)
            .keyboardType(keyboard)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .foregroundColor(Theme.Palette.paint)
            .padding(Theme.Spacing.s)
            .background(
                RoundedRectangle(cornerRadius: Theme.Radius.chip, style: .continuous)
                    .fill(Theme.Palette.asphalt800)
            )
            .overlay(
                RoundedRectangle(cornerRadius: Theme.Radius.chip, style: .continuous)
                    .stroke(problem == nil ? Theme.Palette.asphalt600 : Theme.Palette.mapleRed,
                            lineWidth: 1)
            )

            if let problem {
                Text(problem)
                    .font(.caption2)
                    .foregroundColor(Theme.Palette.mapleRed)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

#if DEBUG
struct SignInView_Previews: PreviewProvider {
    static var previews: some View {
        let dependencies = AppDependencies.preview()
        return SignInView(
            dependencies: dependencies,
            session: SessionViewModel(dependencies: dependencies)
        )
        .preferredColorScheme(.dark)
    }
}
#endif
