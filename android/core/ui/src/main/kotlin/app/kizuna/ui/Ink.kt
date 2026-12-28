package app.kizuna.ui

import androidx.annotation.DrawableRes
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.constrainHeight
import androidx.compose.ui.unit.dp
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.pow
import kotlin.math.sign
import kotlin.math.sin

/** Case dont les bords du haut et du bas peuvent être penchés : chaque valeur est un retrait vers l'intérieur. */
data class Slant(val topLeft: Dp = 0.dp, val topRight: Dp = 0.dp, val bottomRight: Dp = 0.dp, val bottomLeft: Dp = 0.dp) : Shape {
    fun corners(size: Size, density: Density): List<Offset> = with(density) {
        listOf(Offset(0f, topLeft.toPx()), Offset(size.width, topRight.toPx()), Offset(size.width, size.height - bottomRight.toPx()), Offset(0f, size.height - bottomLeft.toPx()))
    }

    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline =
        Outline.Generic(Path().apply { corners(size, density).forEachIndexed { i, p -> if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y) }; close() })
}

private val Straight = Slant()

/** Bord tracé à la règle et à la plume : l'épaisseur varie, comme de l'encre sur du papier. */
private fun Path.stroke(a: Offset, b: Offset, width: Float, unit: Float, seed: Float) {
    val length = hypot(b.x - a.x, b.y - a.y).coerceAtLeast(1f)
    val nx = -(b.y - a.y) / length
    val ny = (b.x - a.x) / length
    val steps = (length / (7 * unit)).toInt().coerceIn(4, 160)
    fun half(i: Int, phase: Float): Float {
        val d = i * length / steps / unit
        return width / 2 * (1f + 0.20f * sin(d * 0.071f + phase) + 0.13f * sin(d * 0.23f + phase * 2.3f))
    }
    fun at(i: Int, side: Float, phase: Float): Offset {
        val t = i.toFloat() / steps
        val h = half(i, phase) * side
        return Offset(a.x + (b.x - a.x) * t + nx * h, a.y + (b.y - a.y) * t + ny * h)
    }
    for (i in 0..steps) at(i, 1f, seed).let { if (i == 0) moveTo(it.x, it.y) else lineTo(it.x, it.y) }
    for (i in steps downTo 0) at(i, -1f, seed + 4f).let { lineTo(it.x, it.y) }
    close()
}

fun Modifier.inkFrame(color: Color, shape: Slant = Straight, width: Dp = 2.5.dp): Modifier = drawWithCache {
    val w = width.toPx()
    val c = shape.corners(size, this)
    val i = w * 0.55f
    val p = listOf(Offset(c[0].x + i, c[0].y + i), Offset(c[1].x - i, c[1].y + i), Offset(c[2].x - i, c[2].y - i), Offset(c[3].x + i, c[3].y - i))
    val frame = Path().apply { for (k in 0..3) stroke(p[k], p[(k + 1) % 4], w, density, size.width * 0.01f + k * 1.7f) }
    onDrawWithContent { drawContent(); drawPath(frame, color) }
}

/** Case illustrée. Le dessin est décoratif : tout ce qu'il faut savoir est écrit dans [content]. */
@Composable
fun ArtPanel(
    @DrawableRes art: Int,
    modifier: Modifier = Modifier,
    shape: Slant = Straight,
    crop: Alignment = Alignment.Center,
    frame: Boolean = true,
    onClick: (() -> Unit)? = null,
    content: @Composable BoxScope.() -> Unit = {},
) {
    Box(
        modifier.clip(shape).background(Color.White)
            .then(if (frame) Modifier.inkFrame(if (Kizuna.colors.dark) Kizuna.colors.ink else Ink, shape, 3.dp) else Modifier)
            .then(if (onClick != null) Modifier.clickable(role = Role.Button, onClick = onClick) else Modifier),
    ) {
        Image(painterResource(art), null, Modifier.matchParentSize(), crop, ContentScale.Crop)
        CompositionLocalProvider(LocalContentColor provides Ink) { content() }
    }
}

/** Cartouche : le cadre blanc où le manga pose son texte. Il garde les couleurs du papier, même la nuit. */
@Composable
fun Caption(text: String, modifier: Modifier = Modifier, style: TextStyle = MaterialTheme.typography.bodyMedium, inverse: Boolean = false) {
    Text(
        text,
        modifier.background(if (inverse) Ink else Color.White).inkFrame(if (inverse) Color.White else Ink).padding(horizontal = 12.dp, vertical = 7.dp),
        color = if (inverse) Color.White else Ink, style = style,
    )
}

/** Titre crié : lettres blanches cernées d'encre, posées de travers. */
@Composable
fun Shout(text: String, modifier: Modifier = Modifier, style: TextStyle = MaterialTheme.typography.displayMedium, fill: Color = Color.White, tilt: Float = -4f) {
    val stroke = with(LocalDensity.current) { style.fontSize.toPx() * 0.24f }
    Box(modifier.graphicsLayer { rotationZ = tilt }.padding(horizontal = 6.dp)) {
        Text(text, Modifier.clearAndSetSemantics {}, color = Ink, style = style.copy(drawStyle = Stroke(stroke, join = StrokeJoin.Round)))
        Text(text, color = fill, style = style)
    }
}

/** Bulle : un ovale irrégulier dont la pointe monte vers le personnage. */
@Composable
fun Bubble(modifier: Modifier = Modifier, content: @Composable BoxScope.() -> Unit) {
    val c = Kizuna.colors
    Box(
        modifier.drawWithCache {
            val tail = 24.dp.toPx()
            val edge = 3.dp.toPx()
            val cx = size.width / 2
            val cy = tail + (size.height - tail) / 2
            val rx = cx - edge
            val ry = (size.height - tail) / 2 - edge
            // Ovale presque rectangulaire, légèrement bosselé, parcouru depuis la pointe.
            val points = (0..72).map { k ->
                val a = -1.15 + 0.06 + k / 72.0 * (2 * PI - 0.12)
                val bump = 1f - 0.012f * (1 + sin(k * 0.52f))
                fun soft(v: Double) = (abs(v).pow(0.55) * sign(v)).toFloat() * bump
                Offset(cx + rx * soft(cos(a)), cy + ry * soft(sin(a)))
            }
            val shape = Path().apply {
                val from = points.last()
                val to = points.first()
                moveTo(to.x, to.y)
                for (k in 1 until points.size - 1) { val m = (points[k] + points[k + 1]) / 2f; quadraticTo(points[k].x, points[k].y, m.x, m.y) }
                lineTo(from.x, from.y)
                val tip = Offset(from.x + 10.dp.toPx(), edge)
                quadraticTo(from.x + 6.dp.toPx(), from.y - tail * 0.45f, tip.x, tip.y)
                quadraticTo(tip.x - 1.dp.toPx(), to.y - tail * 0.3f, to.x, to.y)
                close()
            }
            val thick = Stroke(3.dp.toPx(), join = StrokeJoin.Round)
            onDrawBehind { drawPath(shape, c.panel); drawPath(shape, c.ink, style = thick) }
        }.padding(start = 26.dp, end = 26.dp, top = 38.dp, bottom = 18.dp),
        contentAlignment = Alignment.Center,
    ) { content() }
}

/** Arrivée « coup de poing » : l'élément tombe sur la page. Sans effet si le téléphone coupe les animations. */
@Composable
fun Modifier.slam(key: Any? = Unit, from: Float = 1.35f): Modifier {
    if (LocalReducedMotion.current) return this
    val scale = remember(key) { Animatable(from) }
    LaunchedEffect(key) { scale.animateTo(1f, spring(dampingRatio = 0.55f, stiffness = Spring.StiffnessMedium)) }
    return graphicsLayer { scaleX = scale.value; scaleY = scale.value; alpha = ((from - scale.value) / (from - 1f) * 3f).coerceIn(0f, 1f) }
}

/** Fait déborder un élément des marges de la page, jusqu'au bord. */
fun Modifier.bleed(side: Dp = 20.dp): Modifier = layout { measurable, constraints ->
    val extra = side.roundToPx()
    val placeable = measurable.measure(constraints.copy(minWidth = constraints.minWidth + 2 * extra, maxWidth = constraints.maxWidth + 2 * extra))
    layout(placeable.width - 2 * extra, constraints.constrainHeight(placeable.height)) { placeable.place(-extra, 0) }
}

/** Remonte un élément sous le bord penché de celui qui le précède. */
fun Modifier.rise(by: Dp) = layout { measurable, constraints ->
    val up = by.roundToPx()
    val placeable = measurable.measure(constraints)
    layout(placeable.width, placeable.height - up) { placeable.place(0, -up) }
}
