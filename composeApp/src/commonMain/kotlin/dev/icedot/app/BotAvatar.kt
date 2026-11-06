package dev.icedot.app

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin

/**
 * 原创 bot 头像：13 种圆润形状 + 两笔斜向小眼睛。坐标在 0..1 单位方框内定义。
 * [rounding] 为描边圆角宽度（单位方框比例），用同色粗描边把多边形的角磨圆。
 */
private class ShapeSpec(
    val path: Path,
    val rounding: Float = 0f,
    val eyes: Offset = Offset(0.5f, 0.42f),
    val eyeScale: Float = 1f,
)

private fun circle(p: Path, cx: Float, cy: Float, r: Float) {
    p.addOval(Rect(cx - r, cy - r, cx + r, cy + r))
}

private fun polygon(points: List<Offset>): Path = Path().apply {
    points.forEachIndexed { i, o -> if (i == 0) moveTo(o.x, o.y) else lineTo(o.x, o.y) }
    close()
}

private fun radial(n: Int, outer: Float, inner: Float?, phase: Double = -PI / 2, cx: Float = 0.5f, cy: Float = 0.5f): List<Offset> {
    val count = if (inner == null) n else n * 2
    return (0 until count).map { i ->
        val r = if (inner != null && i % 2 == 1) inner else outer
        val a = phase + 2 * PI * i / count
        Offset(cx + r * cos(a).toFloat(), cy + r * sin(a).toFloat())
    }
}

private fun specFor(shape: String): ShapeSpec = when (shape) {
    "cloud" -> ShapeSpec(Path().apply {
        circle(this, 0.34f, 0.56f, 0.24f); circle(this, 0.56f, 0.40f, 0.26f)
        circle(this, 0.70f, 0.60f, 0.22f); circle(this, 0.50f, 0.66f, 0.22f)
    }, eyes = Offset(0.55f, 0.48f))
    "square" -> ShapeSpec(Path().apply {
        addRoundRect(RoundRect(Rect(0.16f, 0.16f, 0.84f, 0.84f), CornerRadius(0.16f)))
    }, eyes = Offset(0.5f, 0.47f))
    "spark" -> ShapeSpec(Path().apply {
        moveTo(0.5f, 0.06f)
        quadraticTo(0.58f, 0.42f, 0.94f, 0.5f)
        quadraticTo(0.58f, 0.58f, 0.5f, 0.94f)
        quadraticTo(0.42f, 0.58f, 0.06f, 0.5f)
        quadraticTo(0.42f, 0.42f, 0.5f, 0.06f)
        close()
        circle(this, 0.5f, 0.5f, 0.2f)
    }, rounding = 0.06f, eyes = Offset(0.5f, 0.47f), eyeScale = 0.85f)
    "flower" -> ShapeSpec(Path().apply {
        radial(5, 0.24f, null).forEach { circle(this, it.x, it.y, 0.2f) }
        circle(this, 0.5f, 0.5f, 0.26f)
    }, eyes = Offset(0.5f, 0.5f))
    "bean" -> ShapeSpec(Path().apply {
        moveTo(0.22f, 0.36f)
        cubicTo(0.30f, 0.12f, 0.64f, 0.14f, 0.78f, 0.30f)
        cubicTo(0.94f, 0.48f, 0.86f, 0.80f, 0.60f, 0.84f)
        cubicTo(0.44f, 0.86f, 0.38f, 0.74f, 0.26f, 0.72f)
        cubicTo(0.10f, 0.68f, 0.14f, 0.50f, 0.22f, 0.36f)
        close()
    }, eyes = Offset(0.56f, 0.45f))
    "puff" -> ShapeSpec(Path().apply {
        radial(8, 0.28f, null, phase = -PI / 8).forEach { circle(this, it.x, it.y, 0.16f) }
        circle(this, 0.5f, 0.5f, 0.3f)
    }, eyes = Offset(0.52f, 0.5f))
    "drop" -> ShapeSpec(Path().apply {
        moveTo(0.62f, 0.08f)
        cubicTo(0.90f, 0.30f, 0.92f, 0.62f, 0.78f, 0.78f)
        cubicTo(0.62f, 0.96f, 0.30f, 0.96f, 0.18f, 0.76f)
        cubicTo(0.06f, 0.54f, 0.24f, 0.30f, 0.62f, 0.08f)
        close()
    }, eyes = Offset(0.55f, 0.55f))
    "pill" -> ShapeSpec(Path().apply {
        addRoundRect(RoundRect(Rect(0.08f, 0.26f, 0.92f, 0.74f), CornerRadius(0.24f)))
    }, eyes = Offset(0.55f, 0.46f))
    "tri" -> ShapeSpec(polygon(listOf(Offset(0.20f, 0.18f), Offset(0.88f, 0.52f), Offset(0.22f, 0.86f))),
        rounding = 0.2f, eyes = Offset(0.46f, 0.48f), eyeScale = 0.85f)
    "gem" -> ShapeSpec(polygon(listOf(
        Offset(0.30f, 0.16f), Offset(0.74f, 0.20f), Offset(0.88f, 0.56f), Offset(0.60f, 0.86f), Offset(0.16f, 0.66f),
    )), rounding = 0.16f, eyes = Offset(0.5f, 0.47f))
    "star" -> ShapeSpec(polygon(radial(7, 0.42f, 0.27f)), rounding = 0.08f, eyes = Offset(0.5f, 0.5f), eyeScale = 0.85f)
    "hex" -> ShapeSpec(polygon(radial(6, 0.38f, null, phase = -PI / 12)), rounding = 0.14f, eyes = Offset(0.5f, 0.48f))
    else -> ShapeSpec(Path().apply { circle(this, 0.5f, 0.5f, 0.44f) }, eyes = Offset(0.5f, 0.42f))
}

private val specCache = HashMap<String, ShapeSpec>()

private fun spec(shape: String) = specCache.getOrPut(shape) { specFor(shape) }

fun DrawScope.drawBotShape(shape: String, color: Color) {
    val s = spec(shape)
    val unit = size.minDimension
    val dx = (size.width - unit) / 2
    val dy = (size.height - unit) / 2
    val scaled = Path().apply {
        addPath(s.path)
        transform(androidx.compose.ui.graphics.Matrix().apply {
            translate(dx, dy)
            scale(unit, unit)
        })
    }
    drawPath(scaled, color)
    if (s.rounding > 0f) {
        drawPath(scaled, color, style = Stroke(width = s.rounding * unit, join = StrokeJoin.Round, cap = StrokeCap.Round))
    }
    // 两笔斜向小眼睛
    val ex = dx + s.eyes.x * unit
    val ey = dy + s.eyes.y * unit
    val len = 0.09f * unit * s.eyeScale
    val gap = 0.075f * unit * s.eyeScale
    val stroke = 0.055f * unit * s.eyeScale
    listOf(-gap, gap).forEach { off ->
        rotate(-28f, Offset(ex + off, ey)) {
            drawLine(
                Color.White,
                Offset(ex + off, ey - len / 2),
                Offset(ex + off, ey + len / 2),
                strokeWidth = stroke,
                cap = StrokeCap.Round,
            )
        }
    }
}

@Composable
fun BotAvatar(
    shape: String,
    color: String,
    size: Dp,
    modifier: Modifier = Modifier,
    starred: Boolean = false,
    badge: @Composable BoxScope.() -> Unit = {},
) {
    val fill = parseHexColor(color)
    Box(modifier.size(size)) {
        Canvas(Modifier.size(size)) { drawBotShape(shape, fill) }
        if (starred) {
            val b = size * 0.3f
            Box(
                Modifier
                    .align(Alignment.BottomEnd)
                    .size(b)
                    .border(b * 0.09f, Color.White, CircleShape)
                    .padding(b * 0.09f)
                    .background(Palette.Star, CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Filled.Star, contentDescription = "默认", tint = Color.White, modifier = Modifier.size(b * 0.55f))
            }
        }
        badge()
    }
}
