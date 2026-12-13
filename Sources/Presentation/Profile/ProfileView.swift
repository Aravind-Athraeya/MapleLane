import SwiftUI

public struct ProfileView: View {

    @StateObject private var viewModel: ProfileViewModel
    @FocusState private var nameFieldFocused: Bool

    public init(dependencies: AppDependencies) {
        _viewModel = StateObject(wrappedValue: ProfileViewModel(dependencies: dependencies))
    }

    public var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("First name", text: $viewModel.nameInput)
                        .textContentType(.givenName)
                        .autocorrectionDisabled()
                        .focused($nameFieldFocused)
                        .submitLabel(.done)
                        .onSubmit { Task { await viewModel.save() } }
                } header: {
                    Text("Your name")
                } footer: {
                    Text("No account needed. Your name is kept on this device for "
                         + "the current session and is attached to anything you report.")
                }

                if let message = viewModel.errorMessage {
                    Section {
                        Label(message, systemImage: "exclamationmark.triangle.fill")
                            .foregroundColor(Theme.Palette.urgent)
                            .font(.subheadline)
                    }
                }

                Section {
                    Button {
                        nameFieldFocused = false
                        Task { await viewModel.save() }
                    } label: {
                        HStack {
                            Spacer()
                            if viewModel.isSaving {
                                ProgressView()
                            } else {
                                Text("Save").fontWeight(.semibold)
                            }
                            Spacer()
                        }
                    }
                    .disabled(!viewModel.canSave)
                }

                if let resident = viewModel.resident {
                    Section("Saved") {
                        LabeledRow(label: "Name", value: resident.name.value)
                        LabeledRow(
                            label: "Joined",
                            value: resident.joinedAt.formatted(date: .abbreviated, time: .shortened)
                        )
                        Button("Clear my name", role: .destructive) {
                            Task { await viewModel.signOut() }
                        }
                    }
                }
            }
            .navigationTitle("Profile")
            .overlay(alignment: .top) {
                if viewModel.didJustSave {
                    SavedBanner()
                        .padding(.top, Theme.Spacing.s)
                        .transition(.move(edge: .top).combined(with: .opacity))
                }
            }
            .animation(.easeInOut(duration: 0.25), value: viewModel.didJustSave)
            .task { await viewModel.onAppear() }
        }
    }
}

private struct LabeledRow: View {
    let label: String
    let value: String

    var body: some View {
        HStack {
            Text(label)
            Spacer()
            Text(value).foregroundColor(.secondary)
        }
    }
}

private struct SavedBanner: View {
    var body: some View {
        Label("Saved", systemImage: "checkmark.circle.fill")
            .font(.subheadline.weight(.semibold))
            .foregroundColor(.white)
            .padding(.horizontal, Theme.Spacing.m)
            .padding(.vertical, Theme.Spacing.s)
            .background(Capsule().fill(Theme.Palette.calm))
            .shadow(radius: 4, y: 2)
    }
}

struct ProfileView_Previews: PreviewProvider {
    static var previews: some View {
        ProfileView(dependencies: AppDependencies.preview())
    }
}
