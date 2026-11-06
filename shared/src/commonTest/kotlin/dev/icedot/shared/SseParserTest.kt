package dev.icedot.shared

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertNull

class SseParserTest {
    private fun parseAll(text: String): List<SseEvent> {
        val parser = SseParser()
        val out = text.split("\n").mapNotNull { parser.feed(it) }.toMutableList()
        parser.flush()?.let { out += it }
        return out
    }

    @Test
    fun parsesEventsAndIgnoresComments() {
        val events = parseAll(
            ": ping\n\n" +
                "event: text_delta\ndata: {\"message_id\":\"m_1\",\"delta\":\"你好\"}\n\n" +
                "event: done\r\ndata: {}\r\n\r\n",
        )
        assertEquals(2, events.size)
        assertEquals("text_delta", events[0].event)
        assertEquals("done", events[1].event)
        assertEquals("{}", events[1].data)
    }

    @Test
    fun joinsMultiLineDataAndFlushesTrailingEvent() {
        val events = parseAll("event: x\ndata: a\ndata:b")
        assertEquals(listOf(SseEvent("x", "a\nb")), events)
    }

    @Test
    fun decodesBusinessEvents() {
        val start = decodeStreamEvent(
            SseEvent("assistant_start", """{"message":{"id":"m_2","bot_id":"b_1","role":"assistant","text":"","status":"streaming","extra":1}}"""),
        )
        assertIs<StreamEvent.AssistantStart>(start)
        assertEquals(MessageStatus.STREAMING, start.message.status)

        val delta = decodeStreamEvent(SseEvent("text_delta", """{"message_id":"m_2","delta":"**hi**"}"""))
        assertEquals(StreamEvent.TextDelta("m_2", "**hi**"), delta)

        val tool = decodeStreamEvent(
            SseEvent("tool_call", """{"message_id":"m_2","tool_call":{"id":"c1","name":"get_current_time","arguments":"{}"}}"""),
        )
        assertEquals(StreamEvent.ToolCallEvent("m_2", ToolCall("c1", "get_current_time", "{}")), tool)

        val result = decodeStreamEvent(
            SseEvent("tool_result", """{"message":{"id":"m_3","role":"tool","tool_name":"generate_image","attachments":[{"id":"f_1","mime":"image/png","url":"/api/files/f_1"}]}}"""),
        )
        assertIs<StreamEvent.ToolResult>(result)
        assertEquals(1, result.message.attachments.size)

        assertEquals(StreamEvent.Error("bot_busy", "busy"), decodeStreamEvent(SseEvent("error", """{"code":"bot_busy","message":"busy"}""")))
        assertEquals(StreamEvent.Done, decodeStreamEvent(SseEvent("done", "{}")))
        assertNull(decodeStreamEvent(SseEvent("future_event", "{}")))
    }
}

class AttachmentTest {
    @Test
    fun classifiesAndFormats() {
        val md = Attachment("f_1", mime = "text/markdown", url = "/api/files/f_1", name = "报告.md", size = 12_595)
        assertEquals(true, md.isTextLike)
        assertEquals(false, md.isImage)
        assertEquals("12.2 KB", formatBytes(md.size))
        assertEquals("512 B", formatBytes(512))
        assertEquals("1.5 MB", formatBytes(1_572_864))
        val pdf = Attachment("f_2", mime = "application/pdf", url = "/api/files/f_2")
        assertEquals("file.pdf", pdf.displayName)
        assertEquals(false, pdf.isTextLike)
        assertEquals(true, Attachment("f_3", mime = "application/octet-stream", url = "u", name = "main.go").isTextLike)
    }
}
