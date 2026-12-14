package ca.maplelane.app.presentation.map

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.layout.*
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ca.maplelane.app.AppDependencies
import ca.maplelane.app.designsystem.*
import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.MapRenderer
import ca.maplelane.domain.valueobjects.ExperienceBand

/**
 * A schematic map drawn on a Canvas rather than Google Maps.
 *
 * Google's SDK needs a billable API key; this needs nothing, works offline, and
 * proves the point the architecture makes: `Coordinate` is two plain doubles, so
 * the map provider is a presentation detail. Swapping in Google Maps or Mapbox
 * means replacing this file and nothing below it.
 */
@Composable
fun RoadMapScreen(
    dependencies: AppDependencies,
    modifier: Modifier = Modifier,
    onOpenDriveMode: () -> Unit
) {
    var drivers by remember { mutableStateOf<List<NearbyDriver>>(emptyList()) }
    var hotspots by remember { mutableStateOf<List<CollisionHotspot>>(emptyList()) }
    // Where the phone is, not where Hamilton is. Falls back to Mount Hope
    // when there is no fix, and the banner below says so.
    val location = dependencies.location
    val here = location?.rememberStablePosition() ?: Coordinate.MOUNT_HOPE

    // Which map this deployment wants drawn. Falls back to schematic until
    // the service answers, so the screen is never blank waiting on config.
    var renderer by remember { mutableStateOf(MapRenderer.SCHEMATIC) }
    LaunchedEffect(Unit) {
        renderer = runCatching { dependencies.clientConfigRepository.current() }
            .getOrNull()?.mapRenderer ?: MapRenderer.SCHEMATIC
    }

    LaunchedEffect(here) {
        drivers = dependencies.fetchNearbyDrivers(coordinate = here)
        hotspots = dependencies.fetchCollisionHotspots()
    }

    val nearest = hotspots.minByOrNull { here.distanceTo(it.coordinate) }
    val learners = drivers.count { it.band == ExperienceBand.LEARNING }

    Column(modifier.fillMaxSize()) {
        Text(
            "On the road",
            fontSize = 22.sp,
            fontWeight = FontWeight.Bold,
            color = Palette.Paint,
            modifier = Modifier.padding(Spacing.m)
        )

        Box(
            Modifier
                .weight(1f)
                .fillMaxWidth()
                .background(Palette.Asphalt800)
        ) {
            when (renderer) {
                MapRenderer.GOOGLE ->
                    GoogleRoadMap(here, drivers, hotspots, Modifier.fillMaxSize())
                // Schematic, Apple (which does not exist here) and
                // OpenStreetMap all land on the app's own drawing for now:
                // OSM tiles on Android need a tile source of their own,
                // which is a deployment decision rather than a code one.
                else -> SchematicMap(here, drivers, hotspots, Modifier.fillMaxSize())
            }

            // A map that quietly shows the wrong city looks exactly like one
            // that is right, so the absence of a fix is stated rather than
            // implied.
            if (renderer != MapRenderer.GOOGLE && location?.isUsingFallback != false) {
                Text(
                    "No location fix — showing Mount Hope",
                    fontSize = 12.sp,
                    color = Palette.Paint,
                    modifier = Modifier
                        .align(Alignment.TopCenter)
                        .padding(Spacing.s)
                        .background(Palette.Asphalt700, RoundedCornerShape(12.dp))
                        .padding(horizontal = Spacing.m, vertical = 6.dp)
                )
            }
        }

        Column(
            Modifier
                .fillMaxWidth()
                .background(Palette.Asphalt800)
                .padding(Spacing.m),
            verticalArrangement = Arrangement.spacedBy(Spacing.s)
        ) {
            nearest?.let { hotspot ->
                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(Modifier.weight(1f)) {
                        Text(
                            hotspot.name,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = Palette.Paint
                        )
                        Text(
                            "%.1f km away".format(here.distanceTo(hotspot.coordinate) / 1000),
                            fontSize = 12.sp,
                            color = Palette.PaintDim
                        )
                    }
                    Box(
                        Modifier
                            .background(hotspot.severity.tint, androidx.compose.foundation.shape.RoundedCornerShape(4.dp))
                            .padding(horizontal = 7.dp, vertical = 3.dp)
                    ) {
                        Text(
                            hotspot.severity.displayName.uppercase(),
                            fontSize = 10.sp,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Bold,
                            color = Palette.Asphalt900
                        )
                    }
                }

                Row(horizontalArrangement = Arrangement.spacedBy(Spacing.m)) {
                    Figure("${hotspot.totalCollisions}", "collisions in ${hotspot.yearsOfData} yrs")
                    hotspot.peakWindow?.let { peak ->
                        Figure(hourRange(peak.startHour, peak.endHour), "peak window")
                    }
                    Figure("${(hotspot.rearEndShare * 100).toInt()}%", "rear-end")
                }
            }

            if (learners > 0) {
                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        if (learners == 1) "1 learning driver nearby"
                        else "$learners learning drivers nearby",
                        fontSize = 12.sp,
                        color = ExperienceBand.LEARNING.tint
                    )
                    Text(
                        "Drive mode",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = Palette.Brick,
                        modifier = Modifier.clickable { onOpenDriveMode() }
                    )
                }
            }
        }
    }
}

@Composable
private fun Figure(value: String, caption: String) {
    Column {
        Text(
            value,
            fontSize = 17.sp,
            fontFamily = FontFamily.Monospace,
            fontWeight = FontWeight.SemiBold,
            color = Palette.Paint
        )
        Text(caption, fontSize = 9.sp, color = Palette.PaintFaint)
    }
}

/**
 * Projects latitude and longitude onto the canvas with you at the centre.
 *
 * Flat projection: fine over a couple of kilometres, meaningless over a country,
 * which is all this view needs.
 */
@Composable
private fun SchematicMap(
    here: Coordinate,
    drivers: List<NearbyDriver>,
    hotspots: List<CollisionHotspot>,
    modifier: Modifier = Modifier
) {
    Canvas(modifier) {
        val spanDegrees = 0.09
        fun project(c: Coordinate): Offset = Offset(
            x = size.width / 2 + ((c.longitude - here.longitude) / spanDegrees * size.width).toFloat(),
            y = size.height / 2 - ((c.latitude - here.latitude) / spanDegrees * size.height).toFloat()
        )

        // A faint grid, so the plot reads as a map rather than a scatter chart.
        val step = size.width / 6
        for (i in 0..6) {
            drawLine(Palette.Asphalt600, Offset(i * step, 0f), Offset(i * step, size.height), 1f)
            drawLine(Palette.Asphalt600, Offset(0f, i * step), Offset(size.width, i * step), 1f)
        }

        hotspots.forEach { hotspot ->
            val centre = project(hotspot.coordinate)
            val radius = when (hotspot.severity) {
                CollisionHotspot.Severity.LOW -> 22f
                CollisionHotspot.Severity.MODERATE -> 32f
                CollisionHotspot.Severity.HIGH -> 44f
            }
            drawCircle(hotspot.severity.tint.copy(alpha = 0.18f), radius, centre)
            drawCircle(hotspot.severity.tint.copy(alpha = 0.45f), radius * 0.4f, centre)
        }

        drivers.forEach { driver ->
            val centre = project(driver.coordinate)
            drawCircle(Palette.Asphalt900, 17f, centre)
            drawCircle(driver.band.tint, 14f, centre)
        }

        // You, last, so nothing covers it.
        val me = project(here)
        drawCircle(Palette.Brick.copy(alpha = 0.25f), 26f, me)
        drawCircle(Palette.Paint, 9f, me)
        drawCircle(Palette.Brick, 9f, me, style = androidx.compose.ui.graphics.drawscope.Stroke(3f))
    }
}

private fun hourRange(start: Int, end: Int): String {
    fun label(hour: Int) = if (hour % 12 == 0) 12 else hour % 12
    return "${label(start)}-${label(end)}${if (start < 12) "am" else "pm"}"
}
