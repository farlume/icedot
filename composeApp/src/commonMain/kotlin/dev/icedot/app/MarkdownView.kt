package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withLink
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.Markdown
import dev.icedot.shared.MdBlock
import dev.icedot.shared.MdInline
import kotlinx.coroutines.delay

/**
 * Renders Markdown from a bot reply as Compose blocks.
 * When [streaming] is true, completed top-level blocks are split out via
 * [Markdown.splitStreaming] and skipped by Compose while only the growing tail
 * reparses per frame. [showCursor] renders a streaming cursor at the end of the
 * final block without injecting characters into the raw Markdown syntax.
 */
@Composable
fun MarkdownView(
    text: String,
    modifier: Modifier = Modifier,
    streaming: Boolean = false,
    showCursor: Boolean = streaming,
) {
    if (!streaming) {
        val blocks = remember(text) { Markdown.parse(text) }
        Column(modifier, verticalArrangement = Arrangement.spacedBy(8.dp)) {
            blocks.forEachIndexed { idx, block ->
                MarkdownBlock(block, showCursor = showCursor && idx == blocks.lastIndex)
            }
        }
        return
    }

    val (stablePrefix, activeTail) = remember(text) { Markdown.splitStreaming(text) }
    val tailBlocks = remember(activeTail) {
        if (activeTail.isEmpty()) emptyList() else Markdown.parse(activeTail)
    }
    Column(modifier, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (stablePrefix.isNotEmpty()) {
            StableMarkdownPrefix(stablePrefix)
        }
        tailBlocks.forEachIndexed { idx, block ->
            MarkdownBlock(block, showCursor = showCursor && idx == tailBlocks.lastIndex)
        }
        if (showCursor && tailBlocks.isEmpty()) {
            Text("▍", fontSize = 17.sp, lineHeight = 26.sp, color = Palette.Muted)
        }
    }
}

/**
 * Isolated composable keyed solely on the immutable [prefix] String so Compose
 * skips recomposing all already-completed paragraphs/code blocks/tables while
 * the active tail streams at 60fps.
 */
@Composable
private fun StableMarkdownPrefix(prefix: String) {
    val blocks = remember(prefix) { Markdown.parse(prefix) }
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        blocks.forEach { MarkdownBlock(it, showCursor = false) }
    }
}

@Composable
private fun MarkdownBlock(block: MdBlock, showCursor: Boolean = false) {
    val accent = Palette.Accent
    val inlineCodeBg = Palette.InlineCodeBg
    val cursorColor = Palette.Muted
    when (block) {
        is MdBlock.Heading -> {
            val styled = remember(block.content, accent, inlineCodeBg, cursorColor, showCursor) {
                inlineText(block.content, accent, inlineCodeBg, cursorColor.takeIf { showCursor })
            }
            Text(
                styled,
                fontSize = when (block.level) { 1 -> 21.sp; 2 -> 19.sp; else -> 17.sp },
                lineHeight = when (block.level) { 1 -> 29.sp; 2 -> 27.sp; else -> 25.sp },
                fontWeight = if (block.level <= 2) FontWeight.Bold else FontWeight.SemiBold,
                color = Palette.Ink,
                modifier = Modifier.padding(top = if (block.level <= 2) 4.dp else 2.dp),
            )
        }
        is MdBlock.Paragraph -> {
            val styled = remember(block.content, accent, inlineCodeBg, cursorColor, showCursor) {
                inlineText(block.content, accent, inlineCodeBg, cursorColor.takeIf { showCursor })
            }
            BodyText(styled)
        }
        is MdBlock.ListBlock -> Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            block.items.forEachIndexed { idx, item ->
                val itemCursor = showCursor && idx == block.items.lastIndex
                val styled = remember(item.content, accent, inlineCodeBg, cursorColor, itemCursor) {
                    inlineText(item.content, accent, inlineCodeBg, cursorColor.takeIf { itemCursor })
                }
                Row(Modifier.padding(start = (item.depth * 18).dp)) {
                    Text(
                        item.marker,
                        fontSize = 17.sp, lineHeight = 26.sp, color = Palette.Muted,
                        modifier = Modifier.widthIn(min = 18.dp).padding(end = 6.dp),
                    )
                    BodyText(styled, Modifier.weight(1f))
                }
            }
        }
        is MdBlock.Code -> CodeBlockView(block, showCursor = showCursor)
        is MdBlock.Quote -> {
            val styled = remember(block.content, accent, inlineCodeBg, cursorColor, showCursor) {
                inlineText(block.content, accent, inlineCodeBg, cursorColor.takeIf { showCursor })
            }
            Row(Modifier.height(IntrinsicSize.Min)) {
                Box(Modifier.width(3.dp).fillMaxHeight().clip(RoundedCornerShape(2.dp)).background(Palette.Faint))
                Spacer(Modifier.width(10.dp))
                BodyText(styled, color = Palette.Muted)
            }
        }
        is MdBlock.Table -> {
            TableView(block)
            if (showCursor) Text("▍", fontSize = 15.sp, color = cursorColor)
        }
        MdBlock.Rule -> {
            HorizontalDivider(Modifier.padding(vertical = 4.dp), color = Palette.Faint)
            if (showCursor) Text("▍", fontSize = 15.sp, color = cursorColor)
        }
    }
}

@Composable
private fun CodeBlockView(block: MdBlock.Code, showCursor: Boolean = false) {
    val copyToClipboard = rememberCopyToClipboard()
    var copied by remember(block.code) { mutableStateOf(false) }

    LaunchedEffect(copied) {
        if (copied) {
            delay(1600)
            copied = false
        }
    }

    Column(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(Palette.CodeBg),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(Palette.CodeHeader)
                .padding(horizontal = 12.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                block.language.ifBlank { "code" },
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
                color = Palette.Muted,
                modifier = Modifier.weight(1f),
            )
            Row(
                Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable {
                        copyToClipboard(block.code)
                        copied = true
                    }
                    .padding(horizontal = 6.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(
                    if (copied) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                    contentDescription = "复制代码",
                    tint = if (copied) Palette.Success else Palette.Muted,
                    modifier = Modifier.size(13.dp),
                )
                Spacer(Modifier.width(4.dp))
                Text(
                    if (copied) "已复制" else "复制",
                    fontSize = 11.sp,
                    color = if (copied) Palette.Success else Palette.Muted,
                )
            }
        }
        Text(
            if (showCursor) block.code + " ▍" else block.code,
            fontFamily = FontFamily.Monospace,
            fontSize = 14.sp,
            lineHeight = 21.sp,
            color = Palette.Ink,
            softWrap = false,
            modifier = Modifier.horizontalScroll(rememberScrollState()).padding(12.dp),
        )
    }
}

@Composable
private fun BodyText(text: AnnotatedString, modifier: Modifier = Modifier, color: Color = Palette.Ink) {
    Text(text, fontSize = 17.sp, lineHeight = 26.sp, color = color, modifier = modifier)
}

/** Columns are sized from their longest cell (CJK counted double) and the
 * whole table scrolls sideways when wider than the bubble. */
@Composable
private fun TableView(t: MdBlock.Table) {
    val widths = remember(t) {
        t.header.indices.map { c ->
            val longest = (listOf(t.header) + t.rows).maxOf { row -> visualLength(row.getOrNull(c)?.let(::plainOf) ?: "") }
            (longest * 8 + 24).coerceIn(56, 240).dp
        }
    }
    Column(
        Modifier.clip(RoundedCornerShape(10.dp)).background(Palette.Surface).horizontalScroll(rememberScrollState()),
    ) {
        TableRow(t.header, widths, header = true)
        t.rows.forEach { row ->
            // fillMaxWidth is unbounded inside horizontalScroll, so size explicitly.
            HorizontalDivider(Modifier.width(widths.fold(0.dp) { a, w -> a + w }), color = Palette.Chip)
            TableRow(row, widths, header = false)
        }
    }
}

@Composable
private fun TableRow(cells: List<List<MdInline>>, widths: List<androidx.compose.ui.unit.Dp>, header: Boolean) {
    val accent = Palette.Accent
    val inlineCodeBg = Palette.InlineCodeBg
    Row(if (header) Modifier.background(Palette.Chip) else Modifier) {
        widths.forEachIndexed { i, w ->
            Text(
                inlineText(cells.getOrElse(i) { emptyList() }, accent, inlineCodeBg),
                fontSize = 14.sp,
                lineHeight = 20.sp,
                fontWeight = if (header) FontWeight.SemiBold else FontWeight.Normal,
                color = Palette.Ink,
                modifier = Modifier.width(w).padding(horizontal = 10.dp, vertical = 8.dp),
            )
        }
    }
}

private fun plainOf(inl: List<MdInline>): String = inl.joinToString("") { plainOne(it) }

private fun plainOne(i: MdInline): String = when (i) {
    is MdInline.Text -> i.text
    is MdInline.Code -> i.code
    is MdInline.Bold -> i.children.joinToString("") { plainOne(it) }
    is MdInline.Italic -> i.children.joinToString("") { plainOne(it) }
    is MdInline.Strike -> i.children.joinToString("") { plainOne(it) }
    is MdInline.Link -> i.children.joinToString("") { plainOne(it) }
}

private fun visualLength(s: String): Int = s.sumOf { if (it.code >= 0x2E80) 2.toInt() else 1.toInt() }

fun inlineText(
    content: List<MdInline>,
    accent: Color = LightIceColors.accent,
    inlineCodeBg: Color = LightIceColors.inlineCodeBg,
    cursorColor: Color? = null,
): AnnotatedString = buildAnnotatedString {
    appendInlines(content, accent, inlineCodeBg)
    if (cursorColor != null) {
        withStyle(SpanStyle(color = cursorColor)) { append(" ▍") }
    }
}

private fun AnnotatedString.Builder.appendInlines(
    content: List<MdInline>,
    accent: Color,
    inlineCodeBg: Color,
) {
    content.forEach { node ->
        when (node) {
            is MdInline.Text -> append(node.text)
            is MdInline.Bold -> withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { appendInlines(node.children, accent, inlineCodeBg) }
            is MdInline.Italic -> withStyle(SpanStyle(fontStyle = FontStyle.Italic)) { appendInlines(node.children, accent, inlineCodeBg) }
            is MdInline.Strike -> withStyle(SpanStyle(textDecoration = TextDecoration.LineThrough)) { appendInlines(node.children, accent, inlineCodeBg) }
            is MdInline.Code -> withStyle(SpanStyle(fontFamily = FontFamily.Monospace, background = inlineCodeBg, fontSize = 15.sp)) {
                append(node.code)
            }
            is MdInline.Link -> {
                val safe = node.url.startsWith("http://") || node.url.startsWith("https://") || node.url.startsWith("mailto:")
                if (safe) {
                    withLink(LinkAnnotation.Url(node.url, TextLinkStyles(SpanStyle(color = accent, textDecoration = TextDecoration.Underline)))) {
                        appendInlines(node.children, accent, inlineCodeBg)
                    }
                } else {
                    appendInlines(node.children, accent, inlineCodeBg)
                }
            }
        }
    }
}
