package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.ApiException
import dev.icedot.shared.Bot
import dev.icedot.shared.Role
import dev.icedot.shared.SearchResponse
import kotlinx.coroutines.FlowPreview
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.distinctUntilChanged

private enum class SearchTab(val label: String) { All("全部"), Messages("消息"), Bots("Bot") }

@OptIn(FlowPreview::class)
@Composable
fun SearchScreen(app: AppController) {
    var tab by remember { mutableStateOf(SearchTab.All) }
    var query by remember { mutableStateOf("") }
    var result by remember { mutableStateOf<SearchResponse?>(null) }
    var loading by remember { mutableStateOf(false) }
    val focus = remember { FocusRequester() }

    LaunchedEffect(Unit) {
        runCatching { focus.requestFocus() }
        snapshotFlow { query.trim() }.debounce(300).distinctUntilChanged().collect { q ->
            if (q.isEmpty()) { result = null; return@collect }
            loading = true
            try {
                result = app.api.search(q)
            } catch (e: ApiException) {
                app.report(e)
            } finally {
                loading = false
            }
        }
    }

    // 无关键词时列出全部 bot
    val bots: List<Bot> = result?.bots ?: app.bots
    val messages = result?.messages.orEmpty()

    Column(Modifier.fillMaxSize().statusBarsPadding().imePadding().navigationBarsPadding()) {
        Row(
            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            SearchTab.entries.forEach { t ->
                val selected = t == tab
                Text(
                    t.label,
                    color = if (selected) Color.White else Palette.Ink,
                    fontSize = 16.sp,
                    modifier = Modifier
                        .clip(RoundedCornerShape(22.dp))
                        .background(if (selected) Palette.Ink else Palette.Chip)
                        .clickable { tab = t }
                        .padding(horizontal = 20.dp, vertical = 10.dp),
                )
            }
        }
        Box(Modifier.weight(1f).fillMaxWidth()) {
            LazyColumn(Modifier.fillMaxSize()) {
                if (tab != SearchTab.Messages) {
                    items(bots, key = { "b" + it.id }) { b ->
                        Row(
                            Modifier.fillMaxWidth().clickable { app.back(); app.open(Screen.Chat(b.id)) }.padding(horizontal = 20.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            BotAvatar(b.shape, b.color, 52.dp)
                            Spacer(Modifier.width(16.dp))
                            Text(highlightMatches(b.name, query.trim()), fontSize = 19.sp, modifier = Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text("Bot", color = Palette.Faint, fontSize = 15.sp)
                        }
                    }
                }
                if (tab != SearchTab.Bots) {
                    items(messages, key = { "m" + it.id }) { m ->
                        val b = app.bot(m.botId)
                        Row(
                            Modifier.fillMaxWidth().clickable { app.back(); app.open(Screen.Chat(m.botId, focusMessageId = m.id)) }
                                .padding(horizontal = 20.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            BotAvatar(b?.shape ?: "round", b?.color ?: "#7A7A7A", 40.dp)
                            Spacer(Modifier.width(14.dp))
                            Column(Modifier.weight(1f)) {
                                Text(
                                    (b?.name ?: "Bot") + if (m.role == Role.USER) " · 我" else "",
                                    fontSize = 13.sp, color = Palette.Muted,
                                )
                                Text(highlightMatches(snippet(m.text, query.trim()), query.trim()), fontSize = 16.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                            }
                        }
                    }
                }
                val empty = when (tab) {
                    SearchTab.All -> bots.isEmpty() && messages.isEmpty()
                    SearchTab.Messages -> messages.isEmpty()
                    SearchTab.Bots -> bots.isEmpty()
                }
                if (empty && !loading) item {
                    Text(
                        if (query.isBlank()) "输入关键词搜索消息" else "没有找到相关内容",
                        color = Palette.Muted, modifier = Modifier.padding(24.dp),
                    )
                }
            }
            if (loading) CircularProgressIndicator(Modifier.align(Alignment.TopCenter).padding(12.dp), color = Palette.Muted, strokeWidth = 2.dp)
        }
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            RoundField(
                query, { query = it }, "搜索",
                modifier = Modifier.weight(1f).focusRequester(focus),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            )
            Spacer(Modifier.width(12.dp))
            CircleButton(Icons.Outlined.Close, "关闭") { app.back() }
        }
    }
}
