package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.MoreHoriz
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Stop
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.compose.AsyncImage
import androidx.compose.ui.layout.ContentScale
import dev.icedot.shared.ApiException
import dev.icedot.shared.Bot
import dev.icedot.shared.Message
import dev.icedot.shared.MessageStatus
import dev.icedot.shared.Role
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import kotlinx.coroutines.FlowPreview
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch

@Composable
fun ChatScreen(app: AppController, screen: Screen.Chat) {
    val scope = rememberCoroutineScope()
    val chat = remember(screen.botId) { ChatController(app, screen.botId, scope).also { it.start() } }
    var bot by remember(screen.botId) { mutableStateOf(app.bot(screen.botId)) }
    LaunchedEffect(screen.botId) {
        app.loadSkills() // titles for "使用技能 · …" chips
        if (bot == null) {
            try {
                bot = app.api.bot(screen.botId).also { app.upsertBot(it) }
            } catch (e: ApiException) {
                app.report(e)
            }
        }
    }
    // 编辑后同步列表里的最新资料
    val latest = app.bot(screen.botId)
    if (latest != null && latest != bot) bot = latest

    var menu by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }
    var searching by remember { mutableStateOf(false) }
    var showTasks by remember { mutableStateOf(false) }
    var highlight by remember { mutableStateOf<String?>(null) }
    // While jumping to a message, the follow-the-latest behaviour must not pull
    // the list back to the bottom.
    var focusing by remember { mutableStateOf(screen.focusMessageId != null) }
    val listState = rememberLazyListState()
    val pick = rememberImagePicker { chat.upload(it) }

    PlatformBackHandler(enabled = searching) { searching = false }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { chat.resume() }

    // reverseLayout：index 0 是最新消息。滚到顶部附近时加载更早的消息。
    // A turn's tool calls fold into one timeline between the question and the answer.
    val items by remember(chat) { derivedStateOf { groupTimeline(chat.messages).asReversed() } }

    LaunchedEffect(chat) {
        snapshotFlow { listState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0 }
            .distinctUntilChanged()
            .collect { last -> if (last >= items.size - 3) chat.loadOlder() }
    }

    suspend fun focus(messageId: String) {
        focusing = true
        try {
            if (!chat.ensureLoaded(messageId)) {
                app.toast = "这条消息太早了，没能定位到"
                return
            }
            val idx = items.indexOfFirst { item ->
                when (item) {
                    is ChatItem.Msg -> item.message.id == messageId
                    is ChatItem.Steps -> item.messages.any { it.id == messageId }
                }
            }
            if (idx >= 0) {
                listState.scrollToItem(idx)
                // reverseLayout aligns the item's bottom edge; for a message taller
                // than the viewport, scroll further so its beginning is visible.
                val info = listState.layoutInfo
                val item = info.visibleItemsInfo.firstOrNull { it.index == idx }
                val viewport = info.viewportEndOffset - info.viewportStartOffset
                if (item != null && item.size > viewport) listState.scrollBy((item.size - viewport + 48).toFloat())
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

    // 新消息到达且用户在底部附近时跟随到底部
    LaunchedEffect(chat) {
        snapshotFlow { chat.messages.lastOrNull()?.let { it.id to it.text.length } }
            .collect { if (!focusing && listState.firstVisibleItemIndex <= 1) listState.scrollToItem(0) }
    }

    Box(Modifier.fillMaxSize().statusBarsPadding()) {
        Column(Modifier.fillMaxSize().imePadding().navigationBarsPadding()) {
            Spacer(Modifier.height(76.dp))
            Box(Modifier.weight(1f).fillMaxWidth()) {
                LazyColumn(
                    state = listState,
                    reverseLayout = true,
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    items(items, key = { it.key }) { item ->
                        when (item) {
                            is ChatItem.Msg -> MessageItem(app, item.message, highlighted = item.message.id == highlight)
                            is ChatItem.Steps -> StepsTimeline(app, chat, item)
                        }
                    }
                    if (chat.loadingOlder) item(key = "older") {
                        Box(Modifier.fillMaxWidth().padding(8.dp), contentAlignment = Alignment.Center) {
                            CircularProgressIndicator(Modifier.size(20.dp), color = Palette.Muted, strokeWidth = 2.dp)
                        }
                    }
                }
                if (chat.loading) {
                    CircularProgressIndicator(Modifier.align(Alignment.Center), color = Palette.Ink, strokeWidth = 2.dp)
                } else if (chat.messages.isEmpty()) {
                    bot?.let { b ->
                        Column(Modifier.align(Alignment.Center), horizontalAlignment = Alignment.CenterHorizontally) {
                            BotAvatar(b.shape, b.color, 88.dp)
                            Spacer(Modifier.height(12.dp))
                            Text("和 ${b.name} 的对话会一直保留在这里", color = Palette.Muted, fontSize = 14.sp)
                        }
                    }
                }
            }
            InputBar(app.api, chat, bot?.name ?: "Bot", onPick = pick)
        }

        // 顶部栏
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            CircleButton(Icons.AutoMirrored.Outlined.ArrowBack, "返回") { app.back() }
            Spacer(Modifier.width(10.dp))
            bot?.let { b ->
                Row(
                    Modifier
                        .weight(1f, fill = false)
                        .height(52.dp)
                        .shadow(6.dp, RoundedCornerShape(26.dp), ambientColor = Color(0x22000000), spotColor = Color(0x22000000))
                        .clip(RoundedCornerShape(26.dp))
                        .background(Palette.Surface)
                        .clickable { editing = true }
                        .padding(start = 10.dp, end = 18.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    BotAvatar(b.shape, b.color, 34.dp)
                    Spacer(Modifier.width(10.dp))
                    Text(b.name, fontSize = 18.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
            Spacer(Modifier.weight(0.01f).widthIn(min = 10.dp))
            Box {
                CircleButton(Icons.Outlined.MoreHoriz, "更多") { menu = true }
                DropdownMenu(menu, onDismissRequest = { menu = false }, containerColor = Palette.Surface, shape = RoundedCornerShape(20.dp)) {
                    DropdownMenuItem({ Text("查看资料") }, leadingIcon = { Icon(Icons.Outlined.Person, null) }, onClick = { menu = false; editing = true })
                    DropdownMenuItem({ Text("在聊天中查找") }, leadingIcon = { Icon(Icons.Outlined.Search, null) }, onClick = { menu = false; searching = true })
                    DropdownMenuItem({ Text("任务") }, leadingIcon = { Icon(Icons.Outlined.Schedule, null) }, onClick = { menu = false; showTasks = true })
                    if (bot?.isDefault == false) {
                        DropdownMenuItem(
                            { Text("删除 Bot", color = Palette.Danger) },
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

    if (showTasks) {
        TasksSheet(app, screen.botId) { showTasks = false }
    }
    val b = bot
    if (editing && b != null) {
        BotEditorSheet(app, editing = b, onDismiss = { editing = false }) { editing = false; bot = it }
    }
    if (confirmDelete && b != null) {
        AlertDialog(
            onDismissRequest = { confirmDelete = false },
            title = { Text("删除 ${b.name}？") },
            text = { Text("它和你的全部对话都会被删除，无法恢复。") },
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
private fun MessageItem(app: AppController, m: Message, highlighted: Boolean) {
    val bg = if (highlighted) Color(0xFFFFF1C2) else null
    when (m.role) {
        Role.USER -> Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.End) {
            if (m.text.isNotBlank()) {
                Bubble(m.text, bg ?: Palette.UserBubble, Modifier.padding(start = 48.dp))
            }
            AttachmentsView(app, m.attachments, alignEnd = true)
        }
        Role.TOOL -> AttachmentsView(app, m.attachments) // results normally live inside a timeline
        else -> Column(Modifier.fillMaxWidth()) {
            val streaming = m.status == MessageStatus.STREAMING
            when {
                m.text.isNotBlank() -> AssistantBubble(
                    m.text + if (streaming) " ▍" else "",
                    bg ?: Palette.AssistantBubble,
                    Modifier,
                )
                streaming && m.toolCalls.isEmpty() -> Bubble("…", Palette.AssistantBubble, Modifier)
            }
            AttachmentsView(app, m.attachments)
            when (m.status) {
                MessageStatus.ERROR -> Text("回复失败", color = Palette.Danger, fontSize = 12.sp, modifier = Modifier.padding(start = 8.dp, top = 4.dp))
                MessageStatus.CANCELLED -> Text("已停止", color = Palette.Muted, fontSize = 12.sp, modifier = Modifier.padding(start = 8.dp, top = 4.dp))
                MessageStatus.TIMEOUT -> Text("已超时", color = Palette.Danger, fontSize = 12.sp, modifier = Modifier.padding(start = 8.dp, top = 4.dp))
            }
        }
    }
}

/** Bot replies render Markdown (headings, lists, code, tables, links). */
@Composable
private fun AssistantBubble(text: String, color: Color, modifier: Modifier) {
    SelectionContainer(modifier) {
        MarkdownView(
            text,
            Modifier
                .clip(RoundedCornerShape(22.dp))
                .background(color)
                .padding(horizontal = 18.dp, vertical = 12.dp),
        )
    }
}

/** The user's own words are shown verbatim. */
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
private fun InputBar(api: dev.icedot.shared.IcedotApi, chat: ChatController, botName: String, onPick: () -> Unit) {
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp)) {
        if (chat.pending.isNotEmpty() || chat.uploading) {
            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.padding(bottom = 8.dp)) {
                items(chat.pending, key = { it.id }) { att ->
                    Box(Modifier.size(68.dp)) {
                        AsyncImage(
                            api.fileUrl(att), null,
                            contentScale = ContentScale.Crop,
                            modifier = Modifier.padding(top = 4.dp, end = 4.dp).fillMaxSize().clip(RoundedCornerShape(12.dp)).background(Palette.Chip),
                        )
                        Box(
                            Modifier.align(Alignment.TopEnd).size(22.dp).clip(CircleShape).background(Palette.Ink).clickable { chat.removePending(att.id) },
                            contentAlignment = Alignment.Center,
                        ) { Icon(Icons.Outlined.Close, "移除", tint = Color.White, modifier = Modifier.size(14.dp)) }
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
            RoundIcon(Icons.Outlined.Add, "添加图片", Palette.Chip, Palette.Ink, enabled = !chat.uploading && !chat.active, onClick = onPick)
            BasicTextField(
                value = chat.input,
                onValueChange = { chat.input = it },
                textStyle = TextStyle(fontSize = 17.sp, color = Palette.Ink),
                cursorBrush = SolidColor(Palette.Ink),
                maxLines = 6,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Default),
                keyboardActions = KeyboardActions.Default,
                modifier = Modifier.weight(1f).heightIn(min = 44.dp).padding(horizontal = 12.dp, vertical = 11.dp),
                decorationBox = { inner ->
                    Box {
                        if (chat.input.isEmpty()) Text("向 $botName 提问", color = Palette.Faint, fontSize = 17.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        inner()
                    }
                },
            )
            if (chat.active) {
                RoundIcon(Icons.Outlined.Stop, "停止", Palette.Ink, Color.White) { chat.stop() }
            } else {
                RoundIcon(Icons.Outlined.ArrowUpward, "发送", if (chat.canSend) Palette.Ink else Palette.Chip, if (chat.canSend) Color.White else Palette.Faint, enabled = chat.canSend) { chat.send() }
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
                query, { query = it }, "在聊天中查找",
                modifier = Modifier.weight(1f).then(Modifier.focusRequester(focus)),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            )
            Spacer(Modifier.width(10.dp))
            CircleButton(Icons.Outlined.Close, "关闭", onClick = onClose)
        }
        if (loading) CircularProgressIndicator(Modifier.align(Alignment.CenterHorizontally).size(20.dp), color = Palette.Muted, strokeWidth = 2.dp)
        LazyColumn(Modifier.fillMaxSize()) {
            items(results, key = { it.id }) { m ->
                Column(Modifier.fillMaxWidth().clickable { onSelect(m.id) }.padding(horizontal = 20.dp, vertical = 12.dp)) {
                    Text(if (m.role == Role.USER) "我" else app.bot(botId)?.name ?: "Bot", fontSize = 13.sp, color = Palette.Muted)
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
fun highlightMatches(text: String, q: String): androidx.compose.ui.text.AnnotatedString =
    androidx.compose.ui.text.buildAnnotatedString {
        append(text)
        if (q.isEmpty()) return@buildAnnotatedString
        var from = 0
        while (true) {
            val i = text.indexOf(q, from, ignoreCase = true)
            if (i < 0) break
            addStyle(
                androidx.compose.ui.text.SpanStyle(fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold, background = Color(0xFFFFE9A8)),
                i, i + q.length,
            )
            from = i + q.length
        }
    }
