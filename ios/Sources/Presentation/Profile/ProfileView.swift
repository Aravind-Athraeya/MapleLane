import SwiftUI

public struct ProfileView: View {

    @StateObject private var viewModel: ProfileViewModel

    public init(dependencies: AppDependencies) {
        _viewModel = StateObject(wrappedValue: ProfileViewModel(dependencies: dependencies))
    }

    public var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: Theme.Spacing.m) {
                    scoreCard
                    disclosureNote
                    experienceForm
                    breakdown
                    privacyCard
                    actions
                }
                .padding(Theme.Spacing.m)
            }
            .background(Theme.Palette.asphalt900.ignoresSafeArea())
            .navigationTitle("Your profile")
            .task { await viewModel.onAppear() }
        }
    }

    // MARK: Score

    @ViewBuilder
    private var scoreCard: some View {
        if let score = viewModel.displayedScore {
            VStack(spacing: Theme.Spacing.s) {
                TokenLabel("Road score")
                Text("\(score.value)")
                    .font(.system(size: 64, weight: .semibold, design: .monospaced))
                    .foregroundColor(
                        viewModel.isScoreStale ? Theme.Palette.paintDim : Theme.Palette.paint
                    )
                BandChip(score.band)
                bandScale(current: score)

                // A stale number presented as current would be a quieter
                // version of the drift this migration exists to remove.
                if let reason = viewModel.staleReason {
                    Label(reason, systemImage: "wifi.slash")
                        .font(.caption2)
                        .foregroundColor(Theme.Palette.paintFaint)
                        .multilineTextAlignment(.center)
                        .padding(.top, Theme.Spacing.xs)
                        .padding(.horizontal, Theme.Spacing.s)
                }
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, Theme.Spacing.m)
            .cardStyle()
        }
    }

    /// The full 0–100 scale with the four bands in proportion, so a driver can
    /// see where they sit rather than just reading a number.
    private func bandScale(current: RoadScore) -> some View {
        VStack(spacing: 6) {
            GeometryReader { geometry in
                ZStack(alignment: .leading) {
                    HStack(spacing: 0) {
                        ForEach(viewModel.scoringModel.bands) { band in
                            Rectangle()
                                .fill(band.band.tint)
                                .frame(width: geometry.size.width * widthFraction(of: band))
                        }
                    }
                    .clipShape(Capsule())

                    Capsule()
                        .fill(Theme.Palette.paint)
                        .frame(width: 3, height: 16)
                        .offset(x: geometry.size.width * CGFloat(current.value) / 100 - 1.5)
                }
            }
            .frame(height: 16)

            HStack {
                Text("\(viewModel.scoringModel.minimum)").monospacedDigit()
                Spacer()
                Text("\(viewModel.scoringModel.maximum)").monospacedDigit()
            }
            .font(.system(size: 10, design: .monospaced))
            .foregroundColor(Theme.Palette.paintFaint)
        }
        .padding(.top, Theme.Spacing.xs)
        .padding(.horizontal, Theme.Spacing.s)
    }

    /// The band's share of the scale, taken from the model the service
    /// published rather than from a constant compiled into this app.
    private func widthFraction(of band: ScoringModel.Band) -> CGFloat {
        CGFloat(band.widthFraction(across: viewModel.scoringModel.span))
    }

    private var disclosureNote: some View {
        HStack(alignment: .top, spacing: Theme.Spacing.s) {
            Image(systemName: "lock.shield.fill")
                .foregroundColor(Theme.Palette.brick)
            Text("Four questions. No name, no licence number, no plate.")
                .font(.footnote)
                .foregroundColor(Theme.Palette.paintDim)
        }
    }

    // MARK: Form

    private var experienceForm: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.m) {
            TokenLabel("Your experience")

            stepperRow(
                "Years licensed",
                value: $viewModel.yearsLicensed,
                range: 0...DrivingHistory.maxYears
            )

            VStack(alignment: .leading, spacing: Theme.Spacing.s) {
                Text("Licence class")
                    .font(.subheadline)
                    .foregroundColor(Theme.Palette.paintDim)
                Picker("Licence class", selection: $viewModel.licenceClass) {
                    ForEach(LicenceClass.allCases, id: \.self) { licence in
                        Text(licence.displayName).tag(licence)
                    }
                }
                .pickerStyle(.segmented)
                Text(viewModel.licenceClass.longDescription)
                    .font(.caption)
                    .foregroundColor(Theme.Palette.paintFaint)
            }

            stepperRow(
                "At-fault collisions",
                caption: "Last five years",
                value: $viewModel.atFaultCollisions,
                range: 0...20
            )

            stepperRow(
                "Insurance claims",
                caption: "Last five years",
                value: $viewModel.insuranceClaims,
                range: 0...20
            )
        }
        .cardStyle()
    }

    private func stepperRow(
        _ title: String,
        caption: String? = nil,
        value: Binding<Int>,
        range: ClosedRange<Int>
    ) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Stepper(value: value, in: range) {
                HStack {
                    Text(title)
                        .font(.subheadline)
                        .foregroundColor(Theme.Palette.paintDim)
                    Spacer()
                    Text("\(value.wrappedValue)")
                        .font(.system(size: 19, weight: .semibold, design: .monospaced))
                        .foregroundColor(Theme.Palette.paint)
                }
            }
            if let caption {
                Text(caption)
                    .font(.caption2)
                    .foregroundColor(Theme.Palette.paintFaint)
            }
        }
    }

    // MARK: Breakdown

    @ViewBuilder
    private var breakdown: some View {
        if !viewModel.previewContributions.isEmpty {
            VStack(alignment: .leading, spacing: Theme.Spacing.m) {
                TokenLabel("What builds it")
                ForEach(viewModel.previewContributions) { item in
                    VStack(alignment: .leading, spacing: 6) {
                        HStack {
                            Text(item.label)
                                .font(.subheadline)
                                .foregroundColor(Theme.Palette.paintDim)
                            Spacer()
                            Text(item.points > 0 ? "+\(item.points)" : "\(item.points)")
                                .font(.system(size: 14, weight: .semibold, design: .monospaced))
                                .foregroundColor(item.isPenalty
                                                 ? Theme.Palette.mapleRed
                                                 : Theme.Palette.paint)
                        }
                        GeometryReader { geometry in
                            ZStack(alignment: .leading) {
                                Capsule().fill(Theme.Palette.asphalt600)
                                Capsule()
                                    .fill(item.isPenalty
                                          ? Theme.Palette.mapleRed
                                          : Theme.Palette.brick)
                                    .frame(width: geometry.size.width * item.fraction)
                            }
                        }
                        .frame(height: 4)
                    }
                }
            }
            .cardStyle()
        }
    }

    @ViewBuilder
    private var privacyCard: some View {
        if let score = viewModel.displayedScore {
            HStack(alignment: .top, spacing: Theme.Spacing.s) {
                Image(systemName: "eye.fill")
                    .foregroundColor(Theme.Palette.brick)
                VStack(alignment: .leading, spacing: 4) {
                    Text("What other drivers see")
                        .font(.subheadline.weight(.semibold))
                        .foregroundColor(Theme.Palette.paint)
                    Text("Only the word \(score.band.displayName). Never your number, never these answers.")
                        .font(.caption)
                        .foregroundColor(Theme.Palette.paintDim)
                }
            }
            .cardStyle()
        }
    }

    // MARK: Actions

    private var actions: some View {
        VStack(spacing: Theme.Spacing.s) {
            if let message = viewModel.errorMessage {
                Label(message, systemImage: "exclamationmark.triangle.fill")
                    .font(.footnote)
                    .foregroundColor(Theme.Palette.mapleRed)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }

            Button {
                Task { await viewModel.save() }
            } label: {
                HStack {
                    Spacer()
                    if viewModel.isSaving {
                        ProgressView()
                    } else {
                        Text(viewModel.didJustSave && !viewModel.hasUnsavedChanges
                             ? "Saved" : "Save profile")
                            .fontWeight(.semibold)
                    }
                    Spacer()
                }
                .padding(.vertical, 6)
            }
            .buttonStyle(.borderedProminent)
            .disabled(viewModel.isSaving)

            if viewModel.savedDriver != nil {
                Button("Clear my profile", role: .destructive) {
                    Task { await viewModel.clear() }
                }
                .font(.footnote)
            }
        }
    }
}

struct ProfileView_Previews: PreviewProvider {
    static var previews: some View {
        ProfileView(dependencies: .preview())
            .preferredColorScheme(.dark)
    }
}
