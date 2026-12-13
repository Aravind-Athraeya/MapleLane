package ca.maplelane.app

import android.content.Context
import ca.maplelane.data.remote.DriverCache
import ca.maplelane.domain.entities.Driver
import ca.maplelane.domain.valueobjects.DrivingHistory
import ca.maplelane.domain.valueobjects.ExperienceBand
import ca.maplelane.domain.valueobjects.LicenceClass
import ca.maplelane.domain.valueobjects.RoadScore
import org.json.JSONArray
import org.json.JSONObject

/**
 * The offline cache, backed by SharedPreferences.
 *
 * Lives in :app rather than :data because it touches `android.content.Context`,
 * and :data is a plain Kotlin module that must stay testable on the JVM without
 * an emulator. The interface it implements is declared in :data, so the
 * dependency arrow still points the right way.
 *
 * This is also what finally makes a profile survive a relaunch — "nothing
 * persists" was a listed limitation of v0.2.0.
 */
class SharedPreferencesDriverCache(context: Context) : DriverCache {

    private val preferences =
        context.getSharedPreferences("ca.maplelane.profile", Context.MODE_PRIVATE)

    override fun savedDriverId(): String? = preferences.getString(KEY_ID, null)

    override fun cachedDriver(): Driver? {
        val raw = preferences.getString(KEY_DRIVER, null) ?: return null
        return runCatching { decode(JSONObject(raw)) }.getOrNull()
    }

    override fun save(driver: Driver) {
        preferences.edit()
            .putString(KEY_ID, driver.id)
            .putString(KEY_DRIVER, encode(driver).toString())
            .apply()
    }

    override fun clear() {
        // "No identity, ever" means clearing a profile leaves no id behind
        // either, not just no score.
        preferences.edit().remove(KEY_ID).remove(KEY_DRIVER).apply()
    }

    /**
     * Hand-rolled JSON rather than kotlinx.serialization on the domain types.
     *
     * The domain must not become `@Serializable` just because something wants
     * to store it; that would put a wire concern inside the one module that is
     * meant to have none.
     */
    private fun encode(driver: Driver) = JSONObject().apply {
        put("id", driver.id)
        put("years_licensed", driver.history.yearsLicensed)
        put("licence_class", driver.history.licenceClass.wireName)
        put("at_fault_collisions", driver.history.atFaultCollisions)
        put("insurance_claims", driver.history.insuranceClaims)
        put("score_value", driver.score.value)
        put("band", driver.score.band.wireName)
        put("band_display_name", driver.score.bandDisplayName)
        put("band_guidance", driver.score.bandGuidance)
        put("joined_at", driver.joinedAtEpochSeconds)
        put("contributions", JSONArray().apply {
            driver.score.contributions.forEach { contribution ->
                put(JSONObject().apply {
                    put("label", contribution.label)
                    put("points", contribution.points)
                    put("maximum", contribution.maximum)
                    put("fraction", contribution.fraction)
                })
            }
        })
    }

    private fun decode(json: JSONObject): Driver {
        val contributions = mutableListOf<RoadScore.Contribution>()
        val array = json.optJSONArray("contributions") ?: JSONArray()
        for (index in 0 until array.length()) {
            val item = array.getJSONObject(index)
            contributions += RoadScore.Contribution(
                label = item.getString("label"),
                points = item.getInt("points"),
                maximum = item.getInt("maximum"),
                fraction = item.getDouble("fraction")
            )
        }

        return Driver(
            id = json.getString("id"),
            history = DrivingHistory(
                yearsLicensed = json.getInt("years_licensed"),
                licenceClass = LicenceClass.fromWire(json.getString("licence_class")),
                atFaultCollisions = json.getInt("at_fault_collisions"),
                insuranceClaims = json.getInt("insurance_claims")
            ),
            score = RoadScore(
                value = json.getInt("score_value"),
                band = ExperienceBand.fromWire(json.getString("band")),
                bandDisplayName = json.optString("band_display_name"),
                bandGuidance = json.optString("band_guidance"),
                contributions = contributions
            ),
            joinedAtEpochSeconds = json.optLong("joined_at")
        )
    }

    private companion object {
        const val KEY_ID = "driver_id"
        const val KEY_DRIVER = "driver"
    }
}
