import SwiftUI

public struct HomeView: View {

    @StateObject private var viewModel: HomeViewModel
    @Binding private var selection: RootTabView.Tab

    public init(dependencies: AppDependencies, selection: Binding<RootTabView.Tab>) {
        _viewModel = StateObject(wrappedValue: HomeViewModel(dependencies: dependencies))
        _selection = selection
    }

    public var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: Theme.Spacing.m) {
                    switch viewModel.state {
                    case .idle, .loading:
                        ProgressView().frame(maxWidth: .infinity).padding(.top, Theme.Spacing.xl)

                    case .failed(let message):
                        EmptyStateView(
                            icon: "wifi.exclamationmark",
                            title: "Could not load",
                            message: message
                        )

                    case .loaded(let summary):
                        greeting(summary)
                        statusRow(summary)
                        if let alert = summary.latestAlert { latestAlertCard(alert) }
                        recentIncidents(summary)
                        quickActions()
                    }
                }
                .padding(Theme.Spacing.m)
            }
            .background(Color(.systemGroupedBackground))
            .navigationTitle("Maple Lane")
            .task { await viewModel.load() }
        }
    }

    // MARK: Sections

    private func greeting(_ summary: NeighbourhoodSummary) -> some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.xs) {
            Text(summary.residentName.map { "Hello, \($0.value)" } ?? "Hello, neighbour")
                .font(.title2.weight(.semibold))
            Text(summary.isQuiet
                 ? "It has been quiet on the street this week."
                 : "Here is what neighbours have reported recently.")
                .font(.subheadline)
                .foregroundColor(.secondary)
        }
    }

    private func statusRow(_ summary: NeighbourhoodSummary) -> some View {
        HStack(spacing: Theme.Spacing.m) {
            StatTile(
                value: "\(summary.urgentAlertCount)",
                label: summary.urgentAlertCount == 1 ? "Urgent alert" : "Urgent alerts",
                tint: summary.urgentAlertCount > 0 ? Theme.Palette.urgent : Theme.Palette.calm
            )
            StatTile(
                value: "\(summary.recentIncidentCount)",
                label: "Reports this week",
                tint: Theme.Palette.slate
            )
        }
    }

    private func latestAlertCard(_ alert: SafetyAlert) -> some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.s) {
            Label(alert.severity.displayName, systemImage: alert.severity.iconName)
                .font(.caption.weight(.bold))
                .foregroundColor(alert.severity.tint)
            Text(alert.title).font(.headline)
            Text(alert.message).font(.subheadline).foregroundColor(.secondary)
            HStack {
                Text(alert.source.displayName)
                Text("·")
                RelativeDateText(alert.issuedAt)
            }
            .font(.caption)
            .foregroundColor(.secondary)
        }
        .cardStyle()
        .overlay(alignment: .leading) {
            Rectangle()
                .fill(alert.severity.tint)
                .frame(width: 4)
                .clipShape(RoundedRectangle(cornerRadius: 2))
        }
    }

    @ViewBuilder
    private func recentIncidents(_ summary: NeighbourhoodSummary) -> some View {
        if !summary.recentIncidents.isEmpty {
            VStack(alignment: .leading, spacing: Theme.Spacing.s) {
                Text("Recent reports").font(.headline)
                ForEach(summary.recentIncidents) { incident in
                    IncidentRow(incident: incident)
                }
            }
            .cardStyle()
        }
    }

    private func quickActions() -> some View {
        HStack(spacing: Theme.Spacing.m) {
            Button {
                selection = .report
            } label: {
                Label("Report something", systemImage: "plus.circle.fill")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)

            Button {
                selection = .map
            } label: {
                Label("View map", systemImage: "map.fill")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.bordered)
        }
        .padding(.top, Theme.Spacing.s)
    }
}

private struct StatTile: View {
    let value: String
    let label: String
    let tint: Color

    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.xs) {
            Text(value).font(.system(size: 30, weight: .bold, design: .rounded)).foregroundColor(tint)
            Text(label).font(.caption).foregroundColor(.secondary)
        }
        .cardStyle()
    }
}

struct IncidentRow: View {
    let incident: Incident

    var body: some View {
        HStack(alignment: .top, spacing: Theme.Spacing.s) {
            Image(systemName: incident.kind.iconName)
                .foregroundColor(incident.kind.tint)
                .frame(width: 24)
            VStack(alignment: .leading, spacing: 2) {
                Text(incident.kind.displayName).font(.subheadline.weight(.semibold))
                Text(incident.details).font(.caption).foregroundColor(.secondary)
                HStack(spacing: 4) {
                    RelativeDateText(incident.reportedAt)
                    if let who = incident.reportedByName {
                        Text("· reported by \(who)")
                    }
                }
                .font(.caption2)
                .foregroundColor(.secondary)
            }
            Spacer(minLength: 0)
        }
    }
}

struct HomeView_Previews: PreviewProvider {
    static var previews: some View {
        HomeView(dependencies: .preview(), selection: .constant(.home))
    }
}
