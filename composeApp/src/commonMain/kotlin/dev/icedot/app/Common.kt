package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlin.time.Clock
import kotlin.time.ExperimentalTime
import kotlin.time.Instant

/** 黑色胶囊主按钮。 */
@Composable
fun PrimaryButton(
    text: String,
    enabled: Boolean,
    loading: Boolean = false,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    Box(
        modifier
            .fillMaxWidth()
            .height(54.dp)
            .clip(RoundedCornerShape(27.dp))
            .background(if (enabled && !loading) Palette.Ink else Palette.Faint)
            .clickable(enabled = enabled && !loading, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        if (loading) {
            CircularProgressIndicator(color = Palette.OnInk, strokeWidth = 2.dp, modifier = Modifier.height(22.dp))
        } else {
            Text(text, color = Palette.OnInk, fontSize = 16.sp, fontWeight = FontWeight.Medium)
        }
    }
}

/** 白色大圆角输入框（登录、搜索等独立输入框）。 */
@Composable
fun RoundField(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    modifier: Modifier = Modifier,
    singleLine: Boolean = true,
    minLines: Int = 1,
    center: Boolean = false,
    fontSize: Int = 16,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    trailing: (@Composable () -> Unit)? = null,
) {
    val style = TextStyle(
        fontSize = fontSize.sp,
        color = Palette.Ink,
        textAlign = if (center) TextAlign.Center else TextAlign.Start,
    )
    BasicTextField(
        value = value,
        onValueChange = onValueChange,
        singleLine = singleLine,
        minLines = minLines,
        textStyle = style,
        cursorBrush = SolidColor(Palette.Ink),
        visualTransformation = visualTransformation,
        keyboardOptions = keyboardOptions,
        keyboardActions = keyboardActions,
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(24.dp))
            .background(Palette.Surface)
            .border(1.dp, Palette.Border, RoundedCornerShape(24.dp)),
        decorationBox = { inner ->
            Row(
                Modifier.padding(
                    start = 18.dp,
                    end = if (trailing != null) 8.dp else 18.dp,
                    top = 15.dp,
                    bottom = 15.dp,
                ),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.weight(1f),
                    contentAlignment = if (center) Alignment.Center else Alignment.CenterStart,
                ) {
                    if (value.isEmpty()) {
                        Text(
                            placeholder,
                            style = style.copy(color = Palette.Faint),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    inner()
                }
                if (trailing != null) {
                    Spacer(Modifier.width(4.dp))
                    trailing()
                }
            }
        },
    )
}

/**
 * 统一的表单输入框（圆角 16dp，浅底细边框），与下拉选择框保持一致的视觉语言。
 */
@Composable
fun FormField(
    value: String,
    onValueChange: (String) -> Unit,
    placeholder: String,
    modifier: Modifier = Modifier,
    label: String? = null,
    singleLine: Boolean = true,
    minLines: Int = 1,
    monospace: Boolean = false,
    enabled: Boolean = true,
    fontSize: Int = 14,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    trailing: (@Composable () -> Unit)? = null,
) {
    val style = TextStyle(
        fontSize = fontSize.sp,
        lineHeight = (fontSize + 7).sp,
        fontFamily = if (monospace) FontFamily.Monospace else FontFamily.Default,
        color = if (enabled) Palette.Ink else Palette.Muted,
    )
    Column(modifier) {
        if (!label.isNullOrBlank()) {
            Text(
                label,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                color = Palette.Muted,
                modifier = Modifier.padding(start = 2.dp, bottom = 6.dp),
            )
        }
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            enabled = enabled,
            singleLine = singleLine,
            minLines = minLines,
            textStyle = style,
            cursorBrush = SolidColor(Palette.Ink),
            visualTransformation = visualTransformation,
            keyboardOptions = keyboardOptions,
            keyboardActions = keyboardActions,
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(16.dp))
                .background(Palette.Background)
                .border(1.dp, Palette.Chip, RoundedCornerShape(16.dp)),
            decorationBox = { inner ->
                Row(
                    Modifier.padding(
                        start = 14.dp,
                        end = if (trailing != null) 6.dp else 14.dp,
                        top = 12.dp,
                        bottom = 12.dp,
                    ),
                    verticalAlignment = if (singleLine) Alignment.CenterVertically else Alignment.Top,
                ) {
                    Box(Modifier.weight(1f)) {
                        if (value.isEmpty()) {
                            Text(placeholder, style = style.copy(color = Palette.Faint))
                        }
                        inner()
                    }
                    if (trailing != null) {
                        Spacer(Modifier.width(4.dp))
                        trailing()
                    }
                }
            },
        )
    }
}

/** 顶部渐变蒙层，避免悬浮顶部栏与下方滚动内容文字重叠。 */
@Composable
fun TopFadeScrim(modifier: Modifier = Modifier, height: Dp = 84.dp) {
    Box(
        modifier
            .fillMaxWidth()
            .height(height)
            .background(
                Brush.verticalGradient(
                    colorStops = arrayOf(
                        0.0f to Palette.Background,
                        0.68f to Palette.Background.copy(alpha = 0.94f),
                        1.0f to Color.Transparent,
                    ),
                ),
            ),
    )
}

/** 底部渐变蒙层，让悬浮导航栏与下方滚动卡片有自然过渡。 */
@Composable
fun BottomFadeScrim(modifier: Modifier = Modifier, height: Dp = 92.dp) {
    Box(
        modifier
            .fillMaxWidth()
            .height(height)
            .background(
                Brush.verticalGradient(
                    colorStops = arrayOf(
                        0.0f to Color.Transparent,
                        0.45f to Palette.Background.copy(alpha = 0.86f),
                        1.0f to Palette.Background,
                    ),
                ),
            ),
    )
}

/**
 * 精简 CLI 版本号字符串用于标签展示。
 * 例如 "2.1.332 (Claude Code)" -> "2.1.332"，"codex-cli 0.114.0" -> "0.114.0"。
 */
fun cleanVersionLabel(raw: String): String {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return ""
    val noParen = trimmed.substringBefore(" (").trim()
    val tokens = noParen.split(" ").filter { it.isNotBlank() }
    val verToken = tokens.firstOrNull { it.first().isDigit() || (it.startsWith("v") && it.length > 1 && it[1].isDigit()) }
    return verToken?.removePrefix("v") ?: noParen.take(18)
}

/**
 * 精简模型名称用于卡片副标题与聊天顶栏，避免长模型 ID 挤掉其它信息。
 */
fun shortModelLabel(raw: String): String {
    val m = raw.trim()
    if (m.isEmpty()) return ""
    if (m.equals("default", ignoreCase = true)) return "默认模型"
    val base = if ('/' in m) m.substringAfterLast('/') else m
    val stripped = base
        .removePrefix("claude-")
        .replace(Regex("-\\d{8}$"), "")
    return if (stripped.length > 26) stripped.take(25) + "…" else stripped
}

/**
 * 将 RFC3339 / ISO-8601 时间字符串格式化为紧凑的中文相对时间（如「刚刚」「5 分钟前」「昨天」「11-28」）。
 */
@OptIn(ExperimentalTime::class)
fun relativeTimeLabel(iso: String?): String {
    val raw = iso?.trim().orEmpty()
    if (raw.isEmpty()) return ""
    val instant = runCatching { Instant.parse(raw) }.getOrNull() ?: return ""
    val diffSec = (Clock.System.now() - instant).inWholeSeconds
    return when {
        diffSec < 60 -> "刚刚"
        diffSec < 3600 -> "${diffSec / 60} 分钟前"
        diffSec < 86_400 -> "${diffSec / 3600} 小时前"
        diffSec < 172_800 -> "昨天"
        diffSec < 604_800 -> "${diffSec / 86_400} 天前"
        else -> {
            // Fall back to MM-dd from ISO date prefix "YYYY-MM-DD..."
            if (raw.length >= 10) raw.substring(5, 10) else ""
        }
    }
}
