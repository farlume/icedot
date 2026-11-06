package dev.icedot.app

import androidx.compose.foundation.background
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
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

private val CodeBackground = Color(0x0F000000)
private val InlineCodeBackground = Color(0x14000000)

/** Renders Markdown from a bot reply as Compose blocks. */
@Composable
fun MarkdownView(text: String, modifier: Modifier = Modifier) {
    val blocks = remember(text) { Markdown.parse(text) }
    Column(modifier, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        blocks.forEach { MarkdownBlock(it) }
    }
}

@Composable
private fun MarkdownBlock(block: MdBlock) {
    when (block) {
        is MdBlock.Heading -> Text(
            inlineText(block.content),
            fontSize = when (block.level) { 1 -> 21.sp; 2 -> 19.sp; else -> 17.sp },
            lineHeight = when (block.level) { 1 -> 29.sp; 2 -> 27.sp; else -> 25.sp },
            fontWeight = if (block.level <= 2) FontWeight.Bold else FontWeight.SemiBold,
            color = Palette.Ink,
            modifier = Modifier.padding(top = if (block.level <= 2) 4.dp else 2.dp),
        )
        is MdBlock.Paragraph -> BodyText(inlineText(block.content))
        is MdBlock.ListBlock -> Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            block.items.forEach { item ->
                Row(Modifier.padding(start = (item.depth * 18).dp)) {
                    Text(
                        item.marker,
                        fontSize = 17.sp, lineHeight = 26.sp, color = Palette.Muted,
                        modifier = Modifier.widthIn(min = 18.dp).padding(end = 6.dp),
                    )
                    BodyText(inlineText(item.content), Modifier.weight(1f))
                }
            }
        }
        is MdBlock.Code -> Column(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(CodeBackground),
        ) {
            if (block.language.isNotBlank()) {
                Text(block.language, fontSize = 12.sp, color = Palette.Muted, modifier = Modifier.padding(start = 12.dp, top = 8.dp))
            }
            Text(
                block.code,
                fontFamily = FontFamily.Monospace,
                fontSize = 14.sp,
                lineHeight = 21.sp,
                color = Palette.Ink,
                softWrap = false,
                modifier = Modifier.horizontalScroll(rememberScrollState()).padding(12.dp),
            )
        }
        is MdBlock.Quote -> Row(Modifier.height(IntrinsicSize.Min)) {
            Box(Modifier.width(3.dp).fillMaxHeight().clip(RoundedCornerShape(2.dp)).background(Palette.Faint))
            Spacer(Modifier.width(10.dp))
            BodyText(inlineText(block.content), color = Palette.Muted)
        }
        is MdBlock.Table -> TableView(block)
        MdBlock.Rule -> HorizontalDivider(Modifier.padding(vertical = 4.dp), color = Palette.Faint)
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
    Row(if (header) Modifier.background(Palette.Chip) else Modifier) {
        widths.forEachIndexed { i, w ->
            Text(
                inlineText(cells.getOrElse(i) { emptyList() }),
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

fun inlineText(content: List<MdInline>): AnnotatedString = buildAnnotatedString { appendInlines(content) }

private fun AnnotatedString.Builder.appendInlines(content: List<MdInline>) {
    content.forEach { node ->
        when (node) {
            is MdInline.Text -> append(node.text)
            is MdInline.Bold -> withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { appendInlines(node.children) }
            is MdInline.Italic -> withStyle(SpanStyle(fontStyle = FontStyle.Italic)) { appendInlines(node.children) }
            is MdInline.Strike -> withStyle(SpanStyle(textDecoration = TextDecoration.LineThrough)) { appendInlines(node.children) }
            is MdInline.Code -> withStyle(SpanStyle(fontFamily = FontFamily.Monospace, background = InlineCodeBackground, fontSize = 15.sp)) {
                append(node.code)
            }
            is MdInline.Link -> {
                val safe = node.url.startsWith("http://") || node.url.startsWith("https://") || node.url.startsWith("mailto:")
                if (safe) {
                    withLink(LinkAnnotation.Url(node.url, TextLinkStyles(SpanStyle(color = Palette.Accent, textDecoration = TextDecoration.Underline)))) {
                        appendInlines(node.children)
                    }
                } else {
                    appendInlines(node.children)
                }
            }
        }
    }
}
