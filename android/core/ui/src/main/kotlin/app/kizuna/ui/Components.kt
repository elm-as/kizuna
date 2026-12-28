package app.kizuna.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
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

/** Case : filet d'encre tracé à la main, papier uni, trame facultative. */
@Composable
fun Panel(
    modifier: Modifier = Modifier,
    stock: Stock? = null,
    tone: Boolean = false,
    shape: Slant = Slant(),
    onClick: (() -> Unit)? = null,
    padding: PaddingValues = PaddingValues(16.dp),
    content: @Composable ColumnScope.() -> Unit,
) {
    val c = Kizuna.colors
    val paper = stock?.paper ?: c.panel
    val ink = stock?.ink ?: c.ink
    Column(
        modifier
            .clip(shape)
            .background(paper)
            .then(if (tone) Modifier.screentone(ink.copy(alpha = 0.16f)) else Modifier)
            .inkFrame(c.ink, shape)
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
        colors = ButtonDefaults.buttonColors(c.ink, c.paper, c.quiet.paper, c.muted),
    ) {
        if (busy) CircularProgressIndicator(Modifier.size(20.dp), color = c.muted, strokeWidth = 2.dp) else Text(text, textAlign = TextAlign.Center)
    }
}

/** Bouton posé sur un dessin : noir cerné de blanc, de jour comme de nuit. */
@Composable
fun PaperButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Button(onClick, modifier.heightIn(min = 52.dp).inkFrame(Color.White, width = 3.dp), shape = MaterialTheme.shapes.small, colors = ButtonDefaults.buttonColors(Ink, Color.White)) { Text(text, textAlign = TextAlign.Center) }
}

@Composable
fun SecondaryButton(text: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    OutlinedButton(
        onClick, modifier.heightIn(min = 52.dp).inkFrame(if (enabled) Kizuna.colors.ink else Kizuna.colors.line), enabled = enabled, shape = MaterialTheme.shapes.small,
        colors = ButtonDefaults.outlinedButtonColors(Kizuna.colors.panel, Kizuna.colors.ink, Kizuna.colors.panel, Kizuna.colors.muted), border = null,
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
            CircularProgressIndicator(Modifier.clearAndSetSemantics {}, color = Kizuna.colors.ink)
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
fun Notice(text: String, modifier: Modifier = Modifier, stock: Stock = Kizuna.colors.quiet) {
    Text(
        text,
        modifier.fillMaxWidth().background(stock.paper).inkFrame(stock.ink).padding(horizontal = 14.dp, vertical = 12.dp).semantics { liveRegion = LiveRegionMode.Polite },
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
        Canvas(Modifier.weight(1f).height(14.dp).inkFrame(c.ink)) { gauge(left.toFloat() / total.coerceAtLeast(1), if (urgent) c.spot else c.ink) }
        Text("$seconds", Modifier.padding(start = 12.dp).widthIn(min = 28.dp), color = if (urgent) c.spot else c.ink, style = MaterialTheme.typography.titleMedium, textAlign = TextAlign.End)
    }
}

@Composable
fun Meter(fraction: Float, modifier: Modifier = Modifier, color: Color = Kizuna.colors.ink) {
    val c = Kizuna.colors
    Canvas(modifier.fillMaxWidth().height(12.dp).inkFrame(c.ink)) { gauge(fraction, color) }
}

/** Remplissage au bout penché, comme un trait de vitesse. */
private fun DrawScope.gauge(fraction: Float, color: Color) {
    val end = size.width * fraction.coerceIn(0f, 1f)
    if (end <= 0f) return
    val cut = minOf(size.height * 0.7f, end)
    drawPath(Path().apply { moveTo(0f, 0f); lineTo(end, 0f); lineTo(if (fraction >= 1f) end else end - cut, size.height); lineTo(0f, size.height); close() }, color)
}

val Avatars = listOf("ronin", "kitsune", "oni", "tengu", "neko", "ryu", "karasu", "tanuki")

private val masks = listOf(R.drawable.masque_ronin, R.drawable.masque_kitsune, R.drawable.masque_oni, R.drawable.masque_tengu, R.drawable.masque_neko, R.drawable.masque_ryu, R.drawable.masque_karasu, R.drawable.masque_tanuki)

/** Masques originaux, dessinés par scripts/dessins : aucun droit d'auteur à gérer. [lit] met en couleur : soi-même, ou un vainqueur. */
@Composable
fun Avatar(key: String, size: Dp, modifier: Modifier = Modifier, lit: Boolean = false) {
    val c = Kizuna.colors
    Image(
        painterResource(masks[Avatars.indexOf(key).coerceAtLeast(0)]), null,
        modifier.size(size).background(if (lit) c.win.paper else Color(0xFFDDDCE2)).inkFrame(c.ink, width = 2.dp).clipToBounds(), contentScale = ContentScale.Crop,
    )
}

@Composable
fun Stat(label: String, value: String, modifier: Modifier = Modifier) {
    Column(modifier.semantics(mergeDescendants = true) {}) {
        Text(value, style = MaterialTheme.typography.headlineMedium)
        Text(label, style = MaterialTheme.typography.labelMedium)
    }
}

