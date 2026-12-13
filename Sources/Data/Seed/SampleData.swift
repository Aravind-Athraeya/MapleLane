import Foundation

/// Seed content so every screen has something to show on first launch.
///
/// This lives in the Data layer, not the Domain, because it is a detail of one
/// particular storage implementation rather than a rule of the business.
public enum SampleData {

    private static func daysAgo(_ days: Double) -> Date {
        Date().addingTimeInterval(-days * 24 * 60 * 60)
    }

    public static func alerts() -> [SafetyAlert] {
        [
            SafetyAlert(
                title: "Vehicle thefts on Freedom Crescent",
                message: "Three vehicles were entered overnight. Lock your car, "
                    + "take your key fob inside, and keep it away from the front door.",
                severity: .urgent,
                source: .policeService(name: "Hamilton Police Service"),
                issuedAt: daysAgo(0.4)
            ),
            SafetyAlert(
                title: "Porch pirates reported nearby",
                message: "Parcels taken from porches on two streets this week. "
                    + "Arrange deliveries for when someone is home where you can.",
                severity: .caution,
                source: .watchCoordinator,
                issuedAt: daysAgo(1.6)
            ),
            SafetyAlert(
                title: "Street lighting repair on Maple Lane",
                message: "The city is replacing two lamp standards on Thursday. "
                    + "Expect the block to be darker than usual that night.",
                severity: .information,
                source: .watchCoordinator,
                issuedAt: daysAgo(3.2)
            ),
            SafetyAlert(
                title: "Neighbourhood walk this Saturday",
                message: "Meet at the corner of Maple Lane at 7pm. "
                    + "Bring a flashlight and a high-visibility vest if you have one.",
                severity: .information,
                source: .neighbour(name: "Priya"),
                issuedAt: daysAgo(5.0)
            )
        ]
    }

    public static func incidents() -> [Incident] {
        let raw: [(Incident.Kind, String, Double, Double, Double, String?)] = [
            (.theft, "Car entered overnight, glovebox emptied.", 43.1571, -79.9250, 0.5, "Daniel"),
            (.packageTheft, "Parcel taken from the porch around 4pm.", 43.1559, -79.9231, 1.2, "Priya"),
            (.suspiciousActivity, "Two people trying door handles on parked cars.", 43.1578, -79.9218, 2.1, nil),
            (.vandalism, "Fence panel damaged behind the park.", 43.1552, -79.9263, 4.0, "Marcus"),
            (.suspiciousActivity, "Unfamiliar van parked with engine running for an hour.", 43.1566, -79.9205, 6.5, nil)
        ]

        return raw.compactMap { kind, details, lat, lon, days, reporter in
            try? Incident(
                kind: kind,
                details: details,
                coordinate: Coordinate(latitude: lat, longitude: lon),
                reportedAt: daysAgo(days),
                reportedByName: reporter
            )
        }
    }
}
