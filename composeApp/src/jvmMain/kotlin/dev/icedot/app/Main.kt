package dev.icedot.app

import androidx.compose.runtime.remember
import androidx.compose.ui.graphics.painter.BitmapPainter
import androidx.compose.ui.graphics.toComposeImageBitmap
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
        icon = remember { appIcon() },
        state = rememberWindowState(width = 430.dp, height = 860.dp),
    ) {
        IcedotApp(store)
    }
}

private fun appIcon(): BitmapPainter? =
    Thread.currentThread().contextClassLoader.getResourceAsStream("icedot.png")?.use {
        BitmapPainter(org.jetbrains.skia.Image.makeFromEncoded(it.readBytes()).toComposeImageBitmap())
    }
