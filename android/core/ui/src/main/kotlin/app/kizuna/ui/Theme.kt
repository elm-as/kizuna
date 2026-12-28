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
 * Une planche de manga : encre noire, papier blanc, gris de trame. La couleur est une récompense,
 * elle n'apparaît que sur une bonne réponse, une victoire ou un succès débloqué.
 * La nuit, la page devient noire et les dessins gardent leur papier.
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
    /** Rouge corail : temps presque écoulé, points gagnés. */
    val spot: Color,
    val wrong: Color,
    /** Gris de trame, pour les messages et les choix appariés. */
    val quiet: Stock,
    /** Négatif : l'élément choisi. */
    val picked: Stock,
    /** Jaune soleil : ce qui est juste ou gagné. */
    val win: Stock,
    val dark: Boolean,
)

val Ink = Color(0xFF0B0A0D)
private val Sun = Stock(Color(0xFFFFC914), Ink)
private val Light = KizunaColors(
    ink = Ink, paper = Color.White, panel = Color.White, muted = Color(0xFF5B5A63), line = Color(0xFFC6C5CC),
    spot = Color(0xFFCF1238), wrong = Color(0xFFB5102F),
    quiet = Stock(Color(0xFFE7E6EA), Ink), picked = Stock(Ink, Color.White), win = Sun, dark = false,
)
private val Snow = Color(0xFFF5F4F7)
private val Dark = KizunaColors(
    ink = Snow, paper = Ink, panel = Color(0xFF17161B), muted = Color(0xFFADABB6), line = Color(0xFF46444F),
    spot = Color(0xFFFF7088), wrong = Color(0xFFFF8E9E),
    quiet = Stock(Color(0xFF2B2932), Snow), picked = Stock(Snow, Ink), win = Sun, dark = true,
)

private val LocalColors = staticCompositionLocalOf { Light }
val LocalReducedMotion = staticCompositionLocalOf { false }

object Kizuna {
    val colors: KizunaColors @Composable @ReadOnlyComposable get() = LocalColors.current
}

val Display = FontFamily(Font(R.font.dela_gothic_one, FontWeight.Black))
private fun display(size: Int, line: Int) = TextStyle(fontFamily = Display, fontWeight = FontWeight.Black, fontSize = size.sp, lineHeight = line.sp)

private val Type = Typography(
    displayLarge = display(56, 60),
    displayMedium = display(40, 46),
    headlineLarge = display(28, 34),
    headlineMedium = display(22, 28),
    headlineSmall = display(17, 22),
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
        primary = c.ink, onPrimary = c.paper, secondary = c.ink, onSecondary = c.paper, tertiary = c.spot, onTertiary = c.paper,
        primaryContainer = c.ink, onPrimaryContainer = c.paper, secondaryContainer = c.ink, onSecondaryContainer = c.paper,
        background = c.paper, onBackground = c.ink, surface = c.paper, onSurface = c.ink, surfaceVariant = c.panel, onSurfaceVariant = c.muted,
        surfaceContainer = c.panel, surfaceContainerHigh = c.panel, surfaceContainerHighest = c.panel, surfaceContainerLow = c.panel,
        outline = c.ink, outlineVariant = c.line, error = c.wrong, onError = c.paper,
    )
    CompositionLocalProvider(LocalColors provides c, LocalReducedMotion provides reduced) {
        // Une case de manga a des angles vifs : l'arrondi reste à peine perceptible.
        MaterialTheme(scheme, Shapes(RoundedCornerShape(2.dp), RoundedCornerShape(3.dp), RoundedCornerShape(4.dp), RoundedCornerShape(4.dp), RoundedCornerShape(6.dp)), Type, content)
    }
}
