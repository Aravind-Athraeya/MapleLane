package ca.maplelane.app

import android.content.Context
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import ca.maplelane.data.remote.TokenStore

/**
 * The refresh token, on disk, encrypted.
 *
 * Lives in `:app` rather than `:data` for the same reason
 * [SharedPreferencesDriverCache] does: it needs `android.content.Context`, and
 * `:data` is a plain Kotlin module that must keep testing on the JVM without an
 * emulator. The interface it implements is declared in `:data`, so the
 * dependency arrow still points the right way.
 *
 * **Why not plain `SharedPreferences`.** It is an XML file in the app's data
 * directory, in plain text. The sandbox keeps other apps out of it on a healthy
 * device and does nothing at all on a rooted one, or against `adb backup`, or
 * against anybody with the file system in hand. The thing being stored is a
 * thirty-day credential for somebody's account, which is precisely the asset
 * worth taking. `EncryptedSharedPreferences` costs one dependency and a
 * keystore-backed master key — the key material sits in hardware on most
 * devices and never appears in the file — and the plain version would have cost
 * one line less and put that credential in a readable file.
 *
 * The access token is **not** here. It stays in this object's memory and dies
 * with the process, which is correct: it lasts an hour, so persisting it buys
 * an attacker an hour and costs us another secret to protect.
 */
class EncryptedTokenStore(context: Context) : TokenStore {

    /**
     * In memory only, and deliberately not `@Volatile`-free by accident: the
     * client reads this from an IO dispatcher and screens write it from the
     * main one, so the write has to be visible across threads.
     */
    @Volatile
    private var access: String? = null

    /**
     * Built lazily and tolerantly.
     *
     * Creating the master key talks to the Android keystore, which can fail on
     * a device with a corrupt keystore or a restored backup whose keys did not
     * come with it. A crash on launch would be the worst outcome — the app has
     * worked without accounts since v0.1.0 — so a failure here degrades to no
     * persistence rather than no app, and the driver is asked to sign in again.
     */
    private val preferences by lazy {
        runCatching {
            val key = MasterKey.Builder(context)
                .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
                .build()

            EncryptedSharedPreferences.create(
                context,
                "ca.maplelane.session",
                key,
                EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
                EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM
            )
        }.getOrNull()
    }

    override fun accessToken(): String? = access

    override fun refreshToken(): String? = preferences?.getString(KEY_REFRESH, null)

    override fun save(accessToken: String, refreshToken: String) {
        access = accessToken
        // `commit` rather than `apply`: the next thing that happens after a
        // sign-in is usually a request, and a refresh token still queued in
        // memory when the process dies is a driver who has to sign in twice.
        preferences?.edit()?.putString(KEY_REFRESH, refreshToken)?.commit()
    }

    override fun clear() {
        access = null
        // `remove` rather than `clear`: this file holds the session and nothing
        // else today, but a future key in here must not be deleted silently by
        // a sign-out.
        preferences?.edit()?.remove(KEY_REFRESH)?.commit()
    }

    private companion object {
        const val KEY_REFRESH = "refresh_token"
    }
}
