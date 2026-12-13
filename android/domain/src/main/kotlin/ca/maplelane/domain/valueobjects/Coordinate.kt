package ca.maplelane.domain.valueobjects

import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.sin
import kotlin.math.sqrt

/**
 * A point on the map, expressed without any dependency on a maps SDK.
 *
 * Keeping the domain free of platform types is what lets the same rules run on
 * a server, in a test, or behind a different map provider without modification.
 */
data class Coordinate(val latitude: Double, val longitude: Double) {

    /** Rough great-circle distance in metres. Good enough for "is this nearby?". */
    fun distanceTo(other: Coordinate): Double {
        val earthRadius = 6_371_000.0
        val dLat = (other.latitude - latitude) * Math.PI / 180
        val dLon = (other.longitude - longitude) * Math.PI / 180
        val a = sin(dLat / 2) * sin(dLat / 2) +
            cos(latitude * Math.PI / 180) * cos(other.latitude * Math.PI / 180) *
            sin(dLon / 2) * sin(dLon / 2)
        return earthRadius * 2 * atan2(sqrt(a), sqrt(1 - a))
    }

    companion object {
        /** Mount Hope, Hamilton, Ontario — the neighbourhood this build centres on. */
        val MOUNT_HOPE = Coordinate(43.1566, -79.9242)
    }
}
