package dev.icedot.app

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.icedot.shared.ApiException
import dev.icedot.shared.Bot
import dev.icedot.shared.ErrorCode
import dev.icedot.shared.IcedotApi
import dev.icedot.shared.SessionStore
import dev.icedot.shared.Skill
import dev.icedot.shared.User
import dev.icedot.shared.userMessage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

sealed interface Screen {
    data object Home : Screen
    data object Search : Screen
    data class Chat(val botId: String, val focusMessageId: String? = null) : Screen
}

enum class Phase { Restoring, LoggedOut, LoggedIn }

/** 全局会话与导航状态。 */
class AppController(private val store: SessionStore, private val scope: CoroutineScope) {
    var phase by mutableStateOf(Phase.Restoring)
        private set
    var api by mutableStateOf(IcedotApi(store.serverUrl, store.token))
        private set
    var user by mutableStateOf<User?>(null)
        private set

    val stack = mutableStateListOf<Screen>(Screen.Home)
    val current: Screen get() = stack.last()

    val bots = mutableStateListOf<Bot>()
    var botsLoading by mutableStateOf(false)
        private set
    var toast by mutableStateOf<String?>(null)

    val serverUrl: String get() = store.serverUrl

    private var refreshJob: Job? = null

    init {
        if (store.token == null) {
            phase = Phase.LoggedOut
        } else {
            scope.launch {
                try {
                    user = api.me()
                    phase = Phase.LoggedIn
                    refreshBots()
                } catch (e: ApiException) {
                    if (e.code == ErrorCode.UNAUTHORIZED) {
                        signOutLocally()
                    } else {
                        // 离线时保留登录态，进入首页后再重试。
                        phase = Phase.LoggedIn
                        toast = e.userMessage()
                    }
                }
            }
        }
    }

    /** The server's sign-up mode, or null when it can't be reached (or predates the endpoint). */
    suspend fun registrationMode(serverUrl: String): String? {
        val probe = IcedotApi(serverUrl)
        return try {
            probe.authOptions().registration
        } catch (e: ApiException) {
            null
        } finally {
            probe.close()
        }
    }

    suspend fun authenticate(serverUrl: String, username: String, password: String, displayName: String?, register: Boolean, inviteCode: String? = null) {
        val fresh = IcedotApi(serverUrl)
        val auth = try {
            if (register) fresh.register(username, password, displayName, inviteCode) else fresh.login(username, password)
        } catch (e: Exception) {
            fresh.close()
            throw e
        }
        fresh.token = auth.token
        store.serverUrl = fresh.baseUrl
        store.token = auth.token
        api.close()
        api = fresh
        user = auth.user
        stack.clear()
        stack.add(Screen.Home)
        bots.clear()
        skills = null
        phase = Phase.LoggedIn
        refreshBots()
    }

    fun logout() {
        val old = api
        scope.launch {
            runCatching { old.logout() }
            old.close()
        }
        signOutLocally()
    }

    private fun signOutLocally() {
        store.token = null
        api = IcedotApi(store.serverUrl)
        user = null
        bots.clear()
        skills = null
        stack.clear()
        stack.add(Screen.Home)
        phase = Phase.LoggedOut
    }

    /** 统一处理接口错误：登录失效回到登录页，其余提示。 */
    fun report(e: ApiException) {
        if (e.code == ErrorCode.UNAUTHORIZED) signOutLocally() else toast = e.userMessage()
    }

    fun refreshBots(silent: Boolean = false) {
        if (refreshJob?.isActive == true) return
        refreshJob = scope.launch {
            if (!silent) botsLoading = true
            try {
                val list = api.bots()
                bots.clear()
                bots.addAll(list)
                if (user == null) user = runCatching { api.me() }.getOrNull()
            } catch (e: ApiException) {
                if (!silent || e.code == ErrorCode.UNAUTHORIZED) report(e)
            } finally {
                botsLoading = false
            }
        }
    }

    fun bot(id: String): Bot? = bots.firstOrNull { it.id == id }

    /** Skills available on the server; null until loaded. */
    var skills by mutableStateOf<List<Skill>?>(null)
        private set
    private var skillsJob: Job? = null

    fun loadSkills(force: Boolean = false) {
        if ((skills != null && !force) || skillsJob?.isActive == true) return
        skillsJob = scope.launch {
            try {
                skills = api.skills()
            } catch (e: ApiException) {
                if (skills == null) report(e)
            }
        }
    }

    fun deleteSkill(name: String) {
        scope.launch {
            try {
                api.deleteSkill(name)
                skills = skills?.filterNot { it.name == name }
                toast = "已删除技能"
            } catch (e: ApiException) {
                report(e)
            }
        }
    }

    /** Connects a skill's apps; returns an error message, or null on success. */
    suspend fun connectSkill(name: String, values: Map<String, String>): String? =
        try {
            val s = api.connectSkill(name, values)
            skills = skills?.map { if (it.name == name) s else it }
            toast = "已连接「${s.displayTitle}」"
            null
        } catch (e: ApiException) {
            if (e.code == "connect_failed") e.message else e.userMessage()
        }

    /** Starts browser authorization; returns the URL to open, or null after reporting the error. */
    suspend fun startOAuth(name: String): String? =
        try {
            api.startOAuth(name)
        } catch (e: ApiException) {
            report(e)
            null
        }

    /** Re-reads one skill's connection state (while the user authorizes in the browser); true once connected. */
    suspend fun checkConnected(name: String): Boolean {
        val fresh = try {
            api.skills()
        } catch (e: ApiException) {
            return false
        }
        skills = fresh
        val s = fresh.firstOrNull { it.name == name } ?: return false
        if (s.connected == true) toast = "已连接「${s.displayTitle}」"
        return s.connected == true
    }

    fun disconnectSkill(name: String) {
        scope.launch {
            try {
                api.disconnectSkill(name)
                skills = skills?.map { if (it.name == name) it.copy(connected = false) else it }
                toast = "已断开"
            } catch (e: ApiException) {
                report(e)
            }
        }
    }

    /** The skill whose connector has an MCP server of this name. */
    fun skillForServer(server: String): Skill? = skills?.firstOrNull { s -> s.connector?.servers?.any { it.name == server } == true }

    fun skillTitle(name: String): String = skills?.firstOrNull { it.name == name }?.displayTitle ?: name

    fun upsertBot(bot: Bot) {
        val i = bots.indexOfFirst { it.id == bot.id }
        if (i >= 0) bots[i] = bot else bots.add(bot)
    }

    fun removeBot(id: String) {
        bots.removeAll { it.id == id }
        stack.removeAll { it is Screen.Chat && it.botId == id }
        if (stack.isEmpty()) stack.add(Screen.Home)
    }

    fun markReadLocally(id: String) {
        val i = bots.indexOfFirst { it.id == id }
        if (i >= 0 && bots[i].unread) bots[i] = bots[i].copy(unread = false)
    }

    fun open(screen: Screen) {
        stack.add(screen)
    }

    fun back(): Boolean {
        if (stack.size <= 1) return false
        stack.removeAt(stack.lastIndex)
        if (current == Screen.Home) refreshBots(silent = true)
        return true
    }
}
