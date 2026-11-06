package dev.icedot.shared

import java.util.prefs.Preferences

actual fun defaultServerUrl(): String = "http://mac.tue.dev:8080"

class JvmKeyValueStore(node: String = "dev/icedot") : KeyValueStore {
    private val prefs = Preferences.userRoot().node(node)
    override fun get(key: String): String? = prefs.get(key, null)
    override fun set(key: String, value: String?) {
        if (value == null) prefs.remove(key) else prefs.put(key, value)
        prefs.flush()
    }
}
