package dev.icedot.app

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Snackbar
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import coil3.ImageLoader
import coil3.compose.setSingletonImageLoaderFactory
import coil3.network.ktor3.KtorNetworkFetcherFactory
import coil3.request.crossfade
import dev.icedot.shared.SessionStore
import kotlinx.coroutines.delay

@Composable
fun IcedotApp(store: SessionStore, openBot: String? = null, onBotOpened: () -> Unit = {}) {
    setSingletonImageLoaderFactory { ctx ->
        ImageLoader.Builder(ctx)
            .components { add(KtorNetworkFetcherFactory()) }
            .crossfade(true)
            .build()
    }
    IcedotTheme {
        val scope = rememberCoroutineScope()
        val app = remember { AppController(store, scope) }
        Box(Modifier.fillMaxSize().background(Palette.Background)) {
            when (app.phase) {
                Phase.Restoring -> CircularProgressIndicator(Modifier.align(Alignment.Center), color = Palette.Ink)
                Phase.LoggedOut -> LoginScreen(app)
                Phase.LoggedIn -> {
                    // Tapped notification: go to that bot's conversation.
                    LaunchedEffect(openBot) {
                        if (openBot != null) {
                            if ((app.current as? Screen.Chat)?.botId != openBot) app.open(Screen.Chat(openBot))
                            onBotOpened()
                        }
                    }
                    PlatformBackHandler(enabled = app.stack.size > 1) { app.back() }
                    when (val screen = app.current) {
                        Screen.Home -> HomeScreen(app)
                        Screen.Search -> SearchScreen(app)
                        is Screen.Chat -> ChatScreen(app, screen)
                    }
                }
            }
            val toast = app.toast
            if (toast != null) {
                LaunchedEffect(toast) {
                    delay(2500)
                    app.toast = null
                }
                Snackbar(
                    Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(top = 72.dp, start = 16.dp, end = 16.dp),
                    containerColor = Palette.Ink,
                ) { Text(toast) }
            }
        }
    }
}
