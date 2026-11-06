package dev.icedot.app

import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Window
import androidx.compose.ui.window.application
import androidx.compose.ui.window.rememberWindowState
import dev.icedot.shared.JvmKeyValueStore
import dev.icedot.shared.SessionStore

fun main() = application {
    val store = SessionStore(JvmKeyValueStore())
    Window(
        onCloseRequest = ::exitApplication,
        title = "icedot",
        state = rememberWindowState(width = 430.dp, height = 860.dp),
    ) {
        IcedotApp(store)
    }
}
