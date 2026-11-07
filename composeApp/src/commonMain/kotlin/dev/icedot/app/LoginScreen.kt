package dev.icedot.app

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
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
    var displayName by remember { mutableStateOf("") }
    var invite by remember { mutableStateOf("") }
    // Sign-up mode of the server: "invite" (default), "open" or "closed".
    var mode by remember { mutableStateOf("invite") }
    var server by remember { mutableStateOf(app.serverUrl) }
    var showServer by remember { mutableStateOf(false) }
    var loading by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(register, server) {
        if (!register || server.isBlank()) return@LaunchedEffect
        delay(400) // the user may still be typing the server address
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
        Spacer(Modifier.height(56.dp))
        BotAvatar("round", "#111111", 104.dp)
        Spacer(Modifier.height(16.dp))
        Text("icedot", fontSize = 30.sp, fontWeight = FontWeight.Bold)
        Text(if (register) "创建账号，认识你的第一个 Bot" else "登录后继续和你的 Bot 聊天", color = Palette.Muted, fontSize = 15.sp)
        Spacer(Modifier.height(32.dp))
        Column(Modifier.widthIn(max = 420.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            RoundField(username, { username = it }, "用户名", keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next))
            if (register) RoundField(displayName, { displayName = it }, "昵称（可选）")
            RoundField(
                password, { password = it }, "密码（至少 6 位）",
                visualTransformation = PasswordVisualTransformation(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
                keyboardActions = androidx.compose.foundation.text.KeyboardActions(onDone = { submit() }),
            )
            if (needInvite) {
                RoundField(invite, { invite = it.uppercase() }, "邀请码", keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done))
            }
            if (closed) Text("这台服务器暂不开放注册", color = Palette.Muted, fontSize = 14.sp, modifier = Modifier.padding(horizontal = 8.dp))
            if (showServer) RoundField(server, { server = it }, "服务器地址", keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri))
            error?.let { Text(it, color = Palette.Danger, fontSize = 14.sp, modifier = Modifier.padding(horizontal = 8.dp)) }
            Spacer(Modifier.height(4.dp))
            PrimaryButton(if (register) "注册" else "登录", enabled = valid, loading = loading) { submit() }
            Text(
                if (register) "已有账号？去登录" else "没有账号？注册一个",
                color = Palette.Ink,
                fontSize = 15.sp,
                modifier = Modifier.align(Alignment.CenterHorizontally).clickable { register = !register; error = null }.padding(8.dp),
            )
            Text(
                if (showServer) "收起服务器设置" else "服务器：${server}",
                color = Palette.Muted,
                fontSize = 13.sp,
                modifier = Modifier.align(Alignment.CenterHorizontally).clickable { showServer = !showServer }.padding(8.dp),
            )
        }
        Spacer(Modifier.height(24.dp))
    }
}
