package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.DarkMode
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.MoreHoriz
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.SmartToy
import androidx.compose.material.icons.outlined.SystemUpdateAlt
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.ApiException
import dev.icedot.shared.Device
import dev.icedot.shared.DeviceLogsResponse
import dev.icedot.shared.PairingSession
import dev.icedot.shared.userMessage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.time.Clock
import kotlin.time.ExperimentalTime
import kotlin.time.Instant

@Composable
fun MeTabContent(
    app: AppController,
    onOpenPairing: () -> Unit,
    contentPadding: PaddingValues,
) {
    var showGitHub by remember { mutableStateOf(false) }
    var showAllSchedules by remember { mutableStateOf(false) }
    var confirmDisconnectGitHub by remember { mutableStateOf(false) }
    var confirmLogout by remember { mutableStateOf(false) }
    var logsDevice by remember { mutableStateOf<Device?>(null) }
    val copyToClipboard = rememberCopyToClipboard()
    var renamingDevice by remember { mutableStateOf<Device?>(null) }
    var deletingDevice by remember { mutableStateOf<Device?>(null) }

    LaunchedEffect(Unit) {
        app.refreshDevices(silent = app.devices.isNotEmpty())
        app.refreshGitHub(silent = true)
    }

    Column(
        Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(contentPadding)
            .padding(horizontal = 16.dp),
    ) {
        // 个人资料卡片
        Row(
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(24.dp))
                .background(Palette.Surface)
                .padding(16.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            UserBadge(app.user?.label ?: "?") {}
            Spacer(Modifier.width(14.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    app.user?.label ?: "未登录",
                    fontSize = 18.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = Palette.Ink,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                app.user?.username?.let {
                    Text("@$it", fontSize = 13.sp, color = Palette.Muted)
                }
                Text(
                    app.serverUrl,
                    fontSize = 12.sp,
                    color = Palette.Faint,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }

        Spacer(Modifier.height(22.dp))

        // 我的设备标题栏
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                Text("我的设备", fontSize = 17.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                Text("在电脑或开发机运行一行脚本，接入本地 Coding Agent 与 ice 命令行", fontSize = 12.sp, color = Palette.Muted)
            }
            Spacer(Modifier.width(8.dp))
            Row(
                Modifier
                    .clip(RoundedCornerShape(20.dp))
                    .background(Palette.Ink)
                    .clickable(onClick = onOpenPairing)
                    .padding(horizontal = 14.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.Add, null, tint = Palette.OnInk, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(4.dp))
                Text("添加设备", color = Palette.OnInk, fontSize = 13.sp, fontWeight = FontWeight.Medium)
            }
        }

        Spacer(Modifier.height(10.dp))

        if (app.devices.isEmpty() && app.devicesLoading) {
            Box(Modifier.fillMaxWidth().padding(28.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(Modifier.size(22.dp), color = Palette.Ink, strokeWidth = 2.dp)
            }
        } else if (app.devices.isEmpty()) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(22.dp))
                    .background(Palette.Surface)
                    .clickable(onClick = onOpenPairing)
                    .padding(24.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Icon(Icons.Outlined.Computer, null, tint = Palette.Faint, modifier = Modifier.size(38.dp))
                Spacer(Modifier.height(8.dp))
                Text("还没有添加任何设备", fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                Spacer(Modifier.height(4.dp))
                Text("点击「添加设备」获取一键安装脚本，支持 macOS / Linux / Windows", fontSize = 13.sp, color = Palette.Muted)
            }
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                app.devices.forEach { dev ->
                    val agentCount = app.bots.count { it.deviceId == dev.id }
                    DeviceCard(
                        device = dev,
                        agentCount = agentCount,
                        latestCliVersion = app.latestCliVersion,
                        onOpenAgents = { app.openAgentsForDevice(dev.id) },
                        onToggleCli = { app.toggleDeviceCli(dev.id, it) },
                        onProbe = { app.probeDevice(dev.id) },
                        onViewLogs = { logsDevice = dev },
                        onCopyUpdateCmd = {
                            copyToClipboard("ice update")
                            app.toast = "已复制升级命令：ice update"
                        },
                        onRename = { renamingDevice = dev },
                        onDelete = { deletingDevice = dev },
                        onCreateAgent = { app.open(Screen.AgentEditor(botId = null, initialDeviceId = dev.id)) },
                    )
                }
            }
        }

        Spacer(Modifier.height(22.dp))

        // 集成与管理
        Text(
            "集成与管理",
            fontSize = 17.sp,
            fontWeight = FontWeight.SemiBold,
            color = Palette.Ink,
            modifier = Modifier.padding(horizontal = 4.dp),
        )
        Spacer(Modifier.height(10.dp))

        val gh = app.githubStatus
        Column(
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(22.dp))
                .background(Palette.Surface),
        ) {
            // GitHub 集成行
            Row(
                Modifier
                    .fillMaxWidth()
                    .clickable {
                        if (gh?.connected == true) confirmDisconnectGitHub = true else showGitHub = true
                    }
                    .padding(16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(40.dp).clip(RoundedCornerShape(12.dp)).background(Palette.Chip),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Icons.Outlined.Code, null, tint = Palette.Ink, modifier = Modifier.size(21.dp))
                }
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("GitHub", fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                        Spacer(Modifier.width(8.dp))
                        if (gh?.connected == true) {
                            StatusChip("已连接", Palette.Success)
                        } else {
                            StatusChip("未连接", Palette.Muted)
                        }
                    }
                    Text(
                        if (gh?.connected == true) {
                            val u = gh.username.takeIf { it.isNotBlank() }?.let { "@$it · " } ?: ""
                            "${u}创建智能体时可直接选择与克隆私有仓库"
                        } else {
                            "连接后可浏览并自动克隆你的 GitHub 仓库"
                        },
                        fontSize = 12.sp,
                        color = Palette.Muted,
                        modifier = Modifier.padding(top = 2.dp),
                    )
                }
                Text(
                    if (gh?.connected == true) "管理" else "连接",
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    color = if (gh?.connected == true) Palette.Muted else Palette.Accent,
                )
            }

            HorizontalDivider(Modifier.padding(start = 68.dp), color = Palette.Chip)

            // 全部定时任务入口
            Row(
                Modifier
                    .fillMaxWidth()
                    .clickable { showAllSchedules = true }
                    .padding(16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(40.dp).clip(RoundedCornerShape(12.dp)).background(Palette.Chip),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(Icons.Outlined.Schedule, null, tint = Palette.Ink, modifier = Modifier.size(21.dp))
                }
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text("全部定时任务", fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                    Text("统一查看与管理所有智能体的定时巡检任务", fontSize = 12.sp, color = Palette.Muted, modifier = Modifier.padding(top = 2.dp))
                }
                Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = Palette.Faint, modifier = Modifier.size(20.dp))
            }

            HorizontalDivider(Modifier.padding(start = 68.dp), color = Palette.Chip)

            // 外观主题切换（跟随系统 / 浅色 / 深色）
            Column(Modifier.fillMaxWidth().padding(16.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(
                        Modifier.size(40.dp).clip(RoundedCornerShape(12.dp)).background(Palette.Chip),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(Icons.Outlined.DarkMode, null, tint = Palette.Ink, modifier = Modifier.size(21.dp))
                    }
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text("外观主题", fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                        Text("自动跟随系统或手动固定浅色 / 深色", fontSize = 12.sp, color = Palette.Muted, modifier = Modifier.padding(top = 2.dp))
                    }
                }
                Spacer(Modifier.height(12.dp))
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .background(Palette.Background)
                        .padding(4.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    ThemeMode.entries.forEach { mode ->
                        val selected = app.themeMode == mode
                        Box(
                            Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(10.dp))
                                .background(if (selected) Palette.Ink else Color.Transparent)
                                .clickable { app.updateThemeMode(mode) }
                                .padding(vertical = 8.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                mode.label,
                                fontSize = 13.sp,
                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                color = if (selected) Palette.OnInk else Palette.Muted,
                            )
                        }
                    }
                }
            }
        }

        Spacer(Modifier.height(22.dp))

        // 退出登录（带二次确认）
        Row(
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(20.dp))
                .background(Palette.Surface)
                .clickable { confirmLogout = true }
                .padding(horizontal = 16.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.Center,
        ) {
            Icon(Icons.AutoMirrored.Filled.Logout, null, tint = Palette.Danger, modifier = Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
            Text("退出登录", color = Palette.Danger, fontSize = 15.sp, fontWeight = FontWeight.Medium)
        }

        Spacer(Modifier.height(16.dp))
    }

    if (showGitHub) {
        GitHubConnectDialog(app) { showGitHub = false }
    }
    if (showAllSchedules) {
        AllSchedulesSheet(app) { showAllSchedules = false }
    }
    logsDevice?.let { dev ->
        DeviceLogsSheet(app = app, device = dev, onDismiss = { logsDevice = null })
    }
    if (confirmLogout) {
        AlertDialog(
            onDismissRequest = { confirmLogout = false },
            title = { Text("退出当前账号？") },
            text = { Text("退出后需要重新输入用户名和密码登录；电脑端正在运行的 ice 守护进程不受影响。") },
            confirmButton = {
                TextButton({
                    confirmLogout = false
                    app.logout()
                }) { Text("退出登录", color = Palette.Danger) }
            },
            dismissButton = { TextButton({ confirmLogout = false }) { Text("取消", color = Palette.Ink) } },
            containerColor = Palette.Surface,
        )
    }
    if (confirmDisconnectGitHub) {
        AlertDialog(
            onDismissRequest = { confirmDisconnectGitHub = false },
            title = { Text("断开 GitHub 连接？") },
            text = { Text("断开后将清除服务端加密保存的 GitHub 令牌，已克隆到本地的仓库不受影响。") },
            confirmButton = {
                TextButton({
                    confirmDisconnectGitHub = false
                    app.disconnectGitHub()
                }) { Text("断开", color = Palette.Danger) }
            },
            dismissButton = { TextButton({ confirmDisconnectGitHub = false }) { Text("取消", color = Palette.Ink) } },
            containerColor = Palette.Surface,
        )
    }
    renamingDevice?.let { dev ->
        var newName by remember(dev.id) { mutableStateOf(dev.name) }
        AlertDialog(
            onDismissRequest = { renamingDevice = null },
            title = { Text("重命名设备") },
            text = {
                FormField(
                    value = newName,
                    onValueChange = { newName = it },
                    label = "设备名称",
                    placeholder = "例如：我的 MacBook Pro",
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        val n = newName.trim()
                        renamingDevice = null
                        if (n.isNotEmpty()) app.renameDevice(dev.id, n)
                    },
                    enabled = newName.trim().isNotEmpty(),
                ) { Text("保存", color = Palette.Ink) }
            },
            dismissButton = { TextButton({ renamingDevice = null }) { Text("取消", color = Palette.Muted) } },
            containerColor = Palette.Surface,
        )
    }
    deletingDevice?.let { dev ->
        AlertDialog(
            onDismissRequest = { deletingDevice = null },
            title = { Text("移除「${dev.name}」？") },
            text = { Text("移除后该设备的令牌和 ice CLI 权限会立即失效，绑定到它的智能体将无法对话。") },
            confirmButton = {
                TextButton({
                    deletingDevice = null
                    app.deleteDevice(dev.id)
                }) { Text("移除", color = Palette.Danger) }
            },
            dismissButton = { TextButton({ deletingDevice = null }) { Text("取消", color = Palette.Ink) } },
            containerColor = Palette.Surface,
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun DeviceCard(
    device: Device,
    agentCount: Int,
    latestCliVersion: String,
    onOpenAgents: () -> Unit,
    onToggleCli: (Boolean) -> Unit,
    onProbe: () -> Unit,
    onViewLogs: () -> Unit,
    onCopyUpdateCmd: () -> Unit,
    onRename: () -> Unit,
    onDelete: () -> Unit,
    onCreateAgent: () -> Unit,
) {
    var menu by remember { mutableStateOf(false) }
    val cliVer = device.capabilities.version.trim()
    val hasUpdate = latestCliVersion.isNotBlank() && cliVer != latestCliVersion
    val lastSeen = remember(device.lastSeenAt) { relativeTimeLabel(device.lastSeenAt) }
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(22.dp))
            .background(Palette.Surface)
            .padding(16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier
                    .size(10.dp)
                    .clip(CircleShape)
                    .background(if (device.online) Palette.Success else Palette.Faint),
            )
            Spacer(Modifier.width(10.dp))
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        device.name,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = Palette.Ink,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (cliVer.isNotBlank()) {
                        Spacer(Modifier.width(6.dp))
                        Text(
                            "v$cliVer",
                            fontSize = 10.sp,
                            fontFamily = FontFamily.Monospace,
                            color = Palette.Muted,
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(Palette.Chip)
                                .padding(horizontal = 5.dp, vertical = 1.dp),
                        )
                    }
                }
                val meta = buildList {
                    add(
                        if (device.online) "在线"
                        else if (lastSeen.isNotBlank()) "离线 · 上次 $lastSeen" else "离线",
                    )
                    if (device.platform.isNotBlank()) add(device.platform)
                    if (device.hostname.isNotBlank() && device.hostname != device.name) add(device.hostname)
                }.joinToString(" · ")
                Text(meta, fontSize = 12.sp, color = if (device.online) Palette.Success else Palette.Muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Box {
                IconButton(onClick = { menu = true }) {
                    Icon(Icons.Outlined.MoreHoriz, "更多", tint = Palette.Muted)
                }
                DropdownMenu(expanded = menu, onDismissRequest = { menu = false }, containerColor = Palette.Surface, shape = RoundedCornerShape(16.dp)) {
                    DropdownMenuItem(
                        text = { Text("在此设备创建智能体") },
                        leadingIcon = { Icon(Icons.Outlined.Add, null) },
                        onClick = { menu = false; onCreateAgent() },
                    )
                    if (device.online) {
                        DropdownMenuItem(
                            text = { Text("刷新 Agent 与模型") },
                            leadingIcon = { Icon(Icons.Outlined.Refresh, null) },
                            onClick = { menu = false; onProbe() },
                        )
                        DropdownMenuItem(
                            text = { Text("查看守护进程日志") },
                            leadingIcon = { Icon(Icons.Outlined.Terminal, null) },
                            onClick = { menu = false; onViewLogs() },
                        )
                    }
                    DropdownMenuItem(
                        text = { Text("重命名") },
                        leadingIcon = { Icon(Icons.Outlined.Edit, null) },
                        onClick = { menu = false; onRename() },
                    )
                    DropdownMenuItem(
                        text = { Text("移除设备", color = Palette.Danger) },
                        leadingIcon = { Icon(Icons.Outlined.Delete, null, tint = Palette.Danger) },
                        onClick = { menu = false; onDelete() },
                    )
                }
            }
        }

        if (hasUpdate) {
            Spacer(Modifier.height(8.dp))
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(Palette.Accent.copy(alpha = 0.1f))
                    .clickable(onClick = onCopyUpdateCmd)
                    .padding(horizontal = 10.dp, vertical = 7.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.SystemUpdateAlt, null, tint = Palette.Accent, modifier = Modifier.size(15.dp))
                Spacer(Modifier.width(7.dp))
                Text(
                    "ice v$latestCliVersion 可用 · 点击复制 `ice update`",
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    color = Palette.Accent,
                    modifier = Modifier.weight(1f),
                )
                Icon(Icons.Outlined.ContentCopy, null, tint = Palette.Accent, modifier = Modifier.size(14.dp))
            }
        }

        // 已探测到的 Coding Agent 与精简版本号
        val providers = device.capabilities.providers
        if (providers.isNotEmpty()) {
            Spacer(Modifier.height(10.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                providers.forEach { p ->
                    val bg = if (p.installed) Palette.Success.copy(alpha = 0.1f) else Palette.Chip
                    val fg = if (p.installed) Palette.Success else Palette.Muted
                    val ver = cleanVersionLabel(p.version)
                    val label = if (p.installed) {
                        if (ver.isNotBlank()) "✓ ${p.displayName} $ver" else "✓ ${p.displayName}"
                    } else {
                        "${p.displayName} 未安装"
                    }
                    Text(
                        label,
                        fontSize = 11.sp,
                        fontWeight = if (p.installed) FontWeight.Medium else FontWeight.Normal,
                        color = fg,
                        modifier = Modifier.clip(RoundedCornerShape(8.dp)).background(bg).padding(horizontal = 8.dp, vertical = 4.dp),
                    )
                }
            }
        }

        // 绑定智能体快捷入口（点击跳转到该设备的智能体列表）
        Spacer(Modifier.height(10.dp))
        Row(
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(Palette.Background)
                .clickable(onClick = if (agentCount > 0) onOpenAgents else onCreateAgent)
                .padding(horizontal = 12.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Outlined.SmartToy, null, tint = Palette.Muted, modifier = Modifier.size(16.dp))
            Spacer(Modifier.width(8.dp))
            Text(
                if (agentCount > 0) "已绑定 $agentCount 个智能体" else "还没有绑定智能体，点击创建一个",
                fontSize = 12.sp,
                color = if (agentCount > 0) Palette.Ink else Palette.Accent,
                fontWeight = FontWeight.Medium,
                modifier = Modifier.weight(1f),
            )
            Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = Palette.Faint, modifier = Modifier.size(18.dp))
        }

        Spacer(Modifier.height(10.dp))
        HorizontalDivider(color = Palette.Chip)
        Spacer(Modifier.height(8.dp))

        // 本机 ice 命令行权限开关
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Outlined.Terminal, null, tint = Palette.Muted, modifier = Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
            Column(Modifier.weight(1f)) {
                Text("ice 命令行权限", fontSize = 13.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                Text("允许本机 ice 命令管理智能体、会话和定时任务", fontSize = 11.sp, color = Palette.Muted)
            }
            Switch(
                checked = device.cliEnabled,
                onCheckedChange = onToggleCli,
                colors = SwitchDefaults.colors(checkedThumbColor = Palette.OnInk, checkedTrackColor = Palette.Ink),
            )
        }
    }
}

@Composable
fun StatusChip(text: String, color: Color) {
    Text(
        text,
        fontSize = 11.sp,
        fontWeight = FontWeight.Medium,
        color = color,
        modifier = Modifier
            .clip(RoundedCornerShape(6.dp))
            .background(color.copy(alpha = 0.12f))
            .padding(horizontal = 6.dp, vertical = 2.dp),
    )
}

/**
 * 添加设备底部弹层：生成一次性配对脚本，展示一键复制命令、实时倒计时，并轮询配对状态直到设备上线。
 */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalTime::class)
@Composable
fun DevicePairingSheet(
    app: AppController,
    onDismiss: () -> Unit,
    onEnrolled: (Device) -> Unit = {},
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    val copyToClipboard = rememberCopyToClipboard()
    var useWindows by remember { mutableStateOf(false) }

    var session by remember { mutableStateOf<PairingSession?>(null) }
    var enrolledDevice by remember { mutableStateOf<Device?>(null) }
    var expired by remember { mutableStateOf(false) }
    var remainingSec by remember { mutableIntStateOf(900) }
    var loading by remember { mutableStateOf(true) }
    var copied by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    fun generate() {
        loading = true
        expired = false
        enrolledDevice = null
        error = null
        copied = false
        remainingSec = 900
        scope.launch {
            try {
                val created = app.api.createPairing()
                session = created
                val exp = runCatching { Instant.parse(created.expiresAt) }.getOrNull()
                if (exp != null) {
                    val left = (exp - Clock.System.now()).inWholeSeconds.toInt()
                    remainingSec = left.coerceIn(0, 3600)
                }
            } catch (e: ApiException) {
                error = e.userMessage()
            } finally {
                loading = false
            }
        }
    }

    LaunchedEffect(Unit) { generate() }

    // 每秒刷新配对码倒计时
    LaunchedEffect(session?.id, expired, enrolledDevice) {
        if (session == null || expired || enrolledDevice != null) return@LaunchedEffect
        while (remainingSec > 0 && !expired && enrolledDevice == null) {
            delay(1000)
            remainingSec = (remainingSec - 1).coerceAtLeast(0)
            if (remainingSec == 0) expired = true
        }
    }

    // 轮询配对状态
    LaunchedEffect(session?.id) {
        val id = session?.id ?: return@LaunchedEffect
        while (enrolledDevice == null && !expired) {
            delay(2000)
            try {
                val st = app.api.pairing(id)
                when (st.status) {
                    "enrolled" -> {
                        app.refreshDevices(silent = true)
                        val dev = st.device ?: app.device(st.deviceId)
                        if (dev != null) {
                            app.upsertDevice(dev)
                            enrolledDevice = dev
                            onEnrolled(dev)
                        }
                        return@LaunchedEffect
                    }
                    "expired" -> {
                        expired = true
                        return@LaunchedEffect
                    }
                }
            } catch (_: ApiException) {
                // Keep polling silently on transient blips
            }
        }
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
                .padding(horizontal = 20.dp, vertical = 20.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 44.dp) {
                    scope.launch { sheetState.hide(); onDismiss() }
                }
                Spacer(Modifier.width(14.dp))
                Text("添加设备", fontSize = 20.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
            }

            Spacer(Modifier.height(18.dp))

            val dev = enrolledDevice
            when {
                dev != null -> {
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(22.dp))
                            .background(Palette.Surface)
                            .padding(22.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Icon(Icons.Outlined.CheckCircle, null, tint = Palette.Success, modifier = Modifier.size(48.dp))
                        Spacer(Modifier.height(10.dp))
                        Text("设备已上线！", fontSize = 19.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                        Spacer(Modifier.height(4.dp))
                        Text("${dev.name}（${dev.platform.ifBlank { "已连接" }}）", fontSize = 14.sp, color = Palette.Muted)
                        Spacer(Modifier.height(6.dp))
                        Text(
                            "本机已注册 ice 命令行与后台守护进程。",
                            fontSize = 12.sp,
                            color = Palette.Muted,
                        )
                        Spacer(Modifier.height(18.dp))
                        PrimaryButton("在这台设备创建智能体", enabled = true) {
                            scope.launch {
                                sheetState.hide()
                                onDismiss()
                                app.open(Screen.AgentEditor(botId = null, initialDeviceId = dev.id))
                            }
                        }
                    }
                }
                loading -> {
                    Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(color = Palette.Ink, strokeWidth = 2.dp)
                    }
                }
                error != null -> {
                    Column(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(Palette.Surface).padding(18.dp),
                    ) {
                        Text(error!!, color = Palette.Danger, fontSize = 14.sp)
                        Spacer(Modifier.height(12.dp))
                        PrimaryButton("重试", enabled = true) { generate() }
                    }
                }
                session != null -> {
                    val hasWin = session!!.installCmdWin.isNotBlank()
                    val cmd = if (useWindows && hasWin) session!!.installCmdWin else session!!.installCmd
                    val isLoopback = cmd.contains("127.0.0.1") || cmd.contains("localhost") || cmd.contains("10.0.2.2")
                    if (hasWin) {
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .background(Palette.Surface)
                                .padding(4.dp),
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                        ) {
                            listOf(false to "macOS / Linux", true to "Windows PowerShell").forEach { (isWin, label) ->
                                val selected = useWindows == isWin
                                Box(
                                    Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(if (selected) Palette.Ink else Color.Transparent)
                                        .clickable {
                                            useWindows = isWin
                                            copied = false
                                        }
                                        .padding(vertical = 8.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        label,
                                        fontSize = 13.sp,
                                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                        color = if (selected) Palette.OnInk else Palette.Muted,
                                    )
                                }
                            }
                        }
                        Spacer(Modifier.height(10.dp))
                    }
                    Text(
                        if (useWindows && hasWin) "在 Windows PowerShell 中运行下面这一行命令："
                        else "在你的电脑或开发机终端运行下面这一行脚本（支持 macOS / Linux）：",
                        fontSize = 14.sp,
                        color = Palette.Ink,
                    )
                    Spacer(Modifier.height(10.dp))
                    Box(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(16.dp))
                            .background(Color(0xFF16181D))
                            .padding(14.dp),
                    ) {
                        SelectionContainer {
                            Text(
                                cmd,
                                color = Color(0xFFE6EDF3),
                                fontSize = 12.sp,
                                lineHeight = 18.sp,
                                fontFamily = FontFamily.Monospace,
                            )
                        }
                    }
                    if (isLoopback) {
                        Spacer(Modifier.height(8.dp))
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(Palette.Warning.copy(alpha = 0.12f))
                                .padding(horizontal = 12.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(Icons.Outlined.WarningAmber, null, tint = Palette.Warning, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(8.dp))
                            Text(
                                "当前服务器地址为本机地址，若在其它电脑运行请使用局域网 IP 或公网域名。",
                                fontSize = 11.sp,
                                lineHeight = 16.sp,
                                color = Palette.Warning,
                            )
                        }
                    }
                    Spacer(Modifier.height(12.dp))
                    PrimaryButton(if (copied) "已复制命令 ✓" else "复制一键安装命令", enabled = true) {
                        copyToClipboard(cmd)
                        copied = true
                        app.toast = "已复制到剪贴板"
                    }
                    Spacer(Modifier.height(14.dp))
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(16.dp))
                            .background(Palette.Surface)
                            .padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        if (expired) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text("配对码已过期", color = Palette.Danger, fontSize = 13.sp, modifier = Modifier.weight(1f))
                                TextButton(onClick = { generate() }) { Text("重新生成", color = Palette.Accent) }
                            }
                        } else {
                            val mins = remainingSec / 60
                            val secs = remainingSec % 60
                            val mmss = "${mins.toString().padStart(2, '0')}:${secs.toString().padStart(2, '0')}"
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                CircularProgressIndicator(Modifier.size(14.dp), color = Palette.Accent, strokeWidth = 1.8.dp)
                                Spacer(Modifier.width(8.dp))
                                Text("等待设备运行脚本…", fontSize = 13.sp, color = Palette.Accent, modifier = Modifier.weight(1f))
                                Text(
                                    "剩余 $mmss",
                                    fontSize = 12.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = Palette.Muted,
                                )
                            }
                        }
                        Text(
                            "脚本会自动安装 ice 命令行到 ~/.local/bin/ice、免密完成绑定、启动后台守护进程，并自动探测本机的 Claude Code / Codex / Pi 及可用模型。",
                            fontSize = 12.sp,
                            lineHeight = 18.sp,
                            color = Palette.Muted,
                        )
                    }
                }
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

/**
 * 远程设备守护进程日志查看弹层：实时从在线设备拉取最近 200 行 daemon.log，支持刷新与一键复制。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DeviceLogsSheet(
    app: AppController,
    device: Device,
    onDismiss: () -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    val copyToClipboard = rememberCopyToClipboard()
    val logScroll = rememberScrollState()
    var loading by remember { mutableStateOf(true) }
    var res by remember { mutableStateOf<DeviceLogsResponse?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var copied by remember { mutableStateOf(false) }

    fun load() {
        loading = true
        error = null
        scope.launch {
            try {
                res = app.api.deviceLogs(device.id, lines = 200)
            } catch (e: ApiException) {
                error = e.userMessage()
            } finally {
                loading = false
            }
        }
    }

    LaunchedEffect(device.id) { load() }
    LaunchedEffect(res) {
        if (res != null && res!!.lines.isNotEmpty()) {
            logScroll.animateScrollTo(logScroll.maxValue)
        }
    }
    LaunchedEffect(copied) {
        if (copied) {
            delay(1500)
            copied = false
        }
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
                .padding(horizontal = 20.dp, vertical = 18.dp),
        ) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text("${device.name} · 守护进程日志", fontSize = 17.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    val path = res?.path.orEmpty()
                    if (path.isNotBlank()) {
                        Text(path, fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = Palette.Muted, maxLines = 1, overflow = TextOverflow.MiddleEllipsis)
                    }
                }
                IconButton(onClick = { load() }, enabled = !loading) {
                    Icon(Icons.Outlined.Refresh, "刷新日志", tint = Palette.Ink, modifier = Modifier.size(20.dp))
                }
                val text = res?.lines?.joinToString("\n").orEmpty()
                if (text.isNotBlank()) {
                    IconButton(onClick = {
                        copyToClipboard(text)
                        copied = true
                        app.toast = "已复制日志"
                    }) {
                        Icon(
                            if (copied) Icons.Outlined.Check else Icons.Outlined.ContentCopy,
                            "复制日志",
                            tint = if (copied) Palette.Success else Palette.Ink,
                            modifier = Modifier.size(19.dp),
                        )
                    }
                }
                IconButton(onClick = onDismiss) {
                    Icon(Icons.Outlined.Close, "关闭", tint = Palette.Muted, modifier = Modifier.size(20.dp))
                }
            }
            Spacer(Modifier.height(10.dp))
            Box(
                Modifier
                    .fillMaxWidth()
                    .heightIn(min = 200.dp, max = 420.dp)
                    .clip(RoundedCornerShape(16.dp))
                    .background(Color(0xFF14161B))
                    .padding(12.dp),
            ) {
                when {
                    loading && res == null -> CircularProgressIndicator(Modifier.align(Alignment.Center).size(24.dp), color = Color.White, strokeWidth = 2.dp)
                    error != null -> Text(error!!, color = Palette.Danger, fontSize = 13.sp, modifier = Modifier.align(Alignment.Center))
                    res?.error?.isNotBlank() == true -> Text(res!!.error, color = Palette.Warning, fontSize = 13.sp, modifier = Modifier.align(Alignment.Center))
                    res?.lines.isNullOrEmpty() -> Text("暂无日志输出", color = Palette.Muted, fontSize = 13.sp, modifier = Modifier.align(Alignment.Center))
                    else -> SelectionContainer {
                        Text(
                            res!!.lines.joinToString("\n"),
                            color = Color(0xFFE6EDF3),
                            fontSize = 11.sp,
                            lineHeight = 16.sp,
                            fontFamily = FontFamily.Monospace,
                            modifier = Modifier.fillMaxWidth().verticalScroll(logScroll),
                        )
                    }
                }
            }
        }
    }
}

/**
 * GitHub 连接弹窗：支持浏览器 OAuth 一键授权（如服务端已配置）和 Personal Access Token（PAT）。
 */
@Composable
fun GitHubConnectDialog(app: AppController, onDismiss: () -> Unit) {
    val scope = rememberCoroutineScope()
    val uri = LocalUriHandler.current
    val oauthAvailable = app.githubStatus?.oauthAvailable == true
    var token by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var oauthWaiting by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(oauthWaiting) {
        if (!oauthWaiting) return@LaunchedEffect
        repeat(90) {
            delay(2000)
            try {
                val st = app.api.githubStatus()
                if (st.connected) {
                    app.refreshGitHub(silent = true)
                    app.toast = "已连接 GitHub" + (st.username.takeIf { it.isNotBlank() }?.let { " (@$it)" } ?: "")
                    onDismiss()
                    return@LaunchedEffect
                }
            } catch (_: ApiException) {}
        }
        oauthWaiting = false
    }

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text("连接 GitHub") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                if (oauthAvailable) {
                    PrimaryButton(
                        text = if (oauthWaiting) "等待浏览器授权…" else "通过浏览器授权 GitHub",
                        enabled = !busy,
                        loading = oauthWaiting,
                    ) {
                        busy = true
                        error = null
                        scope.launch {
                            try {
                                val url = app.api.startGitHubOAuth()
                                oauthWaiting = true
                                runCatching { uri.openUri(url) }
                            } catch (e: ApiException) {
                                error = e.userMessage()
                            } finally {
                                busy = false
                            }
                        }
                    }
                    Text("或使用 Personal Access Token：", fontSize = 12.sp, color = Palette.Muted)
                } else {
                    Text(
                        "填入 GitHub Personal Access Token（需勾选 repo 权限），创建智能体时即可浏览并自动克隆私有仓库。",
                        fontSize = 13.sp,
                        lineHeight = 19.sp,
                        color = Palette.Muted,
                    )
                }
                FormField(
                    value = token,
                    onValueChange = { token = it.trim(); error = null },
                    label = "GitHub Token",
                    placeholder = "ghp_... / github_pat_...",
                    enabled = !busy,
                    monospace = true,
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                )
                Row(
                    Modifier.clickable { runCatching { uri.openUri("https://github.com/settings/tokens/new?scopes=repo&description=Ice+Remote") } },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Outlined.Link, null, tint = Palette.Accent, modifier = Modifier.size(14.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("去 GitHub 生成 Token", fontSize = 12.sp, color = Palette.Accent)
                }
                Text(
                    "Token 将使用 AES-256-GCM 加密保存在服务端，仅在克隆仓库时临时通过 GIT_ASKPASS 注入，不会写入 .git/config。",
                    fontSize = 11.sp,
                    lineHeight = 16.sp,
                    color = Palette.Muted,
                )
                error?.let { Text(it, fontSize = 13.sp, color = Palette.Danger) }
            }
        },
        confirmButton = {
            TextButton(
                onClick = {
                    busy = true
                    error = null
                    scope.launch {
                        try {
                            val st = app.api.saveGitHubToken(token.trim())
                            app.refreshGitHub(silent = true)
                            app.toast = "已连接 GitHub" + (st.username.takeIf { it.isNotBlank() }?.let { " (@$it)" } ?: "")
                            onDismiss()
                        } catch (e: ApiException) {
                            error = e.userMessage()
                        } finally {
                            busy = false
                        }
                    }
                },
                enabled = token.isNotBlank() && !busy,
            ) {
                if (busy) CircularProgressIndicator(Modifier.size(16.dp), color = Palette.Ink, strokeWidth = 2.dp)
                else Text("保存并连接", color = if (token.isNotBlank()) Palette.Ink else Palette.Faint)
            }
        },
        dismissButton = { TextButton(onClick = onDismiss, enabled = !busy) { Text("取消", color = Palette.Muted) } },
        containerColor = Palette.Surface,
    )
}
