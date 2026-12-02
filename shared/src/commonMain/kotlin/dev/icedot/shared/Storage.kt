package dev.icedot.shared

/** 简单键值存储，用于保存服务器地址与登录 token。 */
interface KeyValueStore {
    fun get(key: String): String?
    fun set(key: String, value: String?)
}

/** 默认服务器地址（可通过环境变量 `ICEDOT_SERVER_URL` 配置）；登录页可随时修改。 */
expect fun defaultServerUrl(): String

class SessionStore(private val store: KeyValueStore) {
    var serverUrl: String
        get() = store.get(KEY_SERVER) ?: defaultServerUrl()
        set(value) = store.set(KEY_SERVER, value)

    var token: String?
        get() = store.get(KEY_TOKEN)
        set(value) = store.set(KEY_TOKEN, value)

    /** 主题模式：system / light / dark */
    var themeMode: String
        get() = store.get(KEY_THEME) ?: "system"
        set(value) = store.set(KEY_THEME, value)

    private companion object {
        const val KEY_SERVER = "server_url"
        const val KEY_TOKEN = "token"
        const val KEY_THEME = "theme_mode"
    }
}
