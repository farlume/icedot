package dev.icedot.app

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.icedot.shared.ApiException
import dev.icedot.shared.userMessage
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun LoginScreen(app: AppController) {
    var register by remember { mutableStateOf(false) }
    var username by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var passwordVisible by remember { mutableStateOf(false) }
    var displayName by remember { mutableStateOf("") }
    var invite by remember { mutableStateOf("") }
    // "" until probed, preventing an invite-code flash on "open" servers.
    var mode by remember { mutableStateOf("") }
    var server by remember { mutableStateOf(app.serverUrl) }
    var showServer by remember { mutableStateOf(false) }
    var loading by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(server) {
        if (server.isBlank()) return@LaunchedEffect
        delay(300)
        app.registrationMode(server.trim())?.let { mode = it }
    }
    val needInvite = register && mode == "invite"
    val closed = register && mode == "closed"
    val valid = username.trim().length >= 3 && password.length >= 6 && server.isNotBlank() &&
        !closed && (!needInvite || invite.isNotBlank())

    fun submit() {
        if (!valid || loading) return
        loading = true
        error = null
        scope.launch {
            try {
                app.authenticate(server.trim(), username.trim(), password, displayName.trim(), register, invite.trim().takeIf { needInvite })
            } catch (e: ApiException) {
                error = e.userMessage()
            } finally {
                loading = false
            }
        }
    }

    Column(
        Modifier
            .fillMaxSize()
            .safeDrawingPadding()
            .imePadding()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Spacer(Modifier.height(48.dp))
        BotAvatar("round", "#111111", 92.dp)
        Spacer(Modifier.height(14.dp))
        Text("Ice", fontSize = 30.sp, fontWeight = FontWeight.Bold, color = Palette.Ink)
        Spacer(Modifier.height(4.dp))
        Text(
            if (register) "创建账号，连接你的电脑与本地智能体" else "连接你的电脑与本地 Coding Agent",
            color = Palette.Muted,
            fontSize = 14.sp,
        )
        Spacer(Modifier.height(26.dp))

        Column(Modifier.widthIn(max = 420.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            // 顶部登录/注册分段切换
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(22.dp))
                    .background(Palette.Chip)
                    .padding(4.dp),
            ) {
                AuthModeTab("登录", selected = !register, Modifier.weight(1f)) {
                    register = false
                    error = null
                }
                AuthModeTab("注册", selected = register, Modifier.weight(1f)) {
                    register = true
                    error = null
                }
            }

            RoundField(
                value = username,
                onValueChange = { username = it; error = null },
                placeholder = "用户名（至少 3 个字符）",
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
            )

            AnimatedVisibility(visible = register) {
                RoundField(
                    value = displayName,
                    onValueChange = { displayName = it },
                    placeholder = "昵称（可选）",
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
                )
            }

            RoundField(
                value = password,
                onValueChange = { password = it; error = null },
                placeholder = "密码（至少 6 位）",
                visualTransformation = if (passwordVisible) VisualTransformation.None else PasswordVisualTransformation(),
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Password,
                    imeAction = if (needInvite) ImeAction.Next else ImeAction.Done,
                ),
                keyboardActions = KeyboardActions(onDone = { if (!needInvite) submit() }),
                trailing = {
                    IconButton(onClick = { passwordVisible = !passwordVisible }, modifier = Modifier.size(34.dp)) {
                        Icon(
                            if (passwordVisible) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                            contentDescription = if (passwordVisible) "隐藏密码" else "显示密码",
                            tint = Palette.Muted,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                },
            )

            AnimatedVisibility(visible = needInvite) {
                RoundField(
                    value = invite,
                    onValueChange = { invite = it.uppercase(); error = null },
                    placeholder = "邀请码",
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { submit() }),
                )
            }

            if (closed) {
                Text("这台服务器暂不开放新用户注册", color = Palette.Muted, fontSize = 13.sp, modifier = Modifier.padding(horizontal = 8.dp))
            }

            error?.let {
                Text(it, color = Palette.Danger, fontSize = 13.sp, modifier = Modifier.padding(horizontal = 8.dp))
            }

            Spacer(Modifier.height(4.dp))
            PrimaryButton(if (register) "注册并进入" else "登录", enabled = valid, loading = loading) { submit() }

            // 服务器地址设置胶囊
            Spacer(Modifier.height(4.dp))
            Row(
                Modifier
                    .align(Alignment.CenterHorizontally)
                    .clip(RoundedCornerShape(16.dp))
                    .background(Palette.Surface)
                    .clickable { showServer = !showServer }
                    .padding(horizontal = 14.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Outlined.Dns, null, tint = Palette.Muted, modifier = Modifier.size(15.dp))
                Spacer(Modifier.width(6.dp))
                Text(
                    server.removePrefix("https://").removePrefix("http://").ifBlank { "设置服务器地址" },
                    color = Palette.Muted,
                    fontSize = 13.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 240.dp),
                )
                Spacer(Modifier.width(4.dp))
                Icon(
                    if (showServer) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                    null,
                    tint = Palette.Muted,
                    modifier = Modifier.size(16.dp),
                )
            }

            AnimatedVisibility(visible = showServer) {
                RoundField(
                    value = server,
                    onValueChange = { server = it; error = null },
                    placeholder = "服务器地址，如 http://192.168.1.10:8081",
                    fontSize = 14,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done),
                )
            }
        }
        Spacer(Modifier.height(28.dp))
    }
}

@Composable
private fun AuthModeTab(label: String, selected: Boolean, modifier: Modifier = Modifier, onClick: () -> Unit) {
    Box(
        modifier
            .clip(RoundedCornerShape(18.dp))
            .background(if (selected) Palette.Surface else Color.Transparent)
            .clickable(onClick = onClick)
            .padding(vertical = 10.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            label,
            fontSize = 15.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
            color = if (selected) Palette.Ink else Palette.Muted,
        )
    }
}
