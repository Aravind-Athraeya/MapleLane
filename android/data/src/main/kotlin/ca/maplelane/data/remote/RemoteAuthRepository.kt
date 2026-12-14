package ca.maplelane.data.remote

import ca.maplelane.domain.entities.Account
import ca.maplelane.domain.repositories.AuthRepository
import ca.maplelane.domain.valueobjects.Credentials
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.encodeToString

/**
 * Accounts, held by the service, implementing `backend/docs/AUTH_CONTRACT.md`.
 *
 * This class is also the [ApiClient.Authority] — the thing the client asks for
 * a bearer token and for a replacement when one expires. Those could have been
 * two objects, but then two objects would both have had to know when the
 * session had ended, and the second one to find out would have been wrong.
 *
 * Sign-up, sign-in and refresh deliberately pass `authenticated = false`. They
 * carry their own credential in the body, so attaching a bearer token would be
 * pointless, and — far more importantly — it keeps the refresh call outside the
 * retry path. A refresh that could itself trigger a refresh is the infinite
 * loop this whole design is arranged to make impossible.
 */
class RemoteAuthRepository(
    private val client: ApiClient,
    private val tokens: TokenStore
) : AuthRepository, ApiClient.Authority {

    /**
     * One refresh at a time, and no second refresh for the same expiry.
     *
     * Two screens loading at once both get a 401 from the same dead access
     * token. Without this they would both spend the stored refresh token, and
     * because the contract rotates on every use the second attempt presents a
     * token the service revoked microseconds earlier — so the honest answer to
     * the second call is 401, and the user is signed out in the middle of a
     * working session. The `Mutex` serialises the attempts and the token
     * comparison inside it collapses the second one into "somebody already did
     * this". This is the Android counterpart of iOS's `actor`.
     */
    private val mutex = Mutex()

    /**
     * The signed-in account, remembered so that every screen does not hit
     * `/accounts/me` to ask the same question.
     */
    private var account: Account? = null

    private val sessionEndedListeners = mutableListOf<() -> Unit>()

    override fun onSessionEnded(listener: () -> Unit) {
        sessionEndedListeners += listener
    }

    // MARK: Signing in and up

    override suspend fun signUp(credentials: Credentials): Account =
        establish("accounts", credentials)

    override suspend fun signIn(credentials: Credentials): Account =
        establish("sessions", credentials)

    /**
     * Both endpoints take the same body and return the same body, so they are
     * the same code with a different path. The duplication the contract avoided
     * on the wire should not reappear here.
     */
    private suspend fun establish(path: String, credentials: Credentials): Account {
        val payload = ApiClient.defaultJson.encodeToString(
            CredentialsPayload(
                // Normalised once more at the boundary. The use case already
                // did it; doing it here too means a direct caller cannot
                // create a second account differing only in capitals.
                email = Credentials.normalisedEmail(credentials.email),
                password = credentials.password
            )
        )

        val session = client.decode<AccountSessionDto>(
            client.post(path, payload, authenticated = false)
        )

        tokens.save(session.accessToken, session.refreshToken)
        return Account(
            id = session.accountId,
            // The session response does not repeat the address, and asking
            // `/accounts/me` for something we just typed would be a round trip
            // to learn nothing.
            email = Credentials.normalisedEmail(credentials.email),
            driverId = session.driverId
        ).also { account = it }
    }

    // MARK: The session

    override suspend fun currentAccount(): Account? {
        account?.let { return it }
        if (tokens.accessToken() == null) return null

        return try {
            client.decode<AccountDto>(client.get("accounts/me")).let {
                Account(
                    id = it.accountId,
                    email = it.email,
                    driverId = it.driverId,
                    createdAt = it.createdAt,
                    lastLoginAt = it.lastLoginAt
                )
            }.also { account = it }
        } catch (error: ApiClient.Failure.Unauthorized) {
            // The client already tried its one refresh and gave up, so there
            // is nothing left to try here.
            null
        } catch (error: ApiClient.Failure) {
            // Unreachable, or unparseable. The session is not over just
            // because the network is, so do not sign anybody out for it.
            null
        }
    }

    override suspend fun refresh(): Boolean = refreshed(tokens.accessToken())

    override suspend fun signOut() {
        val stored = tokens.refreshToken()
        if (stored != null && tokens.accessToken() != null) {
            // Best effort. A driver who taps sign out ends up signed out on
            // this phone whether or not the service can be reached — leaving
            // them signed in because the network failed would be the worst
            // possible reading of their instruction.
            runCatching {
                client.delete(
                    "sessions",
                    ApiClient.defaultJson.encodeToString(RefreshPayload(stored))
                )
            }
        }
        forget()
    }

    // MARK: ApiClient.Authority

    override suspend fun accessToken(): String? = tokens.accessToken()

    override suspend fun refreshed(presented: String?): Boolean = mutex.withLock {
        val current = tokens.accessToken()

        // Somebody else refreshed while this call queued for the lock. Their
        // token is the live one; spending the rotated refresh token again
        // would be refused and would end a session that is working.
        if (current != null && current != presented) return@withLock true

        val stored = tokens.refreshToken() ?: return@withLock false

        val renewed = try {
            client.decode<AccountSessionDto>(
                client.post(
                    "sessions/refresh",
                    ApiClient.defaultJson.encodeToString(RefreshPayload(stored)),
                    authenticated = false
                )
            )
        } catch (refused: ApiClient.Failure.Unauthorized) {
            // Unknown, expired or already revoked. The session is genuinely
            // over: sign out rather than retrying, which is how a refresh loop
            // starts.
            forget()
            return@withLock false
        } catch (error: ApiClient.Failure) {
            // The service could not be reached. The refresh token may well
            // still be good, so keep it — but this attempt failed, and the
            // caller must not retry as though it had succeeded.
            return@withLock false
        }

        tokens.save(renewed.accessToken, renewed.refreshToken)
        true
    }

    // MARK: Account maintenance

    override suspend fun changePassword(currentPassword: String, newPassword: String) {
        client.put(
            "accounts/me/password",
            ApiClient.defaultJson.encodeToString(
                PasswordChangePayload(currentPassword, newPassword)
            )
        )

        // The service has just revoked every refresh token for this account —
        // this phone's included, because the contract revokes all of them and
        // there is no "except the one asking". So the stored token is already
        // dead, and the next 401 would spend it and sign the driver out of the
        // screen they are standing on.
        //
        // Signing straight back in with the password they just chose costs one
        // round trip and leaves the phone holding a live pair. The alternative
        // — keeping the old access token until it expires — would have meant a
        // session that silently cannot survive its own next hour.
        val email = account?.email
        if (email != null) {
            establish("sessions", Credentials(email, newPassword))
        } else {
            forget()
        }
    }

    override suspend fun linkDriver(driverId: String) {
        client.put(
            "accounts/me/driver",
            ApiClient.defaultJson.encodeToString(DriverLinkPayload(driverId))
        )
        account = account?.copy(driverId = driverId)
    }

    /**
     * Local sign-out: forget both tokens and tell the shell.
     *
     * Only announces when there was in fact a session. A refused refresh calls
     * this and then the client calls [signOut], which calls it again; a shell
     * that was told twice would be harmless but a listener that logs, or
     * navigates, would do it twice too.
     */
    private fun forget() {
        val hadSession =
            account != null || tokens.accessToken() != null || tokens.refreshToken() != null
        tokens.clear()
        account = null
        if (hadSession) sessionEndedListeners.forEach { it() }
    }
}
