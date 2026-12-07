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

// ---- Devices & Capabilities ----

@Serializable
data class ModelInfo(
    val id: String,
    val label: String = "",
    val description: String = "",
) {
    val displayLabel: String get() = label.ifBlank { id }
}

@Serializable
data class ProviderCapability(
    val id: String,
    val name: String = "",
    val installed: Boolean = false,
    val version: String = "",
    @SerialName("default_model") val defaultModel: String = "",
    val models: List<ModelInfo> = emptyList(),
) {
    val displayName: String
        get() = name.ifBlank { providerDisplayName(id) }
}

@Serializable
data class DeviceCapabilities(
    val version: String = "",
    val platform: String = "",
    val hostname: String = "",
    @SerialName("home_dir") val homeDir: String = "",
    val providers: List<ProviderCapability> = emptyList(),
)

@Serializable
data class Device(
    val id: String,
    val name: String,
    val platform: String = "",
    val hostname: String = "",
    @SerialName("home_dir") val homeDir: String = "",
    val capabilities: DeviceCapabilities = DeviceCapabilities(),
    @SerialName("cli_enabled") val cliEnabled: Boolean = true,
    val online: Boolean = false,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("last_seen_at") val lastSeenAt: String? = null,
) {
    val installedProviders: List<ProviderCapability>
        get() = capabilities.providers.filter { it.installed }

    fun provider(id: String): ProviderCapability? =
        capabilities.providers.firstOrNull { it.id == id }
}

@Serializable
data class DevicesSnapshot(
    val devices: List<Device> = emptyList(),
    @SerialName("latest_cli_version") val latestCliVersion: String = "",
)

@Serializable
data class PairingSession(
    val id: String,
    val token: String,
    @SerialName("install_cmd") val installCmd: String,
    @SerialName("install_cmd_win") val installCmdWin: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
)

@Serializable
data class DeviceLogsResponse(
    val path: String = "",
    val lines: List<String> = emptyList(),
    val error: String = "",
)

@Serializable
data class GitStatusResponse(
    val dir: String = "",
    @SerialName("is_git") val isGit: Boolean = false,
    val branch: String = "",
    val ahead: Int = 0,
    val behind: Int = 0,
    val staged: Int = 0,
    val modified: Int = 0,
    val untracked: Int = 0,
    @SerialName("short_status") val shortStatus: String = "",
    val error: String = "",
) {
    val dirtyCount: Int get() = staged + modified + untracked
}

@Serializable
data class PairingStatus(
    val id: String,
    val status: String = "pending",
    @SerialName("device_id") val deviceId: String = "",
    val device: Device? = null,
    @SerialName("expires_at") val expiresAt: String = "",
)

@Serializable
data class DirEntry(
    val name: String,
    val path: String,
    @SerialName("is_git") val isGit: Boolean = false,
)

@Serializable
data class ListDirsResponse(
    val path: String = "",
    val parent: String = "",
    val dirs: List<DirEntry> = emptyList(),
    val error: String = "",
)

// ---- GitHub ----

@Serializable
data class GitHubStatus(
    val connected: Boolean = false,
    val username: String = "",
    @SerialName("oauth_available") val oauthAvailable: Boolean = false,
    @SerialName("install_url") val installUrl: String = "",
)

@Serializable
data class GitHubRepo(
    @SerialName("full_name") val fullName: String,
    val private: Boolean = false,
    @SerialName("default_branch") val defaultBranch: String = "main",
    val description: String = "",
    @SerialName("clone_url") val cloneUrl: String = "",
)

@Serializable
internal data class GitHubReposResponse(val repos: List<GitHubRepo> = emptyList())

// ---- Connectors ----

@Serializable
data class Connector(
    val id: String,
    val slug: String,
    val name: String,
    val kind: String = "mcp_http",
    val url: String = "",
    @SerialName("has_secret") val hasSecret: Boolean = false,
    @SerialName("header_keys") val headerKeys: List<String> = emptyList(),
    val tools: List<String> = emptyList(),
    @SerialName("last_error") val lastError: String = "",
    @SerialName("last_tested_at") val lastTestedAt: String? = null,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
)

@Serializable
data class ConnectorPreset(
    val slug: String,
    val name: String,
    val description: String = "",
    val kind: String = "mcp_http",
    @SerialName("default_url") val defaultUrl: String = "",
    @SerialName("auth_hint") val authHint: String = "",
    @SerialName("needs_auth") val needsAuth: Boolean = false,
    @SerialName("supports_oauth") val supportsOAuth: Boolean = false,
    @SerialName("docs_url") val docsUrl: String = "",
)

@Serializable
data class ConnectorsResponse(
    val connectors: List<Connector> = emptyList(),
    val presets: List<ConnectorPreset> = emptyList(),
)

@Serializable
data class ConnectorDraft(
    val slug: String = "",
    val name: String,
    val url: String,
    val token: String = "",
    val headers: Map<String, String> = emptyMap(),
    @SerialName("clear_secret") val clearSecret: Boolean = false,
    val test: Boolean = true,
)

@Serializable
data class ConnectorTestResponse(
    val ok: Boolean = false,
    val tools: List<String> = emptyList(),
    val error: String = "",
    val connector: Connector? = null,
)

@Serializable
data class ConnectorOAuthStartRequest(
    @SerialName("connector_id") val connectorId: String = "",
    val slug: String = "",
    val name: String = "",
    val url: String = "",
)

@Serializable
internal data class ConnectorOAuthStartResponse(val url: String = "")

// ---- Agents (Bots) ----

object ProviderId {
    const val CLAUDE = "claude"
    const val CODEX = "codex"
    const val PI = "pi"
    const val AGY = "agy"
    val all = listOf(CLAUDE, CODEX, PI, AGY)
}

fun providerDisplayName(id: String): String = when (id.lowercase()) {
    ProviderId.CLAUDE -> "Claude Code"
    ProviderId.CODEX -> "Codex"
    ProviderId.PI -> "Pi"
    ProviderId.AGY -> "Antigravity"
    else -> id.ifBlank { "Claude Code" }
}

object SetupStatus {
    const val READY = "ready"
    const val PENDING = "pending"
    const val RUNNING = "running"
    const val FAILED = "failed"
}

@Serializable
data class Bot(
    val id: String,
    val name: String,
    val shape: String = "round",
    val color: String = "#3B6FE0",
    val instructions: String = "",
    @SerialName("is_default") val isDefault: Boolean = false,
    val unread: Boolean = false,
    val busy: Boolean = false,
    @SerialName("device_id") val deviceId: String = "",
    @SerialName("device_name") val deviceName: String = "",
    @SerialName("device_dir") val deviceDir: String = "",
    @SerialName("device_online") val deviceOnline: Boolean? = null,
    val provider: String = ProviderId.CLAUDE,
    val model: String = "",
    @SerialName("permission_mode") val permissionMode: String = "",
    @SerialName("github_repo") val githubRepo: String = "",
    @SerialName("github_branch") val githubBranch: String = "",
    @SerialName("init_script") val initScript: String = "",
    @SerialName("env_keys") val envKeys: List<String> = emptyList(),
    val connectors: List<String> = emptyList(),
    @SerialName("setup_status") val setupStatus: String = SetupStatus.READY,
    @SerialName("setup_log") val setupLog: String = "",
    @SerialName("setup_error") val setupError: String = "",
    @SerialName("active_session_id") val activeSessionId: String = "",
    @SerialName("last_message_preview") val lastMessagePreview: String? = null,
    @SerialName("last_message_at") val lastMessageAt: String? = null,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
) {
    val providerName: String get() = providerDisplayName(provider)
    val isOnline: Boolean get() = deviceOnline == true
    val needsSetupAttention: Boolean get() = setupStatus == SetupStatus.PENDING || setupStatus == SetupStatus.RUNNING || setupStatus == SetupStatus.FAILED
}

data class BotDraft(
    val name: String,
    val shape: String,
    val color: String,
    val instructions: String = "",
    val deviceId: String = "",
    val deviceDir: String = "",
    val provider: String = ProviderId.CLAUDE,
    val model: String = "",
    val permissionMode: String = "",
    val githubRepo: String = "",
    val githubBranch: String = "",
    val initScript: String = "",
    /** null = keep existing env on PATCH; non-null = replace env map. */
    val env: Map<String, String>? = null,
    val clearEnv: Boolean = false,
    val connectors: List<String>? = null,
    val runSetup: Boolean? = null,
)

@Serializable
data class BotSession(
    val id: String,
    @SerialName("bot_id") val botId: String = "",
    val title: String = "",
    @SerialName("message_count") val messageCount: Int = 0,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("updated_at") val updatedAt: String = "",
)

@Serializable
data class BotSessionsResponse(
    val sessions: List<BotSession> = emptyList(),
    @SerialName("active_session_id") val activeSessionId: String = "",
)

@Serializable
internal data class DeleteSessionResponse(
    @SerialName("active_session_id") val activeSessionId: String = "",
)

@Serializable
internal data class BotEnvResponse(val env: Map<String, String> = emptyMap())

@Serializable
data class BotMemory(
    val id: String,
    @SerialName("bot_id") val botId: String = "",
    val content: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
internal data class BotMemoriesResponse(val memories: List<BotMemory> = emptyList())

@Serializable
internal data class AddMemoryRequest(val content: String)

// ---- Messages & Attachments ----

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
    @SerialName("session_id") val sessionId: String = "",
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
    val approval: Approval? = null,
)

@Serializable
data class Approval(
    val id: String,
    val kind: String = "",
    val status: String = "pending",
    val error: String? = null,
) {
    val pending: Boolean get() = status == "pending"
}

@Serializable
data class MessagesPage(
    val messages: List<Message> = emptyList(),
    @SerialName("has_more") val hasMore: Boolean = false,
    @SerialName("session_id") val sessionId: String = "",
)

@Serializable
data class SearchResponse(
    val bots: List<Bot> = emptyList(),
    val messages: List<Message> = emptyList(),
)

@Serializable
data class AuthResponse(
    val token: String,
    val user: User,
)

@Serializable
internal data class BotsResponse(val bots: List<Bot> = emptyList())

@Serializable
internal data class MessagesResponse(val messages: List<Message> = emptyList())

@Serializable
internal data class RegisterRequest(
    val username: String,
    val password: String,
    @SerialName("display_name") val displayName: String? = null,
    @SerialName("invite_code") val inviteCode: String? = null,
)

/** How new accounts sign up on this server: "open", "invite" or "closed". */
@Serializable
data class AuthOptions(val registration: String = "invite")

@Serializable
internal data class LoginRequest(val username: String, val password: String)

@Serializable
internal data class UrlEnvelope(val url: String)

@Serializable
internal data class SendMessageRequest(
    val text: String,
    @SerialName("attachment_ids") val attachmentIds: List<String> = emptyList(),
    /** Bot busy: add the message to the running turn instead of failing. */
    val queue: Boolean = false,
    @SerialName("session_id") val sessionId: String = "",
)

/** 与服务端约定的固定形状与调色板（13 种形状 × 12 种颜色）。 */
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

// ---- Schedules ----

@Serializable
data class ScheduledTask(
    val id: String,
    @SerialName("bot_id") val botId: String = "",
    @SerialName("bot_name") val botName: String = "",
    val prompt: String = "",
    @SerialName("cron_expr") val cronExpr: String = "",
    @SerialName("every_minutes") val everyMinutes: Int = 0,
    @SerialName("next_text") val nextText: String = "",
    @SerialName("repeat_text") val repeatText: String = "",
    val runs: Int = 0,
)

@Serializable
data class ScheduleDraft(
    val prompt: String,
    val at: String = "",
    @SerialName("in_minutes") val inMinutes: Int = 0,
    @SerialName("every_minutes") val everyMinutes: Int = 0,
    @SerialName("cron_expr") val cronExpr: String = "",
    val timezone: String = "",
    @SerialName("max_runs") val maxRuns: Int = 0,
)

@Serializable
data class TasksResponse(
    val schedules: List<ScheduledTask> = emptyList(),
)

/** Something to tell the user while the app is in the background (GET /api/notifications). */
@Serializable
data class NotificationItem(
    val key: String,
    @SerialName("bot_id") val botId: String,
    @SerialName("bot_name") val botName: String = "",
    val title: String = "",
    val text: String = "",
)

@Serializable
data class NotificationsResponse(val items: List<NotificationItem> = emptyList())

// ---- Quick Prompts & Approvals ----

@Serializable
data class QuickPrompt(
    val id: String,
    @SerialName("bot_id") val botId: String = "",
    val label: String,
    val prompt: String,
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class QuickPromptsResponse(val prompts: List<QuickPrompt> = emptyList())

@Serializable
data class AddQuickPromptRequest(val label: String, val prompt: String)

@Serializable
data class ApprovalDecisionRequest(val approve: Boolean)

@Serializable
data class ApprovalDecisionResponse(
    val id: String,
    @SerialName("message_id") val messageId: String = "",
    val status: String,
)
