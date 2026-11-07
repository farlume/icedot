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
import io.ktor.client.request.put
import io.ktor.client.request.preparePost
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsChannel
import io.ktor.client.statement.bodyAsText
import io.ktor.client.statement.HttpStatement
import io.ktor.client.request.prepareGet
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
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/**
 * icedot 服务端 API（docs/api.md）。[baseUrl] 形如 `http://localhost:8080`，不带结尾斜杠。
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

    // ---- Bot ----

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

    suspend fun skills(): List<Skill> = call(SkillsResponse.serializer()) { http.get(url("/api/skills")) { auth() } }.skills

    /** Answers a bot's request that needs the user's OK; returns the updated message. */
    suspend fun resolveApproval(id: String, approve: Boolean): Message =
        call(MessageEnvelope.serializer()) {
            http.post(url("/api/approvals/$id")) {
                auth()
                setBody(TextContent(buildJsonObject { put("approve", approve) }.toString(), ContentType.Application.Json))
            }
        }.message

    suspend fun deleteSkill(name: String) = callUnit { http.delete(url("/api/skills/$name")) { auth() } }

    /** Saves the values a skill's connections need; the server checks them first (error code connect_failed). */
    suspend fun connectSkill(name: String, values: Map<String, String>): Skill =
        call(SkillEnvelope.serializer()) {
            http.put(url("/api/skills/$name/connection")) {
                auth()
                val body = buildJsonObject { put("values", buildJsonObject { values.forEach { (k, v) -> put(k, v) } }) }
                setBody(TextContent(body.toString(), ContentType.Application.Json))
            }
        }.skill

    /** Starts browser authorization for a skill; returns the URL to open. The server finishes it on its callback. */
    suspend fun startOAuth(name: String): String =
        call(UrlEnvelope.serializer()) { http.post(url("/api/skills/$name/oauth")) { auth() } }.url

    suspend fun disconnectSkill(name: String) = callUnit { http.delete(url("/api/skills/$name/connection")) { auth() } }

    suspend fun deleteBot(id: String) = callUnit { http.delete(url("/api/bots/$id")) { auth() } }

    // ---- 会话 ----

    suspend fun messages(botId: String, before: String? = null, limit: Int = 50): MessagesPage =
        call(MessagesPage.serializer()) {
            http.get(url("/api/bots/$botId/messages")) {
                auth()
                before?.let { parameter("before", it) }
                parameter("limit", limit)
            }
        }

    suspend fun stop(botId: String) = callUnit { http.post(url("/api/bots/$botId/stop")) { auth() } }

    suspend fun tasks(botId: String): TasksResponse =
        call(TasksResponse.serializer()) { http.get(url("/api/bots/$botId/tasks")) { auth() } }

    suspend fun cancelTask(botId: String, taskId: String) =
        callUnit { http.delete(url("/api/bots/$botId/tasks/$taskId")) { auth() } }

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
    fun send(botId: String, text: String, attachmentIds: List<String> = emptyList()): Flow<StreamEvent> = sse {
        http.preparePost(url("/api/bots/$botId/messages")) {
            auth()
            header(HttpHeaders.Accept, "text/event-stream")
            jsonBody(SendMessageRequest.serializer(), SendMessageRequest(text, attachmentIds))
            timeout {
                requestTimeoutMillis = Long.MAX_VALUE
                socketTimeoutMillis = 120_000
            }
        }
    }

    /**
     * 重新接上 bot 正在进行的这一轮：先重放这一轮至今的事件（以 UserMessage 开头），
     * 然后实时继续，直到 Done。没有进行中的回复时立即结束、不产出事件。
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

    private fun sse(prepare: suspend () -> HttpStatement): Flow<StreamEvent> = flow {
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
                    decodeStreamEvent(event)?.let { emit(it) }
                }
                parser.flush()?.let { ev -> decodeStreamEvent(ev)?.let { emit(it) } }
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

/** Bot drafts always carry "skills" — an explicit null means "every skill" — which the shared Json (explicitNulls = false) would drop. */
internal fun draftJson(draft: BotDraft): String = buildJsonObject {
    put("name", draft.name)
    put("shape", draft.shape)
    put("color", draft.color)
    put("instructions", draft.instructions)
    put("skills", draft.skills?.let { list -> JsonArray(list.map(::JsonPrimitive)) } ?: JsonNull)
}.toString()
