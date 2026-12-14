package ca.maplelane.domain.valueobjects

/**
 * How the app should draw a map, decided by the service.
 *
 * A client that hardcodes its map vendor can only be changed through two
 * app stores, and the two apps drift in the gap. The licensing makes this
 * worse than a style choice: route data from one vendor generally may not
 * be drawn on another vendor's tiles, so the renderer and the router have
 * to be chosen together, by one party, at deploy time.
 */
enum class MapRenderer(val wireName: String, val displayName: String) {
    /** The app's own drawing. No vendor, no key, works with no network. */
    SCHEMATIC("schematic", "Schematic"),

    /** Apple MapKit. iOS only — Android falls back to schematic. */
    APPLE("apple", "Apple Maps"),

    /** OpenStreetMap tiles. Free, needs attribution and its own tile host. */
    OPEN_STREET_MAP("osm", "OpenStreetMap"),

    /** Google Maps SDK. Needs an API key in local.properties. */
    GOOGLE("google", "Google Maps");

    /** Whether the vendor's terms require their notice on screen. */
    val requiresAttribution: Boolean get() = this != SCHEMATIC

    /**
     * The notice this renderer must show. Google and Apple draw their own
     * logos, so OpenStreetMap is the one that needs text from the app.
     */
    val attribution: String?
        get() = when (this) {
            OPEN_STREET_MAP -> "© OpenStreetMap contributors"
            else -> null
        }

    companion object {
        /**
         * An unrecognised value falls back to the one that always works
         * rather than failing: the service may be newer than the app.
         *
         * [APPLE] resolves to [SCHEMATIC] here, because MapKit does not
         * exist on Android — a deployment that chooses Apple is choosing it
         * for the other platform, and this one draws what it can.
         */
        fun fromWire(value: String?): MapRenderer {
            val match = values().firstOrNull { it.wireName == value?.trim() }
            return when (match) {
                null, APPLE -> SCHEMATIC
                else -> match
            }
        }
    }
}

/** What this deployment expects of the app. */
data class ClientConfig(
    val mapRenderer: MapRenderer,
    val routingProvider: String,
    /**
     * True when routes are straight lines rather than roads, so a screen
     * can say so instead of presenting geometry as directions.
     */
    val routesAreApproximate: Boolean,
    /**
     * Whether this deployment insists on an account before anything else works.
     *
     * The app has run without accounts since v0.1.0 and still must: that is
     * what `MAPLELANE_AUTH_MODE=off` means, and it is how this app is developed
     * every day. So the gate is this flag, asked for and defaulted to false,
     * rather than a 401 somewhere deep in a screen — discovering the policy by
     * being refused is the crash-shaped version of asking.
     *
     * False is the safe default in both directions. A deployment that does not
     * publish the field behaves exactly as it does today, and a deployment that
     * does require accounts still refuses every request with a 401, so the
     * worst this default can do is show a driver the app before telling them to
     * sign in — it cannot show them anybody's data.
     */
    val accountsRequired: Boolean = false
) {
    companion object {
        /** Used before the service answers, and if it never does. */
        val FALLBACK = ClientConfig(MapRenderer.SCHEMATIC, "local", true, accountsRequired = false)
    }
}
