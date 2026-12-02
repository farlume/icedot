package dev.icedot.shared

import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.timeout
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.delete
import io.ktor.client.request.forms.formData
import io.ktor.client.request.forms.submitFormWithBinaryData
import io.ktor.client.request.get
import io.ktor.client.request.header
import io.ktor.client.request.parameter
import io.ktor.client.request.patch
import io.ktor.client.request.post
import io.ktor.client.request.prepareGet
import io.ktor.client.request.preparePost
import io.ktor.client.request.put
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.HttpStatement
import io.ktor.client.statement.bodyAsChannel
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.Headers
import io.ktor.http.HttpHeaders
import io.ktor.http.content.TextContent
import io.ktor.http.encodeURLParameter
import io.ktor.http.isSuccess
import io.ktor.utils.io.readUTF8Line
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * Ice 服务端 API。[baseUrl] 形如 `http://localhost:8081`，不带结尾斜杠。
 * [token] 为空时只能调用注册/登录。
 */
class IcedotApi(
    baseUrl: String,
    var token: String? = null,
    client: HttpClient? = null,
) {
    val baseUrl: String = baseUrl.trim().trimEnd('/')

    private val http: HttpClient = client ?: HttpClient {
        expectSuccess = false
        install(HttpTimeout) {
            connectTimeoutMillis = 10_000
            requestTimeoutMillis = 60_000
            socketTimeoutMillis = 60_000
        }
    }

    private fun url(path: String) = baseUrl + path

    private fun <T> HttpRequestBuilder.jsonBody(serializer: KSerializer<T>, value: T) {
        setBody(TextContent(IcedotJson.encodeToString(serializer, value), ContentType.Application.Json))
    }

    private fun HttpRequestBuilder.auth() {
        token?.let { header(HttpHeaders.Authorization, "Bearer $it") }
    }

    private suspend fun <T> call(serializer: KSerializer<T>, block: suspend () -> HttpResponse): T {
        val response = send(block)
        val body = response.bodyAsText()
        if (!response.status.isSuccess()) throw parseApiError(response.status.value, body)
        return IcedotJson.decodeFromString(serializer, body)
    }

    private suspend fun callUnit(block: suspend () -> HttpResponse) {
        val response = send(block)
        if (!response.status.isSuccess()) throw parseApiError(response.status.value, response.bodyAsText())
    }

    private suspend fun send(block: suspend () -> HttpResponse): HttpResponse = try {
        block()
    } catch (e: CancellationException) {
        throw e
    } catch (e: ApiException) {
        throw e
    } catch (e: Exception) {
        throw ApiException(ErrorCode.NETWORK, e.message ?: "network error")
    }

    // ---- 认证 ----

    suspend fun authOptions(): AuthOptions =
        call(AuthOptions.serializer()) { http.get(url("/api/auth/options")) }

    suspend fun register(username: String, password: String, displayName: String?, inviteCode: String? = null): AuthResponse =
        call(AuthResponse.serializer()) {
            http.post(url("/api/auth/register")) {
                jsonBody(
                    RegisterRequest.serializer(),
                    RegisterRequest(username, password, displayName?.takeIf { it.isNotBlank() }, inviteCode?.takeIf { it.isNotBlank() }),
                )
            }
        }

    suspend fun login(username: String, password: String): AuthResponse =
        call(AuthResponse.serializer()) {
            http.post(url("/api/auth/login")) {
                jsonBody(LoginRequest.serializer(), LoginRequest(username, password))
            }
        }

    suspend fun logout() = callUnit { http.post(url("/api/auth/logout")) { auth() } }

    suspend fun me(): User = call(User.serializer()) { http.get(url("/api/me")) { auth() } }

    suspend fun notifications(): List<NotificationItem> =
        call(NotificationsResponse.serializer()) { http.get(url("/api/notifications")) { auth() } }.items

    // ---- 实时事件流 ----

    /** 订阅当前用户的实时状态变更（设备上下线、能力刷新、智能体更新）。 */
    fun userEvents(): Flow<UserEvent> = sseRaw({
        http.prepareGet(url("/api/events")) {
            auth()
            header(HttpHeaders.Accept, "text/event-stream")
            timeout {
                requestTimeoutMillis = Long.MAX_VALUE
                socketTimeoutMillis = 90_000
            }
        }
    }, ::decodeUserEvent)

    // ---- 设备 ----

    suspend fun devicesSnapshot(): DevicesSnapshot =
        call(DevicesSnapshot.serializer()) { http.get(url("/api/devices")) { auth() } }

    suspend fun devices(): List<Device> = devicesSnapshot().devices

    suspend fun createPairing(): PairingSession =
        call(PairingSession.serializer()) { http.post(url("/api/pairings")) { auth() } }

    suspend fun pairing(id: String): PairingStatus =
        call(PairingStatus.serializer()) { http.get(url("/api/pairings/$id")) { auth() } }

    suspend fun updateDevice(id: String, name: String? = null, cliEnabled: Boolean? = null): Device =
        call(Device.serializer()) {
            http.patch(url("/api/devices/$id")) {
                auth()
                val body = buildJsonObject {
                    name?.let { put("name", it) }
                    cliEnabled?.let { put("cli_enabled", it) }
                }.toString()
                setBody(TextContent(body, ContentType.Application.Json))
            }
        }

    suspend fun deleteDevice(id: String) = callUnit { http.delete(url("/api/devices/$id")) { auth() } }

    suspend fun probeDevice(id: String) = callUnit { http.post(url("/api/devices/$id/probe")) { auth() } }

    suspend fun listDeviceDirs(id: String, path: String = ""): ListDirsResponse =
        call(ListDirsResponse.serializer()) {
            http.get(url("/api/devices/$id/dirs")) {
                auth()
                if (path.isNotBlank()) parameter("path", path)
            }
        }

    suspend fun deviceLogs(id: String, lines: Int = 200): DeviceLogsResponse =
        call(DeviceLogsResponse.serializer()) {
            http.get(url("/api/devices/$id/logs")) {
                auth()
                parameter("lines", lines)
            }
        }

    // ---- GitHub ----

    suspend fun githubStatus(): GitHubStatus =
        call(GitHubStatus.serializer()) { http.get(url("/api/github/status")) { auth() } }

    suspend fun startGitHubOAuth(): String =
        call(UrlEnvelope.serializer()) { http.post(url("/api/github/oauth")) { auth() } }.url

    suspend fun saveGitHubToken(token: String): GitHubStatus =
        call(GitHubStatus.serializer()) {
            http.put(url("/api/github/token")) {
                auth()
                val body = buildJsonObject { put("token", token) }.toString()
                setBody(TextContent(body, ContentType.Application.Json))
            }
        }

    suspend fun disconnectGitHub() = callUnit { http.delete(url("/api/github")) { auth() } }

    suspend fun githubRepos(q: String = ""): List<GitHubRepo> =
        call(GitHubReposResponse.serializer()) {
            http.get(url("/api/github/repos")) {
                auth()
                if (q.isNotBlank()) parameter("q", q)
            }
        }.repos

    // ---- 智能体 (Bots) ----

    suspend fun bots(): List<Bot> = call(BotsResponse.serializer()) { http.get(url("/api/bots")) { auth() } }.bots

    suspend fun bot(id: String): Bot = call(Bot.serializer()) { http.get(url("/api/bots/$id")) { auth() } }

    suspend fun createBot(draft: BotDraft): Bot = call(Bot.serializer()) {
        http.post(url("/api/bots")) {
            auth()
            setBody(TextContent(draftJson(draft), ContentType.Application.Json))
        }
    }

    suspend fun updateBot(id: String, draft: BotDraft): Bot = call(Bot.serializer()) {
        http.patch(url("/api/bots/$id")) {
            auth()
            setBody(TextContent(draftJson(draft), ContentType.Application.Json))
        }
    }

    /** 快捷更新智能体的部分运行字段（例如聊天内切换模型或权限模式）。 */
    suspend fun quickUpdateBot(id: String, model: String? = null, permissionMode: String? = null): Bot =
        call(Bot.serializer()) {
            http.patch(url("/api/bots/$id")) {
                auth()
                val body = buildJsonObject {
                    model?.let { put("model", it) }
                    permissionMode?.let { put("permission_mode", it) }
                }.toString()
                setBody(TextContent(body, ContentType.Application.Json))
            }
        }

    suspend fun botGitStatus(botId: String): GitStatusResponse =
        call(GitStatusResponse.serializer()) { http.get(url("/api/bots/$botId/git-status")) { auth() } }

    // ---- 多会话（Threads） ----

    suspend fun sessions(botId: String): BotSessionsResponse =
        call(BotSessionsResponse.serializer()) { http.get(url("/api/bots/$botId/sessions")) { auth() } }

    suspend fun createSession(botId: String, title: String = "", activate: Boolean = true): BotSession =
        call(BotSession.serializer()) {
            http.post(url("/api/bots/$botId/sessions")) {
                auth()
                val body = buildJsonObject {
                    if (title.isNotBlank()) put("title", title)
                    put("activate", activate)
                }.toString()
                setBody(TextContent(body, ContentType.Application.Json))
            }
        }

    suspend fun updateSession(botId: String, sessionId: String, title: String? = null, activate: Boolean = false): BotSession =
        call(BotSession.serializer()) {
            http.patch(url("/api/bots/$botId/sessions/$sessionId")) {
                auth()
                val body = buildJsonObject {
                    title?.let { put("title", it) }
                    if (activate) put("activate", true)
                }.toString()
                setBody(TextContent(body, ContentType.Application.Json))
            }
        }

    suspend fun deleteSession(botId: String, sessionId: String): String =
        call(DeleteSessionResponse.serializer()) {
            http.delete(url("/api/bots/$botId/sessions/$sessionId")) { auth() }
        }.activeSessionId

    suspend fun deleteBot(id: String) = callUnit { http.delete(url("/api/bots/$id")) { auth() } }

    suspend fun botEnv(id: String): Map<String, String> =
        call(BotEnvResponse.serializer()) { http.get(url("/api/bots/$id/env")) { auth() } }.env

    suspend fun runBotSetup(id: String): Bot =
        call(Bot.serializer()) { http.post(url("/api/bots/$id/setup")) { auth() } }

    fun attachSetup(id: String): Flow<SetupEvent> = sseRaw({
        http.prepareGet(url("/api/bots/$id/setup/stream")) {
            auth()
            header(HttpHeaders.Accept, "text/event-stream")
            timeout {
                requestTimeoutMillis = Long.MAX_VALUE
                socketTimeoutMillis = 120_000
            }
        }
    }, ::decodeSetupEvent)

    suspend fun newSession(botId: String) = callUnit { http.post(url("/api/bots/$botId/new_session")) { auth() } }

    // ---- 会话 ----

    suspend fun messages(botId: String, before: String? = null, limit: Int = 50, sessionId: String? = null): MessagesPage =
        call(MessagesPage.serializer()) {
            http.get(url("/api/bots/$botId/messages")) {
                auth()
                before?.let { parameter("before", it) }
                sessionId?.takeIf { it.isNotBlank() }?.let { parameter("session_id", it) }
                parameter("limit", limit)
            }
        }

    suspend fun stop(botId: String) = callUnit { http.post(url("/api/bots/$botId/stop")) { auth() } }

    suspend fun tasks(botId: String): TasksResponse =
        call(TasksResponse.serializer()) { http.get(url("/api/bots/$botId/tasks")) { auth() } }

    suspend fun createTask(botId: String, draft: ScheduleDraft): ScheduledTask =
        call(ScheduledTask.serializer()) {
            http.post(url("/api/bots/$botId/tasks")) {
                auth()
                jsonBody(ScheduleDraft.serializer(), draft)
            }
        }

    suspend fun cancelTask(botId: String, taskId: String) =
        callUnit { http.delete(url("/api/bots/$botId/tasks/$taskId")) { auth() } }

    suspend fun allSchedules(): List<ScheduledTask> =
        call(TasksResponse.serializer()) { http.get(url("/api/schedules")) { auth() } }.schedules

    suspend fun cancelSchedule(id: String) =
        callUnit { http.delete(url("/api/schedules/$id")) { auth() } }

    // ---- Connectors ----

    suspend fun connectors(): ConnectorsResponse =
        call(ConnectorsResponse.serializer()) { http.get(url("/api/connectors")) { auth() } }

    suspend fun createConnector(draft: ConnectorDraft): Connector =
        call(Connector.serializer()) {
            http.post(url("/api/connectors")) {
                auth()
                jsonBody(ConnectorDraft.serializer(), draft)
            }
        }

    suspend fun updateConnector(id: String, draft: ConnectorDraft): Connector =
        call(Connector.serializer()) {
            http.put(url("/api/connectors/$id")) {
                auth()
                jsonBody(ConnectorDraft.serializer(), draft)
            }
        }

    suspend fun testConnector(id: String): ConnectorTestResponse =
        call(ConnectorTestResponse.serializer()) {
            http.post(url("/api/connectors/$id/test")) { auth() }
        }

    suspend fun deleteConnector(id: String) =
        callUnit { http.delete(url("/api/connectors/$id")) { auth() } }

    suspend fun startConnectorOAuth(req: ConnectorOAuthStartRequest): String =
        call(ConnectorOAuthStartResponse.serializer()) {
            http.post(url("/api/connectors/oauth/start")) {
                auth()
                jsonBody(ConnectorOAuthStartRequest.serializer(), req)
            }
        }.url

    // ---- Long-Term Memories ----

    suspend fun memories(botId: String): List<BotMemory> =
        call(BotMemoriesResponse.serializer()) { http.get(url("/api/bots/$botId/memories")) { auth() } }.memories

    suspend fun addMemory(botId: String, content: String): BotMemory =
        call(BotMemory.serializer()) {
            http.post(url("/api/bots/$botId/memories")) {
                auth()
                jsonBody(AddMemoryRequest.serializer(), AddMemoryRequest(content))
            }
        }

    suspend fun deleteMemory(botId: String, memoryId: String) =
        callUnit { http.delete(url("/api/bots/$botId/memories/$memoryId")) { auth() } }

    // ---- Quick Prompts ----

    suspend fun prompts(botId: String): List<QuickPrompt> =
        call(QuickPromptsResponse.serializer()) { http.get(url("/api/bots/$botId/prompts")) { auth() } }.prompts

    suspend fun addPrompt(botId: String, label: String, prompt: String): QuickPrompt =
        call(QuickPrompt.serializer()) {
            http.post(url("/api/bots/$botId/prompts")) {
                auth()
                jsonBody(AddQuickPromptRequest.serializer(), AddQuickPromptRequest(label, prompt))
            }
        }

    suspend fun deletePrompt(botId: String, promptId: String) =
        callUnit { http.delete(url("/api/bots/$botId/prompts/$promptId")) { auth() } }

    // ---- Interactive Approvals ----

    suspend fun decideApproval(approvalId: String, approve: Boolean): ApprovalDecisionResponse =
        call(ApprovalDecisionResponse.serializer()) {
            http.post(url("/api/approvals/$approvalId/decision")) {
                auth()
                jsonBody(ApprovalDecisionRequest.serializer(), ApprovalDecisionRequest(approve))
            }
        }

    suspend fun markRead(botId: String) = callUnit { http.post(url("/api/bots/$botId/read")) { auth() } }

    suspend fun searchInBot(botId: String, q: String): List<Message> = call(MessagesResponse.serializer()) {
        http.get(url("/api/bots/$botId/search")) { auth(); parameter("q", q) }
    }.messages

    suspend fun search(q: String): SearchResponse = call(SearchResponse.serializer()) {
        http.get(url("/api/search")) { auth(); parameter("q", q) }
    }

    /**
     * 发送消息并以 Flow 返回 SSE 事件。HTTP 错误（如 409 bot_busy）以 [ApiException] 抛出。
     * 收集方取消只断开连接，服务端的回复会继续。
     */
    fun send(
        botId: String,
        text: String,
        attachmentIds: List<String> = emptyList(),
        queue: Boolean = false,
        sessionId: String = "",
    ): Flow<StreamEvent> = sse {
        http.preparePost(url("/api/bots/$botId/messages")) {
            auth()
            header(HttpHeaders.Accept, "text/event-stream")
            jsonBody(SendMessageRequest.serializer(), SendMessageRequest(text, attachmentIds, queue, sessionId))
            timeout {
                requestTimeoutMillis = Long.MAX_VALUE
                socketTimeoutMillis = 120_000
            }
        }
    }

    /**
     * 重新接上智能体正在进行的这一轮：先重放这一轮至今的事件，然后实时继续，直到 Done。
     * 没有进行中的回复时立即结束、不产出事件。
     */
    fun attach(botId: String): Flow<StreamEvent> = sse {
        http.prepareGet(url("/api/bots/$botId/stream")) {
            auth()
            header(HttpHeaders.Accept, "text/event-stream")
            timeout {
                requestTimeoutMillis = Long.MAX_VALUE
                socketTimeoutMillis = 120_000
            }
        }
    }

    private fun sse(prepare: suspend () -> HttpStatement): Flow<StreamEvent> =
        sseRaw(prepare, ::decodeStreamEvent)

    private fun <T> sseRaw(prepare: suspend () -> HttpStatement, decode: (SseEvent) -> T?): Flow<T> = flow {
        val statement = try {
            prepare()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            throw ApiException(ErrorCode.NETWORK, e.message ?: "network error")
        }
        try {
            statement.execute { response ->
                if (!response.status.isSuccess()) throw parseApiError(response.status.value, response.bodyAsText())
                if (response.status.value == 204) return@execute
                val channel = response.bodyAsChannel()
                val parser = SseParser()
                while (true) {
                    val line = channel.readUTF8Line() ?: break
                    val event = parser.feed(line) ?: continue
                    decode(event)?.let { emit(it) }
                }
                parser.flush()?.let { ev -> decode(ev)?.let { emit(it) } }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: ApiException) {
            throw e
        } catch (e: Exception) {
            throw ApiException(ErrorCode.NETWORK, e.message ?: "network error")
        }
    }

    // ---- 文件 ----

    suspend fun upload(bytes: ByteArray, fileName: String, mime: String): Attachment = call(Attachment.serializer()) {
        http.submitFormWithBinaryData(
            url = url("/api/uploads"),
            formData = formData {
                append("file", bytes, Headers.build {
                    append(HttpHeaders.ContentType, mime)
                    append(HttpHeaders.ContentDisposition, "filename=\"${fileName.replace("\"", "")}\"")
                })
            },
        ) {
            auth()
            timeout { requestTimeoutMillis = 120_000 }
        }
    }

    /** 下载附件内容。 */
    suspend fun download(attachment: Attachment): ByteArray {
        val response = send {
            http.get(fileUrl(attachment)) {
                auth()
                timeout { requestTimeoutMillis = 300_000 }
            }
        }
        if (!response.status.isSuccess()) throw parseApiError(response.status.value, response.bodyAsText())
        return try {
            response.body<ByteArray>()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            throw ApiException(ErrorCode.NETWORK, e.message ?: "network error")
        }
    }

    /** 图片加载器使用的完整 URL（带 access_token）。 */
    fun fileUrl(attachment: Attachment): String {
        val base = if (attachment.url.startsWith("http")) attachment.url else baseUrl + attachment.url
        val t = token ?: return base
        val sep = if ('?' in base) '&' else '?'
        return "$base${sep}access_token=${t.encodeURLParameter()}"
    }

    fun close() = http.close()
}

internal fun draftJson(draft: BotDraft): String = buildJsonObject {
    put("name", draft.name)
    put("shape", draft.shape)
    put("color", draft.color)
    put("instructions", draft.instructions)
    if (draft.deviceId.isNotBlank()) put("device_id", draft.deviceId)
    put("device_dir", draft.deviceDir)
    if (draft.provider.isNotBlank()) put("provider", draft.provider)
    put("model", draft.model)
    put("permission_mode", draft.permissionMode)
    put("github_repo", draft.githubRepo)
    put("github_branch", draft.githubBranch)
    put("init_script", draft.initScript)
    if (draft.clearEnv) {
        put("clear_env", true)
    } else if (draft.env != null) {
        put("env", buildJsonObject { draft.env.forEach { (k, v) -> put(k, v) } })
    }
    if (draft.connectors != null) {
        put("connectors", kotlinx.serialization.json.JsonArray(draft.connectors.map { kotlinx.serialization.json.JsonPrimitive(it) }))
    }
    draft.runSetup?.let { put("run_setup", it) }
}.toString()
