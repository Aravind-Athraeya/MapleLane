import Foundation

/// Who you are, as distinct from how you drive.
///
/// `AUTH_CONTRACT.md` is explicit that an account is not a driver: the service
/// keeps them in two tables with a nullable link, so that nothing serving
/// other drivers can reach the table holding an email address. That separation
/// is reproduced here rather than flattened into one convenient type — a
/// combined `User` with both an email and a score would be the first place
/// somebody later renders an identity beside a band, which is exactly the
/// property `PrivacyModelTests` exists to protect.
///
/// `driverID` is the link and nothing more. An account may have no driver
/// (signed up, never filled in a profile) and a driver may have no account
/// (device-key enrolment, which this does not replace).
public struct Account: Equatable, Identifiable {

    public let id: String
    public let email: String
    /// The driver profile this account is linked to, if any.
    public let driverID: String?
    public let createdAt: Date?
    public let lastLoginAt: Date?

    public init(
        id: String,
        email: String,
        driverID: String? = nil,
        createdAt: Date? = nil,
        lastLoginAt: Date? = nil
    ) {
        self.id = id
        self.email = email
        self.driverID = driverID
        self.createdAt = createdAt
        self.lastLoginAt = lastLoginAt
    }

    public var hasDriverProfile: Bool { driverID != nil }

    /// A new value carrying the same identity with the driver link set.
    ///
    /// The same reasoning as `Driver.updating(history:)`: linking a profile
    /// does not make you a different account, so the id survives.
    public func linking(driverID: String) -> Account {
        Account(
            id: id,
            email: email,
            driverID: driverID,
            createdAt: createdAt,
            lastLoginAt: lastLoginAt
        )
    }
}
