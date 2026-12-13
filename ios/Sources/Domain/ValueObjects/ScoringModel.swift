import Foundation

/// The weighting the service currently uses.
///
/// Fetched rather than hardcoded. The band boundaries, the points per year and
/// the licence class contributions are all provisional and will be recalibrated
/// against real Ontario collision data; an app that draws its band scale from
/// constants baked into the binary would be wrong the day after that happens,
/// and would keep being wrong until everyone updated.
public struct ScoringModel: Equatable {

    public let minimum: Int
    public let maximum: Int
    /// True while the weighting is a plausible starting point rather than an
    /// actuarial model. The screen says so while it is.
    public let isProvisional: Bool
    public let note: String
    public let bands: [Band]

    public init(minimum: Int, maximum: Int, isProvisional: Bool, note: String, bands: [Band]) {
        self.minimum = minimum
        self.maximum = maximum
        self.isProvisional = isProvisional
        self.note = note
        self.bands = bands
    }

    public struct Band: Equatable, Identifiable {
        public let band: ExperienceBand
        public let displayName: String
        public let guidance: String
        public let lower: Int
        public let upper: Int

        public var id: String { band.rawValue }

        public init(band: ExperienceBand, displayName: String, guidance: String, lower: Int, upper: Int) {
            self.band = band
            self.displayName = displayName
            self.guidance = guidance
            self.lower = lower
            self.upper = upper
        }

        /// How wide this band's slice of the scale should be, 0 to 1.
        public func widthFraction(across span: Int) -> Double {
            guard span > 0 else { return 0 }
            return Double(upper - lower + 1) / Double(span)
        }
    }

    /// The number of distinct scores on the scale, inclusive.
    public var span: Int { maximum - minimum + 1 }

    /// A last-resort scale for previews and for a first launch with no
    /// connection. Marked clearly so nobody mistakes it for the live model.
    public static let fallback = ScoringModel(
        minimum: 0,
        maximum: 100,
        isProvisional: true,
        note: "Offline. Showing the last published band layout.",
        bands: [
            Band(band: .learning, displayName: "Learning",
                 guidance: "Give extra space. Expect hesitation at merges and lights.",
                 lower: 0, upper: 39),
            Band(band: .building, displayName: "Building",
                 guidance: "Confident in routine driving, less so in heavy merges.",
                 lower: 40, upper: 64),
            Band(band: .established, displayName: "Established",
                 guidance: "Full licence, clean record. No special handling needed.",
                 lower: 65, upper: 84),
            Band(band: .seasoned, displayName: "Seasoned",
                 guidance: "A decade or more without a claim.",
                 lower: 85, upper: 100)
        ]
    )
}
