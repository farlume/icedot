package dev.icedot.shared

import platform.Foundation.NSUserDefaults

actual fun defaultServerUrl(): String = "http://mac.tue.dev:8081"

class IosKeyValueStore : KeyValueStore {
    private val defaults = NSUserDefaults.standardUserDefaults
    override fun get(key: String): String? = defaults.stringForKey("icedot.$key")
    override fun set(key: String, value: String?) {
        if (value == null) defaults.removeObjectForKey("icedot.$key") else defaults.setObject(value, "icedot.$key")
    }
}
