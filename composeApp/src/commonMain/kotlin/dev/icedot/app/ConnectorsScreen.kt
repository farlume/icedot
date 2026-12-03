package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.DeleteOutline
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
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
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import dev.icedot.shared.ApiException
import dev.icedot.shared.Connector
import dev.icedot.shared.ConnectorDraft
import dev.icedot.shared.ConnectorOAuthStartRequest
import dev.icedot.shared.ConnectorPreset
import dev.icedot.shared.userMessage
import kotlinx.coroutines.launch

@OptIn(ExperimentalLayoutApi::class, ExperimentalMaterial3Api::class)
@Composable
fun ConnectorsScreen(app: AppController, showBackButton: Boolean = true) {
    val scope = rememberCoroutineScope()
    var editing by remember { mutableStateOf<Connector?>(null) }
    var presetToCreate by remember { mutableStateOf<ConnectorPreset?>(null) }
    var showCreateCustom by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf<Connector?>(null) }
    var testingId by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        app.refreshConnectors(silent = app.connectors.isNotEmpty() || app.connectorPresets.isNotEmpty())
        app.refreshGitHub(silent = true)
    }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) {
        app.refreshConnectors(silent = true)
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(Palette.Background)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        // 顶栏
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (showBackButton) {
                CircleButton(Icons.AutoMirrored.Outlined.ArrowBack, "返回", size = 44.dp) { app.back() }
                Spacer(Modifier.width(10.dp))
            }
            Column(Modifier.weight(1f)) {
                Text("连接器中心", fontSize = 20.sp, fontWeight = FontWeight.Bold, color = Palette.Ink)
                Text("为个人助理接入远程 MCP 与外部服务", fontSize = 12.sp, color = Palette.Muted)
            }
            CircleButton(Icons.Outlined.Refresh, "刷新", size = 40.dp) {
                app.refreshConnectors()
            }
            Spacer(Modifier.width(8.dp))
            CircleButton(Icons.Outlined.Add, "添加自定义连接器", size = 40.dp) {
                showCreateCustom = true
            }
        }

        Column(
            Modifier
                .weight(1f)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 6.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            // 已配置连接器
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text("已配置的远程 MCP 连接器", fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                if (app.connectorsLoading && app.connectors.isEmpty()) {
                    Box(Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(Modifier.size(22.dp), color = Palette.Ink, strokeWidth = 2.dp)
                    }
                } else if (app.connectors.isEmpty()) {
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(20.dp))
                            .background(Palette.Surface)
                            .clickable { showCreateCustom = true }
                            .padding(20.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Icon(Icons.Outlined.Extension, null, tint = Palette.Faint, modifier = Modifier.size(34.dp))
                        Spacer(Modifier.height(8.dp))
                        Text("还没有添加远程 MCP 连接器", fontSize = 14.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                        Spacer(Modifier.height(4.dp))
                        Text(
                            "可从下方推荐预设一键添加，或点击右上角「+」接入任意 Streamable HTTP MCP 服务",
                            fontSize = 12.sp,
                            color = Palette.Muted,
                        )
                    }
                } else {
                    app.connectors.forEach { c ->
                        ConnectorCard(
                            connector = c,
                            testing = testingId == c.id,
                            onTest = {
                                if (testingId != null) return@ConnectorCard
                                testingId = c.id
                                scope.launch {
                                    try {
                                        val res = app.api.testConnector(c.id)
                                        res.connector?.let { app.upsertConnector(it) }
                                        app.toast = if (res.ok) {
                                            "连接成功 · 发现 ${res.tools.size} 个可用工具"
                                        } else {
                                            "连接失败：${res.error.ifBlank { "请检查地址与凭据" }}"
                                        }
                                    } catch (e: ApiException) {
                                        app.report(e)
                                    } finally {
                                        testingId = null
                                    }
                                }
                            },
                            onEdit = { editing = c },
                            onDelete = { deleting = c },
                        )
                    }
                }
            }

            // 推荐预设目录
            val existingSlugs = app.connectors.map { it.slug }.toSet()
            val mcpPresets = app.connectorPresets.filter { it.kind == "mcp_http" || it.kind == "google" }
            if (mcpPresets.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("常用连接器预设", fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = Palette.Ink)
                    Column(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(20.dp))
                            .background(Palette.Surface),
                    ) {
                        mcpPresets.forEachIndexed { idx, preset ->
                            val added = preset.slug in existingSlugs
                            Row(
                                Modifier
                                    .fillMaxWidth()
                                    .clickable(enabled = !added) { presetToCreate = preset }
                                    .padding(horizontal = 16.dp, vertical = 13.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(Modifier.weight(1f)) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Text(preset.name, fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                                        if (preset.supportsOAuth) {
                                            Spacer(Modifier.width(6.dp))
                                            Text(
                                                "一键授权",
                                                fontSize = 10.sp,
                                                color = Palette.Accent,
                                                modifier = Modifier
                                                    .clip(RoundedCornerShape(6.dp))
                                                    .background(Palette.Accent.copy(alpha = 0.12f))
                                                    .padding(horizontal = 6.dp, vertical = 2.dp),
                                            )
                                        } else if (!preset.needsAuth) {
                                            Spacer(Modifier.width(6.dp))
                                            Text(
                                                "免密钥",
                                                fontSize = 10.sp,
                                                color = Palette.Success,
                                                modifier = Modifier
                                                    .clip(RoundedCornerShape(6.dp))
                                                    .background(Palette.Success.copy(alpha = 0.12f))
                                                    .padding(horizontal = 6.dp, vertical = 2.dp),
                                            )
                                        }
                                    }
                                    if (preset.description.isNotBlank()) {
                                        Spacer(Modifier.height(2.dp))
                                        Text(preset.description, fontSize = 12.sp, color = Palette.Muted)
                                    }
                                }
                                Spacer(Modifier.width(10.dp))
                                if (added) {
                                    Text(
                                        "已添加",
                                        fontSize = 12.sp,
                                        color = Palette.Success,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(10.dp))
                                            .background(Palette.Success.copy(alpha = 0.12f))
                                            .padding(horizontal = 10.dp, vertical = 5.dp),
                                    )
                                } else {
                                    Text(
                                        "添加",
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Medium,
                                        color = Palette.Accent,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(10.dp))
                                            .background(Palette.Accent.copy(alpha = 0.12f))
                                            .padding(horizontal = 12.dp, vertical = 5.dp),
                                    )
                                }
                            }
                            if (idx < mcpPresets.lastIndex) {
                                Box(Modifier.fillMaxWidth().padding(horizontal = 16.dp).height(1.dp).background(Palette.Border))
                            }
                        }
                    }
                }
            }

            Text(
                "添加后可在「助理设置 → 连接器」按需启用，凭据加密存储。",
                fontSize = 12.sp,
                color = Palette.Faint,
                modifier = Modifier.padding(horizontal = 4.dp),
            )
            Spacer(Modifier.height(16.dp))
        }
    }

    if (showCreateCustom || presetToCreate != null || editing != null) {
        ConnectorEditorSheet(
            app = app,
            existing = editing,
            preset = presetToCreate,
            onDismiss = {
                showCreateCustom = false
                presetToCreate = null
                editing = null
            },
            onSaved = { saved ->
                app.upsertConnector(saved)
                showCreateCustom = false
                presetToCreate = null
                editing = null
            },
        )
    }

    deleting?.let { target ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("删除连接器「${target.name}」？") },
            text = { Text("删除后将清除加密存储的凭据，已绑定该连接器的助理将不再加载其工具。") },
            confirmButton = {
                TextButton(
                    onClick = {
                        val id = target.id
                        deleting = null
                        scope.launch {
                            try {
                                app.api.deleteConnector(id)
                                app.removeConnector(id)
                                app.toast = "已删除连接器"
                            } catch (e: ApiException) {
                                app.report(e)
                            }
                        }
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

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ConnectorCard(
    connector: Connector,
    testing: Boolean,
    onTest: () -> Unit,
    onEdit: () -> Unit,
    onDelete: () -> Unit,
) {
    var toolsExpanded by remember(connector.id) { mutableStateOf(false) }

    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(20.dp))
            .background(Palette.Surface)
            .border(1.dp, Palette.Border, RoundedCornerShape(20.dp))
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(
                        connector.name,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = Palette.Ink,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    Text(
                        connector.slug,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        color = Palette.Muted,
                        maxLines = 1,
                        softWrap = false,
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(Palette.Chip)
                            .padding(horizontal = 6.dp, vertical = 2.dp),
                    )
                    if (connector.hasSecret) {
                        Icon(Icons.Outlined.Lock, "已加密凭据", tint = Palette.Muted, modifier = Modifier.size(13.dp))
                    }
                }
                Spacer(Modifier.height(2.dp))
                Text(
                    if (connector.kind == "google") "Gmail · Google 日历 · Google Drive（内置）" else connector.url,
                    fontSize = 12.sp,
                    fontFamily = if (connector.kind == "google") FontFamily.Default else FontFamily.Monospace,
                    color = Palette.Muted,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            IconButton(onClick = onTest, enabled = !testing) {
                if (testing) {
                    CircularProgressIndicator(Modifier.size(16.dp), color = Palette.Accent, strokeWidth = 2.dp)
                } else {
                    Icon(Icons.Outlined.PlayArrow, "测试连接", tint = Palette.Accent, modifier = Modifier.size(20.dp))
                }
            }
            IconButton(onClick = onEdit) {
                Icon(Icons.Outlined.Edit, "编辑", tint = Palette.Muted, modifier = Modifier.size(18.dp))
            }
            IconButton(onClick = onDelete) {
                Icon(Icons.Outlined.DeleteOutline, "删除", tint = Palette.Danger, modifier = Modifier.size(18.dp))
            }
        }

        if (connector.lastError.isNotBlank()) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(Palette.Danger.copy(alpha = 0.1f))
                    .padding(horizontal = 10.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.ErrorOutline, null, tint = Palette.Danger, modifier = Modifier.size(14.dp))
                Spacer(Modifier.width(6.dp))
                Text(connector.lastError, fontSize = 11.sp, color = Palette.Danger, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
        } else if (connector.tools.isNotEmpty()) {
            Row(
                Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable { toolsExpanded = !toolsExpanded }
                    .padding(vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.CheckCircle, null, tint = Palette.Success, modifier = Modifier.size(14.dp))
                Spacer(Modifier.width(4.dp))
                Text("已就绪 · ${connector.tools.size} 个工具", fontSize = 11.sp, color = Palette.Success, fontWeight = FontWeight.Medium)
                Spacer(Modifier.width(2.dp))
                Icon(
                    if (toolsExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                    contentDescription = if (toolsExpanded) "收起工具列表" else "展开工具列表",
                    tint = Palette.Muted,
                    modifier = Modifier.size(15.dp),
                )
            }
            if (toolsExpanded) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    connector.tools.take(12).forEach { tool ->
                        Text(
                            tool,
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                            color = Palette.Ink,
                            modifier = Modifier
                                .clip(RoundedCornerShape(8.dp))
                                .background(Palette.Chip)
                                .padding(horizontal = 8.dp, vertical = 3.dp),
                        )
                    }
                    if (connector.tools.size > 12) {
                        Text(
                            "+${connector.tools.size - 12}",
                            fontSize = 11.sp,
                            color = Palette.Muted,
                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 3.dp),
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ConnectorEditorSheet(
    app: AppController,
    existing: Connector?,
    preset: ConnectorPreset?,
    onDismiss: () -> Unit,
    onSaved: (Connector) -> Unit,
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val scope = rememberCoroutineScope()
    val isEdit = existing != null

    var name by remember(existing, preset) { mutableStateOf(existing?.name ?: preset?.name ?: "") }
    var slug by remember(existing, preset) { mutableStateOf(existing?.slug ?: preset?.slug ?: "") }
    var url by remember(existing, preset) { mutableStateOf(existing?.url ?: preset?.defaultUrl ?: "") }
    var token by remember(existing, preset) { mutableStateOf("") }
    var tokenVisible by remember { mutableStateOf(false) }
    var clearSecret by remember { mutableStateOf(false) }
    var showManualToken by remember(existing, preset) { mutableStateOf(preset?.supportsOAuth != true) }
    var testOnSave by remember { mutableStateOf(true) }
    var saving by remember { mutableStateOf(false) }
    var authorizing by remember { mutableStateOf(false) }
    var pendingAuthUrl by remember { mutableStateOf<String?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    val openBrowser = rememberOpenBrowser()
    val copyToClipboard = rememberCopyToClipboard()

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
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Text(
                    if (isEdit) "编辑连接器" else if (preset != null) "添加 ${preset.name}" else "添加自定义 MCP 连接器",
                    fontSize = 17.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = Palette.Ink,
                    modifier = Modifier.weight(1f),
                )
                IconButton(onClick = onDismiss) {
                    Icon(Icons.Outlined.Close, "关闭", tint = Palette.Muted, modifier = Modifier.size(20.dp))
                }
            }

            if (preset?.authHint?.isNotBlank() == true) {
                Text(preset.authHint, fontSize = 12.sp, color = Palette.Muted)
            }

            if (preset?.kind != "google") {
                RoundField(value = name, onValueChange = { name = it; error = null }, placeholder = "名称，如 Notion / 内部知识库")
                if (!isEdit) {
                    RoundField(value = slug, onValueChange = { slug = it; error = null }, placeholder = "英文标识（可选，如 notion）")
                }
                RoundField(value = url, onValueChange = { url = it; error = null }, placeholder = "远程 MCP 地址，如 https://mcp.example.com/mcp")
            }

            // 一键 OAuth 2.0 浏览器授权（无需手动填写密钥）
            Button(
                onClick = {
                    if (authorizing || saving) return@Button
                    authorizing = true
                    error = null
                    scope.launch {
                        try {
                            val authUrl = app.api.startConnectorOAuth(
                                ConnectorOAuthStartRequest(
                                    connectorId = existing?.id.orEmpty(),
                                    slug = slug.trim(),
                                    name = name.trim(),
                                    url = url.trim(),
                                ),
                            )
                            pendingAuthUrl = authUrl
                            openBrowser(authUrl)
                            app.toast = "已在浏览器打开授权页，完成后返回即可"
                        } catch (e: ApiException) {
                            error = e.userMessage()
                            showManualToken = true
                        } finally {
                            authorizing = false
                        }
                    }
                },
                enabled = name.isNotBlank() && url.isNotBlank() && !authorizing && !saving,
                shape = RoundedCornerShape(16.dp),
                colors = ButtonDefaults.buttonColors(containerColor = Palette.Accent, contentColor = Palette.OnInk),
                modifier = Modifier.fillMaxWidth().height(46.dp),
            ) {
                if (authorizing) {
                    CircularProgressIndicator(Modifier.size(18.dp), color = Palette.OnInk, strokeWidth = 2.dp)
                } else {
                    Text("浏览器一键 OAuth 授权（免密钥）", fontSize = 14.sp, fontWeight = FontWeight.Medium)
                }
            }

            pendingAuthUrl?.let { urlToCopy ->
                TextButton(
                    onClick = {
                        copyToClipboard(urlToCopy)
                        app.toast = "已复制授权链接，可粘贴到 Chrome 或电脑浏览器完成"
                    },
                    modifier = Modifier.align(Alignment.CenterHorizontally),
                ) {
                    Text("浏览器不兼容？点此复制授权链接", fontSize = 12.sp, color = Palette.Accent)
                }
            }

            if (!showManualToken) {
                TextButton(
                    onClick = { showManualToken = true },
                    modifier = Modifier.align(Alignment.CenterHorizontally),
                ) {
                    Text("或手动填写 Token / 免鉴权直连", fontSize = 12.sp, color = Palette.Muted)
                }
            }

            if (showManualToken) {
                RoundField(
                    value = token,
                    onValueChange = { token = it; clearSecret = false; error = null },
                    placeholder = if (isEdit && existing?.hasSecret == true) "Bearer Token（留空保持原凭据不变）" else "Bearer Token / API Key（可选）",
                    visualTransformation = if (tokenVisible) VisualTransformation.None else PasswordVisualTransformation(),
                    trailing = {
                        IconButton(onClick = { tokenVisible = !tokenVisible }, modifier = Modifier.size(32.dp)) {
                            Icon(
                                if (tokenVisible) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                null,
                                tint = Palette.Muted,
                                modifier = Modifier.size(18.dp),
                            )
                        }
                    },
                )

                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("保存时自动测试连通性并拉取工具", fontSize = 13.sp, color = Palette.Ink, modifier = Modifier.weight(1f))
                    Switch(checked = testOnSave, onCheckedChange = { testOnSave = it })
                }
            }

            if (error != null) {
                Text(error!!, fontSize = 12.sp, color = Palette.Danger)
            }

            if (showManualToken) {
                Button(
                    onClick = {
                        if (saving || authorizing) return@Button
                        saving = true
                        error = null
                        scope.launch {
                            try {
                                val draft = ConnectorDraft(
                                    slug = slug.trim(),
                                    name = name.trim(),
                                    url = url.trim(),
                                    token = token.trim(),
                                    clearSecret = clearSecret,
                                    test = testOnSave,
                                )
                                val saved = if (isEdit) {
                                    app.api.updateConnector(existing!!.id, draft)
                                } else {
                                    app.api.createConnector(draft)
                                }
                                app.toast = when {
                                    saved.lastError.isNotBlank() -> "已保存，但连通性测试失败：${saved.lastError}"
                                    saved.tools.isNotEmpty() -> "连接器已保存 · 发现 ${saved.tools.size} 个工具"
                                    else -> "连接器已保存"
                                }
                                onSaved(saved)
                            } catch (e: ApiException) {
                                error = e.userMessage()
                            } finally {
                                saving = false
                            }
                        }
                    },
                    enabled = name.isNotBlank() && url.isNotBlank() && !saving && !authorizing,
                    shape = RoundedCornerShape(16.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = Palette.Ink, contentColor = Palette.OnInk),
                    modifier = Modifier.fillMaxWidth().height(48.dp),
                ) {
                    if (saving) {
                        CircularProgressIndicator(Modifier.size(18.dp), color = Palette.OnInk, strokeWidth = 2.dp)
                    } else {
                        Text(if (isEdit) "保存修改" else "保存并添加", fontSize = 15.sp, fontWeight = FontWeight.Medium)
                    }
                }
            }
        }
    }
}
