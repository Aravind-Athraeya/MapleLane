package ca.maplelane.app.presentation.drive

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ca.maplelane.app.AppDependencies
import ca.maplelane.app.designsystem.*
import ca.maplelane.domain.entities.DriveSituation
import ca.maplelane.domain.entities.LanePosition
import ca.maplelane.domain.entities.NearbyDriver
import ca.maplelane.domain.valueobjects.Coordinate
import ca.maplelane.domain.valueobjects.ExperienceBand

/**
 * The screen you glance at, not the one you read.
 *
 * Large type, one instruction, lane-relative positions only. The domain picks
 * which advisory to show, so this never pauses to think.
 */
@Composable
fun DriveScreen(dependencies: AppDependencies, modifier: Modifier = Modifier) {
    var situation by remember { mutableStateOf<DriveSituation?>(null) }

    // Fifty metres, half the map's threshold: an advisory about the junction
    // behind you is worse than a redundant request.
    val here = dependencies.location?.rememberStablePosition(thresholdMetres = 50.0)
        ?: Coordinate.MOUNT_HOPE

    LaunchedEffect(here) {
        // Deliberately no "road clear" fallback on failure. An app that invents
        // reassurance when it cannot see the road is worse than one that admits
        // it cannot see the road.
        situation = runCatching {
            dependencies.loadDriveSituation(here)
        }.getOrNull()
    }

    val advisory = situation?.advisory ?: DriveSituation.Advisory.UNAVAILABLE
    val alerting = situation != null && advisory.kind != DriveSituation.Advisory.Kind.CLEAR

    Column(
        modifier
            .fillMaxSize()
            .padding(Spacing.m),
        verticalArrangement = Arrangement.spacedBy(Spacing.m)
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .background(
                    if (alerting) Palette.MapleRed else Palette.Asphalt700,
                    RoundedCornerShape(12.dp)
                )
                .padding(Spacing.m),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Text(
                advisoryTitle(advisory),
                fontSize = 24.sp,
                fontWeight = FontWeight.ExtraBold,
                color = if (alerting) Color.White else Palette.Paint
            )
            Text(
                advisoryDetail(advisory),
                fontSize = 14.sp,
                color = if (alerting) Color.White.copy(alpha = 0.85f) else Palette.PaintDim
            )
        }

        Row(
            Modifier
                .weight(1f)
                .fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(Spacing.s)
        ) {
            LanePosition.values().forEach { lane ->
                LaneColumn(
                    lane = lane,
                    drivers = situation?.driversIn(lane) ?: emptyList(),
                    isOwnLane = lane == LanePosition.CENTRE,
                    modifier = Modifier.weight(1f)
                )
            }
        }

        Row(horizontalArrangement = Arrangement.spacedBy(Spacing.m)) {
            ExperienceBand.values().forEach { band ->
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(
                        Modifier
                            .size(9.dp)
                            .background(band.tint, RoundedCornerShape(2.dp))
                    )
                    Spacer(Modifier.width(5.dp))
                    Text(band.displayName, fontSize = 10.sp, color = Palette.PaintDim)
                }
            }
        }
    }
}

@Composable
private fun LaneColumn(
    lane: LanePosition,
    drivers: List<NearbyDriver>,
    isOwnLane: Boolean,
    modifier: Modifier = Modifier
) {
    BoxWithConstraints(
        modifier
            .fillMaxHeight()
            .background(Palette.Asphalt700, RoundedCornerShape(10.dp))
            .border(
                if (isOwnLane) 1.5.dp else 1.dp,
                if (isOwnLane) Palette.Brick else Palette.Asphalt600,
                RoundedCornerShape(10.dp)
            )
    ) {
        val height = maxHeight

        drivers.forEach { driver ->
            // Maps -250..+250 m onto the column, ahead at the top.
            val fraction = (0.5 - driver.relativeDistanceMetres.coerceIn(-250.0, 250.0) / 500)
            Box(
                Modifier
                    .align(Alignment.TopCenter)
                    .offset(y = height * fraction.toFloat() - 20.dp)
                    .size(width = 26.dp, height = 40.dp)
                    .background(driver.band.tint, RoundedCornerShape(5.dp)),
                contentAlignment = Alignment.Center
            ) {
                Text(
                    driver.licenceClass.displayName,
                    fontSize = 9.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                    color = Palette.Asphalt900
                )
            }
        }

        if (isOwnLane) {
            Box(
                Modifier
                    .align(Alignment.Center)
                    .size(width = 26.dp, height = 40.dp)
                    .background(Palette.Paint, RoundedCornerShape(5.dp))
            )
        }

        Text(
            if (isOwnLane) "YOU" else lane.displayName.uppercase(),
            fontSize = 9.sp,
            fontFamily = FontFamily.Monospace,
            fontWeight = FontWeight.SemiBold,
            color = if (isOwnLane) Palette.Brick else Palette.PaintFaint,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .padding(bottom = 6.dp)
        )
    }
}

/**
 * The headline, as the service phrased it.
 *
 * The one piece of phrasing left on the client is which side a driver is on:
 * that is a property of this screen's layout, not of the road.
 */
private fun advisoryTitle(advisory: DriveSituation.Advisory): String {
    val driver = advisory.driver
    if (advisory.kind == DriveSituation.Advisory.Kind.CAUTION_NEARBY && driver != null) {
        val side = if (driver.lane == LanePosition.CENTRE) "in your lane"
        else "on your ${driver.lane.wireName}"
        return "${driver.band.displayName} driver $side"
    }

    val hotspot = advisory.hotspot
    if (advisory.kind == DriveSituation.Advisory.Kind.HOTSPOT_AHEAD &&
        hotspot != null && advisory.distanceMetres != null
    ) {
        return "${hotspot.name} in ${advisory.distanceMetres} m"
    }

    return advisory.headline
}

/** The supporting sentence, as the service phrased it. */
private fun advisoryDetail(advisory: DriveSituation.Advisory): String {
    val hotspot = advisory.hotspot
    if (advisory.kind == DriveSituation.Advisory.Kind.HOTSPOT_AHEAD && hotspot != null) {
        val peak = hotspot.peakWindow
            ?: return "${hotspot.totalCollisions} collisions recorded here."
        return "${hotspot.totalCollisions} collisions in ${hotspot.yearsOfData} years. " +
            "Worst between ${peak.startHour}:00 and ${peak.endHour}:00."
    }
    return advisory.message
}
