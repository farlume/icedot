package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.key
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.AddToPhotos
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.Bot
import kotlinx.coroutines.delay

@Composable
@OptIn(ExperimentalLayoutApi::class)
fun HomeScreen(app: AppController) {
    var creating by remember { mutableStateOf(false) }
    var showApps by remember { mutableStateOf(false) }
    var menu by remember { mutableStateOf(false) }

    // 首页可见时定期静默刷新，用于更新未读与回复中状态。
    LaunchedEffect(Unit) {
        app.refreshBots(silent = app.bots.isNotEmpty())
        while (true) {
            delay(8_000)
            app.refreshBots(silent = true)
        }
    }

    Box(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
        // Bots are centred like a contact shelf; an incomplete last row stays
        // centred too. A user has a handful of bots, so no lazy grid is needed.
        FlowRow(
            Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(start = 16.dp, end = 16.dp, top = 120.dp, bottom = 120.dp),
            horizontalArrangement = Arrangement.spacedBy(4.dp, Alignment.CenterHorizontally),
            verticalArrangement = Arrangement.spacedBy(20.dp),
        ) {
            app.bots.forEach { bot ->
                key(bot.id) {
                    Box(Modifier.width(116.dp), contentAlignment = Alignment.TopCenter) {
                        BotTile(bot) { app.open(Screen.Chat(bot.id)) }
                    }
                }
            }
        }
        if (app.bots.isEmpty() && app.botsLoading) {
            CircularProgressIndicator(Modifier.align(Alignment.Center), color = Palette.Ink, strokeWidth = 2.dp)
        }

        // 顶部：用户头像 + 新建
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box {
                UserBadge(app.user?.label ?: "?") { menu = true }
                DropdownMenu(expanded = menu, onDismissRequest = { menu = false }, containerColor = Palette.Surface) {
                    DropdownMenuItem(
                        text = { Text(app.user?.let { "${it.label}（@${it.username}）" } ?: "未登录", color = Palette.Muted) },
                        onClick = {},
                        enabled = false,
                    )
                    DropdownMenuItem(
                        text = { Text("退出登录") },
                        leadingIcon = { Icon(Icons.AutoMirrored.Filled.Logout, null) },
                        onClick = { menu = false; app.logout() },
                    )
                }
            }
            Spacer(Modifier.weight(1f))
            CircleButton(Icons.Outlined.Add, "创建 Bot") { creating = true }
        }

        // 底部：连接应用 + 搜索
        Row(
            Modifier.align(Alignment.BottomCenter).fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            CircleButton(Icons.Outlined.AddToPhotos, "技能与应用") { showApps = true }
            Spacer(Modifier.width(12.dp))
            SearchPill(Modifier.weight(1f)) { app.open(Screen.Search) }
        }
    }

    if (creating) {
        BotEditorSheet(app, editing = null, onDismiss = { creating = false }) { bot ->
            creating = false
            app.open(Screen.Chat(bot.id))
        }
    }
    if (showApps) AppsSheet(app) { showApps = false }
}

@Composable
private fun BotTile(bot: Bot, onClick: () -> Unit) {
    Column(
        Modifier.clip(RoundedCornerShape(20.dp)).clickable(onClick = onClick).padding(8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        BotAvatar(bot.shape, bot.color, 92.dp, starred = bot.isDefault)
        Spacer(Modifier.height(10.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(bot.name, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
            if (bot.unread) {
                Spacer(Modifier.width(6.dp))
                Box(Modifier.size(10.dp).background(Palette.Accent, CircleShape))
            }
        }
        if (bot.busy) Text("回复中…", fontSize = 12.sp, color = Palette.Muted)
    }
}

@Composable
fun UserBadge(name: String, onClick: () -> Unit) {
    Box(
        Modifier
            .size(52.dp)
            .shadow(6.dp, CircleShape, ambientColor = Color(0x22000000), spotColor = Color(0x22000000))
            .background(Color.White, CircleShape)
            .padding(3.dp)
            .clip(CircleShape)
            .background(Color(0xFF64A33A))
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Text(name.trim().take(1).uppercase(), color = Color.White, fontSize = 22.sp)
    }
}

@Composable
private fun SearchPill(modifier: Modifier, onClick: () -> Unit) {
    Row(
        modifier
            .height(52.dp)
            .shadow(6.dp, RoundedCornerShape(26.dp), ambientColor = Color(0x22000000), spotColor = Color(0x22000000))
            .clip(RoundedCornerShape(26.dp))
            .background(Palette.Surface)
            .clickable(onClick = onClick)
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Outlined.Search, null, tint = Palette.Ink)
        Spacer(Modifier.width(10.dp))
        Text("搜索", color = Palette.Faint, fontSize = 17.sp)
    }
}
