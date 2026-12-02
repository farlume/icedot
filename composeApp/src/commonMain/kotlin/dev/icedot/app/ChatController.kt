package dev.icedot.app

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.icedot.shared.ApiException
import dev.icedot.shared.Attachment
import dev.icedot.shared.BotSession
import dev.icedot.shared.ErrorCode
import dev.icedot.shared.GitStatusResponse
import dev.icedot.shared.Message
import dev.icedot.shared.MessageStatus
import dev.icedot.shared.Role
import dev.icedot.shared.SetupEvent
import dev.icedot.shared.SetupStatus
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
    var input by mutableStateOf(app.draftFor(botId))
    val pending = mutableStateListOf<Attachment>()
    var uploading by mutableStateOf(false)
        private set

    /** 该智能体下的多会话（Threads）列表与当前活跃会话 ID。 */
    val sessions = mutableStateListOf<BotSession>()
    var activeSessionId by mutableStateOf("")
        private set
    var sessionsLoading by mutableStateOf(false)
        private set

    /** 工作目录实时 Git 状态（聊天内快速面板使用）。 */
    var gitStatus by mutableStateOf<GitStatusResponse?>(null)
        private set
    var gitLoading by mutableStateOf(false)
        private set
    var quickUpdating by mutableStateOf(false)
        private set

    val activeSession: BotSession?
        get() = sessions.firstOrNull { it.id == activeSessionId }

    fun updateInput(value: String) {
        input = value
        app.saveDraft(botId, value)
    }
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

    /** Incremented when the user sends a message so the chat screen jumps back to bottom. */
    var sendScrollSeq by mutableIntStateOf(0)
        private set
    /** Incremented as smooth streaming text reveals more characters while pinned at bottom. */
    var revealScrollSeq by mutableIntStateOf(0)
        private set

    private val revealedLengths = mutableMapOf<String, Int>()
    private val preReplayLengths = mutableMapOf<String, Int>()
    private val liveStreamIds = mutableStateMapOf<String, Boolean>()

    private var sendJob: Job? = null
    private var followJob: Job? = null
    private var setupJob: Job? = null
    private var localSeq = 0

    var setupRunning by mutableStateOf(false)
        private set
    var setupLog by mutableStateOf("")
        private set
    var setupError by mutableStateOf("")
        private set
    var setupStatus by mutableStateOf(SetupStatus.READY)
        private set
    /**
     * Local ids of messages sent while the bot works that the running turn
     * has not taken yet; the chat marks them as waiting.
     */
    val queued = mutableStateListOf<String>()
    /** Messages added during a turn, by queue id → local placeholder id. */
    private val queuedLocal = mutableMapOf<String, String>()
    private var resumedOnce = false

    private val api get() = app.api

    fun start() {
        scope.launch {
            reloadSessions()
            reloadLatest()
            loading = false
            follow() // cheap when idle: the server answers 204 at once
        }
    }

    suspend fun reloadSessions() {
        sessionsLoading = true
        try {
            val res = api.sessions(botId)
            sessions.clear()
            sessions.addAll(res.sessions)
            if (activeSessionId.isBlank() || sessions.none { it.id == activeSessionId }) {
                activeSessionId = res.activeSessionId.ifBlank { res.sessions.firstOrNull()?.id.orEmpty() }
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: ApiException) {
            // 忽略老服务端不支持或离线瞬断
        } finally {
            sessionsLoading = false
        }
    }

    private suspend fun reloadLatest(): Boolean = try {
        val page = api.messages(botId, sessionId = activeSessionId.ifBlank { null })
        if (page.sessionId.isNotBlank() && activeSessionId.isBlank()) {
            activeSessionId = page.sessionId
        }
        val locals = messages.filter { it.id.startsWith("~") }
        messages.clear()
        messages.addAll(page.messages.sortedBy { it.id })
        if (streaming) messages.addAll(locals)
        if (!active) {
            revealedLengths.clear()
            preReplayLengths.clear()
            liveStreamIds.clear()
        }
        hasMore = page.hasMore
        app.markReadLocally(botId)
        true
    } catch (e: CancellationException) {
        throw e
    } catch (e: ApiException) {
        app.report(e)
        false
    }

    fun loadOlder(onBeforePrepend: (() -> Unit)? = null, onAfterPrepend: (suspend () -> Unit)? = null) {
        if (!hasMore || loadingOlder || loading) return
        val first = messages.firstOrNull { !it.id.startsWith("~") } ?: return
        loadingOlder = true
        scope.launch {
            var prepended = false
            try {
                val page = api.messages(botId, before = first.id, sessionId = activeSessionId.ifBlank { null })
                val known = messages.mapTo(HashSet()) { it.id }
                val toAdd = page.messages.filter { it.id !in known }.sortedBy { it.id }
                if (toAdd.isNotEmpty()) {
                    onBeforePrepend?.invoke()
                    messages.addAll(0, toAdd)
                    prepended = true
                }
                hasMore = page.hasMore
            } catch (e: ApiException) {
                app.report(e)
            } finally {
                loadingOlder = false
                if (prepended) onAfterPrepend?.invoke()
            }
        }
    }

    /** 向前翻页直到包含 [messageId]（最多 20 页），返回是否找到。 */
    suspend fun ensureLoaded(messageId: String): Boolean {
        var pages = 0
        while (messages.none { it.id == messageId } && hasMore && pages < 20) {
            val first = messages.firstOrNull { !it.id.startsWith("~") } ?: break
            try {
                val page = api.messages(botId, before = first.id, sessionId = activeSessionId.ifBlank { null })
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

    /** While a turn runs, sending adds the message to it (see [sendQueued]). */
    val canSend: Boolean get() = !uploading && (input.isNotBlank() || pending.isNotEmpty())

    fun send() {
        if (!canSend) return
        val text = input.trim()
        val attachments = pending.toList()
        updateInput("")
        pending.clear()
        sendPayload(text, attachments)
    }

    /** 对失败/超时的助手回复，自动找到上一条用户消息重新发送。 */
    fun retryAfter(failedMessageId: String) {
        if (active) {
            app.toast = "智能体正在运行，请稍后再试"
            return
        }
        val idx = messages.indexOfFirst { it.id == failedMessageId }
        val userMsg = if (idx > 0) {
            messages.subList(0, idx).lastOrNull { it.role == Role.USER }
        } else {
            messages.lastOrNull { it.role == Role.USER }
        }
        if (userMsg == null) {
            app.toast = "没有找到可重试的上一条提问"
            return
        }
        sendPayload(userMsg.text, userMsg.attachments)
    }

    private fun sendPayload(text: String, attachments: List<Attachment>) {
        val localId = "~${localSeq++}"
        val targetSessionId = activeSessionId
        messages += Message(
            id = localId,
            botId = botId,
            sessionId = targetSessionId,
            role = Role.USER,
            text = text,
            attachments = attachments,
            status = MessageStatus.STREAMING,
        )
        sendScrollSeq++
        if (active) {
            queued += localId
            sendQueued(text, attachments, localId)
            return
        }
        streaming = true
        followJob?.cancel()
        sendJob = scope.launch {
            var sawDone = false
            try {
                api.send(botId, text, attachments.map { it.id }, sessionId = targetSessionId).collect { ev ->
                    if (ev is StreamEvent.UserMessage && ev.queueId == null) messages.removeAll { it.id == localId }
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
                    if (input.isEmpty()) updateInput(text)
                    if (pending.isEmpty()) pending.addAll(attachments)
                }
                sawDone -> {
                    if (queuedLocal.isNotEmpty()) {
                        // A queued message's announcement was missed: refetch.
                        queuedLocal.clear()
                        queued.clear()
                        reloadLatest()
                    }
                    runCatching { api.markRead(botId) }
                    app.markReadLocally(botId)
                    reloadSessions()
                }
                else -> {
                    reconnecting = true
                    follow() // 断线：服务端仍在继续，接回这一轮
                }
            }
        }
    }

    /**
     * The user wrote while the bot is working: the server holds the message
     * and puts it into the running turn at the next step (the placeholder is
     * replaced when the turn announces it). If the turn ended meanwhile, the
     * server starts a new one on this same request instead.
     */
    private fun sendQueued(text: String, attachments: List<Attachment>, localId: String) {
        scope.launch {
            var queued = false
            var fresh = false // the server started a new turn on this stream
            var sawDone = false
            try {
                api.send(botId, text, attachments.map { it.id }, queue = true, sessionId = activeSessionId).collect { ev ->
                    if (ev is StreamEvent.Queued) {
                        queued = true
                        queuedLocal[ev.queueId] = localId
                        return@collect
                    }
                    if (!fresh) {
                        fresh = true
                        this@ChatController.queued.remove(localId) // answered in a turn of its own
                        followJob?.cancel()
                        streaming = true
                    }
                    if (ev is StreamEvent.UserMessage && ev.queueId == null) messages.removeAll { it.id == localId }
                    if (apply(ev)) sawDone = true
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: ApiException) {
                if (e.code != ErrorCode.NETWORK || messages.any { it.id == localId }) app.report(e)
            } finally {
                if (fresh) {
                    streaming = false
                    running.clear()
                }
            }
            when {
                queued -> {}
                messages.any { it.id == localId } -> {
                    // Not accepted: give the text back rather than lose it.
                    this@ChatController.queued.remove(localId)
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
                    follow()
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
                ev.queueId?.let { q ->
                    queuedLocal.remove(q)?.let { local ->
                        queued.remove(local)
                        messages.removeAll { it.id == local }
                    }
                }
                if (replay && ev.queueId == null) {
                    for (m in messages) {
                        if (!m.id.startsWith("~") && m.id > ev.message.id && m.role == Role.ASSISTANT) {
                            val prev = revealedLengths[m.id] ?: m.text.length
                            preReplayLengths[m.id] = maxOf(preReplayLengths[m.id] ?: 0, prev)
                        }
                    }
                    messages.removeAll { !it.id.startsWith("~") && it.id > ev.message.id }
                    running.clear()
                }
                upsert(ev.message)
            }
            is StreamEvent.AssistantStart -> {
                liveStreamIds[ev.message.id] = true
                revealedLengths[ev.message.id] = preReplayLengths.remove(ev.message.id)
                    ?.coerceAtMost(ev.message.text.length)
                    ?: ev.message.text.length
                upsert(ev.message)
            }
            is StreamEvent.TextDelta -> {
                if (ev.messageId !in liveStreamIds) {
                    liveStreamIds[ev.messageId] = true
                    val existingLen = messages.firstOrNull { it.id == ev.messageId }?.text?.length ?: 0
                    if (ev.messageId !in revealedLengths) revealedLengths[ev.messageId] = existingLen
                }
                update(ev.messageId) { it.copy(text = it.text + ev.delta) }
            }
            is StreamEvent.ToolCallEvent -> update(ev.messageId) { it.copy(toolCalls = it.toolCalls + ev.toolCall) }
            is StreamEvent.AssistantEnd -> {
                val id = ev.message.id
                if (ev.message.status != MessageStatus.COMPLETE) {
                    revealedLengths[id] = ev.message.text.length
                    liveStreamIds.remove(id)
                } else {
                    val shown = revealedLengths[id]
                    if (shown == null || shown >= ev.message.text.length) {
                        revealedLengths[id] = ev.message.text.length
                        liveStreamIds.remove(id)
                    }
                }
                upsert(ev.message)
            }
            is StreamEvent.ToolStart -> running[ev.toolCallId] = RunningTool(TimeSource.Monotonic.markNow(), ev.limitMs)
            is StreamEvent.ToolResult -> {
                ev.message.toolCallId?.let { running.remove(it) }
                upsert(ev.message)
            }
            // "cancelled" is the user's own stop; the message already shows 已停止.
            is StreamEvent.Error -> if (ev.code != "cancelled" && !replay) app.toast = ApiException(ev.code, ev.message).userMessage()
            is StreamEvent.Queued -> {}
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
                    if (sawDone || messages.any { it.status == MessageStatus.STREAMING }) {
                        queuedLocal.clear()
                        queued.clear()
                        reloadLatest()
                    }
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

    fun syncSetupFromBot(status: String, log: String, error: String) {
        if (!setupRunning) {
            setupStatus = status
            if (log.isNotBlank()) setupLog = log
            setupError = error
        }
        if (status == SetupStatus.PENDING || status == SetupStatus.RUNNING) {
            watchSetup()
        }
    }

    fun watchSetup() {
        if (setupJob?.isActive == true) return
        setupJob = scope.launch {
            setupRunning = true
            try {
                api.attachSetup(botId).collect { ev ->
                    when (ev) {
                        is SetupEvent.Start -> {
                            setupStatus = SetupStatus.RUNNING
                            setupError = ""
                        }
                        is SetupEvent.Log -> {
                            setupStatus = SetupStatus.RUNNING
                            setupLog = (setupLog + ev.text).takeLast(16_000)
                        }
                        is SetupEvent.Done -> {
                            setupStatus = ev.status
                            setupError = ev.error
                            runCatching { api.bot(botId) }.getOrNull()?.let { app.upsertBot(it) }
                        }
                    }
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: ApiException) {
                // Fall back to refreshing bot state below
            } finally {
                setupRunning = false
                runCatching { api.bot(botId) }.getOrNull()?.let { fresh ->
                    app.upsertBot(fresh)
                    setupStatus = fresh.setupStatus
                    if (fresh.setupLog.isNotBlank()) setupLog = fresh.setupLog
                    setupError = fresh.setupError
                }
            }
        }
    }

    fun retrySetup() {
        if (setupRunning) return
        scope.launch {
            try {
                setupLog = ""
                setupError = ""
                setupStatus = SetupStatus.RUNNING
                val updated = api.runBotSetup(botId)
                app.upsertBot(updated)
                watchSetup()
            } catch (e: ApiException) {
                setupStatus = SetupStatus.FAILED
                setupError = e.userMessage()
                app.report(e)
            }
        }
    }

    fun newSession() {
        createSession()
    }

    fun createSession(title: String = "") {
        if (active) {
            app.toast = "智能体正在运行，请先停止后再新建会话"
            return
        }
        scope.launch {
            try {
                val created = api.createSession(botId, title = title, activate = true)
                activeSessionId = created.id
                messages.clear()
                revealedLengths.clear()
                preReplayLengths.clear()
                liveStreamIds.clear()
                hasMore = false
                reloadSessions()
                app.toast = "已新建会话「${created.title.ifBlank { "新会话" }}」"
            } catch (e: ApiException) {
                app.report(e)
            }
        }
    }

    fun switchSession(sessionId: String) {
        if (sessionId == activeSessionId) return
        if (active) {
            app.toast = "智能体正在运行，请先停止后再切换会话"
            return
        }
        scope.launch {
            loading = true
            try {
                api.updateSession(botId, sessionId, activate = true)
                activeSessionId = sessionId
                reloadSessions()
                reloadLatest()
            } catch (e: ApiException) {
                app.report(e)
            } finally {
                loading = false
            }
        }
    }

    fun renameSession(sessionId: String, title: String) {
        val clean = title.trim()
        if (clean.isEmpty()) return
        scope.launch {
            try {
                val updated = api.updateSession(botId, sessionId, title = clean, activate = false)
                val idx = sessions.indexOfFirst { it.id == updated.id }
                if (idx >= 0) sessions[idx] = updated
                app.toast = "已重命名会话"
            } catch (e: ApiException) {
                app.report(e)
            }
        }
    }

    fun deleteSession(sessionId: String) {
        if (active) {
            app.toast = "智能体正在运行，请先停止后再删除会话"
            return
        }
        scope.launch {
            try {
                val nextActive = api.deleteSession(botId, sessionId)
                val switched = sessionId == activeSessionId
                if (nextActive.isNotBlank()) activeSessionId = nextActive
                reloadSessions()
                if (switched) {
                    loading = true
                    reloadLatest()
                    loading = false
                }
                app.toast = "已删除会话"
            } catch (e: ApiException) {
                app.report(e)
            }
        }
    }

    fun refreshGitStatus() {
        if (gitLoading) return
        gitLoading = true
        scope.launch {
            try {
                gitStatus = api.botGitStatus(botId)
            } catch (e: ApiException) {
                gitStatus = GitStatusResponse(error = e.userMessage())
            } finally {
                gitLoading = false
            }
        }
    }

    fun quickUpdate(model: String? = null, permissionMode: String? = null) {
        if (quickUpdating) return
        quickUpdating = true
        scope.launch {
            try {
                val updated = api.quickUpdateBot(botId, model = model, permissionMode = permissionMode)
                app.upsertBot(updated)
                app.toast = when {
                    model != null && permissionMode != null -> "已更新模型与权限模式"
                    model != null -> "已切换模型为 ${shortModelLabel(model).ifBlank { "默认模型" }}"
                    permissionMode != null -> "已切换权限模式"
                    else -> "已更新"
                }
            } catch (e: ApiException) {
                app.report(e)
            } finally {
                quickUpdating = false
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

    /** Whether [message] should use frame-paced smooth text reveal. */
    fun shouldSmoothReveal(message: Message): Boolean {
        if (message.role != Role.ASSISTANT) return false
        if (message.status == MessageStatus.STREAMING) return true
        return message.status == MessageStatus.COMPLETE && message.id in liveStreamIds
    }

    /** Starting revealed character count when [message] enters composition. */
    fun initialRevealedLength(message: Message): Int {
        if (!shouldSmoothReveal(message)) return message.text.length
        val saved = revealedLengths[message.id]
            ?: return if (message.id in liveStreamIds) 0 else message.text.length
        return resumeRevealedLength(
            text = message.text,
            savedLength = saved,
            streaming = message.status == MessageStatus.STREAMING,
        )
    }

    /** Persists revealed progress and pulses auto-follow scroll tracking. */
    fun recordRevealedLength(messageId: String, length: Int) {
        val prev = revealedLengths[messageId] ?: 0
        revealedLengths[messageId] = length
        if (length > prev) {
            revealScrollSeq++
        }
    }

    /** Marks smooth reveal complete once the trailing text finishes draining. */
    fun finishReveal(messageId: String, length: Int) {
        revealedLengths[messageId] = length
        liveStreamIds.remove(messageId)
        revealScrollSeq++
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
