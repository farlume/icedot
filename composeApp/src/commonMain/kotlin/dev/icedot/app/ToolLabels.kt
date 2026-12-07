package dev.icedot.app

import dev.icedot.shared.IcedotJson
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

/** A readable chip label for a tool call from Claude Code, Codex, Pi, or agy. */
fun toolLabel(app: AppController, name: String?, arguments: String?, running: Boolean): String {
    val args = arguments?.let { runCatching { IcedotJson.parseToJsonElement(it) as? JsonObject }.getOrNull() }
    fun arg(key: String) = toolArgValue(args, key)
    val (verb, detail) = when (name) {
        null -> "工具" to null
        else -> deviceToolLabel(name, ::arg) ?: if ("__" in name) {
            val server = name.substringBefore("__")
            server to name.substringAfter("__")
        } else name to null
    }
    val label = if (detail != null) "$verb · ${detail.take(40)}" else verb
    return if (running) "$label…" else label
}

/**
 * Reads one argument from a tool call payload, accepting both `path` and `Path`
 * spellings: agy (Antigravity) emits PascalCase parameter names.
 */
internal fun toolArgValue(args: JsonObject?, key: String): String? {
    val raw = args?.get(key) ?: args?.get(key.replaceFirstChar { it.uppercaseChar() })
    return raw?.let { runCatching { it.jsonPrimitive.contentOrNull }.getOrNull() }?.takeIf { it.isNotBlank() }
}

/**
 * Readable labels for local coding agent tools (Claude Code, Codex, Pi, agy).
 */
internal fun deviceToolLabel(name: String, arg: (String) -> String?): Pair<String, String?>? {
    fun file(key: String = "file_path") = (arg(key) ?: arg("path"))?.substringAfterLast('/')
    return when (name) {
        // Claude Code / Codex / Pi / agy shell commands
        "Bash", "bash", "command_execution", "shell", "run_command" ->
            "运行命令" to (arg("description") ?: arg("command")?.let(::commandSummary))
        "BashOutput", "command_status" -> "查看命令输出" to null
        "KillShell", "KillBash" -> "停止命令" to null
        "send_command_input" -> "输入到终端" to null

        // File operations
        "Read", "read", "read_file", "view_file" -> "查看文件" to file()
        "Write", "write", "write_file", "write_to_file" -> "写入文件" to file()
        "Edit", "MultiEdit", "edit", "edit_file", "file_change",
        "replace_file_content", "multi_replace_file_content", "sed_file" -> "修改文件" to file()
        "NotebookEdit", "notebook_edit" -> "修改笔记本" to file("notebook_path")
        "notebook_execution" -> "运行笔记本" to null
        "Glob", "glob", "find", "find_by_name", "ls" -> "查找文件" to (arg("pattern") ?: arg("query") ?: arg("path"))
        "list_dir" -> "列出目录" to arg("path")
        "Grep", "grep", "grep_search" -> "搜索内容" to (arg("pattern") ?: arg("query"))

        // Web & subagents
        "WebSearch", "web_search", "search_web" -> "搜索网页" to arg("query")
        "WebFetch", "fetch_url", "read_url_content", "read_browser_page", "open_browser_url" ->
            "浏览网页" to arg("url")?.substringAfter("://")?.substringBefore('/')
        "Task", "Agent", "invoke_subagent", "define_subagent", "manage_subagents" ->
            "交给子代理" to (arg("description") ?: arg("role") ?: arg("name"))
        "ask_question", "ask_permission", "ask_custom_permission" -> "向你提问" to arg("question")
        "schedule" -> "设置定时任务" to arg("name")
        "generate_image" -> "生成图片" to arg("prompt")
        "call_mcp_tool" -> "调用 MCP 工具" to arg("name")
        "TodoWrite" -> "更新待办" to null
        "ToolSearch" -> "查找工具" to null
        "Skill" -> "使用技能" to arg("skill")

        // Ice MCP file delivery
        "mcp__ice__send_file", "mcp__icedot__send_file" ->
            "发送文件" to (arg("name") ?: file("path"))

        else -> if (name.startsWith("mcp__")) {
            val rest = name.removePrefix("mcp__")
            rest.substringBefore("__") to rest.substringAfter("__", "").takeIf { it.isNotEmpty() }
        } else null
    }
}

/** Backward-compatible alias for tests. */
internal fun claudeCodeLabel(name: String, arg: (String) -> String?): Pair<String, String?>? =
    deviceToolLabel(name, arg)

/**
 * "cd /workspace && python /skills/pdf/scripts/md2pdf.py a.md b.pdf" → "md2pdf.py";
 * otherwise the first word of the first command that isn't a cd/mkdir.
 */
internal fun commandSummary(cmd: String): String {
    val parts = cmd.split("&&", ";", "|", "\n").map { it.trim() }.filter { it.isNotEmpty() }
    val words = parts.flatMap { it.split(Regex("\\s+")) }
    words.firstOrNull { it.endsWith(".py") || it.endsWith(".sh") || it.endsWith(".js") }?.let { return it.substringAfterLast('/') }
    val main = parts.firstOrNull { p -> p.split(Regex("\\s+")).first() !in setOf("cd", "mkdir", "set", "export") } ?: parts.firstOrNull() ?: ""
    return main.split(Regex("\\s+")).first().substringAfterLast('/')
}
