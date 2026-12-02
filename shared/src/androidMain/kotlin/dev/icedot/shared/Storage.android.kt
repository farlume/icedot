package dev.icedot.shared

import android.content.Context

actual fun defaultServerUrl(): String =
    BuildConfig.DEFAULT_SERVER_URL.ifBlank { "http://10.0.2.2:8081" }

class AndroidKeyValueStore(context: Context) : KeyValueStore {
    private val prefs = context.applicationContext.getSharedPreferences("icedot", Context.MODE_PRIVATE)
    override fun get(key: String): String? = prefs.getString(key, null)
    override fun set(key: String, value: String?) {
        prefs.edit().apply { if (value == null) remove(key) else putString(key, value) }.apply()
    }
}
