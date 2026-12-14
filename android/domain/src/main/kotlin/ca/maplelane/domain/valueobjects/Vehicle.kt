package ca.maplelane.domain.valueobjects

/**
 * The opt-in descriptor other drivers use to point at your car.
 *
 * Colour and body only. A make and model would be more precise and more
 * memorable — and distinctive enough, for an unusual car, to work as a
 * persistent identifier on its own, which would undo the point of rotating
 * the drive handle. "Silver sedan" picks a car out of a four-way stop and is
 * useless for following anyone home.
 *
 * Note where this lives: on a [DriveSession], never on a Driver. A descriptor
 * attached to one drive and discarded with it is a different thing from one
 * attached to a person. `PrivacyModelTest` enforces that split.
 */
data class Vehicle(val colour: Colour, val body: Body) {

    /** What other drivers see: "the silver sedan". */
    val describes: String get() = "the ${colour.displayName} ${body.displayName}"

    enum class Colour(val wireName: String, val displayName: String) {
        SILVER("silver", "silver"),
        WHITE("white", "white"),
        BLACK("black", "black"),
        GREY("grey", "grey"),
        BLUE("blue", "blue"),
        RED("red", "red");

        companion object {
            fun fromWire(value: String): Colour? = values().firstOrNull { it.wireName == value }
        }
    }

    enum class Body(val wireName: String, val displayName: String) {
        SEDAN("sedan", "sedan"),
        HATCHBACK("hatchback", "hatchback"),
        SUV("suv", "SUV"),
        PICKUP("pickup", "pickup"),
        VAN("van", "van");

        companion object {
            fun fromWire(value: String): Body? = values().firstOrNull { it.wireName == value }
        }
    }
}

/**
 * One drive, and the only identity other drivers ever see.
 */
data class DriveSession(
    /**
     * The pseudonym. Stable for this drive, retired when it ends.
     *
     * Deliberately not the driver id, and nothing in the app should store it
     * expecting it to mean anything tomorrow.
     */
    val id: String,
    val startedAtEpochSeconds: Long,
    val expiresAtEpochSeconds: Long,
    /** How other drivers will refer to you this drive. */
    val describes: String,
    /**
     * How long a broadcast stays current, so the app knows how often to send
     * one without hardcoding an interval.
     */
    val positionTtlSeconds: Int
) {
    fun isExpired(nowEpochSeconds: Long): Boolean = nowEpochSeconds >= expiresAtEpochSeconds

    /**
     * Broadcast interval: comfortably inside the TTL so one dropped request
     * does not drop you off the map.
     */
    val broadcastIntervalSeconds: Int get() = maxOf(5, positionTtlSeconds / 4)
}

/** Where you are, as broadcast to drivers around you. */
data class DrivePosition(
    val coordinate: Coordinate,
    val lane: ca.maplelane.domain.entities.LanePosition =
        ca.maplelane.domain.entities.LanePosition.CENTRE,
    /** Your position in traffic relative to an observer. Negative is behind. */
    val relativeDistanceMetres: Double = 0.0
)
