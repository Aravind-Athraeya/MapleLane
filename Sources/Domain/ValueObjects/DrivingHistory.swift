import Foundation

/// Everything a driver volunteers about their experience.
///
/// Note what is absent: no name, no licence number, no plate, no vehicle. The
/// app cannot leak identifying information because it never collects any. That
/// is a design rule expressed as a type.
public struct DrivingHistory: Equatable {

    public static let maxYears = 80

    public let yearsLicensed: Int
    public let licenceClass: LicenceClass
    public let atFaultCollisions: Int
    public let insuranceClaims: Int

    public init(
        yearsLicensed: Int,
        licenceClass: LicenceClass,
        atFaultCollisions: Int,
        insuranceClaims: Int
    ) throws {
        guard (0...Self.maxYears).contains(yearsLicensed) else {
            throw ValidationError.yearsOutOfRange(max: Self.maxYears)
        }
        guard atFaultCollisions >= 0 else { throw ValidationError.negativeCount }
        guard insuranceClaims >= 0 else { throw ValidationError.negativeCount }

        // A G1 holder cannot have been licensed for a decade; the licence
        // expires after five years. Catching it here keeps every screen honest.
        if licenceClass == .g1 && yearsLicensed > 5 {
            throw ValidationError.historyContradictsLicenceClass
        }

        self.yearsLicensed = yearsLicensed
        self.licenceClass = licenceClass
        self.atFaultCollisions = atFaultCollisions
        self.insuranceClaims = insuranceClaims
    }
}
