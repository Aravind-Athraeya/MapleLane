package ca.maplelane.app.designsystem

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import ca.maplelane.domain.entities.CollisionHotspot
import ca.maplelane.domain.valueobjects.ExperienceBand

/**
 * Design tokens in one place, matching the iOS build's Theme.swift exactly.
 *
 * Composables reference [Palette] rather than literal colours, so the whole app
 * re-skins from this file.
 */
object Palette {
    val Asphalt900 = Color(0xFF15171A)
    val Asphalt800 = Color(0xFF1B1E22)
    val Asphalt700 = Color(0xFF23272C)
    val Asphalt600 = Color(0xFF2E333A)

    val Brick = Color(0xFFD4832F)
    val BrickDeep = Color(0xFFA85C21)
    val MapleRed = Color(0xFFC2412B)

    val Paint = Color(0xFFE8E4DC)
    val PaintDim = Color(0xFF9BA2AB)
    val PaintFaint = Color(0xFF6B737C)
}

object Spacing {
    val xs = 4.dp
    val s = 8.dp
    val m = 16.dp
    val l = 24.dp
    val xl = 32.dp
}

/** Semantic colour, kept separate from the brick accent so a band never reads as a button. */
val ExperienceBand.tint: Color
    get() = when (this) {
        ExperienceBand.LEARNING -> Color(0xFFE0A33A)
        ExperienceBand.BUILDING -> Color(0xFFC9A24B)
        ExperienceBand.ESTABLISHED -> Color(0xFF5E9B7A)
        ExperienceBand.SEASONED -> Color(0xFF3E8C64)
    }

val CollisionHotspot.Severity.tint: Color
    get() = when (this) {
        CollisionHotspot.Severity.LOW -> Palette.PaintDim
        CollisionHotspot.Severity.MODERATE -> Palette.Brick
        CollisionHotspot.Severity.HIGH -> Palette.MapleRed
    }

private val MapleLaneColours = darkColorScheme(
    primary = Palette.Brick,
    onPrimary = Palette.Asphalt900,
    secondary = Palette.BrickDeep,
    error = Palette.MapleRed,
    background = Palette.Asphalt900,
    onBackground = Palette.Paint,
    surface = Palette.Asphalt700,
    onSurface = Palette.Paint,
    surfaceVariant = Palette.Asphalt600,
    onSurfaceVariant = Palette.PaintDim
)

/**
 * Always dark. [isSystemInDarkTheme] is deliberately ignored — see the comment
 * on the window theme.
 */
@Composable
fun MapleLaneTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = MapleLaneColours, content = content)
}
