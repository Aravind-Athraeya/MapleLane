package ca.maplelane.app.presentation.insights

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ca.maplelane.app.AppDependencies
import ca.maplelane.app.designsystem.*
import ca.maplelane.domain.entities.CollisionHotspot

/**
 * The half of the product that works with zero other users: collision history
 * for places you actually drive through.
 */
@Composable
fun InsightsScreen(dependencies: AppDependencies, modifier: Modifier = Modifier) {
    var hotspots by remember { mutableStateOf<List<CollisionHotspot>>(emptyList()) }
    LaunchedEffect(Unit) { hotspots = dependencies.fetchCollisionHotspots() }

    LazyColumn(
        modifier = modifier
            .fillMaxSize()
            .padding(horizontal = Spacing.m),
        verticalArrangement = Arrangement.spacedBy(Spacing.m),
        contentPadding = PaddingValues(vertical = Spacing.m)
    ) {
        item {
            Text(
                "Insights",
                fontSize = 28.sp,
                fontWeight = FontWeight.Bold,
                color = Palette.Paint
            )
        }

        items(hotspots) { hotspot -> HotspotCard(hotspot) }

        // Shown only while something on screen is still carrying invented
        // figures. Driven by the service's per-hotspot isPlaceholder rather
        // than hardcoded, so a partial import of real Ontario data retires the
        // disclaimer exactly where it stops being true — and the day the last
        // placeholder goes, this disappears on its own with no app release.
        if (hotspots.any { it.isPlaceholder }) {
            item {
                Text(
                    "Counts shown are development placeholders, not official records.",
                    fontSize = 11.sp,
                    color = Palette.PaintFaint
                )
            }
        }
    }
}

@Composable
private fun HotspotCard(hotspot: CollisionHotspot) {
    Column(
        modifier = Modifier.cardStyle(),
        verticalArrangement = Arrangement.spacedBy(Spacing.s)
    ) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Column(Modifier.weight(1f)) {
                Text(
                    hotspot.name,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = Palette.Paint
                )
                Text(hotspot.municipality, fontSize = 12.sp, color = Palette.PaintDim)
            }
            Box(
                Modifier
                    .background(hotspot.severity.tint, RoundedCornerShape(4.dp))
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

        Row(horizontalArrangement = Arrangement.spacedBy(Spacing.l)) {
            Stat("${hotspot.totalCollisions}", "collisions")
            Stat("${hotspot.collisionsPerYear.toInt()}", "per year")
            Stat("${(hotspot.rearEndShare * 100).toInt()}%", "rear-end")
        }

        HourStrip(hotspot.collisionsByHour)

        hotspot.peakWindow?.let { peak ->
            Text(
                "Worst between ${peak.startHour}:00 and ${peak.endHour}:00, " +
                    "${peak.count} of ${hotspot.totalCollisions} collisions.",
                fontSize = 12.sp,
                color = Palette.PaintDim
            )
        }
    }
}

@Composable
private fun Stat(value: String, caption: String) {
    Column {
        Text(
            value,
            fontSize = 16.sp,
            fontFamily = FontFamily.Monospace,
            fontWeight = FontWeight.SemiBold,
            color = Palette.Paint
        )
        Text(caption, fontSize = 9.sp, color = Palette.PaintFaint)
    }
}

/**
 * A 24-bucket histogram. One scale places every bar, and the peak pair takes
 * the brick accent so the worst window reads without counting.
 */
@Composable
private fun HourStrip(hours: List<Int>) {
    if (hours.size != 24) return
    val maximum = (hours.maxOrNull() ?: 1).coerceAtLeast(1)
    val peakStart = (0 until 24).maxByOrNull { hours[it] + hours[(it + 1) % 24] } ?: 0

    Row(
        Modifier
            .fillMaxWidth()
            .height(44.dp),
        horizontalArrangement = Arrangement.spacedBy(2.dp),
        verticalAlignment = Alignment.Bottom
    ) {
        hours.forEachIndexed { index, count ->
            val isPeak = index == peakStart || index == (peakStart + 1) % 24
            Box(
                Modifier
                    .weight(1f)
                    .fillMaxHeight(
                        (count.toFloat() / maximum).coerceAtLeast(0.04f)
                    )
                    .background(
                        if (isPeak) Palette.Brick else Palette.Asphalt600,
                        RoundedCornerShape(topStart = 2.dp, topEnd = 2.dp)
                    )
            )
        }
    }
    Text(
        "midnight to midnight, peak bar is $maximum",
        fontSize = 9.sp,
        fontFamily = FontFamily.Monospace,
        color = Palette.PaintFaint
    )
}
