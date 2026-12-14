package ca.maplelane.data.remote

/**
 * Where the two tokens live.
 *
 * They are kept apart on purpose, because they are not the same kind of secret:
 *
 * - The **access token** is held in memory and nowhere else. It expires in an
 *   hour, so writing it down buys an attacker very little and costs us a file
 *   that has to be protected anyway. Killing the app forgets it, which is the
 *   correct behaviour.
 * - The **refresh token** is good for thirty days and is the thing that keeps
 *   somebody signed in across a restart, so it has to be written down — and it
 *   is the one secret on this phone worth stealing. It goes in
 *   `EncryptedSharedPreferences`, never plain `SharedPreferences`.
 *
 * The reason that distinction is not a style preference: plain
 * `SharedPreferences` is an XML file under the app's data directory. The
 * sandbox protects it from other apps on a healthy device, and not at all from
 * a rooted one, an `adb backup`, or anything with the file system in hand. The
 * alternative — plain preferences — would have cost nothing to write and would
 * have put a thirty-day credential in plain text; `EncryptedSharedPreferences`
 * costs a dependency and a keystore-backed master key, and that is the trade
 * `backend/docs/AUTH_CONTRACT.md` already decided when it said "never plain
 * `SharedPreferences`".
 *
 * An interface, like [DriverCache], so `:data` stays a plain Kotlin module:
 * the encrypted implementation needs `android.content.Context` and therefore
 * lives in `:app`, while tests here supply an in-memory one.
 */
interface TokenStore {

    /** The access token for the next request, or null when signed out. */
    fun accessToken(): String?

    /** The refresh token kept from a previous run, or null. */
    fun refreshToken(): String?

    /**
     * Stores a freshly issued pair.
     *
     * Both at once because the service rotates both at once; storing them
     * separately invites a half-written session that neither works nor clears.
     */
    fun save(accessToken: String, refreshToken: String)

    /** Forgets both. A sign-out leaves nothing behind to resume from. */
    fun clear()
}

/**
 * For tests and previews, and for a deployment without accounts.
 *
 * Note that this is *not* a lesser implementation of the same thing: it loses
 * the refresh token when the process dies, so it cannot keep anybody signed in
 * across a restart. That is acceptable for a preview and wrong for the app,
 * which is why the composition root's `live` builds the encrypted one.
 */
class InMemoryTokenStore(
    private var access: String? = null,
    private var refresh: String? = null
) : TokenStore {
    override fun accessToken(): String? = access
    override fun refreshToken(): String? = refresh

    override fun save(accessToken: String, refreshToken: String) {
        access = accessToken
        refresh = refreshToken
    }

    override fun clear() {
        access = null
        refresh = null
    }
}
