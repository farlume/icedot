package dev.icedot.app

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.SmartToy
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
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
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isMetaPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil3.ImageLoader
import coil3.compose.setSingletonImageLoaderFactory
import coil3.network.ktor3.KtorNetworkFetcherFactory
import coil3.request.crossfade
import dev.icedot.shared.SessionStore
import kotlinx.coroutines.delay

@Composable
fun IcedotApp(
    store: SessionStore,
    openBot: String? = null,
    onBotOpened: () -> Unit = {},
    sharedText: String? = null,
    onSharedConsumed: () -> Unit = {},
) {
    setSingletonImageLoaderFactory { ctx ->
        ImageLoader.Builder(ctx)
            .components { add(KtorNetworkFetcherFactory()) }
            .crossfade(true)
            .build()
    }
    val scope = rememberCoroutineScope()
    val app = remember { AppController(store, scope) }

    IcedotTheme(mode = app.themeMode) {
        var lastToast by remember { mutableStateOf("") }
        if (app.toast != null) lastToast = app.toast!!

        Box(
            Modifier
                .fillMaxSize()
                .background(Palette.Background)
                .onPreviewKeyEvent { ev ->
                    if (ev.type != KeyEventType.KeyDown || app.phase != Phase.LoggedIn) return@onPreviewKeyEvent false
                    when {
                        ev.key == Key.K && (ev.isMetaPressed || ev.isCtrlPressed) -> {
                            if (app.current != Screen.Search) app.open(Screen.Search)
                            true
                        }
                        ev.key == Key.Escape -> {
                            if (app.stack.size > 1) {
                                app.back()
                                true
                            } else false
                        }
                        else -> false
                    }
                },
        ) {
            when (app.phase) {
                Phase.Restoring -> CircularProgressIndicator(Modifier.align(Alignment.Center), color = Palette.Ink, strokeWidth = 2.dp)
                Phase.LoggedOut -> LoginScreen(app)
                Phase.LoggedIn -> {
                    LaunchedEffect(openBot) {
                        if (openBot != null) {
                            if ((app.current as? Screen.Chat)?.botId != openBot) app.open(Screen.Chat(openBot))
                            onBotOpened()
                        }
                    }
                    LaunchedEffect(sharedText, app.bots.size) {
                        val incoming = sharedText?.trim().orEmpty()
                        if (incoming.isNotEmpty() && app.bots.isNotEmpty()) {
                            val targetId = (app.current as? Screen.Chat)?.botId ?: app.bots.first().id
                            val prev = app.draftFor(targetId)
                            val merged = if (prev.isBlank()) incoming else "$prev\n$incoming"
                            app.saveDraft(targetId, merged)
                            if ((app.current as? Screen.Chat)?.botId != targetId) {
                                app.open(Screen.Chat(targetId))
                            }
                            app.toast = "已填入分享内容，可直接发送"
                            onSharedConsumed()
                        }
                    }
                    PlatformBackHandler(enabled = app.stack.size > 1) { app.back() }

                    BoxWithConstraints(Modifier.fillMaxSize()) {
                        val splitMode = maxWidth >= 840.dp
                        if (splitMode) {
                            val activeChatId = (app.current as? Screen.Chat)?.botId
                            Row(Modifier.fillMaxSize()) {
                                Box(Modifier.width(360.dp).fillMaxHeight()) {
                                    HomeScreen(app = app, splitMode = true, selectedBotId = activeChatId)
                                }
                                Box(Modifier.width(1.dp).fillMaxHeight().background(Palette.Border))
                                Box(Modifier.weight(1f).fillMaxHeight()) {
                                    when (val screen = app.current) {
                                        Screen.Home -> DesktopEmptyDetail(app)
                                        Screen.Search -> SearchScreen(app)
                                        Screen.Connectors -> ConnectorsScreen(app, showBackButton = false)
                                        is Screen.Chat -> ChatScreen(app, screen, showBackButton = false)
                                        is Screen.AgentEditor -> AgentEditorScreen(app, screen)
                                    }
                                }
                            }
                        } else {
                            AnimatedContent(
                                targetState = app.current,
                                transitionSpec = {
                                    val enteringDetail = targetState != Screen.Home && initialState == Screen.Home
                                    val leavingDetail = targetState == Screen.Home && initialState != Screen.Home
                                    when {
                                        enteringDetail ->
                                            (fadeIn(tween(180)) + slideInHorizontally(tween(220)) { it / 6 })
                                                .togetherWith(fadeOut(tween(140)))
                                        leavingDetail ->
                                            (fadeIn(tween(180)) + slideInHorizontally(tween(220)) { -it / 8 })
                                                .togetherWith(fadeOut(tween(160)) + slideOutHorizontally(tween(180)) { it / 6 })
                                        else -> fadeIn(tween(160)).togetherWith(fadeOut(tween(140)))
                                    }
                                },
                                label = "screen_transition",
                            ) { screen ->
                                when (screen) {
                                    Screen.Home -> HomeScreen(app)
                                    Screen.Search -> SearchScreen(app)
                                    Screen.Connectors -> ConnectorsScreen(app)
                                    is Screen.Chat -> ChatScreen(app, screen)
                                    is Screen.AgentEditor -> AgentEditorScreen(app, screen)
                                }
                            }
                        }
                    }
                }
            }

            // 紧凑型顶部悬浮胶囊 Toast，不遮挡导航按钮
            val toast = app.toast
            LaunchedEffect(toast) {
                if (toast != null) {
                    delay(2600)
                    app.toast = null
                }
            }
            AnimatedVisibility(
                visible = toast != null,
                enter = fadeIn(tween(160)) + slideInVertically(tween(200)) { -it / 2 },
                exit = fadeOut(tween(180)) + slideOutVertically(tween(180)) { -it / 2 },
                modifier = Modifier
                    .align(Alignment.TopCenter)
                    .statusBarsPadding()
                    .padding(top = 12.dp, start = 24.dp, end = 24.dp),
            ) {
                Box(
                    Modifier
                        .widthIn(max = 360.dp)
                        .shadow(10.dp, RoundedCornerShape(22.dp), ambientColor = Color(0x33000000), spotColor = Color(0x33000000))
                        .clip(RoundedCornerShape(22.dp))
                        .background(Palette.Ink.copy(alpha = 0.94f))
                        .padding(horizontal = 18.dp, vertical = 10.dp),
                ) {
                    Text(
                        lastToast,
                        color = Palette.OnInk,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}

@Composable
private fun DesktopEmptyDetail(app: AppController) {
    Column(
        Modifier.fillMaxSize().padding(32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Icon(Icons.Outlined.SmartToy, null, tint = Palette.Faint, modifier = Modifier.size(52.dp))
        Spacer(Modifier.height(14.dp))
        Text(
            if (app.bots.isEmpty()) "在左侧创建你的第一个智能体" else "选择一个智能体开始对话",
            fontSize = 17.sp,
            fontWeight = FontWeight.SemiBold,
            color = Palette.Ink,
        )
        Spacer(Modifier.height(8.dp))
        Text(
            "快捷键：Cmd/Ctrl + K 全局搜索 · Cmd/Ctrl + Enter 发送消息 · Esc 返回",
            fontSize = 12.sp,
            color = Palette.Muted,
        )
    }
}
