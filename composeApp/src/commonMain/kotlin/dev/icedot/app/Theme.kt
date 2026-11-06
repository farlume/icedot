package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

object Palette {
    val Background = Color(0xFFFAFAFA)
    val Surface = Color.White
    val Ink = Color(0xFF111111)
    val Muted = Color(0xFF8A8A8E)
    val Faint = Color(0xFFBDBDC2)
    val Chip = Color(0xFFEDEDEF)
    val AssistantBubble = Color(0xFFF1F1F2)
    val UserBubble = Color(0xFFE4EEFF)
    val Accent = Color(0xFF1E88FF)
    val Star = Color(0xFFFF9F0A)
    val Danger = Color(0xFFE5484D)
    val Sheet = Color(0xFFF5F5F6)
}

private val colors = lightColorScheme(
    primary = Palette.Ink,
    onPrimary = Color.White,
    background = Palette.Background,
    onBackground = Palette.Ink,
    surface = Palette.Surface,
    onSurface = Palette.Ink,
    surfaceVariant = Palette.Chip,
    onSurfaceVariant = Palette.Muted,
    secondaryContainer = Palette.Chip,
    error = Palette.Danger,
)

@Composable
fun IcedotTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = colors, content = content)
}

/** 白色圆形浮动按钮，带淡阴影。 */
@Composable
fun CircleButton(
    icon: ImageVector,
    contentDescription: String,
    modifier: Modifier = Modifier,
    size: Dp = 52.dp,
    background: Color = Palette.Surface,
    tint: Color = Palette.Ink,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    Box(
        modifier
            .size(size)
            .shadow(6.dp, CircleShape, ambientColor = Color(0x22000000), spotColor = Color(0x22000000))
            .clip(CircleShape)
            .background(background)
            .clickable(enabled = enabled, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription, tint = if (enabled) tint else Palette.Faint, modifier = Modifier.size(size * 0.46f))
    }
}

fun parseHexColor(hex: String): Color {
    val v = hex.removePrefix("#").toLongOrNull(16) ?: return Palette.Ink
    return Color(0xFF000000 or v)
}
