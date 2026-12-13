import SwiftUI

/// The screen you glance at, not the one you read.
///
/// Large type, one instruction, lane-relative positions only. Everything here
/// is sized so it can be read in well under a second.
public struct DriveModeView: View {

    @StateObject private var viewModel: DriveModeViewModel

    public init(dependencies: AppDependencies) {
        _viewModel = StateObject(wrappedValue: DriveModeViewModel(dependencies: dependencies))
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: Theme.Spacing.m) {
                advisory
                lanes
                legend
            }
            .padding(Theme.Spacing.m)
            .frame(maxHeight: .infinity, alignment: .top)
            .background(Theme.Palette.asphalt900.ignoresSafeArea())
            .navigationTitle("Drive")
            .navigationBarTitleDisplayMode(.inline)
            .task { await viewModel.load() }
        }
    }

    private var advisory: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(viewModel.advisoryTitle)
                .font(.system(size: 24, weight: .heavy))
                .foregroundColor(viewModel.isAlerting ? .white : Theme.Palette.paint)
                .fixedSize(horizontal: false, vertical: true)
            Text(viewModel.advisoryDetail)
                .font(.subheadline)
                .foregroundColor(viewModel.isAlerting
                                 ? Color.white.opacity(0.85)
                                 : Theme.Palette.paintDim)
                .fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(Theme.Spacing.m)
        .background(
            RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
                .fill(viewModel.isAlerting ? Theme.Palette.mapleRed : Theme.Palette.asphalt700)
        )
    }

    private var lanes: some View {
        HStack(spacing: Theme.Spacing.s) {
            ForEach(LanePosition.allCases, id: \.self) { lane in
                LaneColumn(
                    lane: lane,
                    drivers: viewModel.situation?.drivers(in: lane) ?? [],
                    isOwnLane: lane == .centre
                )
            }
        }
        .frame(maxHeight: .infinity)
    }

    private var legend: some View {
        HStack(spacing: Theme.Spacing.m) {
            ForEach(ExperienceBand.allCases, id: \.self) { band in
                HStack(spacing: 5) {
                    RoundedRectangle(cornerRadius: 2)
                        .fill(band.tint)
                        .frame(width: 9, height: 9)
                    Text(band.displayName)
                        .font(.system(size: 10))
                        .foregroundColor(Theme.Palette.paintDim)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// One lane of traffic. Cars are placed by how far ahead or behind they are,
/// so the picture matches what is actually out of the window.
private struct LaneColumn: View {

    let lane: LanePosition
    let drivers: [NearbyDriver]
    let isOwnLane: Bool

    /// Maps −250…+250 m onto the column, with ahead at the top.
    private func offsetFraction(_ metres: Double) -> CGFloat {
        let clamped = max(-250, min(250, metres))
        return CGFloat(0.5 - clamped / 500)
    }

    var body: some View {
        GeometryReader { geometry in
            ZStack(alignment: .top) {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(Theme.Palette.asphalt700)
                    .overlay(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .stroke(isOwnLane ? Theme.Palette.brick : Theme.Palette.asphalt600,
                                    lineWidth: isOwnLane ? 1.5 : 1)
                    )

                ForEach(drivers) { driver in
                    Car(fill: driver.band.tint, label: driver.licenceClass.displayName)
                        .position(
                            x: geometry.size.width / 2,
                            y: geometry.size.height * offsetFraction(driver.relativeDistanceMetres)
                        )
                }

                if isOwnLane {
                    Car(fill: Theme.Palette.paint, label: nil)
                        .overlay(
                            Circle()
                                .stroke(Theme.Palette.brick.opacity(0.35), lineWidth: 6)
                                .frame(width: 46, height: 46)
                        )
                        .position(x: geometry.size.width / 2, y: geometry.size.height * 0.5)
                }

                VStack {
                    Spacer()
                    Text(isOwnLane ? "YOU" : lane.displayName.uppercased())
                        .font(.system(size: 9, weight: .semibold, design: .monospaced))
                        .foregroundColor(isOwnLane ? Theme.Palette.brick : Theme.Palette.paintFaint)
                        .padding(.bottom, 6)
                }
            }
        }
    }
}

private struct Car: View {
    let fill: Color
    let label: String?

    var body: some View {
        RoundedRectangle(cornerRadius: 5, style: .continuous)
            .fill(fill)
            .frame(width: 26, height: 40)
            .overlay(
                Group {
                    if let label {
                        Text(label)
                            .font(.system(size: 9, weight: .bold, design: .monospaced))
                            .foregroundColor(Theme.Palette.asphalt900)
                    }
                }
            )
    }
}

struct DriveModeView_Previews: PreviewProvider {
    static var previews: some View {
        DriveModeView(dependencies: .preview())
            .preferredColorScheme(.dark)
    }
}
