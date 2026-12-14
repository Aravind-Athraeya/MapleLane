import SwiftUI
import UIKit

public struct SignUpView: View {

    @StateObject private var viewModel: SignUpViewModel
    @ObservedObject private var session: SessionViewModel

    public init(dependencies: AppDependencies, session: SessionViewModel) {
        self.session = session
        _viewModel = StateObject(wrappedValue: SignUpViewModel(dependencies: dependencies))
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: Theme.Spacing.m) {
                header
                form
                submitButton
                privacyNote
            }
            .padding(Theme.Spacing.m)
        }
        .background(Theme.Palette.asphalt900.ignoresSafeArea())
        .navigationTitle("Create an account")
        .navigationBarTitleDisplayMode(.inline)
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.s) {
            Text("An account is not a driver")
                .font(.title3.weight(.semibold))
                .foregroundColor(Theme.Palette.paint)
            Text("Your email is kept apart from your driving history, in a table nothing that serves other drivers can read. They see a band and a licence class, never who you are.")
                .font(.footnote)
                .foregroundColor(Theme.Palette.paintDim)
        }
    }

    private var form: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.m) {
            AuthField(
                title: "Email",
                text: $viewModel.email,
                problem: viewModel.emailProblem,
                contentType: .username,
                keyboard: .emailAddress)

            VStack(alignment: .leading, spacing: Theme.Spacing.xs) {
                AuthField(
                    title: "Password",
                    text: $viewModel.password,
                    problem: viewModel.passwordProblem,
                    // `.newPassword` is what makes the keychain offer to
                    // generate and save one, which is a better password than
                    // anyone types. Using `.password` here would lose that.
                    contentType: .newPassword,
                    isSecure: true)

                if let remaining = viewModel.charactersRemaining {
                    Text("\(remaining) more character\(remaining == 1 ? "" : "s")")
                        .font(.caption2)
                        .foregroundColor(Theme.Palette.paintFaint)
                } else {
                    Text("Length is what makes a password hard to guess. A phrase works well.")
                        .font(.caption2)
                        .foregroundColor(Theme.Palette.paintFaint)
                }
            }

            AuthField(
                title: "Confirm password",
                text: $viewModel.confirmation,
                problem: viewModel.confirmationProblem,
                contentType: .newPassword,
                isSecure: true)

            if let message = viewModel.errorMessage {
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
                Text(viewModel.isSubmitting ? "Creating account" : "Create account")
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

    private var privacyNote: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.xs) {
            TokenLabel("Worth knowing")
            // Both gaps the contract names, said out loud. An address nobody
            // checks and a password nobody can reset are facts about this
            // build, and finding them out later is worse than reading them now.
            Text("Your address is not verified yet, and there is no password reset. Until both exist, treat this account as a way to keep your profile rather than as proof of who you are.")
                .font(.caption2)
                .foregroundColor(Theme.Palette.paintFaint)
        }
        .cardStyle()
    }
}

#if DEBUG
struct SignUpView_Previews: PreviewProvider {
    static var previews: some View {
        let dependencies = AppDependencies.preview()
        return NavigationStack {
            SignUpView(
                dependencies: dependencies,
                session: SessionViewModel(dependencies: dependencies)
            )
        }
        .preferredColorScheme(.dark)
    }
}
#endif
