package ca.maplelane.domain.entities

/**
 * A read model for Drive mode: what is around you, and the one thing worth
 * saying about it.
 *
 * Drive mode is glanced at, not read, so one party picks the single most
 * important advisory rather than handing a list to the UI and hoping it chooses
 * well. In v0.3.0 that party became the server.
 *
 * The priority rule — a high-severity hotspot within 600 metres outranks a
 * nearby learner, and band matters more than which car is closest — is in
 * `backend/pkg/domain/situation.go`, with the tests that protect it. It used to
 * be here *and* in Swift, which is two implementations of one safety judgement.
 */
data class DriveSituation(
    val nearbyDrivers: List<NearbyDriver>,
    /**
     * Traffic already grouped into lanes, furthest ahead first, so the
     * glanceable screen never has to work anything out.
     */
    val lanes: Map<LanePosition, List<NearbyDriver>>,
    val advisory: Advisory,
    val approachingHotspot: CollisionHotspot? = null,
    val distanceToHotspotMetres: Double? = null
) {
    fun driversIn(lane: LanePosition): List<NearbyDriver> = lanes[lane].orEmpty()

    /**
     * The one thing worth saying, as decided and phrased by the service.
     *
     * [headline] and [message] are carried rather than switched over locally
     * because getting the words right on a screen someone glances at while
     * driving is a copy problem, and copy should be fixable without a Play
     * Store release.
     */
    data class Advisory(
        val kind: Kind,
        val headline: String,
        val message: String,
        val driver: NearbyDriver? = null,
        val hotspot: CollisionHotspot? = null,
        val distanceMetres: Int? = null
    ) {
        enum class Kind(val wireName: String) {
            CLEAR("clear"),
            CAUTION_NEARBY("caution_nearby"),
            HOTSPOT_AHEAD("hotspot_ahead");

            companion object {
                /**
                 * An unknown kind must not become CLEAR: a future server-side
                 * warning silently turning into silence on an older app is the
                 * most dangerous failure mode this API has. The headline and
                 * message still come from the server, so the driver still sees
                 * the words.
                 */
                fun fromWire(value: String): Kind =
                    values().firstOrNull { it.wireName == value } ?: CAUTION_NEARBY
            }
        }

        companion object {
            /**
             * Shown when the service cannot be reached. Deliberately says
             * nothing reassuring: an advisory the app invented must never be
             * mistaken for one the road actually warranted.
             */
            val UNAVAILABLE = Advisory(
                kind = Kind.CLEAR,
                headline = "Not connected",
                message = "Drive mode needs a connection to see other drivers."
            )
        }
    }
}
