package dev.icedot.shared

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertTrue

class MarkdownTest {
    @Test
    fun headingsParagraphsAndRules() {
        val b = Markdown.parse("# 标题\n\n第一行\n第二行\n\n---\n## Sub ##")
        assertEquals(4, b.size)
        assertEquals(MdBlock.Heading(1, listOf(MdInline.Text("标题"))), b[0])
        assertEquals("第一行\n第二行", (b[1] as MdBlock.Paragraph).content.plain())
        assertEquals(MdBlock.Rule, b[2])
        assertEquals(2, (b[3] as MdBlock.Heading).level)
        assertEquals("Sub", (b[3] as MdBlock.Heading).content.plain())
    }

    @Test
    fun nestedAndOrderedLists() {
        val b = Markdown.parse("- a\n  - b\n- c\n\n1. one\n2. two")
        // A blank line followed by another item keeps one list going.
        val list = assertIs<MdBlock.ListBlock>(b.single())
        assertEquals(listOf(0, 1, 0, 0, 0), list.items.map { it.depth })
        assertEquals(listOf("•", "•", "•", "1.", "2."), list.items.map { it.marker })
        assertEquals("b", list.items[1].content.plain())
    }

    @Test
    fun fencedCodeIncludingUnterminatedWhileStreaming() {
        val b = Markdown.parse("看：\n```kotlin\nval x = 1 // **not bold**\n```\n后面")
        assertEquals(MdBlock.Code("kotlin", "val x = 1 // **not bold**"), b[1])
        assertEquals("后面", (b[2] as MdBlock.Paragraph).content.plain())

        val streaming = Markdown.parse("```py\nprint(1)\nprint(2")
        assertEquals(MdBlock.Code("py", "print(1)\nprint(2"), streaming.single())
    }

    @Test
    fun tableNormalisesRowWidth() {
        val b = Markdown.parse("| 项目 | 价格 |\n|---|---:|\n| 火锅 | ¥90 |\n| 茶 |")
        val t = assertIs<MdBlock.Table>(b.single())
        assertEquals(listOf("项目", "价格"), t.header.map { it.plain() })
        assertEquals(2, t.rows.size)
        assertEquals(listOf("茶", ""), t.rows[1].map { it.plain() })
    }

    @Test
    fun quote() {
        val q = assertIs<MdBlock.Quote>(Markdown.parse("> 引用 **重点**\n> 第二行").single())
        assertEquals("引用 重点\n第二行", q.content.plain())
    }

    @Test
    fun inlineStyles() {
        val r = Markdown.inline("**粗 *斜* 体** `a*b` ~~删~~ *it*")
        val bold = assertIs<MdInline.Bold>(r[0])
        assertIs<MdInline.Italic>(bold.children[1])
        assertEquals(MdInline.Code("a*b"), r[2])
        assertIs<MdInline.Strike>(r[4])
        assertIs<MdInline.Italic>(r[6])
    }

    @Test
    fun linksAndAutolinks() {
        val r = Markdown.inline("见 [文档](https://example.com/a?b=1) 或 https://x.dev/p。")
        val l1 = assertIs<MdInline.Link>(r[1])
        assertEquals("https://example.com/a?b=1", l1.url)
        assertEquals("文档", l1.children.plain())
        val l2 = r.filterIsInstance<MdInline.Link>()[1]
        assertEquals("https://x.dev/p", l2.url)
    }

    @Test
    fun literalMarkersStayLiteral() {
        assertEquals("a * b * c", Markdown.inline("a * b * c").plain())
        assertEquals("snake_case_name", Markdown.inline("snake_case_name").plain())
        assertEquals("**未闭合", Markdown.inline("**未闭合").plain())
        assertEquals("2*3*4", Markdown.inline("2\\*3\\*4").plain())
        assertTrue(Markdown.inline("[not a link]").single() is MdInline.Text)
    }

    @Test
    fun plainTextStripsSyntax() {
        val plain = Markdown.toPlainText("## Mapo **Tofu**\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\n- one\n- `two`")
        assertEquals("Mapo Tofu\nA · B\n1 · 2\n• one\n• two", plain)
    }

    @Test
    fun splitStreamingPreservesParsedBlocksAcrossAllConstructs() {
        val samples = listOf(
            "",
            "单段落流式输出中",
            "第一段\n\n",
            "第一段\n\n第二段正在流式输出",
            "# 标题\n\n段落一\n\n```kotlin\nval a = 1\n\nval b = 2\n```\n\n尾部段落",
            "前文\n\n```kotlin\nval a = 1\n\n未闭合代码",
            "- a\n- b\n\n1. c\n2. d",
            "- a\n- b\n\n后接普通段落",
            "| A | B |\n|---|---|\n| 1 | 2 |\n\n表格后文字",
            "Windows\r\n\r\n换行段落\r\n\r\n尾部",
        )
        for (sample in samples) {
            val (stable, tail) = Markdown.splitStreaming(sample)
            assertEquals(sample, stable + tail, "concat mismatch for: $sample")
            val combined = (if (stable.isEmpty()) emptyList() else Markdown.parse(stable)) +
                (if (tail.isEmpty()) emptyList() else Markdown.parse(tail))
            assertEquals(Markdown.parse(sample), combined, "block mismatch for: $sample")
        }

        // Verify completed code block moves to stable prefix while tail stays small
        val (s1, t1) = Markdown.splitStreaming("# 标题\n\n```kotlin\nval a = 1\n\nval b = 2\n```\n\n尾部段落")
        assertEquals("# 标题\n\n```kotlin\nval a = 1\n\nval b = 2\n```\n\n", s1)
        assertEquals("尾部段落", t1)

        // Verify unterminated code block with blank line does not split inside the fence
        val (s2, t2) = Markdown.splitStreaming("前文\n\n```kotlin\nval a = 1\n\n未闭合代码")
        assertEquals("前文\n\n", s2)
        assertEquals("```kotlin\nval a = 1\n\n未闭合代码", t2)

        // Verify loose list does not split between list items
        val (s3, t3) = Markdown.splitStreaming("- a\n- b\n\n1. c\n2. d")
        assertEquals("", s3)
        assertEquals("- a\n- b\n\n1. c\n2. d", t3)
    }
}

class AgentDraftAndSetupTest {
    @Test
    fun draftSerializesDeviceProviderAndEnv() {
        val json = draftJson(
            BotDraft(
                name = "backend",
                shape = "round",
                color = "#3B6FE0",
                deviceId = "d_1",
                deviceDir = "/Users/dev/api",
                provider = ProviderId.CODEX,
                model = "gpt-5.3-codex",
                githubRepo = "acme/api",
                githubBranch = "main",
                initScript = "npm ci",
                env = mapOf("API_KEY" to "secret"),
            ),
        )
        assertTrue(json.contains("\"device_id\":\"d_1\""))
        assertTrue(json.contains("\"provider\":\"codex\""))
        assertTrue(json.contains("\"model\":\"gpt-5.3-codex\""))
        assertTrue(json.contains("\"github_repo\":\"acme/api\""))
        assertTrue(json.contains("\"API_KEY\":\"secret\""))
        assertTrue(draftJson(BotDraft("a", "round", "#111111", clearEnv = true)).contains("\"clear_env\":true"))
    }

    @Test
    fun decodesSetupEvents() {
        val log = decodeSetupEvent(SseEvent("setup_log", """{"text":"Cloning...\n"}"""))
        assertEquals(SetupEvent.Log("Cloning...\n"), log)
        val done = decodeSetupEvent(SseEvent("setup_done", """{"status":"ready","dir":"/tmp/repo"}"""))
        assertEquals(SetupEvent.Done("ready", "", "/tmp/repo"), done)
    }
}
