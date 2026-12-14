package ca.maplelane.domain.repositories

import ca.maplelane.domain.entities.Account
import ca.maplelane.domain.valueobjects.Credentials

/**
 * The account port.
 *
 * Declared here with the other ports, so the dependency arrow still points
 * inward: :data knows about JWTs, refresh rotation and encrypted preferences,
 * and :domain knows only that somebody can be signed in.
 *
 * Note what is absent. No `accessToken()`, no `refreshToken()`, no way for a
 * screen to read either. A token a screen can read is a token a screen can log,
 * and the contract's rule is that neither is ever written down. The tokens live
 * entirely behind this interface.
 */
interface AuthRepository {

    /**
     * Registers a new account and signs it in.
     *
     * @throws ca.maplelane.domain.ValidationError if the local checks fail.
     */
    suspend fun signUp(credentials: Credentials): Account

    /** Exchanges an email and password for a session. */
    suspend fun signIn(credentials: Credentials): Account

    /**
     * Spends the stored refresh token for a new pair.
     *
     * Returns false when there is nothing to refresh or the service refused,
     * in which case the session is already gone — the implementation signs out
     * rather than leaving the app holding a token it knows is dead.
     *
     * Implementations must collapse concurrent calls into one network refresh.
     * Rotation means the presented token is revoked the moment it is accepted,
     * so a second simultaneous attempt would spend a token that no longer
     * exists and sign a perfectly healthy session out.
     */
    suspend fun refresh(): Boolean

    /**
     * Ends the session and forgets both tokens, locally and at the service.
     *
     * Best effort on the network half: a user who taps sign out must end up
     * signed out on this phone whether or not the service can be reached.
     */
    suspend fun signOut()

    /**
     * Who is signed in, or null.
     *
     * Null is the normal answer, not an error: a deployment may not require
     * accounts at all, and this app has run without them since v0.1.0.
     */
    suspend fun currentAccount(): Account?

    /**
     * Changes the password and, at the service, revokes every refresh token the
     * account has.
     *
     * That logout-everywhere behaviour is the point rather than a side effect:
     * changing a password is how somebody responds to a suspected compromise,
     * and it has to actually remove the other device.
     */
    suspend fun changePassword(currentPassword: String, newPassword: String)

    /**
     * Attaches a driver profile to the signed-in account.
     *
     * One direction only. There is no `unlinkDriver` and no way to ask which
     * account owns a driver, because answering that question is exactly the
     * join the privacy model exists to prevent.
     */
    suspend fun linkDriver(driverId: String)

    /**
     * Registers interest in the session ending without being asked.
     *
     * A refresh that the service refuses signs the user out from underneath
     * whatever screen happened to make the call, and the shell has to notice —
     * otherwise the app sits on a dead session showing stale data until
     * somebody taps something.
     *
     * A plain lambda rather than a `Flow` or a `LiveData`: either would put a
     * library import into the one module whose imports are currently four
     * trigonometry functions, to carry a single event that has no backpressure
     * and no history worth replaying.
     */
    fun onSessionEnded(listener: () -> Unit)
}
