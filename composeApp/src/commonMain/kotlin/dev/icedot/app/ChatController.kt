package dev.icedot.app

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.icedot.shared.ApiException
import dev.icedot.shared.Attachment
import dev.icedot.shared.ErrorCode
import dev.icedot.shared.Message
import dev.icedot.shared.MessageStatus
import dev.icedot.shared.Role
import dev.icedot.shared.StreamEvent
import dev.icedot.shared.userMessage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.time.TimeSource

/** A tool the server reported as started and not yet finished. */
data class RunningTool(val started: TimeSource.Monotonic.ValueTimeMark, val limitMs: Long?)

/** 单个 bot 的持续会话状态。生命周期跟随聊天页。 */
class ChatController(
    private val app: AppController,
    val botId: String,
    private val scope: CoroutineScope,
) {
    /** 按 id 升序（服务端保证 id 字典序 == 时间序；本地临时消息以 "~" 开头排在最后）。 */
    val messages = mutableStateListOf<Message>()
    var hasMore by mutableStateOf(false)
        private set
    var loading by mutableStateOf(true)
        private set
    var loadingOlder by mutableStateOf(false)
        private set
    var streaming by mutableStateOf(false)
        private set
    var input by mutableStateOf("")
    val pending = mutableStateListOf<Attachment>()
    var uploading by mutableStateOf(false)
        private set
    /** Re-attached to a turn whose stream we lost (network blip / reopened chat). */
    var following by mutableStateOf(false)
        private set
    /** Lost the connection to a running turn and trying to get it back. */
    var reconnecting by mutableStateOf(false)
        private set
    /** A turn is in progress and we are receiving its events. */
    val active: Boolean get() = streaming || following
    /** Tools currently running, by tool call id (only known while streaming). */
    val running = mutableStateMapOf<String, RunningTool>()

    private var sendJob: Job? = null
    private var followJob: Job? = null
    private var localSeq = 0
    private var resumedOnce = false

    private val api get() = app.api

    fun start() {
        scope.launch {
            reloadLatest()
            loading = false
            follow() // cheap when idle: the server answers 204 at once
        }
    }

    private suspend fun reloadLatest(): Boolean = try {
        val page = api.messages(botId)
        val locals = messages.filter { it.id.startsWith("~") }
        messages.clear()
        messages.addAll(page.messages.sortedBy { it.id })
        if (streaming) messages.addAll(locals)
        hasMore = page.hasMore
        app.markReadLocally(botId)
        true
    } catch (e: CancellationException) {
        throw e
    } catch (e: ApiException) {
        app.report(e)
        false
    }

    fun loadOlder() {
        if (!hasMore || loadingOlder || loading) return
        val first = messages.firstOrNull { !it.id.startsWith("~") } ?: return
        loadingOlder = true
        scope.launch {
            try {
                val page = api.messages(botId, before = first.id)
                val known = messages.mapTo(HashSet()) { it.id }
                messages.addAll(0, page.messages.filter { it.id !in known }.sortedBy { it.id })
                hasMore = page.hasMore
            } catch (e: ApiException) {
                app.report(e)
            } finally {
                loadingOlder = false
            }
        }
    }

    /** 向前翻页直到包含 [messageId]（最多 20 页），返回是否找到。 */
    suspend fun ensureLoaded(messageId: String): Boolean {
        var pages = 0
        while (messages.none { it.id == messageId } && hasMore && pages < 20) {
            val first = messages.firstOrNull { !it.id.startsWith("~") } ?: break
            try {
                val page = api.messages(botId, before = first.id)
                val known = messages.mapTo(HashSet()) { it.id }
                messages.addAll(0, page.messages.filter { it.id !in known }.sortedBy { it.id })
                hasMore = page.hasMore
            } catch (e: ApiException) {
                app.report(e)
                break
            }
            pages++
        }
        return messages.any { it.id == messageId }
    }

    fun upload(image: PickedImage) {
        if (uploading) return
        uploading = true
        scope.launch {
            try {
                pending += api.upload(image.bytes, image.name, image.mime)
            } catch (e: ApiException) {
                app.report(e)
            } finally {
                uploading = false
            }
        }
    }

    fun removePending(id: String) {
        pending.removeAll { it.id == id }
    }

    val canSend: Boolean get() = !active && !uploading && (input.isNotBlank() || pending.isNotEmpty())

    fun send() {
        if (!canSend) return
        val text = input.trim()
        val attachments = pending.toList()
        val localId = "~${localSeq++}"
        messages += Message(id = localId, botId = botId, role = Role.USER, text = text, attachments = attachments, status = MessageStatus.STREAMING)
        input = ""
        pending.clear()
        streaming = true
        followJob?.cancel()
        sendJob = scope.launch {
            var sawDone = false
            try {
                api.send(botId, text, attachments.map { it.id }).collect { ev ->
                    if (ev is StreamEvent.UserMessage) messages.removeAll { it.id == localId }
                    if (apply(ev)) sawDone = true
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: ApiException) {
                if (e.code != ErrorCode.NETWORK || messages.any { it.id == localId }) app.report(e)
            } finally {
                streaming = false
                running.clear()
            }
            val accepted = messages.none { it.id == localId }
            when {
                !accepted -> {
                    // 服务端没有确认收到：把输入还给用户，避免丢失。
                    messages.removeAll { it.id == localId }
                    if (input.isEmpty()) input = text
                    if (pending.isEmpty()) pending.addAll(attachments)
                }
                sawDone -> {
                    runCatching { api.markRead(botId) }
                    app.markReadLocally(botId)
                }
                else -> {
                    reconnecting = true
                    follow() // 断线：服务端仍在继续，接回这一轮
                }
            }
        }
    }

    /**
     * Applies one turn event to the message list; returns true on Done.
     * A replayed turn (after [follow]) starts with UserMessage: everything
     * after it is dropped first and rebuilt from the replay, so deltas are
     * never applied twice.
     */
    private fun apply(ev: StreamEvent, replay: Boolean = false): Boolean {
        when (ev) {
            is StreamEvent.UserMessage -> {
                if (replay) {
                    messages.removeAll { !it.id.startsWith("~") && it.id > ev.message.id }
                    running.clear()
                }
                upsert(ev.message)
            }
            is StreamEvent.AssistantStart -> upsert(ev.message)
            is StreamEvent.TextDelta -> update(ev.messageId) { it.copy(text = it.text + ev.delta) }
            is StreamEvent.ToolCallEvent -> update(ev.messageId) { it.copy(toolCalls = it.toolCalls + ev.toolCall) }
            is StreamEvent.AssistantEnd -> upsert(ev.message)
            is StreamEvent.ToolStart -> running[ev.toolCallId] = RunningTool(TimeSource.Monotonic.markNow(), ev.limitMs)
            is StreamEvent.ToolResult -> {
                ev.message.toolCallId?.let { running.remove(it) }
                upsert(ev.message)
            }
            // "cancelled" is the user's own stop; the message already shows 已停止.
            is StreamEvent.Error -> if (ev.code != "cancelled" && !replay) app.toast = ApiException(ev.code, ev.message).userMessage()
            StreamEvent.Done -> return true
        }
        return false
    }

    /**
     * Re-attaches to the bot's running turn and follows it to the end,
     * reconnecting after network drops. Returns at once when nothing runs.
     */
    private fun follow() {
        followJob?.cancel()
        followJob = scope.launch {
            var backoff = 1_000L
            while (true) {
                var gotEvents = false
                var sawDone = false
                try {
                    api.attach(botId).collect { ev ->
                        if (!gotEvents) following = true
                        gotEvents = true
                        reconnecting = false
                        if (apply(ev, replay = true)) sawDone = true
                    }
                } catch (e: CancellationException) {
                    following = false
                    throw e
                } catch (e: ApiException) {
                    if (e.code != ErrorCode.NETWORK) {
                        following = false
                        reconnecting = false
                        app.report(e)
                        return@launch
                    }
                    following = true // still believe a turn may be running; retry
                    reconnecting = true
                    delay(backoff)
                    backoff = (backoff * 2).coerceAtMost(10_000)
                    continue
                }
                reconnecting = false
                if (!gotEvents || sawDone) {
                    // Idle (204) or finished: make sure we show the final state.
                    following = false
                    running.clear()
                    if (sawDone || messages.any { it.status == MessageStatus.STREAMING }) reloadLatest()
                    if (sawDone) {
                        runCatching { api.markRead(botId) }
                        app.markReadLocally(botId)
                    }
                    return@launch
                }
                reconnecting = true // the stream ended mid-turn
                delay(backoff)
                backoff = (backoff * 2).coerceAtMost(10_000)
            }
        }
    }

    /**
     * The app came back to the front: catch up at once instead of waiting for
     * the next retry, and pick up turns that started meanwhile (scheduled
     * tasks, finished background jobs).
     */
    fun resume() {
        if (!resumedOnce) { // the first resume comes with start()
            resumedOnce = true
            return
        }
        if (streaming) return
        scope.launch {
            if (!following) reloadLatest()
            follow()
        }
    }

    /** Answers a pending approval (e.g. installing a skill) shown in the chat. */
    fun resolveApproval(id: String, approve: Boolean) {
        scope.launch {
            try {
                val m = api.resolveApproval(id, approve)
                // The turn may already have pushed the final result of an app
                // action; don't put "正在执行" back over it.
                val cur = messages.firstOrNull { it.id == m.id }
                if (cur == null || cur.approval?.pending != false) upsert(m)
                if (m.approval?.kind == "install_skill" && m.approval?.status == "approved") app.loadSkills(force = true)
                if (m.approval?.kind == "update_instructions" && m.approval?.status == "approved") app.refreshBots(silent = true)
                if (m.approval?.status == "failed") app.toast = m.approval?.error ?: "操作失败"
            } catch (e: ApiException) {
                app.report(e)
            }
        }
    }

    fun stop() {
        scope.launch {
            try {
                api.stop(botId)
            } catch (e: ApiException) {
                app.report(e)
            }
        }
    }

    private fun upsert(message: Message) {
        val i = messages.indexOfFirst { it.id == message.id }
        if (i >= 0) {
            messages[i] = message
            return
        }
        // 插入到第一个比它大的服务端消息之前（临时消息总在最后）。
        val at = messages.indexOfFirst { it.id.startsWith("~") || it.id > message.id }
        if (at < 0) messages += message else messages.add(at, message)
    }

    private fun update(id: String, f: (Message) -> Message) {
        val i = messages.indexOfFirst { it.id == id }
        if (i >= 0) messages[i] = f(messages[i])
    }
}
