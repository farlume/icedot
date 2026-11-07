package dev.icedot.shared

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class User(
    val id: String,
    val username: String,
    @SerialName("display_name") val displayName: String = "",
    @SerialName("created_at") val createdAt: String = "",
) {
    val label: String get() = displayName.ifBlank { username }
}

@Serializable
data class Bot(
    val id: String,
    val name: String,
    val shape: String = "round",
    val color: String = "#111111",
    val instructions: String = "",
    /** Skills this bot may use (resolved by the server). */
    val skills: List<String> = emptyList(),
    @SerialName("is_default") val isDefault: Boolean = false,
    val unread: Boolean = false,
    val busy: Boolean = false,
    @SerialName("last_message_preview") val lastMessagePreview: String? = null,
    @SerialName("last_message_at") val lastMessageAt: String? = null,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
)

@Serializable
data class Attachment(
    val id: String,
    val mime: String = "",
    val url: String,
    val name: String = "",
    val size: Long = 0,
    val width: Int? = null,
    val height: Int? = null,
) {
    val isImage: Boolean get() = mime.startsWith("image/")

    /** 文件名，缺省时按 mime 推一个。 */
    val displayName: String get() = name.ifBlank { "file" + (extensionForMime(mime)?.let { ".$it" } ?: "") }

    val extension: String get() = displayName.substringAfterLast('.', "").lowercase()

    /** 适合应用内等宽预览的文本类文件。 */
    val isTextLike: Boolean
        get() = mime.startsWith("text/") ||
            mime in setOf("application/json", "application/xml", "application/x-yaml", "application/yaml", "application/javascript") ||
            extension in TextExtensions
}

private val TextExtensions = setOf(
    "md", "markdown", "txt", "json", "csv", "tsv", "yaml", "yml", "xml", "toml", "ini", "log", "html", "css",
    "js", "ts", "kt", "kts", "java", "go", "py", "rb", "rs", "swift", "c", "h", "cpp", "sh", "sql",
)

private fun extensionForMime(mime: String): String? = when (mime) {
    "text/markdown" -> "md"
    "text/plain" -> "txt"
    "text/csv" -> "csv"
    "text/html" -> "html"
    "application/json" -> "json"
    "application/pdf" -> "pdf"
    "application/zip" -> "zip"
    "image/png" -> "png"
    "image/jpeg" -> "jpg"
    "image/webp" -> "webp"
    "image/gif" -> "gif"
    else -> null
}

/** 可读文件大小，如 "12.3 KB"。 */
fun formatBytes(bytes: Long): String {
    if (bytes < 1024) return "$bytes B"
    val units = listOf("KB", "MB", "GB")
    var value = bytes / 1024.0
    var i = 0
    while (value >= 1024 && i < units.lastIndex) { value /= 1024; i++ }
    val rounded = (value * 10).toLong()
    return "${rounded / 10}.${rounded % 10} ${units[i]}"
}

@Serializable
data class ToolCall(
    val id: String,
    val name: String,
    val arguments: String = "",
)

object Role {
    const val USER = "user"
    const val ASSISTANT = "assistant"
    const val TOOL = "tool"
}

object MessageStatus {
    const val COMPLETE = "complete"
    const val STREAMING = "streaming"
    const val ERROR = "error"
    const val CANCELLED = "cancelled"
    const val TIMEOUT = "timeout"
}

@Serializable
data class Message(
    val id: String,
    @SerialName("bot_id") val botId: String = "",
    val role: String,
    val text: String = "",
    val attachments: List<Attachment> = emptyList(),
    @SerialName("tool_calls") val toolCalls: List<ToolCall> = emptyList(),
    @SerialName("tool_call_id") val toolCallId: String? = null,
    @SerialName("tool_name") val toolName: String? = null,
    val status: String = MessageStatus.COMPLETE,
    @SerialName("created_at") val createdAt: String = "",
    /** Model call (assistant) or tool run (tool) time, in milliseconds. */
    @SerialName("duration_ms") val durationMs: Long = 0,
    /** Something the bot asked to do that waits for the user's OK. */
    val approval: Approval? = null,
)

@Serializable
data class Approval(
    val id: String,
    val kind: String = "",
    /** pending · approved · rejected · failed */
    val status: String = "pending",
    val skill: SkillInfo? = null,
    /** kind "mcp_call": a connected app's action the bot wants to run. */
    val tool: ToolInfo? = null,
    /** kind "update_instructions": the bot proposes a new version of its own setting. */
    val instructions: InstructionsInfo? = null,
    val error: String? = null,
) {
    val pending: Boolean get() = status == "pending"
}

@Serializable
data class InstructionsInfo(
    val old: String = "",
    val new: String = "",
    val reason: String = "",
)

@Serializable
data class ToolInfo(
    val skill: String = "",
    @SerialName("skill_title") val skillTitle: String = "",
    val server: String = "",
    val host: String = "",
    val tool: String = "",
    val title: String = "",
    val description: String? = null,
    /** Pretty-printed JSON arguments. */
    val arguments: String = "",
)

@Serializable
data class SkillInfo(
    val name: String,
    val title: String = "",
    val description: String = "",
    val compatibility: String? = null,
    val license: String? = null,
    val from: String = "",
    val files: List<String> = emptyList(),
    /** Hosts of the MCP servers the skill connects to. */
    val connects: List<String> = emptyList(),
    val replaces: Boolean = false,
)

@Serializable
data class AuthResponse(val token: String, val user: User)

@Serializable
data class BotsResponse(val bots: List<Bot> = emptyList())

@Serializable
data class MessagesPage(
    val messages: List<Message> = emptyList(),
    @SerialName("has_more") val hasMore: Boolean = false,
)

@Serializable
data class MessagesResponse(val messages: List<Message> = emptyList())

@Serializable
data class SearchResponse(
    val bots: List<Bot> = emptyList(),
    val messages: List<Message> = emptyList(),
)

@Serializable
internal data class RegisterRequest(
    val username: String,
    val password: String,
    @SerialName("display_name") val displayName: String? = null,
    @SerialName("invite_code") val inviteCode: String? = null,
)

/** How sign-up works on a server: "invite" (needs a code), "open" or "closed". */
@Serializable
data class AuthOptions(val registration: String = "invite")

@Serializable
internal data class LoginRequest(val username: String, val password: String)

@Serializable
data class BotDraft(
    val name: String,
    val shape: String,
    val color: String,
    val instructions: String = "",
    /** Enabled skill names; null = every skill on the server, including ones added later. */
    val skills: List<String>? = null,
)

@Serializable
data class Skill(
    val name: String,
    val title: String = "",
    val description: String = "",
    /** "builtin" (comes with the server) or "user" (installed by one of the user's bots). */
    val source: String = "builtin",
    /** Remote MCP servers the skill brings (its .mcp.json); null for plain skills. */
    val connector: Connector? = null,
    /** For skills with a connector: whether this user has filled in what it needs. */
    val connected: Boolean? = null,
    /** Provider title ("GitHub") when the skill connects by authorizing in the browser instead of pasting a key. */
    val oauth: String? = null,
) {
    val isApp: Boolean get() = connector != null
    val displayTitle: String get() = title.ifBlank { name }
    val installed: Boolean get() = source == "user"

    /** First sentence of the description: what it does, without the "use when…" hints meant for the model. */
    val summary: String get() {
        val zh = description.indexOf('。').takeIf { it >= 0 }?.plus(1)
        val en = description.indexOf(". ").takeIf { it >= 0 }?.plus(1)
        val end = listOfNotNull(zh, en).minOrNull() ?: return description
        return if (end < description.length) description.substring(0, end) else description
    }
}

@Serializable
data class Connector(
    val servers: List<ConnectorServer> = emptyList(),
    val credentials: List<Credential> = emptyList(),
)

@Serializable
data class ConnectorServer(val name: String, val host: String = "")

@Serializable
data class Credential(
    val name: String,
    val title: String = "",
    val help: String? = null,
    /** Where to get the value. */
    val url: String? = null,
)

@Serializable
internal data class SkillEnvelope(val skill: Skill)

@Serializable
internal data class UrlEnvelope(val url: String)

@Serializable
internal data class SkillsResponse(val skills: List<Skill> = emptyList())

@Serializable
internal data class SendMessageRequest(
    val text: String,
    @SerialName("attachment_ids") val attachmentIds: List<String> = emptyList(),
)

/** 与服务端约定的固定形状与调色板（docs/api.md）。 */
object BotLook {
    val shapes = listOf(
        "round", "cloud", "square", "spark", "flower", "bean", "puff",
        "drop", "pill", "tri", "gem", "star", "hex",
    )
    val colors = listOf(
        "#111111", "#8B5E3C", "#F0384B", "#FF6A13", "#FF9F0A", "#16C784",
        "#13B8A6", "#1E88FF", "#8E5CF7", "#F03FA6", "#7A7A7A", "#5B6CFF",
    )
}

/** A wake-up the bot set for itself (schedule_task). Texts are formatted by the server. */
@Serializable
data class ScheduledTask(
    val id: String,
    val prompt: String = "",
    @SerialName("next_text") val nextText: String = "",
    @SerialName("repeat_text") val repeatText: String = "",
    val runs: Int = 0,
)

/** A long command the bot runs in the background (start_job). */
@Serializable
data class BackgroundJob(
    val id: String,
    val title: String = "",
    val command: String = "",
    /** running · done · failed · timeout · stopped · lost */
    val status: String = "",
    @SerialName("status_text") val statusText: String = "",
    val detail: String = "",
) {
    val running: Boolean get() = status == "running"
}

@Serializable
data class TasksResponse(
    val schedules: List<ScheduledTask> = emptyList(),
    val jobs: List<BackgroundJob> = emptyList(),
)

/** Something to tell the user while the app is in the background (GET /api/notifications). */
@Serializable
data class NotificationItem(
    /** Stable per event: show each key once. */
    val key: String,
    @SerialName("bot_id") val botId: String,
    @SerialName("bot_name") val botName: String = "",
    val title: String = "",
    val text: String = "",
)

@Serializable
data class NotificationsResponse(val items: List<NotificationItem> = emptyList())
