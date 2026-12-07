package dev.icedot.app

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue
import dev.icedot.shared.IcedotJson
import dev.icedot.shared.Message
import dev.icedot.shared.MessageStatus
import dev.icedot.shared.Role
import dev.icedot.shared.ToolCall
import kotlinx.serialization.json.JsonObject

class ToolLabelsTest {
    @Test
    fun commandSummarySkipsSetup() {
        assertEquals("md2pdf.py", commandSummary("cd /workspace && python /skills/pdf/scripts/md2pdf.py a.md b.pdf"))
        assertEquals("soffice", commandSummary("cd /workspace && mkdir -p out && soffice --headless --convert-to pdf x.pptx"))
        assertEquals("pdftotext", commandSummary("pdftotext -layout a.pdf - | head -60"))
        assertEquals("ls", commandSummary("ls"))
    }

    /** A device bot's tools are Claude Code's own. */
    @Test
    fun claudeCodeToolsGetReadableLabels() {
        fun label(name: String, vararg args: Pair<String, String>) = claudeCodeLabel(name) { key -> args.toMap()[key] }
        assertEquals("运行命令" to "List files", label("Bash", "command" to "ls -la", "description" to "List files"))
        assertEquals("运行命令" to "git", label("Bash", "command" to "cd /repo && git status"))
        assertEquals("修改文件" to "main.go", label("Edit", "file_path" to "/Users/a/proj/main.go"))
        assertEquals("搜索内容" to "TODO", label("Grep", "pattern" to "TODO"))
        assertEquals("浏览网页" to "example.com", label("WebFetch", "url" to "https://example.com/a/b"))
        assertEquals("发送文件" to "screen.png", label("mcp__ice__send_file", "path" to "/tmp/screen.png"))
        assertEquals("发送文件" to "screen.png", label("mcp__icedot__send_file", "path" to "/tmp/screen.png"))
        assertEquals("github" to "create_issue", label("mcp__github__create_issue"))
        assertEquals("运行命令" to "go", label("command_execution", "command" to "go test ./..."))
        assertEquals("修改文件" to "app.ts", label("edit", "path" to "/src/app.ts"))
        assertEquals(null, label("amap__geocode"))
    }

    /** agy (Antigravity) emits snake_case tool names with PascalCase parameters. */
    @Test
    fun agyToolsGetReadableLabels() {
        fun label(name: String, vararg args: Pair<String, String>): Pair<String, String?>? {
            val payload = IcedotJson.parseToJsonElement(
                args.joinToString(prefix = "{", postfix = "}") { "\"${it.first}\":\"${it.second}\"" }
            ) as JsonObject
            return deviceToolLabel(name) { key -> toolArgValue(payload, key) }
        }
        assertEquals("查看文件" to "hello.txt", label("view_file", "Path" to "/tmp/hello.txt"))
        assertEquals("写入文件" to "out.md", label("write_to_file", "Path" to "/repo/out.md"))
        assertEquals("修改文件" to "main.go", label("replace_file_content", "Path" to "/repo/main.go"))
        assertEquals("运行命令" to "go", label("run_command", "Command" to "cd /repo && go test ./..."))
        assertEquals("搜索内容" to "TODO", label("grep_search", "Query" to "TODO"))
        assertEquals("搜索网页" to "icedot", label("search_web", "Query" to "icedot"))
        assertEquals("向你提问" to "继续？", label("ask_question", "Question" to "继续？"))
        assertEquals("查看命令输出", label("command_status")?.first)
    }

    @Test
    fun toolArgValueAcceptsPascalCase() {
        val args = IcedotJson.parseToJsonElement("""{"Path":"/a/b.txt","Command":"ls -la"}""") as JsonObject
        assertEquals("/a/b.txt", toolArgValue(args, "path"))
        assertEquals("ls -la", toolArgValue(args, "command"))
        assertNull(toolArgValue(args, "missing"))
    }
}

class TimelineTest {
    private fun asst(id: String, text: String = "", vararg calls: String, status: String = MessageStatus.COMPLETE) =
        Message(id = id, role = Role.ASSISTANT, text = text, toolCalls = calls.map { ToolCall(it, "run_command", "{}") }, status = status)
    private fun tool(id: String, call: String, text: String = "exit_code=0", status: String = MessageStatus.COMPLETE, ms: Long = 0) =
        Message(id = id, role = Role.TOOL, toolCallId = call, toolName = "run_command", text = text, status = status, durationMs = ms)

    @Test
    fun foldsToolStepsBetweenQuestionAndAnswer() {
        val items = groupTimeline(listOf(
            Message(id = "1", role = Role.USER, text = "做个PDF"),
            asst("2", "先写文件", "c1", "c2"),
            tool("3", "c1"),
            tool("4", "c2", "exit_code=1"),
            asst("5", "", "c3"),
            tool("6", "c3"),
            asst("7", "好了"),
        ))
        assertEquals(listOf("1", "steps:2", "7"), items.map { it.key })
        val steps = (items[1] as ChatItem.Steps).steps
        assertEquals(4, steps.size)
        assertTrue(steps[0] is Step.Note)
        assertEquals("4", (steps[2] as Step.Tool).result?.id)
    }

    @Test
    fun emptyStreamingAfterStepsIsThinking() {
        val items = groupTimeline(listOf(
            asst("2", "", "c1"), tool("3", "c1"),
            asst("4", status = MessageStatus.STREAMING),
        ))
        assertEquals(1, items.size)
        assertTrue((items[0] as ChatItem.Steps).steps.last() is Step.Thinking)
        // …but a fresh turn's empty streaming message stays a bubble.
        assertTrue(groupTimeline(listOf(asst("9", status = MessageStatus.STREAMING))).single() is ChatItem.Msg)
    }

    @Test
    fun states() {
        assertEquals(StepState.Failed, toolState(tool("1", "c", "exit_code=2"), false, false))
        assertEquals(StepState.Done, toolState(tool("1", "c", "exit_code=0（1.0s）"), false, false))
        assertEquals(StepState.Timeout, toolState(tool("1", "c", status = MessageStatus.TIMEOUT), false, false))
        assertEquals(StepState.Running, toolState(null, true, true))
        assertEquals(StepState.Pending, toolState(null, false, true))
        assertEquals(StepState.Cancelled, toolState(null, false, false))
    }

    @Test
    fun durations() {
        assertEquals("0.4s", formatDuration(420))
        assertEquals("3.2s", formatDuration(3_250))
        assertEquals("12s", formatDuration(12_900))
        assertEquals("1分05秒", formatDuration(65_000))
    }
}
