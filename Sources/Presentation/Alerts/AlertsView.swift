import SwiftUI

public struct AlertsView: View {

    @StateObject private var viewModel: AlertsViewModel

    public init(dependencies: AppDependencies) {
        _viewModel = StateObject(wrappedValue: AlertsViewModel(dependencies: dependencies))
    }

    public var body: some View {
        NavigationStack {
            Group {
                if viewModel.state.isLoading {
                    ProgressView()
                } else if viewModel.visibleAlerts.isEmpty {
                    EmptyStateView(
                        icon: "bell.slash",
                        title: "No alerts",
                        message: "Nothing matches this filter right now."
                    )
                } else {
                    List {
                        ForEach(viewModel.visibleAlerts) { alert in
                            AlertRow(alert: alert)
                        }
                    }
                    .listStyle(.insetGrouped)
                }
            }
            .navigationTitle("Alerts")
            .toolbar {
                ToolbarItem(placement: .navigationBarTrailing) {
                    Menu {
                        Button("All") { viewModel.severityFilter = nil }
                        Divider()
                        ForEach(SafetyAlert.Severity.allCases, id: \.self) { severity in
                            Button(severity.displayName) { viewModel.severityFilter = severity }
                        }
                    } label: {
                        Image(systemName: viewModel.severityFilter == nil
                              ? "line.3.horizontal.decrease.circle"
                              : "line.3.horizontal.decrease.circle.fill")
                    }
                }
            }
            .task { await viewModel.load() }
        }
    }
}

private struct AlertRow: View {
    let alert: SafetyAlert

    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.xs) {
            HStack(spacing: Theme.Spacing.xs) {
                Image(systemName: alert.severity.iconName).foregroundColor(alert.severity.tint)
                Text(alert.severity.displayName)
                    .font(.caption.weight(.bold))
                    .foregroundColor(alert.severity.tint)
                Spacer()
                RelativeDateText(alert.issuedAt).font(.caption).foregroundColor(.secondary)
            }
            Text(alert.title).font(.headline)
            Text(alert.message).font(.subheadline).foregroundColor(.secondary)
            Text(alert.source.displayName).font(.caption2).foregroundColor(.secondary)
        }
        .padding(.vertical, Theme.Spacing.xs)
    }
}

struct AlertsView_Previews: PreviewProvider {
    static var previews: some View {
        AlertsView(dependencies: .preview())
    }
}
