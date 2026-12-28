package app.kizuna.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.kizuna.core.ui.R
import app.kizuna.domain.ApiException
import app.kizuna.domain.NetworkException

/** Trame de points, comme sur une planche : la densité augmente vers le coin inférieur droit. */
fun Modifier.screentone(color: Color, step: Dp = 9.dp): Modifier = clipToBounds().drawBehind {
    val s = step.toPx()
    var row = 0
    var y = 0f
    while (y < size.height + s) {
        var x = if (row % 2 == 0) 0f else s / 2
        while (x < size.width + s) {
            val t = ((x / size.width) + (y / size.height)) / 2f
            val r = s * 0.42f * ((t - 0.45f) / 0.55f).coerceIn(0f, 1f)
            if (r > 0.4f) drawCircle(color, r, Offset(x, y))
            x += s
        }
        y += s / 2
        row++
    }
}

/** Case : filet d'encre, papier uni, trame facultative. */
@Composable
fun Panel(
    modifier: Modifier = Modifier,
    stock: Stock? = null,
    tone: Boolean = false,
    onClick: (() -> Unit)? = null,
    padding: PaddingValues = PaddingValues(16.dp),
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = Kizuna.colors
    val paper = stock?.paper ?: c.panel
    val ink = stock?.ink ?: c.ink
    Column(
        modifier
            .background(paper)
            .then(if (tone) Modifier.screentone(ink.copy(alpha = 0.16f)) else Modifier)
            .border(2.dp, ink)
            .then(if (onClick != null) Modifier.clickable(role = Role.Button, onClick = onClick) else Modifier)
            .padding(padding),
        verticalArrangement = Arrangement.Center,
    ) {
        androidx.compose.runtime.CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides ink) { content() }
    }
}

@Composable
fun PrimaryButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true, busy: Boolean = false) {
    val c = Kizuna.colors
    Button(
        onClick, modifier.heightIn(min = 52.dp), enabled = enabled && !busy, shape = MaterialTheme.shapes.small,
        colors = ButtonDefaults.buttonColors(c.spot, c.onSpot, c.line, c.muted),
    ) {
        if (busy) CircularProgressIndicator(Modifier.size(20.dp), color = c.muted, strokeWidth = 2.dp) else Text(text, textAlign = TextAlign.Center)
    }
}

@Composable
fun SecondaryButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    OutlinedButton(
        onClick, modifier.heightIn(min = 52.dp), enabled = enabled, shape = MaterialTheme.shapes.small,
        colors = ButtonDefaults.outlinedButtonColors(contentColor = Kizuna.colors.ink, disabledContentColor = Kizuna.colors.muted),
        border = BorderStroke(2.dp, if (enabled) Kizuna.colors.ink else Kizuna.colors.line),
    ) { Text(text, textAlign = TextAlign.Center) }
}

@Composable
fun ScreenTitle(text: String, modifier: Modifier = Modifier) =
    Text(text, modifier.semantics { heading() }, style = MaterialTheme.typography.headlineLarge)

@Composable
fun SectionTitle(text: String, modifier: Modifier = Modifier) =
    Text(text, modifier.semantics { heading() }, style = MaterialTheme.typography.titleLarge)

/** Colonne défilante centrée, large de 640 dp au plus : le même écran reste lisible du téléphone à la tablette. */
@Composable
fun Page(modifier: Modifier = Modifier, padding: PaddingValues = PaddingValues(), maxWidth: Dp = 640.dp, content: @Composable ColumnScope.() -> Unit) {
    Box(modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(padding), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = maxWidth).fillMaxWidth().padding(horizontal = 20.dp, vertical = 20.dp), verticalArrangement = Arrangement.spacedBy(16.dp), content = content)
    }
}

@Composable
fun Loading(modifier: Modifier = Modifier) {
    val label = stringResource(R.string.loading)
    Box(modifier.fillMaxSize().semantics { liveRegion = LiveRegionMode.Polite }, Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(12.dp)) {
            CircularProgressIndicator(Modifier.clearAndSetSemantics {}, color = Kizuna.colors.spot)
            Text(label, color = Kizuna.colors.muted)
        }
    }
}

@Composable
fun ErrorState(error: Throwable, onRetry: () -> Unit, modifier: Modifier = Modifier) {
    Box(modifier.fillMaxSize().padding(24.dp), Alignment.Center) {
        Column(Modifier.widthIn(max = 420.dp), Arrangement.spacedBy(16.dp), Alignment.CenterHorizontally) {
            Text(errorText(error), Modifier.semantics { liveRegion = LiveRegionMode.Assertive }, textAlign = TextAlign.Center, style = MaterialTheme.typography.bodyLarge)
            PrimaryButton(stringResource(R.string.retry), onRetry)
        }
    }
}

@Composable
fun Notice(text: String, modifier: Modifier = Modifier, stock: Stock = Kizuna.colors.yellow) {
    Text(
        text,
        modifier.fillMaxWidth().background(stock.paper).padding(12.dp).semantics { liveRegion = LiveRegionMode.Polite },
        color = stock.ink, style = MaterialTheme.typography.bodyMedium,
    )
}

/** Traduit un refus du serveur. Un code inconnu reste un message clair, jamais une exception brute. */
@Composable
fun errorText(error: Throwable): String = stringResource(
    when ((error as? ApiException)?.code) {
        null -> if (error is NetworkException) R.string.err_network else R.string.err_server
        "invalid_credentials" -> R.string.err_credentials
        "email_taken" -> R.string.err_email_taken
        "username_taken" -> R.string.err_username_taken
        "invalid_code" -> R.string.err_code
        "invite_not_found" -> R.string.err_invite
        "rate_limited" -> R.string.err_rate
        "account_suspended" -> R.string.err_suspended
        "email_not_verified" -> R.string.err_verify
        "already_in_duel" -> R.string.err_in_duel
        "duel_unavailable", "rematch_expired" -> R.string.err_duel_gone
        "own_duel" -> R.string.err_own_duel
        "challenge_already_played" -> R.string.err_played
        "not_enough_questions" -> R.string.err_questions
        "wrong_password" -> R.string.err_password
        "not_found" -> R.string.err_not_found
        "validation_failed" -> R.string.err_validation
        else -> R.string.err_server
    },
)

/**
 * Temps restant en ms. [remaining] vient du serveur ; on ne fait que le décompter avec
 * l'horloge monotone de l'affichage, donc changer l'heure du téléphone est sans effet.
 */
@Composable
fun rememberCountdown(key: Any?, remaining: Long, onEnd: () -> Unit = {}): Long {
    var left by remember(key) { mutableFloatStateOf(remaining.toFloat()) }
    LaunchedEffect(key) {
        val start = withFrameNanos { it }
        while (left > 0) withFrameNanos { left = (remaining - (it - start) / 1_000_000f).coerceAtLeast(0f) }
        onEnd()
    }
    return left.toLong()
}

@Composable
fun TimerBar(left: Long, total: Long, modifier: Modifier = Modifier) {
    val c = Kizuna.colors
    val urgent = left < 5_000
    val seconds = ((left + 999) / 1000).toInt()
    val description = stringResource(R.string.seconds_left, seconds)
    Row(modifier.clearAndSetSemantics { if (seconds == 10 || seconds == 5) liveRegion = LiveRegionMode.Polite; this[androidx.compose.ui.semantics.SemanticsProperties.ContentDescription] = listOf(description) }, verticalAlignment = Alignment.CenterVertically) {
        Canvas(Modifier.weight(1f).height(12.dp)) {
            drawRect(c.panel)
            drawRect(if (urgent) c.spot else c.ink, size = Size(size.width * (left.toFloat() / total.coerceAtLeast(1)).coerceIn(0f, 1f), size.height))
            drawRect(c.ink, style = Stroke(2.dp.toPx()))
        }
        Text("$seconds", Modifier.padding(start = 12.dp).widthIn(min = 28.dp), color = if (urgent) c.spot else c.ink, style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.End)
    }
}

@Composable
fun Meter(fraction: Float, modifier: Modifier = Modifier, color: Color = Kizuna.colors.spot) {
    val c = Kizuna.colors
    Canvas(modifier.fillMaxWidth().height(10.dp)) {
        drawRect(c.panel)
        drawRect(color, size = Size(size.width * fraction.coerceIn(0f, 1f), size.height))
        drawRect(c.ink, style = Stroke(1.5.dp.toPx()))
    }
}

val Avatars = listOf("ronin", "kitsune", "oni", "tengu", "neko", "ryu", "karasu", "tanuki")

/** Masques dessinés en code : aucun fichier image, donc aucun droit d'auteur à gérer. */
@Composable
fun Avatar(key: String, size: Dp, modifier: Modifier = Modifier) {
    val c = Kizuna.colors
    val i = Avatars.indexOf(key).coerceAtLeast(0)
    val stock = listOf(c.sky, c.yellow, c.pink, c.mint)[i % 4]
    Canvas(modifier.size(size).background(stock.paper).border(2.dp, stock.ink).clipToBounds()) { mask(i, stock.ink, c.spot, stock.paper) }
}

private fun DrawScope.mask(i: Int, ink: Color, spot: Color, paper: Color) {
    val u = size.minDimension / 24f
    fun poly(color: Color, vararg p: Float) = drawPath(Path().apply { moveTo(p[0] * u, p[1] * u); for (k in 2 until p.size step 2) lineTo(p[k] * u, p[k + 1] * u); close() }, color)
    val eyes = { y: Float -> poly(paper, 7f, y, 11f, y + 1.6f, 7.6f, y + 2.6f); poly(paper, 17f, y, 13f, y + 1.6f, 16.4f, y + 2.6f) }
    when (i) {
        0 -> { poly(ink, 1f, 11f, 12f, 3f, 23f, 11f); poly(ink, 6f, 12f, 18f, 12f, 16f, 21f, 12f, 23f, 8f, 21f); eyes(13.5f) } // chapeau de paille
        1 -> { poly(ink, 3f, 2f, 9f, 8f, 15f, 8f, 21f, 2f, 20f, 14f, 12f, 23f, 4f, 14f); eyes(11f); poly(spot, 11f, 20f, 13f, 20f, 12f, 22f) } // renard
        2 -> { poly(ink, 5f, 8f, 4f, 1f, 9f, 6f, 15f, 6f, 20f, 1f, 19f, 8f, 20f, 17f, 15f, 22f, 9f, 22f, 4f, 17f); eyes(10f); poly(paper, 8f, 17f, 10f, 17f, 9f, 21f); poly(paper, 14f, 17f, 16f, 17f, 15f, 21f) } // démon
        3 -> { poly(ink, 5f, 4f, 19f, 4f, 20f, 15f, 12f, 23f, 4f, 15f); eyes(9f); poly(spot, 11f, 11f, 13f, 11f, 14f, 21f, 10f, 21f) } // long nez
        4 -> { poly(ink, 4f, 3f, 9f, 7f, 15f, 7f, 20f, 3f, 21f, 15f, 16f, 21f, 8f, 21f, 3f, 15f); eyes(11.5f); poly(spot, 11f, 16f, 13f, 16f, 12f, 17.5f) } // chat
        5 -> { poly(ink, 8f, 7f, 3f, 1f, 10f, 4f, 14f, 4f, 21f, 1f, 16f, 7f, 20f, 12f, 15f, 22f, 9f, 22f, 4f, 12f); eyes(10f); poly(spot, 10f, 19f, 14f, 19f, 12f, 20.5f) } // dragon
        6 -> { poly(ink, 4f, 9f, 8f, 3f, 16f, 3f, 20f, 9f, 17f, 15f, 12f, 23f, 7f, 15f); eyes(8f); poly(spot, 9.5f, 14f, 14.5f, 14f, 12f, 22f) } // corbeau
        else -> { poly(ink, 4f, 4f, 8f, 5f, 16f, 5f, 20f, 4f, 21f, 14f, 15f, 21f, 9f, 21f, 3f, 14f); poly(spot, 5f, 10f, 11f, 10f, 9f, 15f); poly(spot, 19f, 10f, 13f, 10f, 15f, 15f); eyes(11f) } // tanuki
    }
}

@Composable
fun Stat(label: String, value: String, modifier: Modifier = Modifier) {
    Column(modifier.semantics(mergeDescendants = true) {}) {
        Text(value, style = MaterialTheme.typography.headlineMedium)
        Text(label, style = MaterialTheme.typography.labelMedium)
    }
}

