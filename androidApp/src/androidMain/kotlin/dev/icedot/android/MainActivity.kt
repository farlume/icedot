package dev.icedot.android

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import dev.icedot.app.IcedotApp
import dev.icedot.shared.AndroidKeyValueStore
import dev.icedot.shared.SessionStore

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        val store = SessionStore(AndroidKeyValueStore(this))
        setContent { IcedotApp(store) }
    }
}
