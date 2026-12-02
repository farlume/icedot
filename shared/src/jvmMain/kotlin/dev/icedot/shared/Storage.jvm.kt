package dev.icedot.shared

import java.util.prefs.Preferences

actual fun defaultServerUrl(): String =
    (System.getenv("ICEDOT_SERVER_URL")
        ?: System.getenv("ICE_SERVER_URL")
        ?: System.getProperty("icedot.serverUrl"))
        ?.trim()
        ?.takeIf { it.isNotEmpty() }
        ?: "http://127.0.0.1:8081"

class JvmKeyValueStore(node: String = "dev/icedot") : KeyValueStore {
    private val prefs = Preferences.userRoot().node(node)
    override fun get(key: String): String? = prefs.get(key, null)
    override fun set(key: String, value: String?) {
        if (value == null) prefs.remove(key) else prefs.put(key, value)
        prefs.flush()
    }
}
