package ca.maplelane.data.remote

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * The wire shapes for `backend/docs/AUTH_CONTRACT.md`.
 *
 * Separate from `ApiModels.kt` because these are the only DTOs in the app that
 * carry a secret. Keeping them in their own file makes it obvious at a glance
 * which types must never gain a `toString` in a log line, and leaves the
 * grep for "where do tokens appear" with one answer.
 */

/**
 * What `POST /accounts`, `POST /sessions` and `POST /sessions/refresh` return.
 *
 * `Account`-prefixed because `SessionDto` is already taken by a drive session,
 * which is an unrelated and deliberately unlinkable thing: one is who you are,
 * the other is the pseudonym that exists so nobody can tell.
 */
@Serializable
data class AccountSessionDto(
    @SerialName("account_id") val accountId: String,
    @SerialName("driver_id") val driverId: String? = null,
    @SerialName("access_token") val accessToken: String,
    @SerialName("refresh_token") val refreshToken: String,
    /**
     * When the access token stops working, as the service sees it.
     *
     * Not used to schedule anything. The app refreshes reactively, on a 401,
     * rather than on a timer: a timer trusts the phone's clock, and a phone
     * whose clock is wrong would either refresh constantly or sit on a dead
     * token. The 401 is the ground truth, so it is the trigger.
     */
    @SerialName("expires_at") val expiresAt: String? = null
) {
    /** Never print a token. */
    override fun toString(): String = "AccountSessionDto(accountId=$accountId, tokens=***)"
}

/** What `GET /accounts/me` returns. */
@Serializable
data class AccountDto(
    @SerialName("account_id") val accountId: String,
    val email: String,
    @SerialName("driver_id") val driverId: String? = null,
    @SerialName("created_at") val createdAt: String? = null,
    @SerialName("last_login_at") val lastLoginAt: String? = null
)

/**
 * The sign-up and sign-in request body.
 *
 * The password is here because it has to cross the wire once. It is built
 * immediately before the call and goes out of scope immediately after; nothing
 * holds one of these.
 */
@Serializable
data class CredentialsPayload(val email: String, val password: String) {
    override fun toString(): String = "CredentialsPayload(email=$email, password=***)"
}

/** `POST /sessions/refresh`, and the optional body of `DELETE /sessions`. */
@Serializable
data class RefreshPayload(@SerialName("refresh_token") val refreshToken: String) {
    override fun toString(): String = "RefreshPayload(refresh_token=***)"
}

/** `PUT /accounts/me/password`. */
@Serializable
data class PasswordChangePayload(
    @SerialName("current_password") val currentPassword: String,
    @SerialName("new_password") val newPassword: String
) {
    override fun toString(): String = "PasswordChangePayload(***)"
}

/** `PUT /accounts/me/driver`. */
@Serializable
data class DriverLinkPayload(@SerialName("driver_id") val driverId: String)
