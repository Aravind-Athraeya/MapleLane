import Foundation

/// The wire format, mirroring the service's OpenAPI document.
///
/// These are deliberately separate from the Domain types rather than making
/// the Domain `Codable`. Two reasons: the Domain should not know a wire format
/// exists, and a DTO can change shape when the API version does without
/// dragging every screen with it.
///
/// `APIClient` converts snake_case to camelCase, so the property names here
/// are the JSON keys with the underscores removed.
enum API {

    // MARK: Drivers

    struct HistoryPayload: Encodable {
        let yearsLicensed: Int
        let licenceClass: String
        let atFaultCollisions: Int
        let insuranceClaims: Int
    }

    struct HistoryDTO: Codable {
        let yearsLicensed: Int
        let licenceClass: String
        let licenceDisplayName: String
        let atFaultCollisions: Int
        let insuranceClaims: Int
    }

    struct ContributionDTO: Codable {
        let label: String
        let points: Int
        let maximum: Int
        let isPenalty: Bool
        let fraction: Double
    }

    struct ScoreDTO: Codable {
        let value: Int
        let band: String
        let bandDisplayName: String
        let bandGuidance: String
        let contributions: [ContributionDTO]
    }

    struct DriverDTO: Codable {
        let id: String
        let history: HistoryDTO
        let score: ScoreDTO
        let joinedAt: Date
    }

    struct ScoringBandDTO: Codable {
        let band: String
        let displayName: String
        let guidance: String
        let lower: Int
        let upper: Int
    }

    struct ScoringModelDTO: Codable {
        let min: Int
        let max: Int
        let provisional: Bool
        let note: String
        let bands: [ScoringBandDTO]
    }

    // MARK: Drive sessions

    struct VehiclePayload: Encodable {
        let colour: String
        let body: String
    }

    struct StartSessionPayload: Encodable {
        let driverID: String
        let vehicle: VehiclePayload?
    }

    struct BroadcastPayload: Encodable {
        let latitude: Double
        let longitude: Double
        let lane: String
        let relativeDistanceMetres: Double
    }

    struct SessionDTO: Codable {
        let id: String
        let startedAt: Date
        let expiresAt: Date
        let describes: String
        let positionTtlSeconds: Int
    }

    struct VehicleDTO: Codable {
        let colour: String
        let body: String
    }

    // MARK: Nearby drivers

    struct CoordinateDTO: Codable {
        let latitude: Double
        let longitude: Double
    }

    /// Another driver, as the service describes them.
    ///
    /// There is no `score` property here, and there is no `score` key in the
    /// JSON either. The privacy promise is no longer a rule this app follows;
    /// it is a thing the app is unable to break, because the number is not in
    /// the response. `PrivacyModelTests` fails if anyone adds one.
    struct NearbyDriverDTO: Codable {
        let id: String
        let band: String
        let bandDisplayName: String
        let bandGuidance: String
        let licenceClass: String
        let licenceDisplayName: String
        let coordinate: CoordinateDTO
        let lane: String
        let laneDisplayName: String
        let relativeDistanceMetres: Double
        let isImmediate: Bool
        let isAhead: Bool
        /// Opt-in, absent when the driver shared no descriptor.
        let vehicle: VehicleDTO?
        /// How to refer to them: "the silver sedan", or a positional
        /// fallback. Phrased by the service so all three clients agree.
        ///
        /// Optional so an older service that does not send it still decodes.
        /// The fallback below repeats the server's positional wording, which
        /// is a small duplication bought deliberately: a driver with no label
        /// at all is worse than one labelled twice the same way.
        let describes: String?
    }

    // MARK: Hotspots

    struct PeakWindowDTO: Codable {
        let startHour: Int
        let endHour: Int
        let count: Int
    }

    struct HotspotDTO: Codable {
        let id: String
        let name: String
        let municipality: String
        let coordinate: CoordinateDTO
        let yearsOfData: Int
        let totalCollisions: Int
        let rearEndCollisions: Int
        let collisionsByHour: [Int]
        let collisionsPerYear: Double
        let rearEndShare: Double
        let severity: String
        let severityDisplayName: String
        let peakWindow: PeakWindowDTO?
        let isPlaceholder: Bool
        let distanceMetres: Double?
    }

    // MARK: Drive

    struct AdvisoryDTO: Codable {
        let kind: String
        let headline: String
        let message: String
        let driver: NearbyDriverDTO?
        let hotspot: HotspotDTO?
        let distanceMetres: Int?
    }

    struct LaneGroupDTO: Codable {
        let lane: String
        let laneDisplayName: String
        let drivers: [NearbyDriverDTO]
    }

    struct DriveSituationDTO: Codable {
        let advisory: AdvisoryDTO
        let lanes: [LaneGroupDTO]
        let drivers: [NearbyDriverDTO]
        let approachingHotspot: HotspotDTO?
        let distanceToHotspotMetres: Double?
    }
}

// MARK: - Mapping to the Domain

extension API.CoordinateDTO {
    var domain: Coordinate {
        Coordinate(latitude: latitude, longitude: longitude)
    }
}

extension API.ContributionDTO {
    var domain: RoadScore.Contribution {
        RoadScore.Contribution(
            label: label,
            points: points,
            maximum: maximum,
            fraction: fraction
        )
    }
}

extension API.ScoreDTO {
    var domain: RoadScore {
        RoadScore(
            value: value,
            band: ExperienceBand(rawValue: band) ?? .learning,
            bandDisplayName: bandDisplayName,
            bandGuidance: bandGuidance,
            contributions: contributions.map(\.domain)
        )
    }
}

extension API.ScoringModelDTO {
    var domain: ScoringModel {
        ScoringModel(
            minimum: min,
            maximum: max,
            isProvisional: provisional,
            note: note,
            bands: bands.compactMap { dto in
                ExperienceBand(rawValue: dto.band).map {
                    ScoringModel.Band(
                        band: $0,
                        displayName: dto.displayName,
                        guidance: dto.guidance,
                        lower: dto.lower,
                        upper: dto.upper
                    )
                }
            }
        )
    }
}

extension API.SessionDTO {
    var domain: DriveSession {
        DriveSession(
            id: id,
            startedAt: startedAt,
            expiresAt: expiresAt,
            describes: describes,
            positionTTL: TimeInterval(positionTtlSeconds)
        )
    }
}

extension API.HistoryDTO {
    /// - Throws: `ValidationError` if the server ever sends a history this app
    ///   considers impossible. It should not — the service validates harder
    ///   than this does — but failing loudly beats rendering a contradiction.
    func domain() throws -> DrivingHistory {
        try DrivingHistory(
            yearsLicensed: yearsLicensed,
            licenceClass: LicenceClass(rawValue: licenceClass) ?? .g1,
            atFaultCollisions: atFaultCollisions,
            insuranceClaims: insuranceClaims
        )
    }
}

extension API.DriverDTO {
    func domain() throws -> Driver {
        Driver(
            id: id,
            history: try history.domain(),
            score: score.domain,
            joinedAt: joinedAt
        )
    }
}

extension API.NearbyDriverDTO {
    var domain: NearbyDriver {
        NearbyDriver(
            id: id,
            band: ExperienceBand(rawValue: band) ?? .learning,
            bandGuidance: bandGuidance,
            licenceClass: LicenceClass(rawValue: licenceClass) ?? .g1,
            coordinate: coordinate.domain,
            lane: LanePosition(rawValue: lane) ?? .centre,
            relativeDistanceMetres: relativeDistanceMetres,
            isImmediate: isImmediate,
            vehicle: vehicle.flatMap { dto in
                guard
                    let colour = Vehicle.Colour(rawValue: dto.colour),
                    let body = Vehicle.Body(rawValue: dto.body)
                else { return nil }
                return Vehicle(colour: colour, body: body)
            },
            describes: describes ?? Self.positional(
                lane: LanePosition(rawValue: lane) ?? .centre,
                isAhead: isAhead
            )
        )
    }

    /// Mirrors `DescribeOrPosition` in backend/pkg/domain/vehicle.go.
    private static func positional(lane: LanePosition, isAhead: Bool) -> String {
        switch lane {
        case .left:   return "the driver on your left"
        case .right:  return "the driver on your right"
        case .centre: return isAhead ? "the driver ahead of you" : "the driver behind you"
        }
    }
}

extension API.HotspotDTO {
    var domain: CollisionHotspot {
        CollisionHotspot(
            id: id,
            name: name,
            municipality: municipality,
            coordinate: coordinate.domain,
            yearsOfData: yearsOfData,
            totalCollisions: totalCollisions,
            rearEndCollisions: rearEndCollisions,
            collisionsByHour: collisionsByHour,
            collisionsPerYear: collisionsPerYear,
            rearEndShare: rearEndShare,
            severity: CollisionHotspot.Severity(rawValue: severity) ?? .low,
            severityDisplayName: severityDisplayName,
            peakWindow: peakWindow.map {
                CollisionHotspot.PeakWindow(
                    startHour: $0.startHour,
                    endHour: $0.endHour,
                    count: $0.count
                )
            },
            isPlaceholder: isPlaceholder
        )
    }
}

extension API.AdvisoryDTO {
    var domain: DriveSituation.Advisory {
        DriveSituation.Advisory(
            kind: DriveSituation.Advisory.Kind(rawValue: kind) ?? .clear,
            headline: headline,
            message: message,
            driver: driver?.domain,
            hotspot: hotspot?.domain,
            distanceMetres: distanceMetres
        )
    }
}

extension API.DriveSituationDTO {
    var domain: DriveSituation {
        DriveSituation(
            nearbyDrivers: drivers.map(\.domain),
            lanes: Dictionary(
                uniqueKeysWithValues: lanes.compactMap { group in
                    LanePosition(rawValue: group.lane).map {
                        ($0, group.drivers.map(\.domain))
                    }
                }
            ),
            advisory: advisory.domain,
            approachingHotspot: approachingHotspot?.domain,
            distanceToHotspotMetres: distanceToHotspotMetres
        )
    }
}
