import Foundation

/// A driver's road score, 0 to 100, higher meaning more experience and a
/// cleaner record.
///
/// The scoring model lives here rather than in a view model because it is the
/// central business rule of the product. Change it once and every screen,
/// every test and any future server agrees.
///
/// This weighting is provisional. It is a plausible starting point, not an
/// actuarial model, and it should be replaced once real collision data is
/// available to calibrate against.
public struct RoadScore: Equatable {

    public static let range = 0...100

    public let value: Int

    /// Experience is worth up to 60, and stops accruing after ten years —
    /// the gap between a new driver and a five-year driver matters far more
    /// than the gap between twenty and twenty-five years.
    static let yearsCap = 10
    static let pointsPerYear = 6
    static let collisionFreeBonus = 30
    static let penaltyPerCollision = 18
    static let penaltyPerClaim = 4

    public init(history: DrivingHistory) {
        let experience = min(history.yearsLicensed, Self.yearsCap) * Self.pointsPerYear
        let licence = history.licenceClass.scoreContribution

        let record: Int
        if history.atFaultCollisions == 0 {
            record = Self.collisionFreeBonus
        } else {
            record = max(0, Self.collisionFreeBonus
                         - history.atFaultCollisions * Self.penaltyPerCollision)
        }

        let claims = history.insuranceClaims * Self.penaltyPerClaim
        let raw = experience + licence + record - claims

        self.value = min(Self.range.upperBound, max(Self.range.lowerBound, raw))
    }

    init(value: Int) {
        self.value = min(Self.range.upperBound, max(Self.range.lowerBound, value))
    }

    public var band: ExperienceBand {
        ExperienceBand.allCases.first { $0.scoreRange.contains(value) } ?? .learning
    }

    /// The itemised breakdown shown on the profile screen, so a driver can see
    /// exactly what their number is made of.
    public func contributions(for history: DrivingHistory) -> [Contribution] {
        var items: [Contribution] = []

        let experience = min(history.yearsLicensed, Self.yearsCap) * Self.pointsPerYear
        items.append(Contribution(
            label: history.yearsLicensed == 1 ? "1 year licensed" : "\(history.yearsLicensed) years licensed",
            points: experience,
            maximum: Self.yearsCap * Self.pointsPerYear
        ))

        items.append(Contribution(
            label: "\(history.licenceClass.displayName) licence",
            points: history.licenceClass.scoreContribution,
            maximum: LicenceClass.g.scoreContribution
        ))

        if history.atFaultCollisions == 0 {
            items.append(Contribution(
                label: "No at-fault collisions",
                points: Self.collisionFreeBonus,
                maximum: Self.collisionFreeBonus
            ))
        } else {
            let record = max(0, Self.collisionFreeBonus
                             - history.atFaultCollisions * Self.penaltyPerCollision)
            items.append(Contribution(
                label: history.atFaultCollisions == 1
                    ? "1 at-fault collision" : "\(history.atFaultCollisions) at-fault collisions",
                points: record,
                maximum: Self.collisionFreeBonus
            ))
        }

        if history.insuranceClaims > 0 {
            items.append(Contribution(
                label: history.insuranceClaims == 1
                    ? "1 insurance claim" : "\(history.insuranceClaims) insurance claims",
                points: -(history.insuranceClaims * Self.penaltyPerClaim),
                maximum: Self.collisionFreeBonus
            ))
        }

        return items
    }

    public struct Contribution: Equatable, Identifiable {
        public let label: String
        public let points: Int
        public let maximum: Int

        public var id: String { label }
        public var isPenalty: Bool { points < 0 }

        /// How full the bar should be, 0 to 1.
        public var fraction: Double {
            guard maximum > 0 else { return 0 }
            return min(1, Double(abs(points)) / Double(maximum))
        }
    }
}
