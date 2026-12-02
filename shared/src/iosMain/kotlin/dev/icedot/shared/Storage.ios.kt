package dev.icedot.shared

import kotlinx.cinterop.BetaInteropApi
import kotlinx.cinterop.ExperimentalForeignApi
import kotlinx.cinterop.alloc
import kotlinx.cinterop.memScoped
import kotlinx.cinterop.ptr
import kotlinx.cinterop.value
import platform.CoreFoundation.CFDictionaryCreateMutable
import platform.CoreFoundation.CFDictionarySetValue
import platform.CoreFoundation.CFTypeRefVar
import platform.CoreFoundation.kCFBooleanTrue
import platform.Foundation.CFBridgingRelease
import platform.Foundation.CFBridgingRetain
import platform.Foundation.NSBundle
import platform.Foundation.NSData
import platform.Foundation.NSProcessInfo
import platform.Foundation.NSString
import platform.Foundation.NSUTF8StringEncoding
import platform.Foundation.NSUserDefaults
import platform.Foundation.create
import platform.Foundation.dataUsingEncoding
import platform.Security.SecItemAdd
import platform.Security.SecItemCopyMatching
import platform.Security.SecItemDelete
import platform.Security.errSecSuccess
import platform.Security.kSecAttrAccessible
import platform.Security.kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
import platform.Security.kSecAttrAccount
import platform.Security.kSecAttrService
import platform.Security.kSecClass
import platform.Security.kSecClassGenericPassword
import platform.Security.kSecMatchLimit
import platform.Security.kSecMatchLimitOne
import platform.Security.kSecReturnData
import platform.Security.kSecValueData

actual fun defaultServerUrl(): String {
    val env = NSProcessInfo.processInfo.environment["ICEDOT_SERVER_URL"] as? String
    if (!env.isNullOrBlank()) return env.trim()
    val plist = NSBundle.mainBundle.objectForInfoDictionaryKey("IcedotServerURL") as? String
    if (!plist.isNullOrBlank() && !plist.startsWith("$(")) return plist.trim()
    return "http://127.0.0.1:8081"
}

class IosKeyValueStore : KeyValueStore {
    private val defaults = NSUserDefaults.standardUserDefaults

    override fun get(key: String): String? {
        if (key == "token") {
            readKeychain(key)?.let { return it }
            // Smoothly migrate legacy NSUserDefaults token into Keychain.
            val legacy = defaults.stringForKey("icedot.$key")
            if (legacy != null) {
                writeKeychain(key, legacy)
                defaults.removeObjectForKey("icedot.$key")
            }
            return legacy
        }
        return defaults.stringForKey("icedot.$key")
    }

    override fun set(key: String, value: String?) {
        if (key == "token") {
            if (value == null) {
                deleteKeychain(key)
            } else {
                writeKeychain(key, value)
            }
            defaults.removeObjectForKey("icedot.$key")
            return
        }
        if (value == null) defaults.removeObjectForKey("icedot.$key") else defaults.setObject(value, "icedot.$key")
    }

    @OptIn(ExperimentalForeignApi::class, BetaInteropApi::class)
    private fun writeKeychain(account: String, value: String) {
        deleteKeychain(account)
        val data = NSString.create(string = value).dataUsingEncoding(NSUTF8StringEncoding) ?: return
        val dict = CFDictionaryCreateMutable(null, 5, null, null)
        CFDictionarySetValue(dict, kSecClass, kSecClassGenericPassword)
        CFDictionarySetValue(dict, kSecAttrService, CFBridgingRetain(SERVICE))
        CFDictionarySetValue(dict, kSecAttrAccount, CFBridgingRetain(account))
        CFDictionarySetValue(dict, kSecValueData, CFBridgingRetain(data))
        CFDictionarySetValue(dict, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly)
        SecItemAdd(dict, null)
    }

    @OptIn(ExperimentalForeignApi::class, BetaInteropApi::class)
    private fun readKeychain(account: String): String? = memScoped {
        val dict = CFDictionaryCreateMutable(null, 5, null, null)
        CFDictionarySetValue(dict, kSecClass, kSecClassGenericPassword)
        CFDictionarySetValue(dict, kSecAttrService, CFBridgingRetain(SERVICE))
        CFDictionarySetValue(dict, kSecAttrAccount, CFBridgingRetain(account))
        CFDictionarySetValue(dict, kSecReturnData, kCFBooleanTrue)
        CFDictionarySetValue(dict, kSecMatchLimit, kSecMatchLimitOne)
        val out = alloc<CFTypeRefVar>()
        val status = SecItemCopyMatching(dict, out.ptr)
        if (status != errSecSuccess) return null
        val data = CFBridgingRelease(out.value) as? NSData ?: return null
        NSString.create(data = data, encoding = NSUTF8StringEncoding)?.toString()
    }

    @OptIn(ExperimentalForeignApi::class)
    private fun deleteKeychain(account: String) {
        val dict = CFDictionaryCreateMutable(null, 3, null, null)
        CFDictionarySetValue(dict, kSecClass, kSecClassGenericPassword)
        CFDictionarySetValue(dict, kSecAttrService, CFBridgingRetain(SERVICE))
        CFDictionarySetValue(dict, kSecAttrAccount, CFBridgingRetain(account))
        SecItemDelete(dict)
    }

    private companion object {
        const val SERVICE = "dev.icedot.app"
    }
}
