import SwiftUI

/// The half of the product that works with zero other users: collision
/// history for places you actually drive through.
public struct InsightsView: View {

    @StateObject private var viewModel: InsightsViewModel

    public init(dependencies: AppDependencies) {
        _viewModel = StateObject(wrappedValue: InsightsViewModel(dependencies: dependencies))
    }

    public var body: some View {
        NavigationStack {
            Group {
                if viewModel.state.isLoading {
                    ProgressView()
                } else if viewModel.visibleHotspots.isEmpty {
                    EmptyStateView(
                        icon: "chart.bar.xaxis",
                        title: "No locations",
                        message: "Nothing matches this filter."
                    )
                } else {
                    ScrollView {
                        LazyVStack(spacing: Theme.Spacing.m) {
                            ForEach(viewModel.visibleHotspots) { hotspot in
                                NavigationLink {
                                    HotspotDetailView(hotspot: hotspot)
                                } label: {
                                    HotspotRow(hotspot: hotspot)
                                }
                                .buttonStyle(.plain)
                            }
                            provenanceNote
                        }
                        .padding(Theme.Spacing.m)
                    }
                }
            }
            .background(Theme.Palette.asphalt900.ignoresSafeArea())
            .navigationTitle("Insights")
            .toolbar {
                ToolbarItem(placement: .navigationBarTrailing) {
                    Menu {
                        Button("All locations") { viewModel.severityFilter = nil }
                        Divider()
                        ForEach(CollisionHotspot.Severity.allCases.reversed(), id: \.self) { severity in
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

    /// Shown only while something on screen is still carrying invented
    /// figures.
    ///
    /// Driven by the service's per-hotspot `is_placeholder` rather than
    /// hardcoded, so a partial import of real Ontario data retires the
    /// disclaimer exactly where it stops being true — and the day the last
    /// placeholder goes, this disappears on its own with no app release.
    @ViewBuilder
    private var provenanceNote: some View {
        if viewModel.isShowingPlaceholderData {
            Text("Counts shown are development placeholders, not official records.")
                .font(.caption2)
                .foregroundColor(Theme.Palette.paintFaint)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.top, Theme.Spacing.s)
        }
    }
}

// MARK: - Row

private struct HotspotRow: View {
    let hotspot: CollisionHotspot

    var body: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.s) {
            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(hotspot.name)
                        .font(.subheadline.weight(.semibold))
                        .foregroundColor(Theme.Palette.paint)
                        .multilineTextAlignment(.leading)
                    Text(hotspot.municipality)
                        .font(.caption)
                        .foregroundColor(Theme.Palette.paintDim)
                }
                Spacer()
                Text(hotspot.severity.displayName.uppercased())
                    .font(.system(size: 10, weight: .bold, design: .monospaced))
                    .foregroundColor(Theme.Palette.asphalt900)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(RoundedRectangle(cornerRadius: 4).fill(hotspot.severity.tint))
            }

            HStack(spacing: Theme.Spacing.m) {
                stat("\(hotspot.totalCollisions)", "collisions")
                stat(String(format: "%.0f", hotspot.collisionsPerYear), "per year")
                stat("\(Int((hotspot.rearEndShare * 100).rounded()))%", "rear-end")
            }

            HourStrip(hours: hotspot.collisionsByHour, compact: true)
        }
        .cardStyle()
    }

    private func stat(_ value: String, _ caption: String) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(value)
                .font(.system(size: 16, weight: .semibold, design: .monospaced))
                .foregroundColor(Theme.Palette.paint)
            Text(caption)
                .font(.system(size: 9))
                .foregroundColor(Theme.Palette.paintFaint)
        }
    }
}

// MARK: - Detail

struct HotspotDetailView: View {
    let hotspot: CollisionHotspot

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: Theme.Spacing.m) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(hotspot.municipality)
                        .font(.caption)
                        .foregroundColor(Theme.Palette.paintDim)
                    Text("\(hotspot.yearsOfData)-year history")
                        .font(.caption)
                        .foregroundColor(Theme.Palette.paintFaint)
                }

                HStack(spacing: Theme.Spacing.s) {
                    bigStat("\(hotspot.totalCollisions)", "collisions", Theme.Palette.paint)
                    bigStat("\(hotspot.rearEndCollisions)", "rear-end",
                            ExperienceBand.learning.tint)
                }

                VStack(alignment: .leading, spacing: Theme.Spacing.s) {
                    TokenLabel("Collisions by hour")
                    HourStrip(hours: hotspot.collisionsByHour, compact: false)
                }
                .cardStyle()

                if let peak = hotspot.peakWindow {
                    HStack(alignment: .top, spacing: Theme.Spacing.s) {
                        Image(systemName: "clock.fill")
                            .foregroundColor(Theme.Palette.brick)
                        Text("Worst window is \(hourLabel(peak.startHour)) to "
                             + "\(hourLabel(peak.endHour)), with \(peak.count) of "
                             + "\(hotspot.totalCollisions) collisions. "
                             + "Leave a longer gap here.")
                            .font(.footnote)
                            .foregroundColor(Theme.Palette.paintDim)
                    }
                    .cardStyle()
                }

                if hotspot.isPlaceholder {
                    Text("Counts shown are development placeholders, not official records.")
                        .font(.caption2)
                        .foregroundColor(Theme.Palette.paintFaint)
                }
            }
            .padding(Theme.Spacing.m)
        }
        .background(Theme.Palette.asphalt900.ignoresSafeArea())
        .navigationTitle(hotspot.name)
        .navigationBarTitleDisplayMode(.inline)
    }

    private func bigStat(_ value: String, _ caption: String, _ tint: Color) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(value)
                .font(.system(size: 30, weight: .semibold, design: .monospaced))
                .foregroundColor(tint)
            Text(caption)
                .font(.caption)
                .foregroundColor(Theme.Palette.paintDim)
        }
        .cardStyle()
    }

    private func hourLabel(_ hour: Int) -> String {
        let suffix = hour < 12 ? "am" : "pm"
        let h = hour % 12 == 0 ? 12 : hour % 12
        return "\(h)\(suffix)"
    }
}

// MARK: - Hour chart

/// A 24-bucket histogram. One scale places every bar, and the peak bars take
/// the brick accent so the worst window is readable without counting.
struct HourStrip: View {
    let hours: [Int]
    let compact: Bool

    private var maximum: Int { max(hours.max() ?? 1, 1) }

    private var peakStart: Int? {
        guard hours.count == 24 else { return nil }
        var best = (start: 0, total: -1)
        for hour in 0..<24 {
            let total = hours[hour] + hours[(hour + 1) % 24]
            if total > best.total { best = (hour, total) }
        }
        return best.total > 0 ? best.start : nil
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(alignment: .bottom, spacing: 2) {
                ForEach(Array(hours.enumerated()), id: \.offset) { index, count in
                    let isPeak = peakStart.map { index == $0 || index == ($0 + 1) % 24 } ?? false
                    RoundedRectangle(cornerRadius: 1.5)
                        .fill(isPeak ? Theme.Palette.brick : Theme.Palette.asphalt600)
                        .frame(height: barHeight(count))
                        .frame(maxWidth: .infinity)
                }
            }
            .frame(height: compact ? 26 : 90, alignment: .bottom)

            if !compact {
                HStack(spacing: 0) {
                    ForEach([0, 6, 12, 18], id: \.self) { hour in
                        Text(hourTick(hour))
                            .font(.system(size: 9, design: .monospaced))
                            .foregroundColor(Theme.Palette.paintFaint)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
                Text("Peak bar is \(maximum) collisions")
                    .font(.system(size: 9, design: .monospaced))
                    .foregroundColor(Theme.Palette.paintFaint)
            }
        }
    }

    private func barHeight(_ count: Int) -> CGFloat {
        let full: CGFloat = compact ? 26 : 90
        guard maximum > 0 else { return 1 }
        return max(1.5, full * CGFloat(count) / CGFloat(maximum))
    }

    private func hourTick(_ hour: Int) -> String {
        switch hour {
        case 0:  return "12am"
        case 12: return "12pm"
        default: return hour < 12 ? "\(hour)am" : "\(hour - 12)pm"
        }
    }
}

struct InsightsView_Previews: PreviewProvider {
    static var previews: some View {
        InsightsView(dependencies: .preview())
            .preferredColorScheme(.dark)
    }
}
