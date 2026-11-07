package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Apps
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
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
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.Skill
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * 连接应用: skills that bring MCP connections. Ones that need a key show 连接;
 * the key is checked by the server before it is saved.
 */
@Composable
fun ConnectedApps(app: AppController, apps: List<Skill>) {
    Text("连接应用", fontSize = 16.sp, fontWeight = FontWeight.Medium, modifier = Modifier.padding(start = 4.dp))
    Text(
        "连接后，Bot 在相关任务里可以直接查询和操作这些应用。会改动数据的操作，每次都会先请你确认。",
        fontSize = 13.sp, color = Palette.Muted, modifier = Modifier.padding(start = 4.dp, top = 2.dp, bottom = 10.dp),
    )
    if (apps.isEmpty()) {
        Row(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(Palette.Surface).padding(16.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(Icons.Outlined.Apps, null, tint = Palette.Faint, modifier = Modifier.size(28.dp))
            Spacer(Modifier.width(12.dp))
            Text("服务端还没有可连接的应用", color = Palette.Muted, fontSize = 14.sp)
        }
        return
    }
    var connecting by remember { mutableStateOf<Skill?>(null) }
    var disconnecting by remember { mutableStateOf<Skill?>(null) }
    Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(Palette.Surface)) {
        apps.forEachIndexed { i, sk ->
            if (i > 0) HorizontalDivider(Modifier.padding(start = 16.dp), color = Palette.Chip)
            val needsKey = sk.connector?.credentials?.isNotEmpty() == true
            Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 12.dp, top = 12.dp, bottom = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(sk.displayTitle, fontSize = 15.sp, fontWeight = FontWeight.Medium, color = Palette.Ink)
                        Spacer(Modifier.width(6.dp))
                        StatusTag(
                            when {
                                !needsKey -> "无需账号"
                                sk.connected == true -> "已连接"
                                else -> "未连接"
                            },
                            on = sk.connected == true,
                        )
                    }
                    Text(sk.summary, fontSize = 13.sp, color = Palette.Muted)
                    sk.connector?.servers?.map { it.host }?.distinct()?.takeIf { it.isNotEmpty() }?.let {
                        Text(it.joinToString(" · "), fontSize = 11.sp, color = Palette.Faint, fontFamily = FontFamily.Monospace)
                    }
                }
                if (needsKey) {
                    Spacer(Modifier.width(8.dp))
                    if (sk.connected == true) {
                        SmallButton("断开", Palette.Chip, Palette.Ink) { disconnecting = sk }
                    } else {
                        SmallButton("连接", Palette.Ink, Color.White) { connecting = sk }
                    }
                }
            }
        }
    }
    connecting?.let { sk ->
        if (sk.oauth != null) OAuthDialog(app, sk) { connecting = null }
        else ConnectDialog(app, sk) { connecting = null }
    }
    disconnecting?.let { sk ->
        AlertDialog(
            onDismissRequest = { disconnecting = null },
            title = { Text("断开「${sk.displayTitle}」？") },
            text = { Text(if (sk.oauth != null) "服务端会删除保存的授权，Bot 将不能再使用这个应用。要彻底撤销，也可以在 ${sk.oauth} 的设置里移除授权。" else "服务端会删除你保存的密钥，Bot 将不能再使用这个应用。") },
            confirmButton = { TextButton({ disconnecting = null; app.disconnectSkill(sk.name) }) { Text("断开", color = Palette.Danger) } },
            dismissButton = { TextButton({ disconnecting = null }) { Text("取消", color = Palette.Ink) } },
            containerColor = Palette.Surface,
        )
    }
}

@Composable
private fun StatusTag(label: String, on: Boolean) {
    val c = if (on) Palette.Accent else Palette.Muted
    Text(
        label, fontSize = 11.sp, color = c,
        modifier = Modifier.clip(RoundedCornerShape(6.dp)).background(c.copy(alpha = 0.1f)).padding(horizontal = 6.dp, vertical = 1.dp),
    )
}

@Composable
private fun SmallButton(label: String, bg: Color, fg: Color, onClick: () -> Unit) {
    Box(
        Modifier.height(34.dp).clip(RoundedCornerShape(17.dp)).background(bg).clickable(onClick = onClick).padding(horizontal = 16.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(label, color = fg, fontSize = 14.sp, fontWeight = FontWeight.Medium)
    }
}

/**
 * Browser authorization: opens the provider's page and waits while the user
 * approves there; the server receives the result, so this polls until the
 * skill shows as connected.
 */
@Composable
private fun OAuthDialog(app: AppController, skill: Skill, onDismiss: () -> Unit) {
    val uri = LocalUriHandler.current
    var link by remember(skill.name) { mutableStateOf<String?>(null) }
    var failed by remember(skill.name) { mutableStateOf(false) }
    LaunchedEffect(skill.name) {
        val url = app.startOAuth(skill.name)
        if (url == null) {
            onDismiss()
            return@LaunchedEffect
        }
        link = url
        if (runCatching { uri.openUri(url) }.isFailure) failed = true
        // Flows expire on the server after 15 minutes.
        repeat(450) {
            delay(2000)
            if (app.checkConnected(skill.name)) {
                onDismiss()
                return@LaunchedEffect
            }
        }
        onDismiss()
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("连接「${skill.displayTitle}」") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(Modifier.size(18.dp), color = Palette.Ink, strokeWidth = 2.dp)
                    Spacer(Modifier.width(10.dp))
                    Text(
                        if (link == null) "正在打开 ${skill.oauth}…"
                        else if (failed) "无法自动打开浏览器，请点下面的「打开授权页」。"
                        else "请在浏览器里登录 ${skill.oauth} 并同意授权，完成后回到这里。",
                        fontSize = 14.sp, lineHeight = 20.sp, color = Palette.Ink,
                    )
                }
                Text(
                    "授权凭证加密保存在服务端，只用于替你调用这个应用，不会发给 AI 模型，也不会出现在对话里。",
                    fontSize = 12.sp, lineHeight = 17.sp, color = Palette.Muted,
                )
            }
        },
        confirmButton = {
            TextButton({ link?.let { runCatching { uri.openUri(it) } } }, enabled = link != null) {
                Text("打开授权页", color = if (link != null) Palette.Ink else Palette.Faint)
            }
        },
        dismissButton = { TextButton(onDismiss) { Text("取消", color = Palette.Ink) } },
        containerColor = Palette.Surface,
    )
}

@Composable
private fun ConnectDialog(app: AppController, skill: Skill, onDismiss: () -> Unit) {
    val creds = skill.connector?.credentials.orEmpty()
    val values = remember(skill.name) { mutableStateMapOf<String, String>() }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val uri = LocalUriHandler.current
    val ready = creds.all { values[it.name].orEmpty().isNotBlank() }
    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text("连接「${skill.displayTitle}」") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                creds.forEach { c ->
                    Column {
                        OutlinedTextField(
                            value = values[c.name].orEmpty(),
                            onValueChange = { values[c.name] = it.trim(); error = null },
                            label = { Text(c.title.ifBlank { c.name }) },
                            singleLine = true,
                            enabled = !busy,
                            visualTransformation = PasswordVisualTransformation(),
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                            colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = Palette.Ink, focusedLabelColor = Palette.Ink, cursorColor = Palette.Ink),
                            modifier = Modifier.fillMaxWidth(),
                        )
                        c.help?.takeIf { it.isNotBlank() }?.let {
                            Text(it, fontSize = 12.sp, lineHeight = 17.sp, color = Palette.Muted, modifier = Modifier.padding(top = 4.dp))
                        }
                        c.url?.takeIf { it.isNotBlank() }?.let { link ->
                            Row(
                                Modifier.padding(top = 4.dp).clickable { runCatching { uri.openUri(link) } },
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Icon(Icons.Outlined.Link, null, tint = Palette.Accent, modifier = Modifier.size(14.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("去获取", fontSize = 12.sp, color = Palette.Accent)
                            }
                        }
                    }
                }
                Text(
                    "密钥加密保存在服务端，只用于替你调用这个应用，不会发给 AI 模型，也不会出现在对话里。",
                    fontSize = 12.sp, lineHeight = 17.sp, color = Palette.Muted,
                )
                error?.let { Text(it, fontSize = 13.sp, lineHeight = 18.sp, color = Palette.Danger) }
            }
        },
        confirmButton = {
            TextButton(
                {
                    busy = true
                    scope.launch {
                        val err = app.connectSkill(skill.name, values.toMap())
                        busy = false
                        if (err == null) onDismiss() else error = err
                    }
                },
                enabled = ready && !busy,
            ) {
                if (busy) CircularProgressIndicator(Modifier.size(16.dp), color = Palette.Ink, strokeWidth = 2.dp)
                else Text("连接", color = if (ready) Palette.Ink else Palette.Faint)
            }
        },
        dismissButton = { TextButton({ onDismiss() }, enabled = !busy) { Text("取消", color = Palette.Ink) } },
        containerColor = Palette.Surface,
    )
}
