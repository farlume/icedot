package dev.icedot.app

import androidx.compose.ui.window.ComposeUIViewController
import dev.icedot.shared.IosKeyValueStore
import dev.icedot.shared.SessionStore

fun MainViewController() = ComposeUIViewController {
    IcedotApp(SessionStore(IosKeyValueStore()))
}
