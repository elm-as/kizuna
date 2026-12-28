package app.kizuna.ui

import android.provider.Settings
import app.kizuna.core.ui.R
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/**
 * Les magazines de prépublication japonais sont imprimés à l'encre unie sur des papiers teintés
 * bon marché : rose, vert d'eau, bleu, jaune. Kizuna reprend ce principe : une encre indigo,
 * et une feuille de couleur par activité. La nuit, l'encre devient le fond et le papier la lumière.
 */
@Immutable
data class Stock(val paper: Color, val ink: Color)

@Immutable
data class KizunaColors(
    val ink: Color,
    val paper: Color,
    val panel: Color,
    val muted: Color,
    val line: Color,
    val spot: Color,
    val onSpot: Color,
    val right: Color,
    val wrong: Color,
    val pink: Stock,
    val mint: Stock,
    val sky: Stock,
    val yellow: Stock,
    val dark: Boolean,
)

private val Indigo = Color(0xFF1B1F4B)
private val Light = KizunaColors(
    ink = Indigo, paper = Color(0xFFE9ECEE), panel = Color(0xFFFAFBFB), muted = Color(0xFF555B80), line = Color(0xFFC3C9D6),
    spot = Color(0xFFD1123F), onSpot = Color.White, right = Color(0xFF0D6B4F), wrong = Color(0xFFB5102F),
    pink = Stock(Color(0xFFFFC9D2), Indigo), mint = Stock(Color(0xFFBFE6CF), Indigo),
    sky = Stock(Color(0xFFBFD9F5), Indigo), yellow = Stock(Color(0xFFFFE27A), Indigo), dark = false,
)
private val Dark = KizunaColors(
    ink = Color(0xFFE8EBF7), paper = Color(0xFF0F1130), panel = Color(0xFF181B42), muted = Color(0xFFA4AAD0), line = Color(0xFF343A70),
    spot = Color(0xFFFF6F8B), onSpot = Color(0xFF2B0510), right = Color(0xFF7FD9B4), wrong = Color(0xFFFF8E9E),
    pink = Stock(Color(0xFF4A1E3A), Color(0xFFFFC9D2)), mint = Stock(Color(0xFF16404A), Color(0xFFBFE6CF)),
    sky = Stock(Color(0xFF1F3A70), Color(0xFFBFD9F5)), yellow = Stock(Color(0xFF4A3F1E), Color(0xFFFFE27A)), dark = true,
)

private val LocalColors = staticCompositionLocalOf { Light }
val LocalReducedMotion = staticCompositionLocalOf { false }

object Kizuna {
    val colors: KizunaColors @Composable @ReadOnlyComposable get() = LocalColors.current
}

private val Display = FontFamily(Font(R.font.dela_gothic_one, FontWeight.Black))
private fun display(size: Int, line: Int) = TextStyle(fontFamily = Display, fontWeight = FontWeight.Black, fontSize = size.sp, lineHeight = line.sp)

private val Type = Typography(
    displayLarge = display(56, 60),
    displayMedium = display(40, 46),
    headlineLarge = display(28, 34),
    headlineMedium = display(22, 28),
    titleLarge = TextStyle(fontWeight = FontWeight.Bold, fontSize = 20.sp, lineHeight = 27.sp),
    titleMedium = TextStyle(fontWeight = FontWeight.Bold, fontSize = 16.sp, lineHeight = 22.sp),
    bodyLarge = TextStyle(fontSize = 16.sp, lineHeight = 24.sp),
    bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 20.sp),
    labelLarge = TextStyle(fontWeight = FontWeight.Bold, fontSize = 15.sp, lineHeight = 20.sp),
    labelMedium = TextStyle(fontWeight = FontWeight.Medium, fontSize = 13.sp, lineHeight = 18.sp),
)

@Composable
fun KizunaTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    val c = if (dark) Dark else Light
    val context = LocalContext.current
    val reduced = remember { Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f }
    val base = if (dark) darkColorScheme() else lightColorScheme()
    val scheme = base.copy(
        primary = c.ink, onPrimary = c.paper, secondary = c.spot, onSecondary = c.onSpot, tertiary = c.sky.paper, onTertiary = c.sky.ink,
        primaryContainer = c.yellow.paper, onPrimaryContainer = c.yellow.ink, secondaryContainer = c.yellow.paper, onSecondaryContainer = c.yellow.ink,
        background = c.paper, onBackground = c.ink, surface = c.paper, onSurface = c.ink, surfaceVariant = c.panel, onSurfaceVariant = c.muted,
        surfaceContainer = c.panel, surfaceContainerHigh = c.panel, surfaceContainerHighest = c.panel, surfaceContainerLow = c.panel,
        outline = c.ink, outlineVariant = c.line, error = c.wrong, onError = if (dark) c.paper else Color.White,
    )
    CompositionLocalProvider(LocalColors provides c, LocalReducedMotion provides reduced) {
        // Une case de manga a des angles vifs : l'arrondi reste à peine perceptible.
        MaterialTheme(scheme, Shapes(RoundedCornerShape(2.dp), RoundedCornerShape(3.dp), RoundedCornerShape(4.dp), RoundedCornerShape(4.dp), RoundedCornerShape(6.dp)), Type, content)
    }
}
