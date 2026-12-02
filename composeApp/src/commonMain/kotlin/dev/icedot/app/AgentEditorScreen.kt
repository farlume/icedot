package dev.icedot.app

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.ContentPaste
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.Palette
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.ApiException
import dev.icedot.shared.BotDraft
import dev.icedot.shared.BotLook
import dev.icedot.shared.Device
import dev.icedot.shared.GitHubRepo
import dev.icedot.shared.ListDirsResponse
import dev.icedot.shared.ModelInfo
import dev.icedot.shared.ProviderId
import dev.icedot.shared.providerDisplayName
import dev.icedot.shared.userMessage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private data class EnvRowState(val key: String, val value: String, val revealed: Boolean = false)

private data class PermissionModeOption(val id: String, val label: String, val desc: String)

private val permissionModes = listOf(
    PermissionModeOption("acceptEdits", "自动接受编辑（推荐）", "自动写入和修改代码，危险命令仍会保护"),
    PermissionModeOption("bypassPermissions", "完全免确认", "自动执行编辑与终端命令，适合信任的沙盒或开发机"),
    PermissionModeOption("default", "默认权限", "按本机 Claude Code 默认安全策略运行"),
    PermissionModeOption("plan", "只读规划模式", "仅分析代码与给出方案，不直接改写文件"),
)

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun AgentEditorScreen(app: AppController, screen: Screen.AgentEditor) {
    val existing = remember(screen.botId) { screen.botId?.let { app.bot(it) } }
    val isEdit = existing != null
    val scope = rememberCoroutineScope()

    var name by remember { mutableStateOf(existing?.name ?: "") }
    var shape by remember { mutableStateOf(existing?.shape ?: BotLook.shapes.random()) }
    var color by remember { mutableStateOf(existing?.color ?: BotLook.colors.random()) }
    var showAvatarPicker by remember { mutableStateOf(false) }

    val defaultDeviceId = existing?.deviceId?.takeIf { it.isNotBlank() }
        ?: screen.initialDeviceId?.takeIf { it.isNotBlank() }
        ?: app.devices.firstOrNull { it.online }?.id
        ?: app.devices.firstOrNull()?.id
        ?: ""
    var deviceId by remember { mutableStateOf(defaultDeviceId) }
    var provider by remember { mutableStateOf(existing?.provider?.ifBlank { ProviderId.CLAUDE } ?: ProviderId.CLAUDE) }
    var model by remember { mutableStateOf(existing?.model ?: "") }
    var permissionMode by remember { mutableStateOf(existing?.permissionMode?.ifBlank { "acceptEdits" } ?: "acceptEdits") }
    var deviceDir by remember { mutableStateOf(existing?.deviceDir ?: "") }
    var githubRepo by remember { mutableStateOf(existing?.githubRepo ?: "") }
    var githubBranch by remember { mutableStateOf(existing?.githubBranch ?: "") }
    var initScript by remember { mutableStateOf(existing?.initScript ?: "") }
    var instructions by remember { mutableStateOf(existing?.instructions ?: "") }
    val selectedConnectors = remember {
        mutableStateListOf<String>().apply {
            existing?.connectors?.let { addAll(it) }
        }
    }

    val hasInitialAdvanced = existing != null && (
        existing.githubRepo.isNotBlank() ||
            existing.initScript.isNotBlank() ||
            existing.envKeys.isNotEmpty() ||
            existing.connectors.isNotEmpty() ||
            existing.instructions.isNotBlank()
        )
    var showAdvanced by remember { mutableStateOf(hasInitialAdvanced) }

    val envRows = remember { mutableStateListOf<EnvRowState>() }
    var envTouched by remember { mutableStateOf(false) }
    var envLoaded by remember { mutableStateOf(!isEdit) }

    var showPairing by remember { mutableStateOf(false) }
    var deviceMenuExpanded by remember { mutableStateOf(false) }
    var providerMenuExpanded by remember { mutableStateOf(false) }
    var modelMenuExpanded by remember { mutableStateOf(false) }
    var permMenuExpanded by remember { mutableStateOf(false) }
    var showModelPicker by remember { mutableStateOf(false) }
    var probingModels by remember { mutableStateOf(false) }
    var showDirPicker by remember { mutableStateOf(false) }
    var showRepoPicker by remember { mutableStateOf(false) }
    var showGitHubConnect by remember { mutableStateOf(false) }
    var showPasteEnv by remember { mutableStateOf(false) }

    var saving by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    // 刷新设备能力与 GitHub 状态，确保本地探测模型为最新
    LaunchedEffect(Unit) {
        app.refreshDevices(silent = true)
        app.refreshGitHub(silent = true)
    }

    // 设备加载后自动选中第一台在线设备
    LaunchedEffect(app.devices.size) {
        if (deviceId.isBlank() && app.devices.isNotEmpty()) {
            deviceId = app.devices.firstOrNull { it.online }?.id ?: app.devices.first().id
        }
    }

    // 编辑模式下加载已加密存储的环境变量
    LaunchedEffect(existing?.id) {
        val id = existing?.id ?: return@LaunchedEffect
        if (existing.envKeys.isEmpty()) {
            envLoaded = true
            return@LaunchedEffect
        }
        try {
            val map = app.api.botEnv(id)
            envRows.clear()
            map.entries.sortedBy { it.key }.forEach { (k, v) ->
                envRows += EnvRowState(k, v, revealed = false)
            }
        } catch (_: ApiException) {
            // 保持 envTouched = false，避免意外清空
        } finally {
            envLoaded = true
        }
    }

    val selectedDevice: Device? = app.device(deviceId)
    val selectedProviderCap = selectedDevice?.provider(provider)
    val availableModels: List<ModelInfo> = selectedProviderCap?.models.orEmpty()

    // 新建时自动填充本机真实探测到的默认模型
    LaunchedEffect(provider, selectedDevice?.id, availableModels) {
        if (!isEdit && availableModels.isNotEmpty() && (model.isBlank() || availableModels.none { it.id == model })) {
            val def = selectedProviderCap?.defaultModel?.takeIf { it.isNotBlank() }
                ?: availableModels.firstOrNull()?.id.orEmpty()
            if (def.isNotBlank()) model = def
        }
    }

    fun save() {
        if (saving) return
        val trimmedName = name.trim()
        if (trimmedName.isEmpty()) {
            error = "请填写智能体名称"
            app.toast = "请先填写智能体名称"
            return
        }
        if (trimmedName.length > 40) {
            error = "智能体名称最多 40 个字符"
            app.toast = "智能体名称最多 40 个字符"
            return
        }
        if (deviceId.isBlank()) {
            error = "请先选择或添加一台运行设备"
            app.toast = "请先选择运行设备"
            return
        }

        val envMap = linkedMapOf<String, String>()
        val keyRegex = Regex("^[A-Za-z_][A-Za-z0-9_]*$")
        for (row in envRows) {
            val k = row.key.trim()
            if (k.isEmpty() && row.value.isEmpty()) continue
            if (!keyRegex.matches(k)) {
                error = "环境变量名「$k」不合法（仅支持字母、数字、下划线，且不能以数字开头）"
                showAdvanced = true
                return
            }
            envMap[k] = row.value
        }

        saving = true
        error = null
        scope.launch {
            try {
                val shouldSendEnv = !isEdit || envTouched
                val draft = BotDraft(
                    name = trimmedName,
                    shape = shape,
                    color = color,
                    instructions = instructions.trim(),
                    deviceId = deviceId,
                    deviceDir = deviceDir.trim(),
                    provider = provider,
                    model = model.trim(),
                    permissionMode = if (provider == ProviderId.CLAUDE) permissionMode else "",
                    githubRepo = githubRepo.trim(),
                    githubBranch = githubBranch.trim(),
                    initScript = initScript.trim(),
                    env = if (shouldSendEnv && envMap.isNotEmpty()) envMap else null,
                    clearEnv = isEdit && envTouched && envMap.isEmpty(),
                    connectors = selectedConnectors.toList(),
                )
                val saved = if (existing == null) {
                    app.api.createBot(draft)
                } else {
                    app.api.updateBot(existing.id, draft)
                }
                app.upsertBot(saved)
                if (existing == null) {
                    app.replaceTop(Screen.Chat(saved.id))
                } else {
                    app.toast = "已保存智能体设置"
                    app.back()
                }
            } catch (e: ApiException) {
                error = e.userMessage()
            } finally {
                saving = false
            }
        }
    }

    val advancedSummary = buildList {
        if (githubRepo.isNotBlank()) add("GitHub 仓库")
        if (initScript.isNotBlank()) add("初始化脚本")
        val envCount = envRows.count { it.key.isNotBlank() }
        if (envCount > 0) add("$envCount 个环境变量")
        if (instructions.isNotBlank()) add("系统设定")
    }.let {
        if (it.isEmpty()) "GitHub 仓库 · 初始化脚本 · 环境变量 · 系统设定"
        else "已配置：${it.joinToString(" · ")}"
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(Palette.Background)
            .statusBarsPadding()
            .imePadding()
            .navigationBarsPadding(),
    ) {
        // 顶部栏
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            CircleButton(Icons.AutoMirrored.Outlined.ArrowBack, "返回", size = 46.dp) { app.back() }
            Spacer(Modifier.width(12.dp))
            Text(
                if (isEdit) "智能体设置" else "创建智能体",
                fontSize = 20.sp,
                fontWeight = FontWeight.SemiBold,
                color = Palette.Ink,
            )
        }

        Column(
            Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp),
        ) {
            // 1. 紧凑型矢量头像 + 名称卡片（点击头像展开 13 形状 × 12 颜色面板，无图片上传）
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
                            .clip(CircleShape)
                            .clickable { showAvatarPicker = !showAvatarPicker },
                    ) {
                        BotAvatar(shape, color, 62.dp)
                        Box(
                            Modifier
                                .align(Alignment.BottomEnd)
                                .size(22.dp)
                                .clip(CircleShape)
                                .background(Palette.Surface)
                                .padding(2.dp)
                                .clip(CircleShape)
                                .background(Palette.Ink),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(Icons.Outlined.Palette, "更换外观", tint = Palette.OnInk, modifier = Modifier.size(12.dp))
                        }
                    }
                    Spacer(Modifier.width(14.dp))
                    Column(Modifier.weight(1f)) {
                        FormField(
                            value = name,
                            onValueChange = { name = it; error = null },
                            placeholder = "智能体名称，如「前端助手」",
                            fontSize = 15,
                        )
                        Row(
                            Modifier
                                .padding(top = 6.dp, start = 2.dp)
                                .clickable { showAvatarPicker = !showAvatarPicker },
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                if (showAvatarPicker) "收起形状与配色" else "点击头像自定义形状与配色",
                                fontSize = 12.sp,
                                color = Palette.Muted,
                            )
                            Spacer(Modifier.width(2.dp))
                            Icon(
                                if (showAvatarPicker) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                                null,
                                tint = Palette.Muted,
                                modifier = Modifier.size(15.dp),
                            )
                        }
                    }
                }

                AnimatedVisibility(visible = showAvatarPicker) {
                    Column(Modifier.padding(top = 14.dp)) {
                        HorizontalDivider(color = Palette.Chip)
                        Spacer(Modifier.height(12.dp))
                        // 13 种矢量形状
                        Row(
                            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            BotLook.shapes.forEach { s ->
                                val picked = s == shape
                                Box(
                                    Modifier
                                        .size(42.dp)
                                        .clip(RoundedCornerShape(12.dp))
                                        .background(if (picked) Palette.Chip else Color.Transparent)
                                        .border(
                                            width = if (picked) 1.5.dp else 0.dp,
                                            color = if (picked) Palette.Ink else Color.Transparent,
                                            shape = RoundedCornerShape(12.dp),
                                        )
                                        .clickable { shape = s },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    BotAvatar(s, color, 28.dp)
                                }
                            }
                        }
                        Spacer(Modifier.height(12.dp))
                        // 12 种颜色
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            BotLook.colors.forEach { hex ->
                                val picked = hex.equals(color, ignoreCase = true)
                                Box(
                                    Modifier
                                        .size(28.dp)
                                        .clip(CircleShape)
                                        .background(parseHexColor(hex))
                                        .border(
                                            width = if (picked) 2.5.dp else 0.dp,
                                            color = if (picked) Palette.Ink else Color.Transparent,
                                            shape = CircleShape,
                                        )
                                        .clickable { color = hex },
                                    contentAlignment = Alignment.Center,
                                ) {
                                    if (picked) Icon(Icons.Outlined.Check, null, tint = Color.White, modifier = Modifier.size(15.dp))
                                }
                            }
                        }
                    }
                }
            }

            // 2. 运行环境卡片（全部统一为下拉列表：运行设备、Agent Provider、模型、权限模式）
            SectionLabel("运行环境", "选择智能体所在的电脑、本地 Coding Agent 与模型")
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(22.dp))
                    .background(Palette.Surface)
                    .padding(16.dp),
            ) {
                // 2.1 运行设备下拉
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("运行设备", fontSize = 12.sp, fontWeight = FontWeight.Medium, color = Palette.Muted)
                    Spacer(Modifier.weight(1f))
                    if (selectedDevice?.online == true) {
                        Row(
                            Modifier
                                .clip(RoundedCornerShape(10.dp))
                                .clickable(enabled = !probingModels) {
                                    probingModels = true
                                    scope.launch {
                                        try {
                                            app.api.probeDevice(selectedDevice.id)
                                            delay(1200)
                                            app.refreshDevices(silent = true)
                                        } catch (e: ApiException) {
                                            error = e.userMessage()
                                        } finally {
                                            probingModels = false
                                        }
                                    }
                                }
                                .padding(horizontal = 6.dp, vertical = 3.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            if (probingModels) {
                                CircularProgressIndicator(Modifier.size(12.dp), color = Palette.Accent, strokeWidth = 1.6.dp)
                            } else {
                                Icon(Icons.Outlined.Refresh, "刷新探测", tint = Palette.Accent, modifier = Modifier.size(14.dp))
                            }
                            Spacer(Modifier.width(4.dp))
                            Text("刷新探测", fontSize = 12.sp, color = Palette.Accent, fontWeight = FontWeight.Medium)
                        }
                    }
                }
                Spacer(Modifier.height(6.dp))

                if (app.devices.isEmpty()) {
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(16.dp))
                            .background(Palette.Background)
                            .border(1.dp, Palette.Chip, RoundedCornerShape(16.dp))
                            .clickable { showPairing = true }
                            .padding(horizontal = 14.dp, vertical = 13.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("还没有可用设备，点击添加一台电脑", fontSize = 14.sp, color = Palette.Accent, modifier = Modifier.weight(1f))
                        Icon(Icons.Outlined.Add, null, tint = Palette.Accent, modifier = Modifier.size(18.dp))
                    }
                } else {
                    BoxWithConstraints(Modifier.fillMaxWidth()) {
                        val menuWidth = maxWidth
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(16.dp))
                                .background(Palette.Background)
                                .border(1.dp, Palette.Chip, RoundedCornerShape(16.dp))
                                .clickable { deviceMenuExpanded = true }
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Box(
                                Modifier
                                    .size(8.dp)
                                    .clip(CircleShape)
                                    .background(if (selectedDevice?.online == true) Palette.Success else Palette.Faint),
                            )
                            Spacer(Modifier.width(10.dp))
                            Column(Modifier.weight(1f)) {
                                Text(
                                    selectedDevice?.name ?: "请选择设备",
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = Palette.Ink,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                val sub = selectedDevice?.let { d ->
                                    val installedText = d.installedProviders.joinToString(" · ") { it.displayName }
                                        .ifBlank { if (d.online) "在线" else "离线" }
                                    "${d.platform.ifBlank { "设备" }} · $installedText"
                                } ?: ""
                                if (sub.isNotBlank()) {
                                    Text(
                                        sub,
                                        fontSize = 12.sp,
                                        color = Palette.Muted,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.padding(top = 2.dp),
                                    )
                                }
                            }
                            Spacer(Modifier.width(8.dp))
                            Icon(
                                if (deviceMenuExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                                "展开设备列表",
                                tint = Palette.Muted,
                                modifier = Modifier.size(20.dp),
                            )
                        }

                        DropdownMenu(
                            expanded = deviceMenuExpanded,
                            onDismissRequest = { deviceMenuExpanded = false },
                            containerColor = Palette.Surface,
                            modifier = Modifier.width(menuWidth),
                        ) {
                            app.devices.forEachIndexed { idx, d ->
                                if (idx > 0) HorizontalDivider(Modifier.padding(start = 14.dp), color = Palette.Chip)
                                val picked = d.id == deviceId
                                Row(
                                    Modifier
                                        .fillMaxWidth()
                                        .clickable {
                                            deviceId = d.id
                                            deviceMenuExpanded = false
                                            error = null
                                        }
                                        .padding(horizontal = 14.dp, vertical = 11.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Box(
                                        Modifier
                                            .size(8.dp)
                                            .clip(CircleShape)
                                            .background(if (d.online) Palette.Success else Palette.Faint),
                                    )
                                    Spacer(Modifier.width(10.dp))
                                    Column(Modifier.weight(1f)) {
                                        Text(
                                            d.name,
                                            fontSize = 14.sp,
                                            fontWeight = if (picked) FontWeight.SemiBold else FontWeight.Medium,
                                            color = Palette.Ink,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        val installedText = d.installedProviders.joinToString(" · ") { it.displayName }
                                            .ifBlank { if (d.online) "在线" else "离线" }
                                        Text(
                                            "${d.platform.ifBlank { "设备" }} · $installedText",
                                            fontSize = 12.sp,
                                            color = Palette.Muted,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                            modifier = Modifier.padding(top = 2.dp),
                                        )
                                    }
                                    if (picked) {
                                        Spacer(Modifier.width(8.dp))
                                        Icon(Icons.Outlined.Check, "已选择", tint = Palette.Ink, modifier = Modifier.size(19.dp))
                                    }
                                }
                            }
                            HorizontalDivider(Modifier.padding(start = 14.dp), color = Palette.Chip)
                            Row(
                                Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        deviceMenuExpanded = false
                                        showPairing = true
                                    }
                                    .padding(horizontal = 14.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Icon(Icons.Outlined.Add, null, tint = Palette.Accent, modifier = Modifier.size(17.dp))
                                Spacer(Modifier.width(8.dp))
                                Text("添加新设备", fontSize = 14.sp, color = Palette.Accent, fontWeight = FontWeight.Medium)
                            }
                        }
                    }
                }

                // 2.2 Agent Provider 下拉
                Spacer(Modifier.height(14.dp))
                Text("Agent Provider", fontSize = 12.sp, fontWeight = FontWeight.Medium, color = Palette.Muted)
                Spacer(Modifier.height(6.dp))

                BoxWithConstraints(Modifier.fillMaxWidth()) {
                    val menuWidth = maxWidth
                    val curCap = selectedDevice?.provider(provider)
                    val curInstalled = curCap?.installed == true
                    val ver = cleanVersionLabel(curCap?.version.orEmpty())
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(16.dp))
                            .background(Palette.Background)
                            .border(1.dp, Palette.Chip, RoundedCornerShape(16.dp))
                            .clickable { providerMenuExpanded = true }
                            .padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text(
                                providerDisplayName(provider),
                                fontSize = 14.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = Palette.Ink,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                            val sub = when {
                                selectedDevice == null -> "本地 CLI"
                                curInstalled -> buildString {
                                    append("已安装")
                                    if (ver.isNotBlank()) append(" $ver")
                                }
                                else -> "未检测到 CLI"
                            }
                            Text(
                                sub,
                                fontSize = 12.sp,
                                color = if (curInstalled) Palette.Success else Palette.Muted,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.padding(top = 2.dp),
                            )
                        }
                        Spacer(Modifier.width(8.dp))
                        Icon(
                            if (providerMenuExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                            "展开 Provider 列表",
                            tint = Palette.Muted,
                            modifier = Modifier.size(20.dp),
                        )
                    }

                    DropdownMenu(
                        expanded = providerMenuExpanded,
                        onDismissRequest = { providerMenuExpanded = false },
                        containerColor = Palette.Surface,
                        modifier = Modifier.width(menuWidth),
                    ) {
                        ProviderId.all.forEachIndexed { idx, pid ->
                            if (idx > 0) HorizontalDivider(Modifier.padding(start = 14.dp), color = Palette.Chip)
                            val cap = selectedDevice?.provider(pid)
                            val installed = cap?.installed == true
                            val picked = pid == provider
                            val pVer = cleanVersionLabel(cap?.version.orEmpty())
                            Row(
                                Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        provider = pid
                                        val def = cap?.defaultModel?.takeIf { it.isNotBlank() }
                                            ?: cap?.models?.firstOrNull()?.id
                                            ?: ""
                                        model = def
                                        providerMenuExpanded = false
                                    }
                                    .padding(horizontal = 14.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        providerDisplayName(pid),
                                        fontSize = 14.sp,
                                        fontWeight = if (picked) FontWeight.SemiBold else FontWeight.Medium,
                                        color = Palette.Ink,
                                    )
                                    val desc = when {
                                        selectedDevice == null -> "本地 CLI"
                                        installed -> buildString {
                                            append(if (pVer.isNotBlank()) "v$pVer" else "已安装")
                                            val count = cap?.models?.size ?: 0
                                            if (count > 0) append(" · $count 个可选模型")
                                        }
                                        else -> "未检测到"
                                    }
                                    Text(
                                        desc,
                                        fontSize = 12.sp,
                                        color = if (installed) Palette.Success else Palette.Muted,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.padding(top = 2.dp),
                                    )
                                }
                                if (picked) {
                                    Spacer(Modifier.width(8.dp))
                                    Icon(Icons.Outlined.Check, "已选择", tint = Palette.Ink, modifier = Modifier.size(19.dp))
                                }
                            }
                        }
                    }
                }

                // 2.3 模型下拉（仅展示本机真实探测到的模型）
                Spacer(Modifier.height(14.dp))
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("模型", fontSize = 12.sp, fontWeight = FontWeight.Medium, color = Palette.Muted)
                    if (availableModels.isNotEmpty()) {
                        Spacer(Modifier.width(6.dp))
                        Text("共 ${availableModels.size} 个本地可选", fontSize = 11.sp, color = Palette.Faint)
                    }
                }
                Spacer(Modifier.height(6.dp))

                if (availableModels.isEmpty()) {
                    val hint = when {
                        selectedDevice == null -> "请先选择运行设备"
                        !selectedDevice.online -> "设备当前离线，上线后可获取本机可选模型列表"
                        selectedProviderCap?.installed != true -> "该设备未检测到 ${providerDisplayName(provider)} CLI"
                        else -> "暂未获取到本机模型列表，点击右上角「刷新探测」"
                    }
                    Box(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(16.dp))
                            .background(Palette.Background)
                            .border(1.dp, Palette.Chip, RoundedCornerShape(16.dp))
                            .padding(horizontal = 14.dp, vertical = 13.dp),
                    ) {
                        Text(hint, fontSize = 13.sp, color = Palette.Muted)
                    }
                } else {
                    val current = availableModels.firstOrNull { it.id == model }
                    val useSheet = availableModels.size > 10
                    BoxWithConstraints(Modifier.fillMaxWidth()) {
                        val menuWidth = maxWidth
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(16.dp))
                                .background(Palette.Background)
                                .border(1.dp, Palette.Chip, RoundedCornerShape(16.dp))
                                .clickable {
                                    if (useSheet) showModelPicker = true else modelMenuExpanded = true
                                }
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(Modifier.weight(1f)) {
                                Text(
                                    current?.displayLabel ?: model.ifBlank { "请选择模型" },
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = Palette.Ink,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                val sub = when {
                                    current != null && current.id != current.displayLabel -> current.id
                                    current != null && current.description.isNotBlank() -> current.description
                                    else -> ""
                                }
                                if (sub.isNotBlank()) {
                                    Text(
                                        sub,
                                        fontSize = 12.sp,
                                        fontFamily = if (current != null && sub == current.id) FontFamily.Monospace else FontFamily.Default,
                                        color = Palette.Muted,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.padding(top = 2.dp),
                                    )
                                }
                            }
                            Spacer(Modifier.width(8.dp))
                            Icon(
                                if (modelMenuExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                                "展开模型列表",
                                tint = Palette.Muted,
                                modifier = Modifier.size(20.dp),
                            )
                        }

                        if (!useSheet) {
                            DropdownMenu(
                                expanded = modelMenuExpanded,
                                onDismissRequest = { modelMenuExpanded = false },
                                containerColor = Palette.Surface,
                                modifier = Modifier.width(menuWidth).heightIn(max = 380.dp),
                            ) {
                                availableModels.forEachIndexed { idx, m ->
                                    if (idx > 0) HorizontalDivider(Modifier.padding(start = 14.dp), color = Palette.Chip)
                                    ModelOptionRow(
                                        item = m,
                                        selected = model == m.id,
                                        onClick = {
                                            model = m.id
                                            modelMenuExpanded = false
                                        },
                                    )
                                }
                            }
                        }
                    }
                }

                // 2.4 Claude Code 权限模式下拉
                if (provider == ProviderId.CLAUDE) {
                    Spacer(Modifier.height(14.dp))
                    Text("权限模式（Claude Code）", fontSize = 12.sp, fontWeight = FontWeight.Medium, color = Palette.Muted)
                    Spacer(Modifier.height(6.dp))
                    val curPerm = permissionModes.firstOrNull { it.id == permissionMode } ?: permissionModes.first()
                    BoxWithConstraints(Modifier.fillMaxWidth()) {
                        val menuWidth = maxWidth
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(16.dp))
                                .background(Palette.Background)
                                .border(1.dp, Palette.Chip, RoundedCornerShape(16.dp))
                                .clickable { permMenuExpanded = true }
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(Modifier.weight(1f)) {
                                Text(curPerm.label, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                                Text(curPerm.desc, fontSize = 12.sp, color = Palette.Muted, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 2.dp))
                            }
                            Spacer(Modifier.width(8.dp))
                            Icon(
                                if (permMenuExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                                "展开权限模式",
                                tint = Palette.Muted,
                                modifier = Modifier.size(20.dp),
                            )
                        }
                        DropdownMenu(
                            expanded = permMenuExpanded,
                            onDismissRequest = { permMenuExpanded = false },
                            containerColor = Palette.Surface,
                            modifier = Modifier.width(menuWidth),
                        ) {
                            permissionModes.forEachIndexed { idx, opt ->
                                if (idx > 0) HorizontalDivider(Modifier.padding(start = 14.dp), color = Palette.Chip)
                                val picked = opt.id == permissionMode
                                Row(
                                    Modifier
                                        .fillMaxWidth()
                                        .clickable {
                                            permissionMode = opt.id
                                            permMenuExpanded = false
                                        }
                                        .padding(horizontal = 14.dp, vertical = 11.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Column(Modifier.weight(1f)) {
                                        Text(opt.label, fontSize = 14.sp, fontWeight = if (picked) FontWeight.SemiBold else FontWeight.Medium, color = Palette.Ink)
                                        Text(opt.desc, fontSize = 12.sp, color = Palette.Muted, modifier = Modifier.padding(top = 2.dp))
                                    }
                                    if (picked) {
                                        Spacer(Modifier.width(8.dp))
                                        Icon(Icons.Outlined.Check, "已选择", tint = Palette.Ink, modifier = Modifier.size(19.dp))
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 3. 工作目录
            SectionLabel("工作目录", "智能体在目标设备上执行命令和读写代码的目录（留空则使用默认目录）")
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(22.dp))
                    .background(Palette.Surface)
                    .padding(16.dp),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    FormField(
                        value = deviceDir,
                        onValueChange = { deviceDir = it },
                        placeholder = "目录路径，如 ~/projects/app",
                        monospace = true,
                        modifier = Modifier.weight(1f),
                    )
                    if (selectedDevice?.online == true) {
                        Spacer(Modifier.width(8.dp))
                        Box(
                            Modifier
                                .size(46.dp)
                                .clip(RoundedCornerShape(14.dp))
                                .background(Palette.Chip)
                                .clickable { showDirPicker = true },
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(Icons.Outlined.Folder, "浏览目录", tint = Palette.Ink, modifier = Modifier.size(20.dp))
                        }
                    }
                }
            }

            // 4. 高级配置（可折叠，包含 GitHub 仓库、初始化脚本、环境变量、系统设定）
            Spacer(Modifier.height(18.dp))
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(22.dp))
                    .background(Palette.Surface)
                    .padding(16.dp),
            ) {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .clickable { showAdvanced = !showAdvanced },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(
                        Modifier.size(36.dp).clip(RoundedCornerShape(11.dp)).background(Palette.Background),
                        contentAlignment = Alignment.Center,
                    ) {
                        Icon(Icons.Outlined.Tune, null, tint = Palette.Ink, modifier = Modifier.size(19.dp))
                    }
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text("高级配置（可选）", fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                        Text(
                            advancedSummary,
                            fontSize = 12.sp,
                            color = Palette.Muted,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.padding(top = 2.dp),
                        )
                    }
                    Icon(
                        if (showAdvanced) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                        if (showAdvanced) "收起高级配置" else "展开高级配置",
                        tint = Palette.Muted,
                        modifier = Modifier.size(22.dp),
                    )
                }

                AnimatedVisibility(visible = showAdvanced) {
                    Column(
                        Modifier.padding(top = 16.dp),
                        verticalArrangement = Arrangement.spacedBy(18.dp),
                    ) {
                        HorizontalDivider(color = Palette.Chip)

                        // 4.1 GitHub 仓库与分支
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("GitHub 仓库", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                            Text("绑定后创建智能体时会自动在工作目录克隆该仓库", fontSize = 12.sp, color = Palette.Muted)
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                FormField(
                                    value = githubRepo,
                                    onValueChange = { githubRepo = it },
                                    placeholder = "owner/repo 或完整 Git URL",
                                    monospace = true,
                                    modifier = Modifier.weight(1f),
                                )
                                Spacer(Modifier.width(8.dp))
                                Box(
                                    Modifier
                                        .height(46.dp)
                                        .clip(RoundedCornerShape(14.dp))
                                        .background(Palette.Chip)
                                        .clickable {
                                            if (app.githubStatus?.connected == true) showRepoPicker = true
                                            else showGitHubConnect = true
                                        }
                                        .padding(horizontal = 12.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Icon(Icons.Outlined.Code, null, tint = Palette.Ink, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text(if (app.githubStatus?.connected == true) "选择" else "连接", fontSize = 13.sp, color = Palette.Ink)
                                    }
                                }
                            }
                            FormField(
                                value = githubBranch,
                                onValueChange = { githubBranch = it },
                                placeholder = "分支（可选，默认使用仓库主分支）",
                                monospace = true,
                            )
                        }

                        HorizontalDivider(color = Palette.Chip)

                        // 4.2 初始化脚本
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text("初始化脚本", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                            Text("创建智能体并克隆仓库后自动执行，如安装依赖、构建环境", fontSize = 12.sp, color = Palette.Muted)
                            FormField(
                                value = initScript,
                                onValueChange = { initScript = it },
                                placeholder = "# 示例：\nnpm install\ncp .env.example .env",
                                singleLine = false,
                                minLines = 3,
                                monospace = true,
                                fontSize = 13,
                            )
                        }

                        HorizontalDivider(color = Palette.Chip)

                        // 4.3 环境变量
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("环境变量", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                            Text("AES-256-GCM 加密存储，自动注入初始化脚本与每轮运行环境", fontSize = 12.sp, color = Palette.Muted)
                            if (!envLoaded) {
                                CircularProgressIndicator(Modifier.size(18.dp).align(Alignment.CenterHorizontally), color = Palette.Muted, strokeWidth = 2.dp)
                            } else {
                                envRows.forEachIndexed { idx, row ->
                                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                                        FormField(
                                            value = row.key,
                                            onValueChange = {
                                                envRows[idx] = row.copy(key = it)
                                                envTouched = true
                                            },
                                            placeholder = "KEY",
                                            monospace = true,
                                            fontSize = 13,
                                            modifier = Modifier.weight(0.42f),
                                        )
                                        Spacer(Modifier.width(6.dp))
                                        FormField(
                                            value = row.value,
                                            onValueChange = {
                                                envRows[idx] = row.copy(value = it)
                                                envTouched = true
                                            },
                                            placeholder = "VALUE",
                                            monospace = true,
                                            fontSize = 13,
                                            visualTransformation = if (row.revealed) VisualTransformation.None else PasswordVisualTransformation(),
                                            modifier = Modifier.weight(0.58f),
                                        )
                                        IconButton(
                                            onClick = { envRows[idx] = row.copy(revealed = !row.revealed) },
                                            modifier = Modifier.size(32.dp),
                                        ) {
                                            Icon(
                                                if (row.revealed) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                                null,
                                                tint = Palette.Muted,
                                                modifier = Modifier.size(17.dp),
                                            )
                                        }
                                        IconButton(
                                            onClick = {
                                                envRows.removeAt(idx)
                                                envTouched = true
                                            },
                                            modifier = Modifier.size(32.dp),
                                        ) {
                                            Icon(Icons.Outlined.Delete, null, tint = Palette.Muted, modifier = Modifier.size(17.dp))
                                        }
                                    }
                                }
                                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    TextButton(
                                        onClick = {
                                            envRows += EnvRowState("", "", revealed = true)
                                            envTouched = true
                                        },
                                    ) {
                                        Icon(Icons.Outlined.Add, null, tint = Palette.Ink, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text("添加变量", color = Palette.Ink, fontSize = 13.sp)
                                    }
                                    TextButton(onClick = { showPasteEnv = true }) {
                                        Icon(Icons.Outlined.ContentPaste, null, tint = Palette.Accent, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text("粘贴 .env", color = Palette.Accent, fontSize = 13.sp)
                                    }
                                }
                            }
                        }

                        HorizontalDivider(color = Palette.Chip)

                        // 4.4 连接器（远程 MCP）
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                                Text("连接器（远程 MCP）", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink, modifier = Modifier.weight(1f))
                                TextButton(onClick = { app.open(Screen.Connectors) }) {
                                    Text("管理连接器", fontSize = 12.sp, color = Palette.Accent)
                                }
                            }
                            if (provider == ProviderId.PI) {
                                Text("提示：当前 Pi 引擎暂不支持按轮次注入远程 MCP，切换为 Claude Code 或 Codex 后生效。", fontSize = 11.sp, color = Palette.Warning)
                            }
                            if (app.connectors.isEmpty()) {
                                Text(
                                    "还没有配置远程 MCP 连接器，点击右上角「管理连接器」添加后即可在此勾选启用。",
                                    fontSize = 12.sp,
                                    color = Palette.Muted,
                                )
                            } else {
                                FlowRow(
                                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                                    verticalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    app.connectors.forEach { c ->
                                        val checked = c.id in selectedConnectors || c.slug in selectedConnectors
                                        Row(
                                            Modifier
                                                .clip(RoundedCornerShape(14.dp))
                                                .background(if (checked) Palette.Accent.copy(alpha = 0.14f) else Palette.Chip)
                                                .border(
                                                    1.dp,
                                                    if (checked) Palette.Accent else Palette.Border,
                                                    RoundedCornerShape(14.dp),
                                                )
                                                .clickable {
                                                    if (checked) {
                                                        selectedConnectors.removeAll { it == c.id || it == c.slug }
                                                    } else {
                                                        selectedConnectors += c.id
                                                    }
                                                }
                                                .padding(horizontal = 12.dp, vertical = 7.dp),
                                            verticalAlignment = Alignment.CenterVertically,
                                        ) {
                                            Text(
                                                if (checked) "✓ ${c.name}" else c.name,
                                                fontSize = 13.sp,
                                                fontWeight = if (checked) FontWeight.Medium else FontWeight.Normal,
                                                color = if (checked) Palette.Accent else Palette.Ink,
                                            )
                                            if (c.tools.isNotEmpty()) {
                                                Spacer(Modifier.width(5.dp))
                                                Text("${c.tools.size}", fontSize = 11.sp, color = Palette.Muted)
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        HorizontalDivider(color = Palette.Chip)

                        // 4.5 系统设定 / Instructions
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text("系统设定 / Instructions", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                            Text("补充给这个智能体的角色说明、编码规范或常用偏好", fontSize = 12.sp, color = Palette.Muted)
                            FormField(
                                value = instructions,
                                onValueChange = { instructions = it },
                                placeholder = "例如：你是后端架构师，改完代码后自动运行 go test ./...",
                                singleLine = false,
                                minLines = 3,
                                fontSize = 14,
                            )
                        }
                    }
                }
            }

            error?.let {
                Spacer(Modifier.height(12.dp))
                Text(it, color = Palette.Danger, fontSize = 13.sp, modifier = Modifier.padding(horizontal = 4.dp))
            }

            Spacer(Modifier.height(24.dp))
        }

        // 底部操作栏（保持可点击，缺失必填项时给出明确提示）
        Column(Modifier.fillMaxWidth().background(Palette.Background)) {
            HorizontalDivider(color = Palette.Chip.copy(alpha = 0.6f))
            Box(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp)) {
                PrimaryButton(
                    text = if (isEdit) "保存修改" else "创建并开始对话",
                    enabled = !saving,
                    loading = saving,
                    onClick = { save() },
                )
            }
        }
    }

    if (showPairing) {
        DevicePairingSheet(
            app = app,
            onDismiss = { showPairing = false },
            onEnrolled = { dev -> deviceId = dev.id },
        )
    }

    if (showModelPicker) {
        ModelPickerSheet(
            providerName = providerDisplayName(provider),
            models = availableModels,
            selectedId = model,
            onDismiss = { showModelPicker = false },
            onPicked = { picked ->
                model = picked.id
                showModelPicker = false
            },
        )
    }

    if (showDirPicker && selectedDevice != null) {
        DirectoryPickerSheet(
            app = app,
            deviceId = selectedDevice.id,
            initialPath = deviceDir.ifBlank { selectedDevice.homeDir },
            onDismiss = { showDirPicker = false },
            onPicked = { picked ->
                deviceDir = picked
                showDirPicker = false
            },
        )
    }

    if (showRepoPicker) {
        GitHubRepoPickerSheet(
            app = app,
            onDismiss = { showRepoPicker = false },
            onPicked = { repo ->
                githubRepo = repo.fullName
                if (githubBranch.isBlank()) githubBranch = repo.defaultBranch
                if (name.isBlank()) name = repo.fullName.substringAfterLast('/')
                showRepoPicker = false
            },
        )
    }

    if (showGitHubConnect) {
        GitHubConnectDialog(app) {
            showGitHubConnect = false
            if (app.githubStatus?.connected == true) showRepoPicker = true
        }
    }

    if (showPasteEnv) {
        var raw by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { showPasteEnv = false },
            title = { Text("粘贴 .env 内容") },
            text = {
                FormField(
                    value = raw,
                    onValueChange = { raw = it },
                    placeholder = "API_KEY=xxx\nNODE_ENV=development",
                    singleLine = false,
                    minLines = 5,
                    monospace = true,
                    fontSize = 13,
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        raw.lines().forEach { line ->
                            val trimmed = line.trim().removePrefix("export ").trim()
                            if (trimmed.isEmpty() || trimmed.startsWith("#")) return@forEach
                            val eq = trimmed.indexOf('=')
                            if (eq <= 0) return@forEach
                            val k = trimmed.substring(0, eq).trim()
                            val v = trimmed.substring(eq + 1).trim().removeSurrounding("\"").removeSurrounding("'")
                            val existingIdx = envRows.indexOfFirst { it.key == k }
                            if (existingIdx >= 0) envRows[existingIdx] = EnvRowState(k, v, revealed = false)
                            else envRows += EnvRowState(k, v, revealed = false)
                        }
                        envTouched = true
                        showPasteEnv = false
                    },
                ) { Text("导入", color = Palette.Ink) }
            },
            dismissButton = { TextButton({ showPasteEnv = false }) { Text("取消", color = Palette.Muted) } },
            containerColor = Palette.Surface,
        )
    }
}

@Composable
private fun SectionLabel(title: String, subtitle: String) {
    Spacer(Modifier.height(18.dp))
    Text(title, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink, modifier = Modifier.padding(start = 4.dp))
    Text(subtitle, fontSize = 12.sp, color = Palette.Muted, modifier = Modifier.padding(start = 4.dp, top = 2.dp, bottom = 8.dp))
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun DirectoryPickerSheet(
    app: AppController,
    deviceId: String,
    initialPath: String,
    onDismiss: () -> Unit,
    onPicked: (String) -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var currentPath by remember { mutableStateOf(initialPath) }
    var listing by remember { mutableStateOf<ListDirsResponse?>(null) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf<String?>(null) }

    fun load(path: String) {
        loading = true
        error = null
        scope.launch {
            try {
                val res = app.api.listDeviceDirs(deviceId, path)
                listing = res
                if (res.path.isNotBlank()) currentPath = res.path
                if (res.error.isNotBlank()) error = res.error
            } catch (e: ApiException) {
                error = e.userMessage()
            } finally {
                loading = false
            }
        }
    }

    LaunchedEffect(deviceId) { load(initialPath) }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = Palette.Sheet, dragHandle = null) {
        Column(
            Modifier
                .fillMaxWidth()
                .heightIn(max = 560.dp)
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 18.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 40.dp) { scope.launch { sheetState.hide(); onDismiss() } }
                Spacer(Modifier.width(12.dp))
                Text("选择工作目录", fontSize = 18.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                TextButton(
                    onClick = { onPicked(currentPath) },
                    enabled = currentPath.isNotBlank(),
                ) {
                    Text("选定此目录", color = Palette.Accent, fontWeight = FontWeight.SemiBold)
                }
            }
            Spacer(Modifier.height(10.dp))
            Text(
                currentPath.ifBlank { "~" },
                fontSize = 12.sp,
                fontFamily = FontFamily.Monospace,
                color = Palette.Muted,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(Palette.Surface)
                    .padding(horizontal = 12.dp, vertical = 8.dp),
            )
            Spacer(Modifier.height(10.dp))
            when {
                loading -> Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(Modifier.size(22.dp), color = Palette.Ink, strokeWidth = 2.dp)
                }
                error != null -> Text(error!!, color = Palette.Danger, fontSize = 13.sp, modifier = Modifier.padding(12.dp))
                else -> {
                    val res = listing
                    LazyColumn(
                        Modifier
                            .weight(1f, fill = false)
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(18.dp))
                            .background(Palette.Surface),
                    ) {
                        val parent = res?.parent.orEmpty()
                        if (parent.isNotBlank() && parent != currentPath) {
                            item(key = "..") {
                                Row(
                                    Modifier.fillMaxWidth().clickable { load(parent) }.padding(horizontal = 16.dp, vertical = 13.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Icon(Icons.Outlined.ArrowUpward, null, tint = Palette.Muted, modifier = Modifier.size(18.dp))
                                    Spacer(Modifier.width(10.dp))
                                    Text("返回上一级", fontSize = 14.sp, color = Palette.Muted)
                                }
                                HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
                            }
                        }
                        val dirs = res?.dirs.orEmpty()
                        if (dirs.isEmpty()) {
                            item(key = "empty") {
                                Text("当前目录下没有子文件夹", fontSize = 13.sp, color = Palette.Muted, modifier = Modifier.padding(18.dp))
                            }
                        } else {
                            items(dirs, key = { it.path }) { entry ->
                                Row(
                                    Modifier.fillMaxWidth().clickable { load(entry.path) }.padding(horizontal = 16.dp, vertical = 13.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Icon(Icons.Outlined.Folder, null, tint = Palette.Accent, modifier = Modifier.size(18.dp))
                                    Spacer(Modifier.width(10.dp))
                                    Text(
                                        entry.name,
                                        fontSize = 14.sp,
                                        color = Palette.Ink,
                                        modifier = Modifier.weight(1f),
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    if (entry.isGit) {
                                        Spacer(Modifier.width(6.dp))
                                        StatusChip("git", Palette.Accent)
                                    }
                                }
                                HorizontalDivider(Modifier.padding(start = 44.dp), color = Palette.Chip)
                            }
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun GitHubRepoPickerSheet(
    app: AppController,
    onDismiss: () -> Unit,
    onPicked: (GitHubRepo) -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var query by remember { mutableStateOf("") }
    var repos by remember { mutableStateOf<List<GitHubRepo>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        try {
            repos = app.api.githubRepos()
        } catch (e: ApiException) {
            error = e.userMessage()
        } finally {
            loading = false
        }
    }

    val filtered = remember(repos, query) {
        val q = query.trim().lowercase()
        if (q.isEmpty()) repos
        else repos.filter { it.fullName.lowercase().contains(q) || it.description.lowercase().contains(q) }
    }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = Palette.Sheet, dragHandle = null) {
        Column(
            Modifier
                .fillMaxWidth()
                .heightIn(max = 580.dp)
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 18.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 40.dp) { scope.launch { sheetState.hide(); onDismiss() } }
                Spacer(Modifier.width(12.dp))
                Text("选择 GitHub 仓库", fontSize = 18.sp, fontWeight = FontWeight.SemiBold)
            }
            Spacer(Modifier.height(12.dp))
            RoundField(
                value = query,
                onValueChange = { query = it },
                placeholder = "搜索仓库名…",
                fontSize = 15,
                trailing = if (query.isNotEmpty()) {
                    {
                        IconButton(onClick = { query = "" }, modifier = Modifier.size(30.dp)) {
                            Icon(Icons.Outlined.Close, "清空", tint = Palette.Muted, modifier = Modifier.size(18.dp))
                        }
                    }
                } else null,
            )
            Spacer(Modifier.height(12.dp))
            when {
                loading -> Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(Modifier.size(22.dp), color = Palette.Ink, strokeWidth = 2.dp)
                }
                error != null -> Text(error!!, color = Palette.Danger, fontSize = 13.sp, modifier = Modifier.padding(12.dp))
                filtered.isEmpty() -> Text("没有找到匹配的仓库", color = Palette.Muted, fontSize = 14.sp, modifier = Modifier.padding(16.dp))
                else -> LazyColumn(
                    Modifier
                        .weight(1f, fill = false)
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(18.dp))
                        .background(Palette.Surface),
                ) {
                    items(filtered, key = { it.fullName }) { repo ->
                        Column(
                            Modifier
                                .fillMaxWidth()
                                .clickable { onPicked(repo) }
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(repo.fullName, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = Palette.Ink, modifier = Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                                if (repo.private) {
                                    Spacer(Modifier.width(6.dp))
                                    Icon(Icons.Outlined.Lock, "私有仓库", tint = Palette.Muted, modifier = Modifier.size(14.dp))
                                }
                            }
                            if (repo.description.isNotBlank()) {
                                Text(repo.description, fontSize = 12.sp, color = Palette.Muted, maxLines = 2, overflow = TextOverflow.Ellipsis, modifier = Modifier.padding(top = 2.dp))
                            }
                        }
                        HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
                    }
                }
            }
        }
    }
}

@Composable
private fun ModelOptionRow(
    item: ModelInfo,
    selected: Boolean,
    onClick: () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 11.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(
                item.displayLabel,
                fontSize = 14.sp,
                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                color = Palette.Ink,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (item.id != item.displayLabel) {
                Text(
                    item.id,
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    color = Palette.Muted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(top = 1.dp),
                )
            }
            if (item.description.isNotBlank()) {
                Text(
                    item.description,
                    fontSize = 12.sp,
                    color = Palette.Muted,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(top = 2.dp),
                )
            }
        }
        Spacer(Modifier.width(10.dp))
        if (selected) {
            Icon(Icons.Outlined.Check, "已选择", tint = Palette.Ink, modifier = Modifier.size(19.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ModelPickerSheet(
    providerName: String,
    models: List<ModelInfo>,
    selectedId: String,
    onDismiss: () -> Unit,
    onPicked: (ModelInfo) -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    var query by remember { mutableStateOf("") }

    val filtered = remember(models, query) {
        val q = query.trim().lowercase()
        if (q.isEmpty()) models
        else models.filter {
            it.id.lowercase().contains(q) ||
                it.label.lowercase().contains(q) ||
                it.description.lowercase().contains(q)
        }
    }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheetState, containerColor = Palette.Sheet, dragHandle = null) {
        Column(
            Modifier
                .fillMaxWidth()
                .heightIn(max = 580.dp)
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 18.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircleButton(Icons.Outlined.Close, "关闭", size = 40.dp) { scope.launch { sheetState.hide(); onDismiss() } }
                Spacer(Modifier.width(12.dp))
                Text("选择 $providerName 模型", fontSize = 18.sp, fontWeight = FontWeight.SemiBold)
            }
            Spacer(Modifier.height(12.dp))
            RoundField(
                value = query,
                onValueChange = { query = it },
                placeholder = "搜索模型名称或 ID…",
                fontSize = 15,
                trailing = if (query.isNotEmpty()) {
                    {
                        IconButton(onClick = { query = "" }, modifier = Modifier.size(30.dp)) {
                            Icon(Icons.Outlined.Close, "清空", tint = Palette.Muted, modifier = Modifier.size(18.dp))
                        }
                    }
                } else null,
            )
            Spacer(Modifier.height(12.dp))
            if (filtered.isEmpty()) {
                Text("没有找到匹配的模型", color = Palette.Muted, fontSize = 14.sp, modifier = Modifier.padding(16.dp))
            } else {
                LazyColumn(
                    Modifier
                        .weight(1f, fill = false)
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(18.dp))
                        .background(Palette.Surface),
                ) {
                    items(filtered, key = { it.id }) { m ->
                        ModelOptionRow(
                            item = m,
                            selected = m.id == selectedId,
                            onClick = { onPicked(m) },
                        )
                        HorizontalDivider(Modifier.padding(start = 14.dp), color = Palette.Chip)
                    }
                }
            }
        }
    }
}
