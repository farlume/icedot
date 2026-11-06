package dev.icedot.app

import dev.icedot.shared.IcedotJson
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive

/** A readable chip label for a tool call, e.g. "使用技能 · 旅行规划". */
fun toolLabel(app: AppController, name: String?, arguments: String?, running: Boolean): String {
    val args = arguments?.let { runCatching { IcedotJson.parseToJsonElement(it) as? JsonObject }.getOrNull() }
    fun arg(key: String) = args?.get(key)?.let { runCatching { it.jsonPrimitive.contentOrNull }.getOrNull() }?.takeIf { it.isNotBlank() }
    val (verb, detail) = when (name) {
        "load_skill" -> "使用技能" to arg("name")?.let(app::skillTitle)
        "read_skill_file" -> "读取技能资料" to arg("path")
        "install_skill" -> "提交安装技能" to (arg("skill") ?: arg("path")?.trimEnd('/')?.substringAfterLast('/'))
        "uninstall_skill" -> "删除技能" to arg("name")?.let(app::skillTitle)
        "get_current_time" -> "查看时间" to null
        "remember" -> "记住" to arg("content")
        "forget" -> "删除记忆" to null
        "web_search" -> "搜索网页" to arg("query")
        "fetch_url" -> "浏览网页" to arg("url")?.substringAfter("://")?.substringBefore('/')
        "generate_image" -> "生成图片" to null
        "generate_video" -> "生成视频" to (arg("duration")?.let { "$it 秒" } ?: "5 秒")
        "deliver_file" -> "交付文件" to (arg("filename") ?: arg("path")?.substringAfterLast('/'))
        "write_file" -> "写入文件" to arg("path")?.substringAfterLast('/')
        "read_file" -> "查看文件" to arg("path")?.substringAfterLast('/')
        "run_command" -> "运行代码" to arg("command")?.let(::commandSummary)
        null -> "工具" to null
        else -> if ("__" in name) {
            // A connected app's tool: "server__tool".
            val server = name.substringBefore("__")
            (app.skillForServer(server)?.displayTitle ?: server) to name.substringAfter("__")
        } else name to null
    }
    val label = if (detail != null) "$verb · ${detail.take(40)}" else verb
    return if (running) "$label…" else label
}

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
