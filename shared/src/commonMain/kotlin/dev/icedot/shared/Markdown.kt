package dev.icedot.shared

/**
 * A small Markdown parser for chat replies: headings, paragraphs, bullet and
 * ordered lists (with nesting by indentation), fenced code, block quotes,
 * tables and rules; inline bold, italic, strikethrough, code and links.
 *
 * It is deliberately forgiving because replies are rendered while they stream:
 * an unterminated code fence runs to the end, and unmatched inline markers are
 * kept as literal text.
 */
object Markdown {
    fun parse(text: String): List<MdBlock> = BlockParser(text.replace("\r\n", "\n").split('\n')).parse()
    fun inline(text: String): List<MdInline> = InlineParser(text).parse()

    /**
     * Splits streaming Markdown into `(stablePrefix, activeTail)` at the last safe
     * top-level block boundary so completed blocks can be memoized without reparsing
     * the whole message on every frame.
     *
     * Invariant: `parse(stablePrefix) + parse(activeTail) == parse(text)`.
     */
    fun splitStreaming(text: String): Pair<String, String> {
        if (text.isEmpty()) return "" to ""
        val n = text.length
        var openFence: String? = null
        var inList = false
        var pendingBlankEnd = -1
        var pendingWasList = false
        var lastSafeSplit = 0

        var lineStart = 0
        while (lineStart < n) {
            var lineEnd = text.indexOf('\n', lineStart)
            val hasNewline = lineEnd >= 0
            if (!hasNewline) lineEnd = n
            val contentEnd = if (lineEnd > lineStart && text[lineEnd - 1] == '\r') lineEnd - 1 else lineEnd
            val line = text.substring(lineStart, contentEnd)
            val nextLineStart = if (hasNewline) lineEnd + 1 else n

            if (openFence != null) {
                if (line.trimStart().startsWith(openFence)) {
                    openFence = null
                }
                pendingBlankEnd = -1
            } else if (line.isBlank()) {
                if (pendingBlankEnd < 0 && lineStart > 0) {
                    pendingWasList = inList
                }
                if (lineStart > 0) {
                    pendingBlankEnd = nextLineStart
                }
            } else {
                val fenceMatch = reFence.find(line)
                val isListItem = (reBullet.matches(line) && !reRule.matches(line)) || reOrdered.matches(line)

                if (pendingBlankEnd > 0) {
                    if (!pendingWasList || !isListItem) {
                        lastSafeSplit = pendingBlankEnd
                    }
                    pendingBlankEnd = -1
                }

                if (fenceMatch != null) {
                    openFence = fenceMatch.groupValues[1]
                    inList = false
                } else if (isListItem) {
                    inList = true
                } else if (!line.startsWith("  ")) {
                    inList = false
                }
            }

            lineStart = nextLineStart
        }

        if (lastSafeSplit <= 0 || lastSafeSplit >= n) return "" to text
        return text.substring(0, lastSafeSplit) to text.substring(lastSafeSplit)
    }

    /** Readable plain text without Markdown syntax (for previews and search snippets). */
    fun toPlainText(text: String): String = parse(text).joinToString("\n") { b ->
        when (b) {
            is MdBlock.Heading -> b.content.plain()
            is MdBlock.Paragraph -> b.content.plain()
            is MdBlock.Quote -> b.content.plain()
            is MdBlock.Code -> b.code
            is MdBlock.ListBlock -> b.items.joinToString("\n") { "${it.marker} ${it.content.plain()}" }
            is MdBlock.Table -> (listOf(b.header) + b.rows).joinToString("\n") { row -> row.joinToString(" · ") { it.plain() } }
            MdBlock.Rule -> ""
        }
    }.trim()
}

sealed interface MdBlock {
    data class Heading(val level: Int, val content: List<MdInline>) : MdBlock
    data class Paragraph(val content: List<MdInline>) : MdBlock
    data class ListBlock(val items: List<MdListItem>) : MdBlock
    data class Code(val language: String, val code: String) : MdBlock
    data class Quote(val content: List<MdInline>) : MdBlock
    data class Table(val header: List<List<MdInline>>, val rows: List<List<List<MdInline>>>) : MdBlock
    data object Rule : MdBlock
}

/** [marker] is "•" for bullets or e.g. "3." for ordered items. */
data class MdListItem(val depth: Int, val marker: String, val content: List<MdInline>)

sealed interface MdInline {
    data class Text(val text: String) : MdInline
    data class Bold(val children: List<MdInline>) : MdInline
    data class Italic(val children: List<MdInline>) : MdInline
    data class Strike(val children: List<MdInline>) : MdInline
    data class Code(val code: String) : MdInline
    data class Link(val children: List<MdInline>, val url: String) : MdInline
}

/** Plain text of inline content (for accessibility, copying and tests). */
fun List<MdInline>.plain(): String = joinToString("") {
    when (it) {
        is MdInline.Text -> it.text
        is MdInline.Code -> it.code
        is MdInline.Bold -> it.children.plain()
        is MdInline.Italic -> it.children.plain()
        is MdInline.Strike -> it.children.plain()
        is MdInline.Link -> it.children.plain()
    }
}

private val reHeading = Regex("""^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$""")
private val reFence = Regex("""^ {0,3}(```+|~~~+)\s*([\w+#.-]*).*$""")
private val reBullet = Regex("""^(\s*)[-*+]\s+(.*)$""")
private val reOrdered = Regex("""^(\s*)(\d{1,9})[.)]\s+(.*)$""")
private val reRule = Regex("""^ {0,3}([-*_])(\s*\1){2,}\s*$""")
private val reQuote = Regex("""^ {0,3}>\s?(.*)$""")
private val reTableSep = Regex("""^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$""")

private class BlockParser(private val lines: List<String>) {
    private var i = 0
    private val out = mutableListOf<MdBlock>()

    fun parse(): List<MdBlock> {
        while (i < lines.size) {
            val line = lines[i]
            when {
                line.isBlank() -> i++
                reFence.matches(line) -> code()
                reHeading.matches(line) -> {
                    val m = reHeading.find(line)!!
                    out += MdBlock.Heading(m.groupValues[1].length, Markdown.inline(m.groupValues[2]))
                    i++
                }
                reRule.matches(line) -> { out += MdBlock.Rule; i++ }
                isTableStart() -> table()
                reBullet.matches(line) || reOrdered.matches(line) -> list()
                reQuote.matches(line) -> quote()
                else -> paragraph()
            }
        }
        return out
    }

    private fun code() {
        val m = reFence.find(lines[i])!!
        val fence = m.groupValues[1]
        val lang = m.groupValues[2]
        i++
        val body = mutableListOf<String>()
        while (i < lines.size && !lines[i].trimStart().startsWith(fence)) {
            body += lines[i]
            i++
        }
        if (i < lines.size) i++ // closing fence
        out += MdBlock.Code(lang, body.joinToString("\n"))
    }

    private fun isTableStart(): Boolean =
        lines[i].contains('|') && i + 1 < lines.size && reTableSep.matches(lines[i + 1]) && lines[i + 1].contains('-')

    private fun cells(line: String): List<List<MdInline>> {
        var s = line.trim()
        if (s.startsWith("|")) s = s.substring(1)
        if (s.endsWith("|") && !s.endsWith("\\|")) s = s.dropLast(1)
        return s.split('|').map { Markdown.inline(it.trim()) }
    }

    private fun table() {
        val header = cells(lines[i])
        i += 2
        val rows = mutableListOf<List<List<MdInline>>>()
        while (i < lines.size && lines[i].isNotBlank() && lines[i].contains('|')) {
            val r = cells(lines[i])
            // Normalise to the header width so columns line up.
            rows += List(header.size) { r.getOrElse(it) { emptyList() } }
            i++
        }
        out += MdBlock.Table(header, rows)
    }

    private fun list() {
        val items = mutableListOf<MdListItem>()
        // Indentation widths seen so far, to map spaces to nesting depth.
        val indents = mutableListOf<Int>()
        fun depthOf(indent: Int): Int {
            while (indents.isNotEmpty() && indents.last() > indent) indents.removeAt(indents.lastIndex)
            if (indents.isEmpty() || indents.last() < indent) indents += indent
            return indents.size - 1
        }
        while (i < lines.size) {
            val line = lines[i]
            val b = reBullet.find(line)
            val o = reOrdered.find(line)
            when {
                b != null && !reRule.matches(line) -> {
                    items += MdListItem(depthOf(b.groupValues[1].length), "•", Markdown.inline(b.groupValues[2]))
                    i++
                }
                o != null -> {
                    items += MdListItem(depthOf(o.groupValues[1].length), o.groupValues[2] + ".", Markdown.inline(o.groupValues[3]))
                    i++
                }
                line.isBlank() -> {
                    // A blank line only continues the list if another item follows.
                    val next = lines.getOrNull(i + 1)
                    if (next != null && (reBullet.matches(next) || reOrdered.matches(next))) i++ else break
                }
                line.startsWith("  ") && items.isNotEmpty() -> {
                    // Lazy continuation of the previous item.
                    val last = items.removeAt(items.lastIndex)
                    items += last.copy(content = last.content + MdInline.Text("\n") + Markdown.inline(line.trim()))
                    i++
                }
                else -> break
            }
        }
        out += MdBlock.ListBlock(items)
    }

    private fun quote() {
        val body = mutableListOf<String>()
        while (i < lines.size) {
            val m = reQuote.find(lines[i]) ?: break
            body += m.groupValues[1]
            i++
        }
        out += MdBlock.Quote(Markdown.inline(body.joinToString("\n")))
    }

    private fun paragraph() {
        val body = mutableListOf<String>()
        while (i < lines.size) {
            val line = lines[i]
            if (line.isBlank() || reFence.matches(line) || reHeading.matches(line) || reRule.matches(line) ||
                reBullet.matches(line) || reOrdered.matches(line) || reQuote.matches(line) || isTableStart()
            ) {
                if (body.isNotEmpty()) break
            }
            body += line
            i++
        }
        out += MdBlock.Paragraph(Markdown.inline(body.joinToString("\n")))
    }
}

private class InlineParser(private val s: String) {
    fun parse(): List<MdInline> = parseRange(0, s.length)

    private fun parseRange(start: Int, end: Int): List<MdInline> {
        val out = mutableListOf<MdInline>()
        val buf = StringBuilder()
        fun flush() {
            if (buf.isNotEmpty()) { out += MdInline.Text(buf.toString()); buf.clear() }
        }
        var i = start
        while (i < end) {
            val c = s[i]
            // Backslash escapes for markdown punctuation.
            if (c == '\\' && i + 1 < end && s[i + 1] in "\\`*_~[]()#|>-.!") {
                buf.append(s[i + 1]); i += 2; continue
            }
            if (c == '`') {
                val close = s.indexOf('`', i + 1)
                if (close in (i + 1) until end) {
                    flush(); out += MdInline.Code(s.substring(i + 1, close)); i = close + 1; continue
                }
            }
            if (s.startsWith("**", i) || s.startsWith("__", i)) {
                val mark = s.substring(i, i + 2)
                val close = s.indexOf(mark, i + 2)
                if (close in (i + 3)..(end - 2)) {
                    flush(); out += MdInline.Bold(parseRange(i + 2, close)); i = close + 2; continue
                }
            }
            if (s.startsWith("~~", i)) {
                val close = s.indexOf("~~", i + 2)
                if (close in (i + 3)..(end - 2)) {
                    flush(); out += MdInline.Strike(parseRange(i + 2, close)); i = close + 2; continue
                }
            }
            // Single * italic; needs a non-space right after the opener and
            // before the closer so "a * b * c" stays literal. Underscore italic
            // is skipped on purpose: it breaks snake_case identifiers.
            if (c == '*' && i + 1 < end && !s[i + 1].isWhitespace() && s[i + 1] != '*') {
                var close = s.indexOf('*', i + 1)
                while (close in (i + 1) until end && s.getOrNull(close + 1) == '*') close = s.indexOf('*', close + 2)
                if (close in (i + 2) until end && !s[close - 1].isWhitespace()) {
                    flush(); out += MdInline.Italic(parseRange(i + 1, close)); i = close + 1; continue
                }
            }
            if (c == '[') {
                val closeText = matchingBracket(i, end)
                if (closeText > 0 && closeText + 1 < end && s[closeText + 1] == '(') {
                    val closeUrl = s.indexOf(')', closeText + 2)
                    if (closeUrl in (closeText + 2) until end) {
                        val url = s.substring(closeText + 2, closeUrl).trim().substringBefore(' ')
                        if (url.isNotEmpty()) {
                            flush(); out += MdInline.Link(parseRange(i + 1, closeText), url); i = closeUrl + 1; continue
                        }
                    }
                }
            }
            if ((s.startsWith("http://", i) || s.startsWith("https://", i)) && (i == start || !s[i - 1].isLetterOrDigit())) {
                var j = i
                while (j < end && !s[j].isWhitespace() && s[j] !in "<>\"'）】，。") j++
                while (j > i && s[j - 1] in ".,;:!?)") j-- // trailing punctuation is not part of the URL
                val url = s.substring(i, j)
                flush(); out += MdInline.Link(listOf(MdInline.Text(url)), url); i = j; continue
            }
            buf.append(c); i++
        }
        flush()
        return out
    }

    private fun matchingBracket(open: Int, end: Int): Int {
        var depth = 0
        for (j in open until end) {
            when (s[j]) {
                '[' -> depth++
                ']' -> { depth--; if (depth == 0) return j }
                '\n' -> return -1
            }
        }
        return -1
    }
}
