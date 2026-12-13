package ca.maplelane.app.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import ca.maplelane.domain.valueobjects.ExperienceBand

/** Shared card chrome so every screen looks like the same app. */
fun Modifier.cardStyle(): Modifier = this
    .fillMaxWidth()
    .background(Palette.Asphalt700, RoundedCornerShape(12.dp))
    .border(1.dp, Palette.Asphalt600, RoundedCornerShape(12.dp))
    .padding(Spacing.m)

/** An uppercase monospaced label. Road signage register. */
@Composable
fun TokenLabel(text: String, modifier: Modifier = Modifier) {
    Text(
        text = text.uppercase(),
        fontFamily = FontFamily.Monospace,
        fontSize = 11.sp,
        fontWeight = FontWeight.SemiBold,
        letterSpacing = 1.2.sp,
        color = Palette.PaintFaint,
        modifier = modifier
    )
}

/** The band pill shown beside a driver anywhere in the app. */
@Composable
fun BandChip(band: ExperienceBand, modifier: Modifier = Modifier, compact: Boolean = false) {
    Box(
        modifier = modifier
            .background(band.tint, RoundedCornerShape(4.dp))
            .padding(horizontal = if (compact) 6.dp else 9.dp, vertical = if (compact) 3.dp else 4.dp)
    ) {
        Text(
            text = band.displayName.uppercase(),
            fontFamily = FontFamily.Monospace,
            fontSize = if (compact) 9.sp else 11.sp,
            fontWeight = FontWeight.Bold,
            letterSpacing = 0.8.sp,
            color = Palette.Asphalt900
        )
    }
}
