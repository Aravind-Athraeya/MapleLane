import Foundation

/// A driver's road score, 0 to 100, higher meaning more experience and a
/// cleaner record.
///
/// **This type no longer computes anything.** The scoring model moved to the
/// backend in v0.3.0, and this is now a carrier for the answer the service
/// returned.
///
/// The reason is drift. The weighting is provisional and will be recalibrated
/// against real Ontario collision data, and while it lived here it also lived
/// in `RoadScore.kt` — two copies of one business rule, kept in step by hand
/// and by hope. Recalibrating meant two app releases and waiting for users to
/// update. Now it is one deploy, and the apps cannot disagree with the server
/// because they have no opinion to disagree with.
///
/// The arithmetic that used to be here, and the tests that protected it, are
/// in `backend/pkg/domain/score.go` and `score_test.go`.
public struct RoadScore: Equatable {

    public static let range = 0...100

    public let value: Int
    public let band: ExperienceBand
    /// The band's name and guidance as the service phrased them. Carried
    /// rather than derived so that correcting the copy is a deploy, not a
    /// release.
    public let bandDisplayName: String
    public let bandGuidance: String
    /// The itemised breakdown shown on the profile screen, so a driver can see
    /// exactly what their number is made of.
    public let contributions: [Contribution]

    public init(
        value: Int,
        band: ExperienceBand,
        bandDisplayName: String,
        bandGuidance: String,
        contributions: [Contribution]
    ) {
        self.value = value
        self.band = band
        self.bandDisplayName = bandDisplayName
        self.bandGuidance = bandGuidance
        self.contributions = contributions
    }

    public struct Contribution: Equatable, Identifiable {
        public let label: String
        public let points: Int
        public let maximum: Int
        /// How full the bar should be, 0 to 1. Computed by the service so that
        /// three platforms cannot round one bar three ways.
        public let fraction: Double

        public var id: String { label }
        public var isPenalty: Bool { points < 0 }

        public init(label: String, points: Int, maximum: Int, fraction: Double) {
            self.label = label
            self.points = points
            self.maximum = maximum
            self.fraction = fraction
        }
    }
}
