package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.SmartToy
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.Bot
import dev.icedot.shared.SetupStatus
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun HomeScreen(
    app: AppController,
    splitMode: Boolean = false,
    selectedBotId: String? = null,
) {
    var showPairing by remember { mutableStateOf(false) }

    // 实时 SSE 已连接时仅 45s 兜底同步；断线时退回 8s 静默轮询。
    LaunchedEffect(Unit) {
        app.refreshAll(silent = app.bots.isNotEmpty() || app.devices.isNotEmpty())
        while (true) {
            delay(if (app.eventsConnected) 45_000 else 8_000)
            app.refreshAll(silent = true)
        }
    }

    // 如果当前筛选的设备已被移除，自动回退到全部
    LaunchedEffect(app.devices.size) {
        val f = app.selectedDeviceFilter
        if (f != null && app.devices.isNotEmpty() && app.devices.none { it.id == f }) {
            app.selectedDeviceFilter = null
        }
    }

    Box(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
        when (app.homeTab) {
            HomeTab.Agents -> AgentsTabContent(
                app = app,
                selectedDeviceId = app.selectedDeviceFilter,
                selectedBotId = selectedBotId,
                splitMode = splitMode,
                onSelectDevice = { app.selectedDeviceFilter = it },
                onAddDevice = {
                    app.homeTab = HomeTab.Me
                    showPairing = true
                },
                onCreateAgent = {
                    app.openDetail(Screen.AgentEditor(botId = null, initialDeviceId = app.selectedDeviceFilter), splitMode = splitMode)
                },
            )
            HomeTab.Me -> MeTabContent(
                app = app,
                onOpenPairing = { showPairing = true },
                contentPadding = PaddingValues(top = 74.dp, bottom = 104.dp),
            )
        }

        // 顶部柔和渐变蒙层 + 标题栏
        TopFadeScrim(Modifier.align(Alignment.TopCenter), height = 82.dp)
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                if (app.homeTab == HomeTab.Agents) "Ice" else "我的",
                fontSize = 26.sp,
                fontWeight = FontWeight.Bold,
                color = Palette.Ink,
                modifier = Modifier.padding(start = 4.dp),
            )
            Spacer(Modifier.weight(1f))
            if (app.homeTab == HomeTab.Agents) {
                CircleButton(Icons.Outlined.Search, "搜索", size = 46.dp) {
                    app.openDetail(Screen.Search, splitMode = splitMode)
                }
                Spacer(Modifier.width(10.dp))
                CircleButton(Icons.Outlined.Add, "创建智能体", size = 46.dp, background = Palette.Ink, tint = Palette.OnInk) {
                    app.openDetail(Screen.AgentEditor(botId = null, initialDeviceId = app.selectedDeviceFilter), splitMode = splitMode)
                }
            }
        }

        // 底部柔和渐变蒙层 + 悬浮双 Tab 胶囊导航栏
        BottomFadeScrim(Modifier.align(Alignment.BottomCenter), height = 96.dp)
        BottomTabBar(
            current = app.homeTab,
            onlineDeviceCount = app.devices.count { it.online },
            onSelect = { app.homeTab = it },
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .padding(horizontal = 24.dp, vertical = 14.dp),
        )
    }

    if (showPairing) {
        DevicePairingSheet(app, onDismiss = { showPairing = false })
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun AgentsTabContent(
    app: AppController,
    selectedDeviceId: String?,
    selectedBotId: String? = null,
    splitMode: Boolean = false,
    onSelectDevice: (String?) -> Unit,
    onAddDevice: () -> Unit,
    onCreateAgent: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var refreshing by remember { mutableStateOf(false) }

    val visibleBots = remember(app.bots.toList(), selectedDeviceId) {
        if (selectedDeviceId == null) app.bots.toList()
        else app.bots.filter { it.deviceId == selectedDeviceId }
    }

    PullToRefreshBox(
        isRefreshing = refreshing,
        onRefresh = {
            refreshing = true
            app.refreshAll(silent = true)
            scope.launch {
                delay(600)
                refreshing = false
            }
        },
        modifier = Modifier.fillMaxSize(),
    ) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 74.dp, bottom = 104.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            // 多台设备或已激活筛选时展示设备筛选条，单台设备不占冗余高度
            if (app.devices.size > 1 || selectedDeviceId != null) {
                item(key = "device_filter") {
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState())
                            .padding(bottom = 4.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        FilterChipItem(
                            label = "全部 (${app.bots.size})",
                            selected = selectedDeviceId == null,
                            onlineDot = null,
                            onClick = { onSelectDevice(null) },
                        )
                        app.devices.forEach { d ->
                            val count = app.bots.count { it.deviceId == d.id }
                            FilterChipItem(
                                label = if (count > 0) "${d.name} ($count)" else d.name,
                                selected = selectedDeviceId == d.id,
                                onlineDot = d.online,
                                onClick = { onSelectDevice(if (selectedDeviceId == d.id) null else d.id) },
                            )
                        }
                    }
                }
            }

            if (app.bots.isEmpty() && app.botsLoading) {
                item(key = "loading") {
                    Box(Modifier.fillMaxWidth().padding(48.dp), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(color = Palette.Ink, strokeWidth = 2.dp)
                    }
                }
            } else if (visibleBots.isEmpty()) {
                item(key = "empty") {
                    EmptyAgentsCard(
                        hasDevices = app.devices.isNotEmpty(),
                        filtered = selectedDeviceId != null,
                        onAddDevice = onAddDevice,
                        onCreateAgent = onCreateAgent,
                    )
                }
            } else {
                items(visibleBots, key = { it.id }) { bot ->
                    AgentCard(
                        bot = bot,
                        selected = splitMode && bot.id == selectedBotId,
                        onClick = { app.openDetail(Screen.Chat(bot.id), splitMode = splitMode) },
                    )
                }
            }
        }
    }
}

@Composable
private fun FilterChipItem(label: String, selected: Boolean, onlineDot: Boolean?, onClick: () -> Unit) {
    Row(
        Modifier
            .clip(RoundedCornerShape(18.dp))
            .background(if (selected) Palette.Ink else Palette.Surface)
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (onlineDot != null) {
            Box(
                Modifier
                    .size(7.dp)
                    .clip(CircleShape)
                    .background(if (onlineDot) Palette.Success else Palette.Faint),
            )
            Spacer(Modifier.width(6.dp))
        }
        Text(
            label,
            fontSize = 13.sp,
            fontWeight = if (selected) FontWeight.Medium else FontWeight.Normal,
            color = if (selected) Palette.OnInk else Palette.Ink,
        )
    }
}

@Composable
private fun AgentCard(bot: Bot, selected: Boolean = false, onClick: () -> Unit) {
    val timeLabel = remember(bot.lastMessageAt) { relativeTimeLabel(bot.lastMessageAt) }
    val dirName = remember(bot.deviceDir) {
        bot.deviceDir.trimEnd('/').substringAfterLast('/')
    }
    val modelShort = remember(bot.model) { shortModelLabel(bot.model) }

    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(22.dp))
            .background(Palette.Surface)
            .then(if (selected) Modifier.border(1.5.dp, Palette.Accent, RoundedCornerShape(22.dp)) else Modifier)
            .clickable(onClick = onClick)
            .padding(14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box {
            BotAvatar(bot.shape, bot.color, 52.dp)
            Box(
                Modifier
                    .align(Alignment.BottomEnd)
                    .size(14.dp)
                    .clip(CircleShape)
                    .background(Palette.Surface)
                    .padding(2.dp)
                    .clip(CircleShape)
                    .background(if (bot.isOnline) Palette.Success else Palette.Faint),
            )
        }
        Spacer(Modifier.width(13.dp))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    bot.name,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = Palette.Ink,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
                Spacer(Modifier.width(7.dp))
                StatusChip(bot.providerName, Palette.Accent)
                Spacer(Modifier.weight(1f))
                if (timeLabel.isNotBlank()) {
                    Text(timeLabel, fontSize = 11.sp, color = Palette.Faint)
                }
                if (bot.unread) {
                    Spacer(Modifier.width(6.dp))
                    Box(Modifier.size(8.dp).clip(CircleShape).background(Palette.Accent))
                }
            }

            Spacer(Modifier.height(4.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                val meta = buildList {
                    if (bot.deviceName.isNotBlank()) add(bot.deviceName)
                    if (modelShort.isNotBlank()) add(modelShort)
                }.joinToString(" · ")
                if (meta.isNotBlank()) {
                    Text(
                        meta,
                        fontSize = 12.sp,
                        color = Palette.Muted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                }
                if (dirName.isNotBlank()) {
                    if (meta.isNotBlank()) Spacer(Modifier.width(6.dp))
                    Row(
                        Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(Palette.Background)
                            .padding(horizontal = 5.dp, vertical = 1.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Outlined.Folder, null, tint = Palette.Muted, modifier = Modifier.size(11.dp))
                        Spacer(Modifier.width(3.dp))
                        Text(
                            dirName,
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                            color = Palette.Muted,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }

            Spacer(Modifier.height(5.dp))
            when {
                bot.setupStatus == SetupStatus.RUNNING || bot.setupStatus == SetupStatus.PENDING ->
                    Text("正在初始化工作目录…", fontSize = 13.sp, color = Palette.Warning, maxLines = 1)
                bot.setupStatus == SetupStatus.FAILED ->
                    Text("初始化失败 · 点击查看日志", fontSize = 13.sp, color = Palette.Danger, maxLines = 1)
                bot.busy ->
                    Text("正在思考并执行任务…", fontSize = 13.sp, color = Palette.Accent, fontWeight = FontWeight.Medium, maxLines = 1)
                !bot.lastMessagePreview.isNullOrBlank() ->
                    Text(
                        bot.lastMessagePreview!!,
                        fontSize = 13.sp,
                        color = if (bot.unread) Palette.Ink else Palette.Muted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                else ->
                    Text("点击开始对话", fontSize = 13.sp, color = Palette.Faint, maxLines = 1)
            }
        }
    }
}

@Composable
private fun EmptyAgentsCard(
    hasDevices: Boolean,
    filtered: Boolean,
    onAddDevice: () -> Unit,
    onCreateAgent: () -> Unit,
) {
    Column(
        Modifier
            .fillMaxWidth()
            .padding(top = 36.dp)
            .clip(RoundedCornerShape(26.dp))
            .background(Palette.Surface)
            .padding(28.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        if (!hasDevices) {
            Icon(Icons.Outlined.Computer, null, tint = Palette.Ink, modifier = Modifier.size(48.dp))
            Spacer(Modifier.height(14.dp))
            Text("先添加一台你的电脑或开发机", fontSize = 18.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
            Spacer(Modifier.height(6.dp))
            Text(
                "在「我的」页面获取一行安装脚本，运行后即可把本机的 Claude Code、Codex 或 Pi 接入手机随时对话。",
                fontSize = 14.sp,
                lineHeight = 20.sp,
                color = Palette.Muted,
            )
            Spacer(Modifier.height(20.dp))
            PrimaryButton("去添加设备", enabled = true, onClick = onAddDevice)
        } else {
            Icon(Icons.Outlined.SmartToy, null, tint = Palette.Ink, modifier = Modifier.size(48.dp))
            Spacer(Modifier.height(14.dp))
            Text(
                if (filtered) "这台设备上还没有智能体" else "创建你的第一个智能体",
                fontSize = 18.sp,
                fontWeight = FontWeight.SemiBold,
                color = Palette.Ink,
            )
            Spacer(Modifier.height(6.dp))
            Text(
                "选择设备、Provider（Claude Code / Codex / Pi）、模型、工作目录和 GitHub 仓库，创建后即可直接对话。",
                fontSize = 14.sp,
                lineHeight = 20.sp,
                color = Palette.Muted,
            )
            Spacer(Modifier.height(20.dp))
            PrimaryButton("创建智能体", enabled = true, onClick = onCreateAgent)
        }
    }
}

@Composable
private fun BottomTabBar(
    current: HomeTab,
    onlineDeviceCount: Int,
    onSelect: (HomeTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier
            .shadow(10.dp, RoundedCornerShape(32.dp), ambientColor = Color(0x28000000), spotColor = Color(0x28000000))
            .clip(RoundedCornerShape(32.dp))
            .background(Palette.Surface)
            .padding(6.dp),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        TabPill(
            icon = Icons.Outlined.SmartToy,
            label = "智能体",
            selected = current == HomeTab.Agents,
            showOnlineDot = false,
            onClick = { onSelect(HomeTab.Agents) },
        )
        TabPill(
            icon = Icons.Outlined.Person,
            label = "我的",
            selected = current == HomeTab.Me,
            showOnlineDot = onlineDeviceCount > 0,
            onClick = { onSelect(HomeTab.Me) },
        )
    }
}

@Composable
private fun TabPill(
    icon: ImageVector,
    label: String,
    selected: Boolean,
    showOnlineDot: Boolean,
    onClick: () -> Unit,
) {
    Row(
        Modifier
            .clip(RoundedCornerShape(26.dp))
            .background(if (selected) Palette.Ink else Color.Transparent)
            .clickable(onClick = onClick)
            .padding(horizontal = 22.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, label, tint = if (selected) Palette.OnInk else Palette.Muted, modifier = Modifier.size(20.dp))
        Spacer(Modifier.width(7.dp))
        Text(
            label,
            color = if (selected) Palette.OnInk else Palette.Ink,
            fontSize = 15.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
        )
        if (showOnlineDot) {
            Spacer(Modifier.width(6.dp))
            Box(
                Modifier
                    .size(7.dp)
                    .clip(CircleShape)
                    .background(Palette.Success),
            )
        }
    }
}

@Composable
fun UserBadge(name: String, onClick: () -> Unit) {
    Box(
        Modifier
            .size(52.dp)
            .shadow(4.dp, CircleShape, ambientColor = Color(0x18000000), spotColor = Color(0x18000000))
            .background(Color.White, CircleShape)
            .padding(3.dp)
            .clip(CircleShape)
            .background(Color(0xFF1E88FF))
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Text(name.trim().take(1).uppercase(), color = Color.White, fontSize = 22.sp, fontWeight = FontWeight.SemiBold)
    }
}
