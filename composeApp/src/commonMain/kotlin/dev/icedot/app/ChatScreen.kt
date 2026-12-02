package dev.icedot.app

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ArrowDownward
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.Build
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.Mic
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.Image
import androidx.compose.material.icons.outlined.MoreHoriz
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Stop
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isMetaPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import coil3.compose.AsyncImage
import dev.icedot.shared.ApiException
import dev.icedot.shared.Bot
import dev.icedot.shared.BotSession
import dev.icedot.shared.Message
import dev.icedot.shared.MessageStatus
import dev.icedot.shared.Role
import dev.icedot.shared.SetupStatus
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.FlowPreview
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlin.coroutines.coroutineContext

private val starterPrompts = listOf(
    "概览当前项目结构",
    "查看最近 git 状态和改动",
    "运行测试并检查报错",
)

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ChatScreen(app: AppController, screen: Screen.Chat, showBackButton: Boolean = true) {
    val scope = rememberCoroutineScope()
    val chat = remember(screen.botId) { ChatController(app, screen.botId, scope).also { it.start() } }
    var bot by remember(screen.botId) { mutableStateOf(app.bot(screen.botId)) }

    LaunchedEffect(screen.botId) {
        try {
            val fresh = app.api.bot(screen.botId)
            bot = fresh
            app.upsertBot(fresh)
            chat.syncSetupFromBot(fresh.setupStatus, fresh.setupLog, fresh.setupError)
        } catch (e: ApiException) {
            if (bot == null) app.report(e)
        }
    }

    // 编辑后同步列表里的最新资料
    val latest = app.bot(screen.botId)
    if (latest != null && latest != bot) {
        bot = latest
        chat.syncSetupFromBot(latest.setupStatus, latest.setupLog, latest.setupError)
    }

    var menu by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }
    var searching by remember { mutableStateOf(false) }
    var showTasks by remember { mutableStateOf(false) }
    var showMemories by remember { mutableStateOf(false) }
    var showQuickSwitcher by remember { mutableStateOf(false) }
    var showSessions by remember { mutableStateOf(false) }
    var highlight by remember(screen.botId) { mutableStateOf<String?>(null) }
    var focusing by remember(screen.botId) { mutableStateOf(screen.focusMessageId != null) }
    val listState = remember(screen.botId) { LazyListState() }
    val pick = rememberImagePicker { chat.upload(it) }
    val pickFile = rememberFilePicker({ chat.upload(it) }, { app.toast = it })

    PlatformBackHandler(enabled = searching) { searching = false }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { chat.resume() }

    val items by remember(chat) { derivedStateOf { groupTimeline(chat.messages) } }
    // 所有滚动状态共享同一份 remember(screen.botId) 实例，禁止在子状态上叠加 activeSessionId 导致闭包捕获过期 delegate。
    var autoFollow by remember(screen.botId) { mutableStateOf(screen.focusMessageId == null) }
    var lastUserScrollUp by remember(screen.botId) { mutableStateOf(false) }
    var programmaticScrolling by remember(screen.botId) { mutableStateOf(false) }
    var pointerDown by remember(screen.botId) { mutableStateOf(false) }
    var initialScrolled by remember(screen.botId) { mutableStateOf(false) }

    val scrollConnection = remember(screen.botId) {
        object : NestedScrollConnection {
            override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                // 正向布局下：available.y > 0 表示手指向下滑 / 滚轮向上滚（看上方历史），立即解除贴底跟随；
                // available.y < 0 表示向底部滚动。
                if (available.y > 0f && listState.canScrollBackward) {
                    lastUserScrollUp = true
                    autoFollow = false
                } else if (available.y < 0f) {
                    lastUserScrollUp = false
                }
                return Offset.Zero
            }
        }
    }

    val showScrollToBottom by remember(screen.botId) {
        derivedStateOf {
            if (items.isEmpty() || !initialScrolled) return@derivedStateOf false
            listState.distanceToBottomPx() > 120
        }
    }
    val deviceOffline = bot != null && !bot!!.isOnline

    // 监听用户滚动状态：拖动离开底部立即解除跟随；向下滑到底并松手停稳后恢复贴底跟随。
    LaunchedEffect(screen.botId, listState) {
        snapshotFlow {
            listOf(listState.isScrollInProgress, listState.canScrollForward, programmaticScrolling, pointerDown)
        }
            .distinctUntilChanged()
            .collect { (inProgress, canForward, programmatic, pressed) ->
                if (programmatic) return@collect
                if (inProgress && canForward) {
                    autoFollow = false
                } else if (!inProgress && !pressed && !focusing && initialScrolled) {
                    if (shouldReengageAutoFollow(lastUserScrollUp, listState.distanceToBottomPx(), canForward)) {
                        autoFollow = true
                        lastUserScrollUp = false
                    }
                }
            }
    }

    // 首次加载或切换会话后直接落底并开启贴底跟随，避免从顶部闪跳到底部。
    LaunchedEffect(screen.botId, chat.activeSessionId) {
        initialScrolled = false
        if (screen.focusMessageId != null) {
            initialScrolled = true
            return@LaunchedEffect
        }
        snapshotFlow { chat.loading }.first { !it }
        if (items.isNotEmpty()) {
            snapshotFlow { listState.layoutInfo.totalItemsCount }.first { it > 0 }
            programmaticScrolling = true
            try {
                val lastIdx = (listState.layoutInfo.totalItemsCount - 1).coerceAtLeast(0)
                listState.scrollToItem(lastIdx)
            } finally {
                programmaticScrolling = false
            }
        }
        autoFollow = true
        lastUserScrollUp = false
        initialScrolled = true
    }

    // 滑近顶部时向前加载更早消息，并在插入前后锚定当前首条可见消息防止视口跳动。
    LaunchedEffect(screen.botId, chat, initialScrolled) {
        if (!initialScrolled) return@LaunchedEffect
        snapshotFlow { listState.firstVisibleItemIndex }
            .distinctUntilChanged()
            .collect { firstIdx ->
                if (firstIdx <= 3 && chat.hasMore && !chat.loading && !chat.loadingOlder) {
                    var anchorKey: Any? = null
                    var anchorOffset = 0
                    chat.loadOlder(
                        onBeforePrepend = {
                            val anchor = listState.layoutInfo.visibleItemsInfo
                                .firstOrNull { it.key != "older" && it.key != "bottom_anchor" }
                            if (anchor != null) {
                                anchorKey = anchor.key
                                anchorOffset = if (anchor.index == listState.firstVisibleItemIndex) {
                                    listState.firstVisibleItemScrollOffset
                                } else {
                                    (-anchor.offset).coerceAtLeast(0)
                                }
                            }
                        },
                        onAfterPrepend = {
                            val key = anchorKey ?: return@loadOlder
                            val newIdx = groupTimeline(chat.messages).indexOfFirst { it.key == key }
                            if (newIdx >= 0) {
                                programmaticScrolling = true
                                try {
                                    listState.scrollToItem(newIdx, anchorOffset)
                                } finally {
                                    programmaticScrolling = false
                                }
                            }
                        },
                    )
                }
            }
    }

    suspend fun focus(messageId: String) {
        focusing = true
        autoFollow = false
        try {
            if (!chat.ensureLoaded(messageId)) {
                app.toast = "这条消息太早了，没能定位到"
                return
            }
            val currentItems = groupTimeline(chat.messages)
            val idx = currentItems.indexOfFirst { item ->
                when (item) {
                    is ChatItem.Msg -> item.message.id == messageId
                    is ChatItem.Steps -> item.messages.any { it.id == messageId }
                }
            }
            if (idx >= 0) {
                val listIdx = idx + if (chat.loadingOlder) 1 else 0
                programmaticScrolling = true
                try {
                    listState.scrollToItem(listIdx)
                } finally {
                    programmaticScrolling = false
                }
            }
            highlight = messageId
            delay(1800)
            highlight = null
        } finally {
            focusing = false
        }
    }

    LaunchedEffect(screen.focusMessageId) {
        val target = screen.focusMessageId ?: return@LaunchedEffect
        snapshotFlow { chat.loading }.collect { if (!it) { focus(target); return@collect } }
    }

    // 用户发送新消息时恢复贴底并滚到最新位置。
    LaunchedEffect(screen.botId, chat.sendScrollSeq) {
        if (chat.sendScrollSeq == 0) return@LaunchedEffect
        autoFollow = true
        lastUserScrollUp = false
        withFrameNanos { }
        val total = listState.layoutInfo.totalItemsCount
        if (total > 0) {
            programmaticScrolling = true
            try {
                listState.scrollToItem(total - 1)
            } catch (_: CancellationException) {
                coroutineContext.ensureActive()
                autoFollow = false
            } finally {
                programmaticScrolling = false
            }
        }
    }

    // 业界标准贴底平滑跟随（ChatGPT / Claude 模式）：
    // - 处于底部（autoFollow == true）且用户未按住/未手动拖动时，随流式增长按帧平滑下滑；
    // - 大跨度变化（大块插入、键盘弹起）直接贴底不掉队；
    // - 用户任何按压或上滑手势立刻中断并让权，看上面时纹丝不动。
    LaunchedEffect(screen.botId, chat, listState) {
        while (true) {
            snapshotFlow {
                autoFollow && !focusing && initialScrolled && !pointerDown &&
                    !listState.isScrollInProgress && listState.canScrollForward
            }.first { it }

            val total = listState.layoutInfo.totalItemsCount
            val remaining = listState.distanceToBottomPx()
            if (total <= 0 || remaining <= 0) {
                withFrameNanos { }
                continue
            }

            programmaticScrolling = true
            try {
                val step = autoFollowScrollStepPx(remaining)
                if (step == null) {
                    listState.scrollToItem(total - 1)
                } else if (step > 0f) {
                    val consumed = listState.scrollBy(step)
                    if (consumed < 0.5f && listState.canScrollForward) {
                        listState.scrollToItem(total - 1)
                    }
                }
            } catch (_: CancellationException) {
                coroutineContext.ensureActive()
                autoFollow = false
            } finally {
                programmaticScrolling = false
            }
            withFrameNanos { }
        }
    }

    Box(Modifier.fillMaxSize().statusBarsPadding()) {
        Column(Modifier.fillMaxSize().imePadding().navigationBarsPadding()) {
            Spacer(Modifier.height(72.dp))

            // 实时工作区初始化横幅（克隆仓库 / 执行初始化脚本）
            if (chat.setupRunning || chat.setupStatus != SetupStatus.READY) {
                SetupBanner(
                    status = chat.setupStatus,
                    log = chat.setupLog,
                    error = chat.setupError,
                    onRetry = { chat.retrySetup() },
                )
            }

            // 设备离线提示条
            if (deviceOffline) {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 4.dp)
                        .clip(RoundedCornerShape(14.dp))
                        .background(Palette.Warning.copy(alpha = 0.12f))
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.ErrorOutline, null, tint = Palette.Warning, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(
                        "设备「${bot!!.deviceName.ifBlank { bot!!.deviceId }}」当前离线，请确认电脑已运行 ice daemon",
                        fontSize = 12.sp,
                        color = Palette.Warning,
                    )
                }
            }

            Box(Modifier.weight(1f).fillMaxWidth().nestedScroll(scrollConnection)) {
                val showPendingTyping = chat.active && items.lastOrNull().let { bottom ->
                    when (bottom) {
                        is ChatItem.Msg -> bottom.message.role == Role.USER
                        is ChatItem.Steps -> false
                        null -> true
                    }
                }
                LazyColumn(
                    state = listState,
                    reverseLayout = false,
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier
                        .fillMaxSize()
                        .alpha(if (initialScrolled || chat.loading || items.isEmpty()) 1f else 0f)
                        .pointerInput(Unit) {
                            awaitPointerEventScope {
                                while (true) {
                                    val event = awaitPointerEvent(PointerEventPass.Initial)
                                    pointerDown = event.changes.any { it.pressed }
                                }
                            }
                        },
                ) {
                    if (chat.loadingOlder) item(key = "older") {
                        Box(Modifier.fillMaxWidth().padding(8.dp), contentAlignment = Alignment.Center) {
                            CircularProgressIndicator(Modifier.size(20.dp), color = Palette.Muted, strokeWidth = 2.dp)
                        }
                    }
                    items(items, key = { it.key }) { item ->
                        when (item) {
                            is ChatItem.Msg -> MessageItem(
                                app = app,
                                chat = chat,
                                m = item.message,
                                highlighted = item.message.id == highlight,
                                waiting = if (item.message.id !in chat.queued) null
                                else "排队中 · 当前任务做完后处理",
                                onRetry = if (!chat.active && !deviceOffline) {
                                    { chat.retryAfter(item.message.id) }
                                } else null,
                            )
                            is ChatItem.Steps -> StepsTimeline(app, chat, item)
                        }
                    }
                    if (showPendingTyping) {
                        item(key = "typing_pending") {
                            TypingIndicatorBubble()
                        }
                    }
                    if (items.isNotEmpty() || showPendingTyping) {
                        item(key = "bottom_anchor") {
                            Spacer(Modifier.height(1.dp))
                        }
                    }
                }
                if (chat.loading) {
                    CircularProgressIndicator(Modifier.align(Alignment.Center), color = Palette.Ink, strokeWidth = 2.dp)
                } else if (chat.messages.isEmpty()) {
                    bot?.let { b ->
                        Column(
                            Modifier.align(Alignment.Center).padding(horizontal = 28.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            BotAvatar(b.shape, b.color, 80.dp)
                            Spacer(Modifier.height(12.dp))
                            Text(b.name, fontSize = 18.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                            Spacer(Modifier.height(4.dp))
                            val meta = buildList {
                                if (b.deviceName.isNotBlank()) add(b.deviceName)
                                add(b.providerName)
                                val sm = shortModelLabel(b.model)
                                if (sm.isNotBlank()) add(sm)
                            }.joinToString(" · ")
                            Text(meta, color = Palette.Muted, fontSize = 13.sp)
                            if (b.deviceDir.isNotBlank()) {
                                Spacer(Modifier.height(4.dp))
                                Text(
                                    b.deviceDir,
                                    color = Palette.Faint,
                                    fontSize = 11.sp,
                                    fontFamily = FontFamily.Monospace,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                            if (!deviceOffline) {
                                Spacer(Modifier.height(20.dp))
                                FlowRow(
                                    horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally),
                                    verticalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    starterPrompts.forEach { prompt ->
                                        Text(
                                            prompt,
                                            fontSize = 13.sp,
                                            color = Palette.Ink,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(16.dp))
                                                .background(Palette.Surface)
                                                .clickable {
                                                    chat.updateInput(prompt)
                                                    chat.send()
                                                }
                                                .padding(horizontal = 12.dp, vertical = 8.dp),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }

                // 滚动到底部快捷按钮
                androidx.compose.animation.AnimatedVisibility(
                    visible = showScrollToBottom,
                    enter = fadeIn(),
                    exit = fadeOut(),
                    modifier = Modifier.align(Alignment.BottomEnd).padding(16.dp),
                ) {
                    CircleButton(Icons.Outlined.ArrowDownward, "回到最新消息", size = 40.dp) {
                        autoFollow = true
                        lastUserScrollUp = false
                        scope.launch {
                            programmaticScrolling = true
                            try {
                                val lastIdx = (listState.layoutInfo.totalItemsCount - 1).coerceAtLeast(0)
                                listState.animateScrollToItem(lastIdx)
                            } catch (_: CancellationException) {
                                coroutineContext.ensureActive()
                                autoFollow = false
                            } finally {
                                programmaticScrolling = false
                            }
                        }
                    }
                }
            }

            if (!chat.active && chat.input.isBlank()) {
                QuickPromptsBar(
                    app = app,
                    botId = screen.botId,
                    onSelect = { chat.updateInput(it) },
                )
            }

            InputBar(
                api = app.api,
                chat = chat,
                botName = bot?.name ?: "智能体",
                offline = deviceOffline,
                onPick = pick,
                onPickFile = pickFile,
                onToast = { app.toast = it },
            )
        }

        // 顶部柔和渐变蒙层 + 悬浮顶栏
        TopFadeScrim(Modifier.align(Alignment.TopCenter), height = 78.dp)
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            if (showBackButton) {
                CircleButton(Icons.AutoMirrored.Outlined.ArrowBack, "返回", size = 48.dp) { app.back() }
                Spacer(Modifier.width(10.dp))
            }
            bot?.let { b ->
                Row(
                    Modifier
                        .weight(1f, fill = false)
                        .height(52.dp)
                        .shadow(if (Palette.IsDark) 2.dp else 6.dp, RoundedCornerShape(26.dp), ambientColor = Color(0x22000000), spotColor = Color(0x22000000))
                        .clip(RoundedCornerShape(26.dp))
                        .background(Palette.Surface)
                        .then(if (Palette.IsDark) Modifier.border(1.dp, Palette.Border, RoundedCornerShape(26.dp)) else Modifier)
                        .clickable { showQuickSwitcher = true }
                        .padding(start = 10.dp, end = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    BotAvatar(b.shape, b.color, 34.dp)
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f, fill = false)) {
                        Text(b.name, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(
                                Modifier
                                    .size(7.dp)
                                    .clip(CircleShape)
                                    .background(if (b.isOnline) Palette.Success else Palette.Faint),
                            )
                            Spacer(Modifier.width(5.dp))
                            val sub = buildList {
                                add(b.providerName)
                                val sm = shortModelLabel(b.model)
                                if (sm.isNotBlank()) add(sm)
                                else if (b.deviceName.isNotBlank()) add(b.deviceName)
                            }.joinToString(" · ")
                            Text(sub, fontSize = 11.sp, color = Palette.Muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    }
                    Spacer(Modifier.width(4.dp))
                    Icon(Icons.Outlined.ExpandMore, "快速切换", tint = Palette.Muted, modifier = Modifier.size(18.dp))
                }
            }
            Spacer(Modifier.weight(0.01f).widthIn(min = 8.dp))
            // 多会话切换按钮（显示会话数量徽标）
            Box {
                CircleButton(Icons.Outlined.Forum, "会话话题", size = 46.dp) {
                    scope.launch { chat.reloadSessions() }
                    showSessions = true
                }
                if (chat.sessions.size > 1) {
                    Box(
                        Modifier
                            .align(Alignment.TopEnd)
                            .clip(CircleShape)
                            .background(Palette.Accent)
                            .padding(horizontal = 5.dp, vertical = 1.dp),
                    ) {
                        Text(
                            "${chat.sessions.size}",
                            fontSize = 10.sp,
                            fontWeight = FontWeight.Bold,
                            color = Color.White,
                        )
                    }
                }
            }
            Spacer(Modifier.width(8.dp))
            Box {
                CircleButton(Icons.Outlined.MoreHoriz, "更多", size = 46.dp) { menu = true }
                DropdownMenu(menu, onDismissRequest = { menu = false }, containerColor = Palette.Surface, shape = RoundedCornerShape(20.dp)) {
                    bot?.let { b ->
                        DropdownMenuItem(
                            { Text("模型与工作区状态") },
                            leadingIcon = { Icon(Icons.Outlined.Tune, null) },
                            onClick = { menu = false; showQuickSwitcher = true },
                        )
                        DropdownMenuItem(
                            { Text("智能体完整设置") },
                            leadingIcon = { Icon(Icons.Outlined.Settings, null) },
                            onClick = { menu = false; app.open(Screen.AgentEditor(botId = b.id)) },
                        )
                        DropdownMenuItem(
                            { Text("长期记忆") },
                            leadingIcon = { Icon(Icons.Outlined.AutoAwesome, null) },
                            onClick = { menu = false; showMemories = true },
                        )
                        DropdownMenuItem(
                            { Text("新建会话话题") },
                            leadingIcon = { Icon(Icons.Outlined.Add, null) },
                            onClick = { menu = false; chat.createSession() },
                        )
                        if (b.githubRepo.isNotBlank() || b.initScript.isNotBlank()) {
                            DropdownMenuItem(
                                { Text("重新运行初始化") },
                                leadingIcon = { Icon(Icons.Outlined.Build, null) },
                                onClick = { menu = false; chat.retrySetup() },
                            )
                        }
                    }
                    DropdownMenuItem({ Text("在聊天中查找") }, leadingIcon = { Icon(Icons.Outlined.Search, null) }, onClick = { menu = false; searching = true })
                    DropdownMenuItem({ Text("定时任务") }, leadingIcon = { Icon(Icons.Outlined.Schedule, null) }, onClick = { menu = false; showTasks = true })
                    if (bot != null) {
                        DropdownMenuItem(
                            { Text("删除智能体", color = Palette.Danger) },
                            leadingIcon = { Icon(Icons.Outlined.Delete, null, tint = Palette.Danger) },
                            onClick = { menu = false; confirmDelete = true },
                        )
                    }
                }
            }
        }

        if (searching) {
            ChatSearchOverlay(app, screen.botId, onClose = { searching = false }) { id ->
                searching = false
                scope.launch { focus(id) }
            }
        }
    }

    val b = bot
    if (showQuickSwitcher && b != null) {
        QuickSwitcherSheet(
            app = app,
            bot = b,
            chat = chat,
            onOpenFullSettings = {
                showQuickSwitcher = false
                app.open(Screen.AgentEditor(botId = b.id))
            },
            onDismiss = { showQuickSwitcher = false },
        )
    }
    if (showSessions) {
        SessionsSheet(
            chat = chat,
            onDismiss = { showSessions = false },
        )
    }
    if (showTasks) {
        TasksSheet(app, screen.botId) { showTasks = false }
    }
    if (showMemories) {
        MemoriesSheet(app, screen.botId, bot?.name ?: "助理") { showMemories = false }
    }
    if (confirmDelete && b != null) {
        AlertDialog(
            onDismissRequest = { confirmDelete = false },
            title = { Text("删除 ${b.name}？") },
            text = { Text("智能体配置和它的全部对话都会被删除，无法恢复（电脑上的代码文件不会被删除）。") },
            confirmButton = {
                TextButton({
                    confirmDelete = false
                    scope.launch {
                        try {
                            app.api.deleteBot(b.id)
                            app.removeBot(b.id)
                        } catch (e: ApiException) {
                            app.report(e)
                        }
                    }
                }) { Text("删除", color = Palette.Danger) }
            },
            dismissButton = { TextButton({ confirmDelete = false }) { Text("取消", color = Palette.Ink) } },
            containerColor = Palette.Surface,
        )
    }
}

@Composable
private fun SetupBanner(
    status: String,
    log: String,
    error: String,
    onRetry: () -> Unit,
) {
    var expanded by remember(status) { mutableStateOf(status == SetupStatus.RUNNING || status == SetupStatus.FAILED) }
    val logScroll = rememberScrollState()
    val isFailed = status == SetupStatus.FAILED
    val accent = if (isFailed) Palette.Danger else Palette.Accent

    // 实时初始化日志自动跟随滚动到底部
    LaunchedEffect(log.length, expanded) {
        if (expanded && log.isNotBlank()) {
            logScroll.animateScrollTo(logScroll.maxValue)
        }
    }

    Column(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 4.dp)
            .clip(RoundedCornerShape(18.dp))
            .background(Palette.Surface)
            .padding(12.dp),
    ) {
        Row(
            Modifier.fillMaxWidth().clickable { expanded = !expanded },
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (isFailed) {
                Icon(Icons.Outlined.ErrorOutline, null, tint = Palette.Danger, modifier = Modifier.size(18.dp))
            } else {
                CircularProgressIndicator(Modifier.size(16.dp), color = accent, strokeWidth = 2.dp)
            }
            Spacer(Modifier.width(8.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    when (status) {
                        SetupStatus.FAILED -> "工作目录初始化失败"
                        SetupStatus.PENDING -> "等待设备开始初始化…"
                        else -> "正在初始化工作目录（克隆仓库 / 执行脚本）…"
                    },
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = accent,
                )
                if (isFailed && error.isNotBlank()) {
                    Text(error, fontSize = 12.sp, color = Palette.Danger, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
            }
            if (isFailed) {
                TextButton(onClick = onRetry) {
                    Text("重试", color = Palette.Accent, fontSize = 13.sp, fontWeight = FontWeight.Medium)
                }
            }
            Icon(
                if (expanded) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                null,
                tint = Palette.Muted,
                modifier = Modifier.size(20.dp),
            )
        }
        if (expanded && log.isNotBlank()) {
            Spacer(Modifier.height(8.dp))
            Box(
                Modifier
                    .fillMaxWidth()
                    .heightIn(max = 160.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(Color(0xFF16181D))
                    .verticalScroll(logScroll)
                    .padding(10.dp),
            ) {
                SelectionContainer {
                    Text(
                        log.trimEnd(),
                        color = Color(0xFFE6EDF3),
                        fontSize = 11.sp,
                        lineHeight = 16.sp,
                        fontFamily = FontFamily.Monospace,
                    )
                }
            }
        }
    }
}

@Composable
private fun MessageItem(
    app: AppController,
    chat: ChatController,
    m: Message,
    highlighted: Boolean,
    waiting: String? = null,
    onRetry: (() -> Unit)? = null,
) {
    val bg = if (highlighted) {
        if (Palette.IsDark) Color(0xFF4A3D15) else Color(0xFFFFF1C2)
    } else null
    val copyToClipboard = rememberCopyToClipboard()
    var copied by remember(m.id) { mutableStateOf(false) }

    LaunchedEffect(copied) {
        if (copied) {
            delay(1500)
            copied = false
        }
    }

    when (m.role) {
        Role.USER -> Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.End) {
            Column(Modifier.alpha(if (waiting != null) 0.5f else 1f), horizontalAlignment = Alignment.End) {
                if (m.text.isNotBlank()) {
                    Bubble(m.text, bg ?: Palette.UserBubble, Modifier.padding(start = 48.dp))
                }
                AttachmentsView(app, m.attachments, alignEnd = true)
            }
            if (waiting != null) {
                Row(Modifier.padding(top = 4.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Outlined.Schedule, null, tint = Palette.Muted, modifier = Modifier.size(13.dp))
                    Spacer(Modifier.width(4.dp))
                    Text(waiting, color = Palette.Muted, fontSize = 12.sp)
                }
            }
        }
        Role.TOOL -> AttachmentsView(app, m.attachments)
        else -> {
            val smooth = chat.shouldSmoothReveal(m)
            if (smooth) {
                StreamingAssistantMessageItem(
                    app = app,
                    chat = chat,
                    m = m,
                    bubbleColor = bg ?: Palette.AssistantBubble,
                    copied = copied,
                    onCopy = {
                        copyToClipboard(m.text)
                        copied = true
                        app.toast = "已复制回复"
                    },
                    onRetry = onRetry,
                )
            } else {
                StaticAssistantMessageItem(
                    app = app,
                    m = m,
                    bubbleColor = bg ?: Palette.AssistantBubble,
                    copied = copied,
                    onCopy = {
                        copyToClipboard(m.text)
                        copied = true
                        app.toast = "已复制回复"
                    },
                    onRetry = onRetry,
                )
            }
        }
    }
}

@Composable
private fun StreamingAssistantMessageItem(
    app: AppController,
    chat: ChatController,
    m: Message,
    bubbleColor: Color,
    copied: Boolean,
    onCopy: () -> Unit,
    onRetry: (() -> Unit)?,
) {
    var shownLen by remember(m.id) { mutableIntStateOf(chat.initialRevealedLength(m)) }
    val latestText by rememberUpdatedState(m.text)
    val latestStatus by rememberUpdatedState(m.status)
    val pacer = remember(m.id) { SmoothTextPacer() }

    LaunchedEffect(m.id) {
        var lastNanos = 0L
        while (true) {
            val statusNow = latestStatus
            val targetNow = latestText
            if (statusNow != MessageStatus.STREAMING && statusNow != MessageStatus.COMPLETE) {
                shownLen = targetNow.length
                chat.finishReveal(m.id, shownLen)
                break
            }
            if (shownLen == targetNow.length) {
                if (statusNow != MessageStatus.STREAMING) {
                    chat.finishReveal(m.id, shownLen)
                    break
                }
                // 已追平当前内容：零开销挂起，直到下一批流式文本或结束事件到达。
                lastNanos = 0L
                snapshotFlow { latestText.length to latestStatus }
                    .first { (len, st) -> len != shownLen || st != MessageStatus.STREAMING }
                continue
            }
            withFrameNanos { frameNanos ->
                val dt = if (lastNanos == 0L) 1.0 / 60.0 else (frameNanos - lastNanos) / 1_000_000_000.0
                lastNanos = frameNanos
                val target = latestText
                val status = latestStatus
                if (shownLen > target.length) {
                    shownLen = alignUtf16Boundary(target, target.length)
                    chat.recordRevealedLength(m.id, shownLen)
                } else if (shownLen < target.length) {
                    val next = pacer.step(
                        target = target,
                        currentLength = shownLen,
                        dtSeconds = dt,
                        draining = status != MessageStatus.STREAMING,
                    )
                    if (next != shownLen) {
                        shownLen = next
                        chat.recordRevealedLength(m.id, next)
                    }
                }
            }
        }
    }

    val safeLen = shownLen.coerceIn(0, m.text.length)
    val visibleText = if (safeLen == m.text.length) m.text else m.text.substring(0, safeLen)
    val stillActive = m.status == MessageStatus.STREAMING || safeLen < m.text.length

    Column(Modifier.fillMaxWidth()) {
        when {
            visibleText.isNotBlank() -> AssistantBubble(
                text = visibleText,
                color = bubbleColor,
                modifier = Modifier,
                streaming = true,
                showCursor = stillActive,
            )
            m.status == MessageStatus.STREAMING && m.toolCalls.isEmpty() -> TypingIndicatorBubble()
        }
        AttachmentsView(app, m.attachments)
        AssistantStatusRow(
            app = app,
            m = m,
            streaming = stillActive,
            copied = copied,
            onCopy = onCopy,
            onRetry = onRetry,
        )
    }
}

@Composable
private fun StaticAssistantMessageItem(
    app: AppController,
    m: Message,
    bubbleColor: Color,
    copied: Boolean,
    onCopy: () -> Unit,
    onRetry: (() -> Unit)?,
) {
    val streaming = m.status == MessageStatus.STREAMING
    Column(Modifier.fillMaxWidth()) {
        when {
            m.text.isNotBlank() -> AssistantBubble(
                text = m.text,
                color = bubbleColor,
                modifier = Modifier,
                streaming = false,
                showCursor = false,
            )
            streaming && m.toolCalls.isEmpty() -> TypingIndicatorBubble()
        }
        AttachmentsView(app, m.attachments)
        AssistantStatusRow(
            app = app,
            m = m,
            streaming = streaming,
            copied = copied,
            onCopy = onCopy,
            onRetry = onRetry,
        )
    }
}

@Composable
private fun AssistantStatusRow(
    app: AppController,
    m: Message,
    streaming: Boolean,
    copied: Boolean,
    onCopy: () -> Unit,
    onRetry: (() -> Unit)?,
) {
    m.approval?.let { approval ->
        val aprScope = rememberCoroutineScope()
        ApprovalCard(approval = approval) { approve ->
            aprScope.launch {
                runCatching { app.api.decideApproval(approval.id, approve) }
                    .onSuccess { app.toast = if (approve) "已允许执行" else "已拒绝" }
                    .onFailure { app.toast = it.message ?: "审批提交失败" }
            }
        }
    }
    Row(
        Modifier.padding(start = 6.dp, top = 3.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        when (m.status) {
            MessageStatus.ERROR -> Text("回复失败", color = Palette.Danger, fontSize = 12.sp)
            MessageStatus.CANCELLED -> Text("已停止", color = Palette.Muted, fontSize = 12.sp)
            MessageStatus.TIMEOUT -> Text("已超时", color = Palette.Danger, fontSize = 12.sp)
        }
        if ((m.status == MessageStatus.ERROR || m.status == MessageStatus.TIMEOUT) && onRetry != null) {
            Row(
                Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(Palette.Accent.copy(alpha = 0.12f))
                    .clickable(onClick = onRetry)
                    .padding(horizontal = 8.dp, vertical = 3.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(
                    Icons.Outlined.Refresh,
                    contentDescription = "重试",
                    tint = Palette.Accent,
                    modifier = Modifier.size(13.dp),
                )
                Spacer(Modifier.width(3.dp))
                Text(
                    "重试",
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Medium,
                    color = Palette.Accent,
                )
            }
        }
        if (!streaming && m.text.isNotBlank()) {
            val memScope = rememberCoroutineScope()
            var remembered by remember(m.id) { mutableStateOf(false) }
            Row(
                Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable(onClick = onCopy)
                    .padding(horizontal = 4.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(
                    if (copied) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                    contentDescription = "复制回复",
                    tint = if (copied) Palette.Success else Palette.Faint,
                    modifier = Modifier.size(13.dp),
                )
                Spacer(Modifier.width(3.dp))
                Text(
                    if (copied) "已复制" else "复制",
                    fontSize = 11.sp,
                    color = if (copied) Palette.Success else Palette.Faint,
                )
            }
            Row(
                Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable(enabled = !remembered) {
                        remembered = true
                        memScope.launch {
                            try {
                                val snippet = m.text.trim().take(800)
                                app.api.addMemory(m.botId, snippet)
                                app.toast = "已存入长期记忆"
                            } catch (e: ApiException) {
                                remembered = false
                                app.report(e)
                            }
                        }
                    }
                    .padding(horizontal = 4.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(
                    if (remembered) Icons.Outlined.Check else Icons.Outlined.AutoAwesome,
                    contentDescription = "存入长期记忆",
                    tint = if (remembered) Palette.Success else Palette.Faint,
                    modifier = Modifier.size(13.dp),
                )
                Spacer(Modifier.width(3.dp))
                Text(
                    if (remembered) "已记住" else "记住",
                    fontSize = 11.sp,
                    color = if (remembered) Palette.Success else Palette.Faint,
                )
            }
        }
    }
}

@Composable
private fun TypingIndicatorBubble(modifier: Modifier = Modifier) {
    val transition = rememberInfiniteTransition(label = "typing_dots")
    val phase by transition.animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 1200, easing = LinearEasing),
            repeatMode = RepeatMode.Restart,
        ),
        label = "typing_phase",
    )
    Row(
        modifier
            .clip(RoundedCornerShape(22.dp))
            .background(Palette.AssistantBubble)
            .padding(horizontal = 18.dp, vertical = 16.dp),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        repeat(3) { index ->
            val local = (phase - index * 0.16f + 1f) % 1f
            val pulse = if (local < 0.5f) {
                kotlin.math.sin(local * 2.0 * kotlin.math.PI).toFloat().coerceAtLeast(0f)
            } else 0f
            Box(
                Modifier
                    .offset(y = (-4.5f * pulse).dp)
                    .scale(0.86f + 0.24f * pulse)
                    .size(7.dp)
                    .clip(CircleShape)
                    .background(Palette.Muted.copy(alpha = 0.35f + 0.65f * pulse)),
            )
        }
    }
}

@Composable
private fun AssistantBubble(
    text: String,
    color: Color,
    modifier: Modifier,
    streaming: Boolean = false,
    showCursor: Boolean = streaming,
) {
    SelectionContainer(modifier) {
        MarkdownView(
            text = text,
            modifier = Modifier
                .clip(RoundedCornerShape(22.dp))
                .background(color)
                .padding(horizontal = 18.dp, vertical = 12.dp),
            streaming = streaming,
            showCursor = showCursor,
        )
    }
}

@Composable
private fun Bubble(text: String, color: Color, modifier: Modifier) {
    SelectionContainer(modifier) {
        Text(
            text,
            fontSize = 17.sp,
            lineHeight = 26.sp,
            color = Palette.Ink,
            modifier = Modifier
                .clip(RoundedCornerShape(22.dp))
                .background(color)
                .padding(horizontal = 18.dp, vertical = 12.dp),
        )
    }
}

@Composable
private fun InputBar(
    api: dev.icedot.shared.IcedotApi,
    chat: ChatController,
    botName: String,
    offline: Boolean,
    onPick: () -> Unit,
    onPickFile: () -> Unit,
    onToast: (String) -> Unit = {},
) {
    var attachMenu by remember { mutableStateOf(false) }
    val canSendNow = chat.canSend && !offline
    val voiceInput = rememberVoiceInput(
        onResult = { spoken ->
            val next = if (chat.input.isBlank()) spoken else "${chat.input.trimEnd()} $spoken"
            chat.updateInput(next)
        },
        onError = onToast,
    )

    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp)) {
        if (chat.pending.isNotEmpty() || chat.uploading) {
            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.padding(bottom = 8.dp)) {
                items(chat.pending, key = { it.id }) { att ->
                    val image = att.mime.startsWith("image/")
                    Box(if (image) Modifier.size(68.dp) else Modifier.height(68.dp).widthIn(max = 180.dp)) {
                        if (image) {
                            AsyncImage(
                                api.fileUrl(att), null,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.padding(top = 4.dp, end = 4.dp).fillMaxSize().clip(RoundedCornerShape(12.dp)).background(Palette.Chip),
                            )
                        } else {
                            Row(
                                Modifier.padding(top = 4.dp, end = 4.dp).fillMaxHeight().clip(RoundedCornerShape(12.dp)).background(Palette.Chip).padding(horizontal = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Icon(Icons.Outlined.Description, null, tint = Palette.Muted, modifier = Modifier.size(22.dp))
                                Spacer(Modifier.width(8.dp))
                                Column {
                                    Text(att.name, fontSize = 13.sp, color = Palette.Ink, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                    Text(sizeLabel(att.size), fontSize = 11.sp, color = Palette.Muted)
                                }
                            }
                        }
                        Box(
                            Modifier.align(Alignment.TopEnd).size(22.dp).clip(CircleShape).background(Palette.Ink).clickable { chat.removePending(att.id) },
                            contentAlignment = Alignment.Center,
                        ) { Icon(Icons.Outlined.Close, "移除", tint = Palette.OnInk, modifier = Modifier.size(14.dp)) }
                    }
                }
                if (chat.uploading) item {
                    Box(Modifier.size(68.dp).padding(top = 4.dp, end = 4.dp).clip(RoundedCornerShape(12.dp)).background(Palette.Chip), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(Modifier.size(20.dp), color = Palette.Muted, strokeWidth = 2.dp)
                    }
                }
            }
        }
        Row(
            Modifier
                .fillMaxWidth()
                .shadow(6.dp, RoundedCornerShape(28.dp), ambientColor = Color(0x22000000), spotColor = Color(0x22000000))
                .clip(RoundedCornerShape(28.dp))
                .background(Palette.Surface)
                .padding(6.dp),
            verticalAlignment = Alignment.Bottom,
        ) {
            Box {
                RoundIcon(Icons.Outlined.Add, "添加图片或文件", Palette.Chip, Palette.Ink, enabled = !chat.uploading && !offline) { attachMenu = true }
                DropdownMenu(attachMenu, onDismissRequest = { attachMenu = false }, containerColor = Palette.Surface, shape = RoundedCornerShape(20.dp)) {
                    DropdownMenuItem({ Text("图片") }, leadingIcon = { Icon(Icons.Outlined.Image, null) }, onClick = { attachMenu = false; onPick() })
                    DropdownMenuItem({ Text("文件") }, leadingIcon = { Icon(Icons.Outlined.Description, null) }, onClick = { attachMenu = false; onPickFile() })
                }
            }
            BasicTextField(
                value = chat.input,
                onValueChange = { chat.updateInput(it) },
                enabled = !offline,
                textStyle = TextStyle(fontSize = 16.sp, color = Palette.Ink),
                cursorBrush = SolidColor(Palette.Ink),
                maxLines = 6,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Default),
                keyboardActions = KeyboardActions.Default,
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 44.dp)
                    .onPreviewKeyEvent { ev ->
                        if (ev.type == KeyEventType.KeyDown &&
                            (ev.key == Key.Enter || ev.key == Key.NumPadEnter) &&
                            (ev.isMetaPressed || ev.isCtrlPressed)
                        ) {
                            if (canSendNow) chat.send()
                            true
                        } else {
                            false
                        }
                    }
                    .padding(horizontal = 12.dp, vertical = 11.dp),
                decorationBox = { inner ->
                    Box {
                        if (chat.input.isEmpty()) {
                            Text(
                                when {
                                    offline -> "设备离线，暂无法发送消息"
                                    chat.active -> "补充或修改要求…"
                                    else -> "给 $botName 发消息"
                                },
                                color = Palette.Faint,
                                fontSize = 16.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        inner()
                    }
                },
            )
            if (chat.active && !canSendNow) {
                RoundIcon(Icons.Outlined.Stop, "停止", Palette.Ink, Palette.OnInk) { chat.stop() }
            } else if (!canSendNow && !offline && voiceInput != null) {
                RoundIcon(Icons.Outlined.Mic, "语音输入", Palette.Chip, Palette.Ink) { voiceInput() }
            } else {
                RoundIcon(
                    Icons.Outlined.ArrowUpward,
                    "发送",
                    if (canSendNow) Palette.Ink else Palette.Chip,
                    if (canSendNow) Palette.OnInk else Palette.Faint,
                    enabled = canSendNow,
                ) { chat.send() }
            }
        }
    }
}

@Composable
private fun RoundIcon(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    description: String,
    background: Color,
    tint: Color,
    enabled: Boolean = true,
    onClick: () -> Unit,
) {
    Box(
        Modifier.size(44.dp).clip(CircleShape).background(background).clickable(enabled = enabled, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { Icon(icon, description, tint = tint, modifier = Modifier.size(22.dp)) }
}

@OptIn(FlowPreview::class)
@Composable
private fun ChatSearchOverlay(app: AppController, botId: String, onClose: () -> Unit, onSelect: (String) -> Unit) {
    var query by remember { mutableStateOf("") }
    val results = remember { mutableStateListOf<Message>() }
    var loading by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        snapshotFlow { query.trim() }.debounce(300).distinctUntilChanged().collect { q ->
            if (q.isEmpty()) { results.clear(); return@collect }
            loading = true
            try {
                val found = app.api.searchInBot(botId, q)
                results.clear(); results.addAll(found)
            } catch (e: ApiException) {
                app.report(e)
            } finally {
                loading = false
            }
        }
    }
    val focus = remember { androidx.compose.ui.focus.FocusRequester() }
    LaunchedEffect(Unit) { runCatching { focus.requestFocus() } }
    Column(Modifier.fillMaxSize().background(Palette.Background).imePadding().navigationBarsPadding()) {
        Row(Modifier.fillMaxWidth().padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            RoundField(
                value = query,
                onValueChange = { query = it },
                placeholder = "在聊天中查找",
                modifier = Modifier.weight(1f).then(Modifier.focusRequester(focus)),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                trailing = if (query.isNotEmpty()) {
                    {
                        IconButton(onClick = { query = "" }, modifier = Modifier.size(30.dp)) {
                            Icon(Icons.Outlined.Close, "清空", tint = Palette.Muted, modifier = Modifier.size(18.dp))
                        }
                    }
                } else null,
            )
            Spacer(Modifier.width(10.dp))
            CircleButton(Icons.Outlined.Close, "关闭", size = 46.dp, onClick = onClose)
        }
        if (loading) CircularProgressIndicator(Modifier.align(Alignment.CenterHorizontally).size(20.dp), color = Palette.Muted, strokeWidth = 2.dp)
        LazyColumn(Modifier.fillMaxSize()) {
            items(results, key = { it.id }) { m ->
                Column(Modifier.fillMaxWidth().clickable { onSelect(m.id) }.padding(horizontal = 20.dp, vertical = 12.dp)) {
                    Text(if (m.role == Role.USER) "我" else app.bot(botId)?.name ?: "智能体", fontSize = 13.sp, color = Palette.Muted)
                    Text(highlightMatches(snippet(m.text, query.trim()), query.trim()), fontSize = 16.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
            }
            if (!loading && query.isNotBlank() && results.isEmpty()) item {
                Text("没有找到相关消息", color = Palette.Muted, modifier = Modifier.padding(20.dp))
            }
        }
    }
}

/** 截取命中词附近的文字。 */
fun snippet(text: String, q: String): String {
    val flat = dev.icedot.shared.Markdown.toPlainText(text).replace('\n', ' ')
    val i = if (q.isEmpty()) -1 else flat.indexOf(q, ignoreCase = true)
    if (i <= 20) return flat
    return "…" + flat.substring(i - 16)
}

/** [text] with every case-insensitive occurrence of [q] emphasised. */
fun highlightMatches(text: String, q: String): AnnotatedString =
    androidx.compose.ui.text.buildAnnotatedString {
        append(text)
        if (q.isEmpty()) return@buildAnnotatedString
        var from = 0
        while (true) {
            val i = text.indexOf(q, from, ignoreCase = true)
            if (i < 0) break
            addStyle(
                androidx.compose.ui.text.SpanStyle(fontWeight = FontWeight.SemiBold, background = Color(0x66FFB020)),
                i, i + q.length,
            )
            from = i + q.length
        }
    }

private val quickPermissionOptions = listOf(
    "acceptEdits" to "自动接受编辑",
    "bypassPermissions" to "完全免确认",
    "default" to "默认权限",
)

/**
 * 聊天页顶部快速面板：无需离开对话即可切换本机探测到的模型、权限模式，
 * 查看工作区路径与远端设备实时 git status。
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
private fun QuickSwitcherSheet(
    app: AppController,
    bot: Bot,
    chat: ChatController,
    onOpenFullSettings: () -> Unit,
    onDismiss: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val device = app.device(bot.deviceId)
    val providerCap = device?.provider(bot.provider)
    val probedModels = providerCap?.models.orEmpty()
    var modelMenu by remember { mutableStateOf(false) }
    var showShortStatus by remember { mutableStateOf(false) }

    LaunchedEffect(bot.id, bot.isOnline) {
        if (bot.isOnline) chat.refreshGitStatus()
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = Palette.Sheet,
        dragHandle = null,
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp, vertical = 18.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            // 顶部摘要 + 完整设置入口
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                BotAvatar(bot.shape, bot.color, 42.dp)
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(bot.name, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(
                            Modifier
                                .size(7.dp)
                                .clip(CircleShape)
                                .background(if (bot.isOnline) Palette.Success else Palette.Faint),
                        )
                        Spacer(Modifier.width(6.dp))
                        Text(
                            buildList {
                                if (bot.deviceName.isNotBlank()) add(bot.deviceName)
                                add(bot.providerName)
                                add(if (bot.isOnline) "在线" else "离线")
                            }.joinToString(" · "),
                            fontSize = 12.sp,
                            color = Palette.Muted,
                        )
                    }
                }
                Row(
                    Modifier
                        .clip(RoundedCornerShape(14.dp))
                        .background(Palette.Surface)
                        .clickable(onClick = onOpenFullSettings)
                        .padding(horizontal = 12.dp, vertical = 7.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.Settings, null, tint = Palette.Ink, modifier = Modifier.size(15.dp))
                    Spacer(Modifier.width(5.dp))
                    Text("完整设置", fontSize = 12.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                }
            }

            // 模型快捷切换（严格使用本机探测到的真实模型列表）
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(Palette.Surface)
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("当前模型", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink, modifier = Modifier.weight(1f))
                    if (chat.quickUpdating) {
                        CircularProgressIndicator(Modifier.size(14.dp), color = Palette.Accent, strokeWidth = 1.8.dp)
                    } else if (device != null && device.online) {
                        Text(
                            "刷新探测",
                            fontSize = 12.sp,
                            color = Palette.Accent,
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .clickable { app.probeDevice(device.id) }
                                .padding(horizontal = 6.dp, vertical = 2.dp),
                        )
                    }
                }
                Box {
                    val curModelInfo = probedModels.firstOrNull { it.id == bot.model }
                    val displayModel = when {
                        bot.model.isBlank() -> "设备默认" + (providerCap?.defaultModel?.takeIf { it.isNotBlank() }?.let { "（${shortModelLabel(it)}）" } ?: "")
                        curModelInfo != null -> curModelInfo.displayLabel
                        else -> bot.model
                    }
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .background(Palette.Background)
                            .border(1.dp, Palette.Border, RoundedCornerShape(12.dp))
                            .clickable(enabled = !chat.quickUpdating) { modelMenu = true }
                            .padding(horizontal = 12.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(displayModel, fontSize = 14.sp, color = Palette.Ink, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                        Icon(Icons.Outlined.ExpandMore, null, tint = Palette.Muted, modifier = Modifier.size(18.dp))
                    }
                    DropdownMenu(
                        expanded = modelMenu,
                        onDismissRequest = { modelMenu = false },
                        containerColor = Palette.Surface,
                        shape = RoundedCornerShape(16.dp),
                    ) {
                        DropdownMenuItem(
                            text = {
                                Column {
                                    Text("设备默认", fontSize = 14.sp, fontWeight = if (bot.model.isBlank()) FontWeight.SemiBold else FontWeight.Normal)
                                    providerCap?.defaultModel?.takeIf { it.isNotBlank() }?.let {
                                        Text(it, fontSize = 11.sp, color = Palette.Muted)
                                    }
                                }
                            },
                            trailingIcon = if (bot.model.isBlank()) {
                                { Icon(Icons.Outlined.Check, null, tint = Palette.Accent, modifier = Modifier.size(16.dp)) }
                            } else null,
                            onClick = {
                                modelMenu = false
                                if (bot.model.isNotBlank()) chat.quickUpdate(model = "")
                            },
                        )
                        probedModels.forEach { m ->
                            val selected = bot.model == m.id
                            DropdownMenuItem(
                                text = {
                                    Column {
                                        Text(m.displayLabel, fontSize = 14.sp, fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal)
                                        if (m.description.isNotBlank()) {
                                            Text(m.description, fontSize = 11.sp, color = Palette.Muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        }
                                    }
                                },
                                trailingIcon = if (selected) {
                                    { Icon(Icons.Outlined.Check, null, tint = Palette.Accent, modifier = Modifier.size(16.dp)) }
                                } else null,
                                onClick = {
                                    modelMenu = false
                                    if (!selected) chat.quickUpdate(model = m.id)
                                },
                            )
                        }
                        if (probedModels.isEmpty()) {
                            DropdownMenuItem(
                                text = { Text("暂无已探测模型，请点右上角「刷新探测」", fontSize = 12.sp, color = Palette.Muted) },
                                enabled = false,
                                onClick = {},
                            )
                        }
                    }
                }

                // Claude Code 权限模式快捷切换
                if (bot.provider == dev.icedot.shared.ProviderId.CLAUDE) {
                    Spacer(Modifier.height(2.dp))
                    Text("权限模式", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                    val curPerm = bot.permissionMode.ifBlank { "acceptEdits" }
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        quickPermissionOptions.forEach { (id, label) ->
                            val selected = curPerm == id
                            Box(
                                Modifier
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(if (selected) Palette.Ink else Palette.Chip)
                                    .clickable(enabled = !chat.quickUpdating && !selected) {
                                        chat.quickUpdate(permissionMode = id)
                                    }
                                    .padding(horizontal = 12.dp, vertical = 7.dp),
                            ) {
                                Text(
                                    label,
                                    fontSize = 12.sp,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                    color = if (selected) Palette.OnInk else Palette.Ink,
                                )
                            }
                        }
                    }
                }
            }

            // 工作区路径 + 实时远端 Git 状态
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(Palette.Surface)
                    .padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Outlined.Folder, null, tint = Palette.Muted, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("工作区与 Git 状态", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink, modifier = Modifier.weight(1f))
                    if (bot.isOnline) {
                        if (chat.gitLoading) {
                            CircularProgressIndicator(Modifier.size(14.dp), color = Palette.Muted, strokeWidth = 1.6.dp)
                        } else {
                            Icon(
                                Icons.Outlined.Refresh,
                                "刷新 Git 状态",
                                tint = Palette.Muted,
                                modifier = Modifier
                                    .size(18.dp)
                                    .clip(CircleShape)
                                    .clickable { chat.refreshGitStatus() },
                            )
                        }
                    }
                }
                Text(
                    bot.deviceDir.ifBlank { "（设备默认主目录）" },
                    fontSize = 12.sp,
                    fontFamily = FontFamily.Monospace,
                    color = Palette.Muted,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                val gs = chat.gitStatus
                when {
                    !bot.isOnline -> Text("设备离线，无法查询实时 Git 状态", fontSize = 12.sp, color = Palette.Faint)
                    gs == null && chat.gitLoading -> Text("正在向设备查询 git status…", fontSize = 12.sp, color = Palette.Muted)
                    gs == null -> {}
                    gs.error.isNotBlank() -> Text(gs.error, fontSize = 12.sp, color = Palette.Danger)
                    !gs.isGit -> Text("当前目录不是 Git 仓库", fontSize = 12.sp, color = Palette.Muted)
                    else -> {
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            if (gs.branch.isNotBlank()) {
                                GitBadge("分支 ${gs.branch}", Palette.Accent)
                            }
                            if (gs.ahead > 0) GitBadge("↑${gs.ahead}", Palette.Success)
                            if (gs.behind > 0) GitBadge("↓${gs.behind}", Palette.Warning)
                            if (gs.dirtyCount == 0) {
                                GitBadge("工作区干净", Palette.Success)
                            } else {
                                if (gs.staged > 0) GitBadge("已暂存 ${gs.staged}", Palette.Success)
                                if (gs.modified > 0) GitBadge("已修改 ${gs.modified}", Palette.Warning)
                                if (gs.untracked > 0) GitBadge("未跟踪 ${gs.untracked}", Palette.Muted)
                            }
                        }
                        if (gs.shortStatus.isNotBlank()) {
                            Text(
                                if (showShortStatus) "收起变更文件列表 ▲" else "查看变更文件列表 ▼",
                                fontSize = 12.sp,
                                color = Palette.Accent,
                                modifier = Modifier.clickable { showShortStatus = !showShortStatus },
                            )
                            if (showShortStatus) {
                                SelectionContainer {
                                    Text(
                                        gs.shortStatus,
                                        fontSize = 11.sp,
                                        lineHeight = 16.sp,
                                        fontFamily = FontFamily.Monospace,
                                        color = Palette.Ink,
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .heightIn(max = 160.dp)
                                            .clip(RoundedCornerShape(10.dp))
                                            .background(Palette.CodeBg)
                                            .verticalScroll(rememberScrollState())
                                            .padding(10.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun GitBadge(text: String, color: Color) {
    Box(
        Modifier
            .clip(RoundedCornerShape(8.dp))
            .background(color.copy(alpha = 0.12f))
            .padding(horizontal = 8.dp, vertical = 4.dp),
    ) {
        Text(text, fontSize = 11.sp, fontWeight = FontWeight.Medium, color = color)
    }
}

/**
 * 单智能体多会话（Threads）切换面板：支持新建话题、切换上下文、重命名与删除。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SessionsSheet(
    chat: ChatController,
    onDismiss: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var renaming by remember { mutableStateOf<BotSession?>(null) }
    var renameText by remember { mutableStateOf("") }
    var deleting by remember { mutableStateOf<BotSession?>(null) }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = Palette.Sheet,
        dragHandle = null,
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 18.dp),
        ) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Text("会话话题", fontSize = 18.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink, modifier = Modifier.weight(1f))
                Row(
                    Modifier
                        .clip(RoundedCornerShape(14.dp))
                        .background(Palette.Ink)
                        .clickable {
                            chat.createSession()
                            onDismiss()
                        }
                        .padding(horizontal = 12.dp, vertical = 7.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.Add, null, tint = Palette.OnInk, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("新建会话", fontSize = 13.sp, fontWeight = FontWeight.Medium, color = Palette.OnInk)
                }
            }
            Spacer(Modifier.height(12.dp))
            if (chat.sessionsLoading && chat.sessions.isEmpty()) {
                Box(Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(Modifier.size(22.dp), color = Palette.Ink, strokeWidth = 2.dp)
                }
            } else if (chat.sessions.isEmpty()) {
                Text("暂无历史会话，点击右上角「新建会话」开始新话题", fontSize = 13.sp, color = Palette.Muted, modifier = Modifier.padding(vertical = 16.dp))
            } else {
                LazyColumn(
                    Modifier.fillMaxWidth().heightIn(max = 380.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    items(chat.sessions, key = { it.id }) { session ->
                        val active = session.id == chat.activeSessionId
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(16.dp))
                                .background(Palette.Surface)
                                .then(if (active) Modifier.border(1.5.dp, Palette.Accent, RoundedCornerShape(16.dp)) else Modifier)
                                .clickable {
                                    chat.switchSession(session.id)
                                    onDismiss()
                                }
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(Modifier.weight(1f)) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        session.title.ifBlank { "默认会话" },
                                        fontSize = 15.sp,
                                        fontWeight = if (active) FontWeight.SemiBold else FontWeight.Medium,
                                        color = Palette.Ink,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false),
                                    )
                                    if (active) {
                                        Spacer(Modifier.width(6.dp))
                                        Text(
                                            "当前",
                                            fontSize = 10.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = Palette.Accent,
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(6.dp))
                                                .background(Palette.Accent.copy(alpha = 0.12f))
                                                .padding(horizontal = 6.dp, vertical = 2.dp),
                                        )
                                    }
                                }
                                Spacer(Modifier.height(3.dp))
                                val meta = buildList {
                                    add("${session.messageCount} 条消息")
                                    val t = relativeTimeLabel(session.updatedAt.ifBlank { session.createdAt })
                                    if (t.isNotBlank()) add(t)
                                }.joinToString(" · ")
                                Text(meta, fontSize = 12.sp, color = Palette.Muted)
                            }
                            IconButton(
                                onClick = {
                                    renaming = session
                                    renameText = session.title
                                },
                                modifier = Modifier.size(32.dp),
                            ) {
                                Icon(Icons.Outlined.Edit, "重命名", tint = Palette.Muted, modifier = Modifier.size(16.dp))
                            }
                            if (chat.sessions.size > 1) {
                                IconButton(
                                    onClick = { deleting = session },
                                    modifier = Modifier.size(32.dp),
                                ) {
                                    Icon(Icons.Outlined.Delete, "删除会话", tint = Palette.Danger.copy(alpha = 0.8f), modifier = Modifier.size(16.dp))
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    renaming?.let { target ->
        AlertDialog(
            onDismissRequest = { renaming = null },
            title = { Text("重命名会话") },
            text = {
                RoundField(
                    value = renameText,
                    onValueChange = { renameText = it },
                    placeholder = "输入会话名称",
                    singleLine = true,
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        chat.renameSession(target.id, renameText)
                        renaming = null
                    },
                    enabled = renameText.isNotBlank(),
                ) { Text("保存", color = Palette.Accent) }
            },
            dismissButton = {
                TextButton(onClick = { renaming = null }) { Text("取消", color = Palette.Ink) }
            },
            containerColor = Palette.Surface,
        )
    }

    deleting?.let { target ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("删除会话「${target.title.ifBlank { "默认会话" }}」？") },
            text = { Text("该会话中的所有聊天记录都会被删除，无法恢复。") },
            confirmButton = {
                TextButton(
                    onClick = {
                        chat.deleteSession(target.id)
                        deleting = null
                    },
                ) { Text("删除", color = Palette.Danger) }
            },
            dismissButton = {
                TextButton(onClick = { deleting = null }) { Text("取消", color = Palette.Ink) }
            },
            containerColor = Palette.Surface,
        )
    }
}

internal fun LazyListState.distanceToBottomPx(): Int {
    val info = layoutInfo
    val total = info.totalItemsCount
    if (total == 0 || !canScrollForward) return 0
    val lastVisible = info.visibleItemsInfo.lastOrNull() ?: return 0
    if (lastVisible.index < total - 1) return Int.MAX_VALUE
    val contentEnd = info.viewportEndOffset - info.afterContentPadding
    return (lastVisible.offset + lastVisible.size - contentEnd).coerceAtLeast(1)
}
