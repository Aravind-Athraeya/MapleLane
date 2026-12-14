import Foundation

/// Accounts, as the service keeps them.
///
/// The endpoints are `AUTH_CONTRACT.md` verbatim. What this type adds on top
/// of them is the bookkeeping the contract requires of an app and not of a
/// server: the session goes into `TokenStore` the moment one is issued, and
/// comes out of it the moment one ends.
///
/// An `actor` like every other repository here, so two screens asking at once
/// are serialised by the compiler rather than by a lock somebody has to
/// remember to take.
public actor RemoteAuthRepository: AuthRepository {

    private let client: APIClient
    private let tokens: TokenStore

    public init(client: APIClient, tokens: TokenStore) {
        self.client = client
        self.tokens = tokens
    }

    // MARK: Signing up and in

    public func signUp(email: EmailAddress, password: Password) async throws -> Account {
        let dto: SessionDTO = try await client.postUnauthenticated(
            "accounts",
            body: CredentialsPayload(email: email.value, password: password.value))
        return try await adopt(dto)
    }

    public func signIn(email: EmailAddress, password: Password) async throws -> Account {
        let dto: SessionDTO = try await client.postUnauthenticated(
            "sessions",
            body: CredentialsPayload(email: email.value, password: password.value))
        return try await adopt(dto)
    }

    /// Stores the issued session and returns who it belongs to.
    ///
    /// Sign-up and sign-in both answer with tokens and an account id but not
    /// an email address, so the address is taken from what was typed rather
    /// than asking `/accounts/me` for it. One fewer round trip, and the value
    /// is the same one the service normalised against.
    private func adopt(_ dto: SessionDTO) async throws -> Account {
        guard let accountID = dto.accountId else {
            throw APIClient.Failure.decoding("session response carried no account id")
        }
        await tokens.store(dto.session)
        return Account(id: accountID, email: dto.email ?? "", driverID: dto.driverId)
    }

    // MARK: Keeping a session

    public func refresh() async throws {
        guard await tokens.hasStoredSession else {
            throw APIClient.Failure.unauthorized(TokenStore.sessionEndedMessage)
        }
        // Routed through the store rather than posting from here, so that this
        // path and the automatic one on a 401 share the single serialisation
        // point. Two ways to refresh would be two ways to refresh twice.
        let presented = await tokens.currentAccessToken
        _ = try await tokens.refreshedToken(replacing: presented) { [client] presentedRefresh in
            try await client.refreshSession(presenting: presentedRefresh)
        }
    }

    public func signOut() async {
        // Revoke this device's session only. The contract also accepts an
        // empty body, which revokes every session the account has; that is the
        // right behaviour for a password change and the wrong one here,
        // because signing out of a phone should not sign out the tablet.
        if let presented = await tokens.storedRefreshToken {
            try? await client.delete("sessions", body: RefreshPayload(refreshToken: presented))
        }
        // Local state is cleared whatever the service said. A person who asks
        // to sign out is signed out even when the network is down; the
        // alternative leaves a live session on a phone its owner believes they
        // have left.
        await tokens.clear()
    }

    public func currentAccount() async throws -> Account {
        let dto: AccountDTO = try await client.get("accounts/me")
        return dto.domain()
    }

    public func onSessionEnded(_ handler: @escaping @Sendable () async -> Void) async {
        await tokens.onSessionEnded(handler)
    }

    // MARK: Changing things

    public func changePassword(current: Password, new: Password) async throws {
        try await client.putNoContent(
            "accounts/me/password",
            body: PasswordChangePayload(
                currentPassword: current.value,
                newPassword: new.value))

        // The service has just revoked every refresh token for this account,
        // including the one in this phone's Keychain. Keeping it would mean
        // the next 401 spends a token that cannot work and signs the person
        // out mid-session; they have to sign in again either way, so say so
        // now rather than at the next request.
        await tokens.clear()
    }

    public func linkDriver(id: String) async throws {
        try await client.putNoContent(
            "accounts/me/driver",
            body: DriverLinkPayload(driverId: id))
    }
}

// MARK: Wire types

/// `APIClient` converts snake_case to camelCase on the way in and back on the
/// way out, so these property names are the JSON keys with the underscores
/// removed and carry no `CodingKeys` of their own. Declaring snake_case keys
/// here would be converted a second time and decode to nothing.
struct CredentialsPayload: Encodable {
    let email: String
    let password: String
}

struct RefreshPayload: Encodable {
    let refreshToken: String
}

struct PasswordChangePayload: Encodable {
    let currentPassword: String
    let newPassword: String
}

struct DriverLinkPayload: Encodable {
    let driverId: String
}

/// The body sign-up, sign-in and refresh all answer with.
///
/// `accountId` and `driverId` are optional because refresh is documented as
/// returning "a new access token and a new refresh token" and may carry
/// nothing else. Being tolerant here costs a nil check in one place; being
/// strict would mean a refresh that works on the server and fails in the app.
struct SessionDTO: Decodable {
    let accountId: String?
    let driverId: String?
    let email: String?
    let accessToken: String
    let refreshToken: String
    let expiresAt: Date?

    var session: TokenStore.Session {
        TokenStore.Session(
            accessToken: accessToken,
            refreshToken: refreshToken,
            expiresAt: expiresAt)
    }
}

struct AccountDTO: Decodable {
    let accountId: String
    let email: String
    let driverId: String?
    let createdAt: Date?
    let lastLoginAt: Date?

    func domain() -> Account {
        Account(
            id: accountId,
            email: email,
            driverID: driverId,
            createdAt: createdAt,
            lastLoginAt: lastLoginAt)
    }
}
