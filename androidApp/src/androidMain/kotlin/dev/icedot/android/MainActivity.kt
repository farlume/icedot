package dev.icedot.android

import android.Manifest
import android.content.Intent
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.mutableStateOf
import androidx.lifecycle.lifecycleScope
import dev.icedot.app.IcedotApp
import dev.icedot.shared.AndroidKeyValueStore
import dev.icedot.shared.SessionStore
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    /** Bot to open, from a tapped notification. */
    private val openBot = mutableStateOf<String?>(null)
    /** Text shared from another app via Android Share Sheet. */
    private val sharedText = mutableStateOf<String?>(null)
    private var backgroundPoll: Job? = null

    private val askNotify = registerForActivityResult(ActivityResultContracts.RequestPermission()) {}

    private fun handleIntent(intent: Intent?) {
        if (intent == null) return
        intent.getStringExtra(Notifier.EXTRA_BOT_ID)?.let { openBot.value = it }
        if (intent.action == Intent.ACTION_SEND && intent.type == "text/plain") {
            intent.getStringExtra(Intent.EXTRA_TEXT)?.trim()?.takeIf { it.isNotEmpty() }?.let {
                sharedText.value = it
            }
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        val store = SessionStore(AndroidKeyValueStore(this))
        handleIntent(intent)
        setContent {
            IcedotApp(
                store,
                openBot = openBot.value,
                onBotOpened = { openBot.value = null },
                sharedText = sharedText.value,
                onSharedConsumed = { sharedText.value = null },
            )
        }
        Notifier.schedule(this)
        maybeAskPermission()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIntent(intent)
    }

    override fun onStart() {
        super.onStart()
        backgroundPoll?.cancel()
        Notifier.clearAll(this) // the app is in front: the list shows what is unread
    }

    override fun onStop() {
        super.onStop()
        // While the process lives in the background, check often; WorkManager
        // takes over once the system stops it.
        backgroundPoll = lifecycleScope.launch {
            delay(5_000)
            while (isActive) {
                Notifier.poll(applicationContext)
                delay(30_000)
            }
        }
    }

    private fun maybeAskPermission() {
        if (Build.VERSION.SDK_INT < 33 || Notifier.canNotify(this)) return
        val prefs = getSharedPreferences("icedot_notify", MODE_PRIVATE)
        if (prefs.getBoolean("asked", false)) return
        prefs.edit().putBoolean("asked", true).apply()
        askNotify.launch(Manifest.permission.POST_NOTIFICATIONS)
    }
}
