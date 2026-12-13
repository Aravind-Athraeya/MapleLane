import SwiftUI

public struct ReportIncidentView: View {

    @StateObject private var viewModel: ReportIncidentViewModel
    @FocusState private var detailsFocused: Bool

    public init(dependencies: AppDependencies) {
        _viewModel = StateObject(wrappedValue: ReportIncidentViewModel(dependencies: dependencies))
    }

    public var body: some View {
        NavigationStack {
            Form {
                Section("What happened") {
                    Picker("Type", selection: $viewModel.kind) {
                        ForEach(Incident.Kind.allCases, id: \.self) { kind in
                            Label(kind.displayName, systemImage: kind.iconName).tag(kind)
                        }
                    }
                }

                Section {
                    TextEditor(text: $viewModel.details)
                        .frame(minHeight: 110)
                        .focused($detailsFocused)
                } header: {
                    Text("Details")
                } footer: {
                    Text("Describe what you saw, when, and roughly where. "
                         + "Call police directly if something is happening now.")
                }

                Section {
                    Toggle("Include my name", isOn: $viewModel.useMyName)
                } footer: {
                    Text(viewModel.useMyName
                         ? "Your saved first name will be attached to this report."
                         : "This report will be posted anonymously.")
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
                        detailsFocused = false
                        Task { await viewModel.submit() }
                    } label: {
                        HStack {
                            Spacer()
                            if viewModel.isSubmitting {
                                ProgressView()
                            } else {
                                Text("Submit report").fontWeight(.semibold)
                            }
                            Spacer()
                        }
                    }
                    .disabled(!viewModel.canSubmit)
                }
            }
            .navigationTitle("Report")
            .alert(
                "Report submitted",
                isPresented: Binding(
                    get: { viewModel.lastSubmitted != nil },
                    set: { if !$0 { viewModel.dismissConfirmation() } }
                )
            ) {
                Button("OK") { viewModel.dismissConfirmation() }
            } message: {
                Text("Thank you. Your neighbours will see this on the map.")
            }
        }
    }
}

struct ReportIncidentView_Previews: PreviewProvider {
    static var previews: some View {
        ReportIncidentView(dependencies: .preview())
    }
}
