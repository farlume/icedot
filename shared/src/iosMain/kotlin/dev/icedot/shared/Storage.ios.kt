package dev.icedot.shared

import platform.Foundation.NSBundle
import platform.Foundation.NSProcessInfo
import platform.Foundation.NSUserDefaults

actual fun defaultServerUrl(): String {
    val env = NSProcessInfo.processInfo.environment["ICEDOT_SERVER_URL"] as? String
    if (!env.isNullOrBlank()) return env.trim()
    val plist = NSBundle.mainBundle.objectForInfoDictionaryKey("IcedotServerURL") as? String
    if (!plist.isNullOrBlank() && !plist.startsWith("$(")) return plist.trim()
    return "http://127.0.0.1:8081"
}

class IosKeyValueStore : KeyValueStore {
    private val defaults = NSUserDefaults.standardUserDefaults
    override fun get(key: String): String? = defaults.stringForKey("icedot.$key")
    override fun set(key: String, value: String?) {
        if (value == null) defaults.removeObjectForKey("icedot.$key") else defaults.setObject(value, "icedot.$key")
    }
}
