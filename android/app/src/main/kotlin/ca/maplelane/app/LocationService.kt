package ca.maplelane.app

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.os.Looper
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.core.content.ContextCompat
import ca.maplelane.domain.valueobjects.Coordinate

/**
 * Where the phone actually is.
 *
 * Until v0.4.0 every screen used a `Coordinate.MOUNT_HOPE` constant. This is
 * the one file in the app that talks to the platform location API, so
 * `:domain` keeps its plain two-doubles Coordinate and nothing below `:app`
 * imports anything from Android.
 *
 * The platform LocationManager rather than Play Services: fused location
 * would be more accurate and would add a dependency on Google Play being
 * present, which it is not on every Android device this might run on. For
 * "which junction, which lane" the platform provider is enough.
 *
 * Foreground only, deliberately. Background location would let the app
 * broadcast a position while the driver believes they have stopped, which is
 * the "only while moving" rule broken quietly.
 */
class LocationService(private val context: Context) {

    private val manager: LocationManager? =
        ContextCompat.getSystemService(context, LocationManager::class.java)

    // Compose state, not a plain field: a screen reading [bestEffort] must
    // recompose when the first fix lands, or the map stays on the fallback
    // for the whole drive and looks exactly as if it were right.
    private var latest by mutableStateOf<Coordinate?>(null)

    private val listeners = mutableListOf<(Coordinate) -> Unit>()

    private val listener = LocationListener { location -> publish(location) }

    /** Whether the user has granted a location permission. */
    val isAuthorized: Boolean
        get() = ContextCompat.checkSelfPermission(
            context, Manifest.permission.ACCESS_FINE_LOCATION
        ) == PackageManager.PERMISSION_GRANTED ||
            ContextCompat.checkSelfPermission(
                context, Manifest.permission.ACCESS_COARSE_LOCATION
            ) == PackageManager.PERMISSION_GRANTED

    /**
     * The best position available right now.
     *
     * Falls back to Mount Hope so a screen always has somewhere to centre,
     * but [isUsingFallback] says so — a map silently showing the wrong city
     * is worse than one that admits it has no fix yet.
     */
    val bestEffort: Coordinate get() = latest ?: Coordinate.MOUNT_HOPE

    val isUsingFallback: Boolean get() = latest == null

    /**
     * The position to ask the service about, changing only when the driver
     * has actually gone somewhere.
     *
     * [bestEffort] moves with every fix, which at ten metres apiece would
     * re-query the service while the car sits at a red light. Keying a
     * `LaunchedEffect` on this instead refetches when the answer could
     * plausibly differ and not before.
     */
    @Composable
    fun rememberStablePosition(thresholdMetres: Double = 100.0): Coordinate {
        val here = bestEffort
        var anchor by remember { mutableStateOf(here) }
        if (anchor.distanceTo(here) >= thresholdMetres) {
            anchor = here
        }
        return anchor
    }

    /** Starts delivering positions. Safe to call repeatedly. */
    fun start() {
        val manager = manager ?: return
        if (!isAuthorized) return

        // Ten metres and five seconds: plenty for "which junction, which
        // lane", and it avoids waking the app for GPS jitter at a red light.
        runCatching {
            manager.requestLocationUpdates(
                LocationManager.GPS_PROVIDER, 5_000L, 10f, listener, Looper.getMainLooper()
            )
        }
        runCatching {
            manager.requestLocationUpdates(
                LocationManager.NETWORK_PROVIDER, 5_000L, 10f, listener, Looper.getMainLooper()
            )
        }
    }

    fun stop() {
        runCatching { manager?.removeUpdates(listener) }
    }

    /** Registers a callback fired on every new fix. */
    fun onUpdate(handler: (Coordinate) -> Unit) {
        listeners += handler
        latest?.let(handler)
    }

    private fun publish(location: Location) {
        val coordinate = Coordinate(location.latitude, location.longitude)
        latest = coordinate
        listeners.forEach { it(coordinate) }
    }
}
