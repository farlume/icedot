package dev.icedot.app

import dev.icedot.shared.IcedotJson
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

/** A readable chip label for a tool call from Claude Code, Codex, or Pi. */
fun toolLabel(app: AppController, name: String?, arguments: String?, running: Boolean): String {
    val args = arguments?.let { runCatching { IcedotJson.parseToJsonElement(it) as? JsonObject }.getOrNull() }
    fun arg(key: String) = args?.get(key)?.let { runCatching { it.jsonPrimitive.contentOrNull }.getOrNull() }?.takeIf { it.isNotBlank() }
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
 * Readable labels for local coding agent tools (Claude Code, Codex, Pi).
 */
internal fun deviceToolLabel(name: String, arg: (String) -> String?): Pair<String, String?>? {
    fun file(key: String = "file_path") = (arg(key) ?: arg("path"))?.substringAfterLast('/')
    return when (name) {
        // Claude Code / Codex / Pi shell commands
        "Bash", "bash", "command_execution", "shell", "run_command" ->
            "运行命令" to (arg("description") ?: arg("command")?.let(::commandSummary))
        "BashOutput" -> "查看命令输出" to null
        "KillShell", "KillBash" -> "停止命令" to null

        // File operations
        "Read", "read", "read_file" -> "查看文件" to file()
        "Write", "write", "write_file" -> "写入文件" to file()
        "Edit", "MultiEdit", "edit", "edit_file", "file_change" -> "修改文件" to file()
        "NotebookEdit" -> "修改笔记本" to file("notebook_path")
        "Glob", "glob", "find", "ls" -> "查找文件" to (arg("pattern") ?: arg("path"))
        "Grep", "grep" -> "搜索内容" to arg("pattern")

        // Web & subagents
        "WebSearch", "web_search" -> "搜索网页" to arg("query")
        "WebFetch", "fetch_url" -> "浏览网页" to arg("url")?.substringAfter("://")?.substringBefore('/')
        "Task", "Agent" -> "交给子代理" to arg("description")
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
