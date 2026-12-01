package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

enum class ThemeMode(val key: String, val label: String) {
    System("system", "跟随系统"),
    Light("light", "浅色"),
    Dark("dark", "深色"),
    ;

    companion object {
        fun fromKey(key: String?): ThemeMode = entries.firstOrNull { it.key == key } ?: System
    }
}

@Immutable
data class IceColors(
    val background: Color,
    val surface: Color,
    val ink: Color,
    val onInk: Color,
    val muted: Color,
    val faint: Color,
    val chip: Color,
    val border: Color,
    val assistantBubble: Color,
    val userBubble: Color,
    val accent: Color,
    val success: Color,
    val warning: Color,
    val star: Color,
    val danger: Color,
    val sheet: Color,
    val codeBg: Color,
    val codeHeader: Color,
    val inlineCodeBg: Color,
    val diffAddBg: Color,
    val diffAddFg: Color,
    val diffDelBg: Color,
    val diffDelFg: Color,
    val diffHunkFg: Color,
    val isDark: Boolean,
)

val LightIceColors = IceColors(
    background = Color(0xFFFAFAFA),
    surface = Color.White,
    ink = Color(0xFF111111),
    onInk = Color.White,
    muted = Color(0xFF8A8A8E),
    faint = Color(0xFFBDBDC2),
    chip = Color(0xFFEDEDEF),
    border = Color(0xFFECECEE),
    assistantBubble = Color(0xFFF1F1F2),
    userBubble = Color(0xFFE4EEFF),
    accent = Color(0xFF1E88FF),
    success = Color(0xFF16A34A),
    warning = Color(0xFFD97706),
    star = Color(0xFFFF9F0A),
    danger = Color(0xFFE5484D),
    sheet = Color(0xFFF5F5F6),
    codeBg = Color(0x0E000000),
    codeHeader = Color(0x0A000000),
    inlineCodeBg = Color(0x14000000),
    diffAddBg = Color(0x1E16A34A),
    diffAddFg = Color(0xFF15803D),
    diffDelBg = Color(0x1EE5484D),
    diffDelFg = Color(0xFFDC2626),
    diffHunkFg = Color(0xFF2563EB),
    isDark = false,
)

val DarkIceColors = IceColors(
    background = Color(0xFF0E0E11),
    surface = Color(0xFF18181D),
    ink = Color(0xFFF2F2F7),
    onInk = Color(0xFF111114),
    muted = Color(0xFF9898A2),
    faint = Color(0xFF565660),
    chip = Color(0xFF26262D),
    border = Color(0xFF2B2B33),
    assistantBubble = Color(0xFF1D1D23),
    userBubble = Color(0xFF1B3456),
    accent = Color(0xFF4DA3FF),
    success = Color(0xFF22C55E),
    warning = Color(0xFFF59E0B),
    star = Color(0xFFFFB020),
    danger = Color(0xFFF87171),
    sheet = Color(0xFF141418),
    codeBg = Color(0xFF141419),
    codeHeader = Color(0xFF1F1F26),
    inlineCodeBg = Color(0xFF282832),
    diffAddBg = Color(0x2822C55E),
    diffAddFg = Color(0xFF4ADE80),
    diffDelBg = Color(0x28F87171),
    diffDelFg = Color(0xFFFCA5A5),
    diffHunkFg = Color(0xFF60A5FA),
    isDark = true,
)

val LocalIceColors = staticCompositionLocalOf { LightIceColors }

object Palette {
    val Background: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.background
    val Surface: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.surface
    val Ink: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.ink
    val OnInk: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.onInk
    val Muted: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.muted
    val Faint: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.faint
    val Chip: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.chip
    val Border: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.border
    val AssistantBubble: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.assistantBubble
    val UserBubble: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.userBubble
    val Accent: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.accent
    val Success: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.success
    val Warning: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.warning
    val Star: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.star
    val Danger: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.danger
    val Sheet: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.sheet
    val CodeBg: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.codeBg
    val CodeHeader: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.codeHeader
    val InlineCodeBg: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.inlineCodeBg
    val DiffAddBg: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.diffAddBg
    val DiffAddFg: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.diffAddFg
    val DiffDelBg: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.diffDelBg
    val DiffDelFg: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.diffDelFg
    val DiffHunkFg: Color @Composable @ReadOnlyComposable get() = LocalIceColors.current.diffHunkFg
    val IsDark: Boolean @Composable @ReadOnlyComposable get() = LocalIceColors.current.isDark
}

private val LightScheme = lightColorScheme(
    primary = LightIceColors.ink,
    onPrimary = LightIceColors.onInk,
    background = LightIceColors.background,
    onBackground = LightIceColors.ink,
    surface = LightIceColors.surface,
    onSurface = LightIceColors.ink,
    surfaceVariant = LightIceColors.chip,
    onSurfaceVariant = LightIceColors.muted,
    secondaryContainer = LightIceColors.chip,
    error = LightIceColors.danger,
)

private val DarkScheme = darkColorScheme(
    primary = DarkIceColors.ink,
    onPrimary = DarkIceColors.onInk,
    background = DarkIceColors.background,
    onBackground = DarkIceColors.ink,
    surface = DarkIceColors.surface,
    onSurface = DarkIceColors.ink,
    surfaceVariant = DarkIceColors.chip,
    onSurfaceVariant = DarkIceColors.muted,
    secondaryContainer = DarkIceColors.chip,
    error = DarkIceColors.danger,
)

@Composable
fun IcedotTheme(mode: ThemeMode = ThemeMode.System, content: @Composable () -> Unit) {
    val dark = when (mode) {
        ThemeMode.System -> isSystemInDarkTheme()
        ThemeMode.Light -> false
        ThemeMode.Dark -> true
    }
    val iceColors = if (dark) DarkIceColors else LightIceColors
    val m3Scheme = if (dark) DarkScheme else LightScheme
    CompositionLocalProvider(LocalIceColors provides iceColors) {
        MaterialTheme(colorScheme = m3Scheme, content = content)
    }
}

/** 圆形浮动按钮，浅色带淡阴影，深色带柔和边框。 */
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
    val isDark = Palette.IsDark
    val borderColor = Palette.Border
    Box(
        modifier
            .size(size)
            .shadow(if (isDark) 2.dp else 6.dp, CircleShape, ambientColor = Color(0x22000000), spotColor = Color(0x22000000))
            .clip(CircleShape)
            .background(background)
            .then(if (isDark && background == Palette.Surface) Modifier.border(1.dp, borderColor, CircleShape) else Modifier)
            .clickable(enabled = enabled, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription, tint = if (enabled) tint else Palette.Faint, modifier = Modifier.size(size * 0.46f))
    }
}

fun parseHexColor(hex: String): Color {
    val v = hex.removePrefix("#").toLongOrNull(16) ?: return Color(0xFF111111)
    return Color(0xFF000000 or v)
}
