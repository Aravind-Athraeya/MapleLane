package ca.maplelane.app.presentation.map

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ca.maplelane.app.designsystem.Palette
import ca.maplelane.app.designsystem.Spacing
import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import com.google.android.gms.maps.model.CameraPosition
import ca.maplelane.app.R
import com.google.android.gms.maps.model.LatLng
import com.google.android.gms.maps.model.MapStyleOptions
import com.google.maps.android.compose.GoogleMap
import com.google.maps.android.compose.MapProperties
import com.google.maps.android.compose.MapType
import com.google.maps.android.compose.MapUiSettings
import com.google.maps.android.compose.Marker
import com.google.maps.android.compose.MarkerState
import com.google.maps.android.compose.rememberCameraPositionState

/**
 * The map drawn by Google.
 *
 * Selected by `maps.renderer: google` on the service, so switching vendor
 * is a restart rather than a release. Google draws its own logo and the
 * "Legal" link, which is what its terms require, so unlike OpenStreetMap
 * there is no attribution for this app to add.
 *
 * The key lives in local.properties and reaches the SDK through a manifest
 * placeholder — never in the repository, never in a build file.
 */
@Composable
fun GoogleRoadMap(
    here: Coordinate,
    drivers: List<NearbyDriver>,
    hotspots: List<CollisionHotspot>,
    modifier: Modifier = Modifier
) {
    if (!hasMapsKey(LocalContext.current)) {
        MissingKeyNotice(modifier)
        return
    }

    val context = LocalContext.current
    val camera = rememberCameraPositionState {
        position = CameraPosition.fromLatLngZoom(LatLng(here.latitude, here.longitude), 12.5f)
    }

    GoogleMap(
        modifier = modifier,
        cameraPositionState = camera,
        properties = remember(context) {
            // Normal rather than terrain or satellite: this screen is read
            // at a glance in a car, and imagery costs legibility for
            // detail nobody is looking for.
            //
            // The night style is not a preference. Asphalt is the design —
            // this app is looked at behind a windshield, frequently in the
            // dark — and a white map at night is a headlight in the cabin.
            // Points of interest are off for the same reason: a restaurant
            // pin is one more thing to look at while driving. Highways keep
            // the app's own amber so the route reads against them.
            MapProperties(
                mapType = MapType.NORMAL,
                mapStyleOptions = MapStyleOptions.loadRawResourceStyle(
                    context, R.raw.maps_night
                )
            )
        },
        uiSettings = remember {
            // No tilt, no rotate, no indoor. A map that has been spun
            // sideways is a map a driver has to re-orient before reading.
            MapUiSettings(
                tiltGesturesEnabled = false,
                rotationGesturesEnabled = false,
                indoorLevelPickerEnabled = false,
                mapToolbarEnabled = false
            )
        }
    ) {
        for (hotspot in hotspots) {
            Marker(
                state = MarkerState(
                    LatLng(hotspot.coordinate.latitude, hotspot.coordinate.longitude)
                ),
                title = hotspot.name,
                snippet = "${hotspot.totalCollisions} collisions · ${hotspot.severityDisplayName}"
            )
        }
        for (driver in drivers) {
            Marker(
                state = MarkerState(
                    LatLng(driver.coordinate.latitude, driver.coordinate.longitude)
                ),
                title = driver.band.name.lowercase().replaceFirstChar { it.uppercase() },
                // Band and guidance only. There is no score on a
                // NearbyDriver and there is nowhere here to put one.
                snippet = driver.bandGuidance
            )
        }
    }
}

/**
 * Says the key is missing rather than showing Google's grey nothing.
 *
 * Without a key the SDK renders an empty grid and logs to logcat, which
 * looks like a broken app rather than an unconfigured one.
 */
@Composable
private fun MissingKeyNotice(modifier: Modifier = Modifier) {
    Box(modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Text(
            "No Google Maps key.\nAdd MAPS_API_KEY to android/local.properties.",
            color = Palette.Paint,
            fontSize = 13.sp,
            modifier = Modifier.padding(Spacing.l)
        )
    }
}

/** Whether a key reached the manifest at build time. */
private fun hasMapsKey(context: android.content.Context): Boolean = runCatching {
    val info = context.packageManager.getApplicationInfo(
        context.packageName, android.content.pm.PackageManager.GET_META_DATA
    )
    !info.metaData?.getString("com.google.android.geo.API_KEY").isNullOrBlank()
}.getOrDefault(false)
