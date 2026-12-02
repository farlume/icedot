package dev.icedot.app

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import dev.icedot.shared.ApiException
import dev.icedot.shared.Bot
import dev.icedot.shared.Connector
import dev.icedot.shared.ConnectorPreset
import dev.icedot.shared.Device
import dev.icedot.shared.ErrorCode
import dev.icedot.shared.GitHubStatus
import dev.icedot.shared.IcedotApi
import dev.icedot.shared.SessionStore
import dev.icedot.shared.User
import dev.icedot.shared.UserEvent
import dev.icedot.shared.userMessage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

enum class HomeTab { Agents, Me }

sealed interface Screen {
    data object Home : Screen
    data object Search : Screen
    data object Connectors : Screen
    data class Chat(val botId: String, val focusMessageId: String? = null) : Screen
    data class AgentEditor(val botId: String? = null, val initialDeviceId: String? = null) : Screen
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
    var homeTab by mutableStateOf(HomeTab.Agents)
    var selectedDeviceFilter by mutableStateOf<String?>(null)

    val bots = mutableStateListOf<Bot>()
    var botsLoading by mutableStateOf(false)
        private set

    val devices = mutableStateListOf<Device>()
    var devicesLoading by mutableStateOf(false)
        private set
    var latestCliVersion by mutableStateOf("")
        private set

    var githubStatus by mutableStateOf<GitHubStatus?>(null)
        private set

    val connectors = mutableStateListOf<Connector>()
    val connectorPresets = mutableStateListOf<ConnectorPreset>()
    var connectorsLoading by mutableStateOf(false)
        private set

    var themeMode by mutableStateOf(ThemeMode.fromKey(store.themeMode))
        private set

    /** 实时用户 SSE 事件流是否已连接（已连接时 HomeScreen 降低轮询频率作为兜底）。 */
    var eventsConnected by mutableStateOf(false)
        private set

    var toast by mutableStateOf<String?>(null)

    val serverUrl: String get() = store.serverUrl

    private val drafts = mutableMapOf<String, String>()

    private var refreshBotsJob: Job? = null
    private var refreshDevicesJob: Job? = null
    private var refreshGitHubJob: Job? = null
    private var refreshConnectorsJob: Job? = null
    private var eventsJob: Job? = null

    init {
        if (store.token == null) {
            phase = Phase.LoggedOut
        } else {
            scope.launch {
                try {
                    user = api.me()
                    phase = Phase.LoggedIn
                    refreshAll()
                    startEventStream()
                } catch (e: ApiException) {
                    if (e.code == ErrorCode.UNAUTHORIZED) {
                        signOutLocally()
                    } else {
                        phase = Phase.LoggedIn
                        toast = e.userMessage()
                        startEventStream()
                    }
                }
            }
        }
    }

    fun updateThemeMode(mode: ThemeMode) {
        themeMode = mode
        store.themeMode = mode.key
    }

    fun draftFor(botId: String): String = drafts[botId].orEmpty()

    fun saveDraft(botId: String, text: String) {
        if (text.isEmpty()) drafts.remove(botId) else drafts[botId] = text
    }

    private fun startEventStream() {
        eventsJob?.cancel()
        val activeApi = api
        eventsJob = scope.launch {
            var backoff = 1_500L
            while (phase == Phase.LoggedIn && api === activeApi) {
                try {
                    eventsConnected = true
                    activeApi.userEvents().collect { ev ->
                        backoff = 1_500L
                        handleUserEvent(ev)
                    }
                } catch (e: CancellationException) {
                    eventsConnected = false
                    throw e
                } catch (e: ApiException) {
                    eventsConnected = false
                    if (e.code == ErrorCode.UNAUTHORIZED) {
                        signOutLocally()
                        return@launch
                    }
                } catch (_: Exception) {
                    eventsConnected = false
                }
                delay(backoff)
                backoff = (backoff * 2).coerceAtMost(15_000L)
            }
            eventsConnected = false
        }
    }

    private fun handleUserEvent(ev: UserEvent) {
        when (ev) {
            is UserEvent.DeviceStatus -> {
                val idx = devices.indexOfFirst { it.id == ev.deviceId }
                if (idx >= 0) {
                    devices[idx] = devices[idx].copy(online = ev.online)
                } else {
                    refreshDevices(silent = true)
                }
                for (i in bots.indices) {
                    if (bots[i].deviceId == ev.deviceId && bots[i].deviceOnline != ev.online) {
                        bots[i] = bots[i].copy(deviceOnline = ev.online)
                    }
                }
            }
            is UserEvent.DeviceCapabilities -> refreshDevices(silent = true)
            is UserEvent.DeviceEnrolled -> {
                refreshDevices(silent = true)
                if (ev.name.isNotBlank()) toast = "设备「${ev.name}」已上线"
            }
            is UserEvent.BotChanged -> refreshBots(silent = true)
            is UserEvent.BotDeleted -> removeBot(ev.botId)
        }
    }

    /** The server's sign-up mode, or null when it can't be reached. */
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

    suspend fun authenticate(
        serverUrl: String,
        username: String,
        password: String,
        displayName: String?,
        register: Boolean,
        inviteCode: String? = null,
    ) {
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
        homeTab = HomeTab.Agents
        selectedDeviceFilter = null
        bots.clear()
        devices.clear()
        drafts.clear()
        latestCliVersion = ""
        githubStatus = null
        phase = Phase.LoggedIn
        refreshAll()
        startEventStream()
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
        eventsJob?.cancel()
        eventsJob = null
        eventsConnected = false
        store.token = null
        api = IcedotApi(store.serverUrl)
        user = null
        bots.clear()
        devices.clear()
        drafts.clear()
        latestCliVersion = ""
        githubStatus = null
        stack.clear()
        stack.add(Screen.Home)
        homeTab = HomeTab.Agents
        selectedDeviceFilter = null
        phase = Phase.LoggedOut
    }

    /** 统一处理接口错误：登录失效回到登录页，其余提示。 */
    fun report(e: ApiException) {
        if (e.code == ErrorCode.UNAUTHORIZED) signOutLocally() else toast = e.userMessage()
    }

    fun refreshAll(silent: Boolean = false) {
        refreshBots(silent)
        refreshDevices(silent)
        refreshGitHub(silent = true)
        refreshConnectors(silent = true)
    }

    fun refreshBots(silent: Boolean = false) {
        if (refreshBotsJob?.isActive == true) return
        refreshBotsJob = scope.launch {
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

    fun refreshDevices(silent: Boolean = false) {
        if (refreshDevicesJob?.isActive == true) return
        refreshDevicesJob = scope.launch {
            if (!silent) devicesLoading = true
            try {
                val snap = api.devicesSnapshot()
                devices.clear()
                devices.addAll(snap.devices)
                if (snap.latestCliVersion.isNotBlank()) {
                    latestCliVersion = snap.latestCliVersion
                }
            } catch (e: ApiException) {
                if (!silent || e.code == ErrorCode.UNAUTHORIZED) report(e)
            } finally {
                devicesLoading = false
            }
        }
    }

    fun refreshGitHub(silent: Boolean = false) {
        if (refreshGitHubJob?.isActive == true) return
        refreshGitHubJob = scope.launch {
            try {
                githubStatus = api.githubStatus()
            } catch (e: ApiException) {
                if (!silent || e.code == ErrorCode.UNAUTHORIZED) report(e)
            }
        }
    }

    fun refreshConnectors(silent: Boolean = false) {
        if (refreshConnectorsJob?.isActive == true) return
        refreshConnectorsJob = scope.launch {
            if (!silent) connectorsLoading = true
            try {
                val res = api.connectors()
                connectors.clear()
                connectors.addAll(res.connectors)
                connectorPresets.clear()
                connectorPresets.addAll(res.presets)
            } catch (e: ApiException) {
                if (!silent || e.code == ErrorCode.UNAUTHORIZED) report(e)
            } finally {
                connectorsLoading = false
            }
        }
    }

    fun upsertConnector(connector: Connector) {
        val idx = connectors.indexOfFirst { it.id == connector.id }
        if (idx >= 0) connectors[idx] = connector else connectors.add(0, connector)
    }

    fun removeConnector(id: String) {
        connectors.removeAll { it.id == id }
    }

    fun toggleDeviceCli(deviceId: String, enabled: Boolean) {
        scope.launch {
            try {
                val updated = api.updateDevice(deviceId, cliEnabled = enabled)
                upsertDevice(updated)
                toast = if (enabled) "已开启本机 ice CLI 权限" else "已关闭本机 ice CLI 权限"
            } catch (e: ApiException) {
                report(e)
            }
        }
    }

    fun renameDevice(deviceId: String, name: String) {
        scope.launch {
            try {
                val updated = api.updateDevice(deviceId, name = name.trim())
                upsertDevice(updated)
                toast = "已重命名设备"
                refreshBots(silent = true)
            } catch (e: ApiException) {
                report(e)
            }
        }
    }

    fun deleteDevice(deviceId: String) {
        scope.launch {
            try {
                api.deleteDevice(deviceId)
                devices.removeAll { it.id == deviceId }
                toast = "已移除设备"
                refreshBots(silent = true)
            } catch (e: ApiException) {
                report(e)
            }
        }
    }

    fun probeDevice(deviceId: String) {
        scope.launch {
            try {
                api.probeDevice(deviceId)
                toast = "已请求设备刷新 Agent 与模型列表…"
                delay(1800)
                refreshDevices(silent = true)
            } catch (e: ApiException) {
                report(e)
            }
        }
    }

    fun disconnectGitHub() {
        scope.launch {
            try {
                api.disconnectGitHub()
                githubStatus = githubStatus?.copy(connected = false, username = "") ?: GitHubStatus()
                toast = "已断开 GitHub"
            } catch (e: ApiException) {
                report(e)
            }
        }
    }

    fun bot(id: String): Bot? = bots.firstOrNull { it.id == id }

    fun device(id: String): Device? = devices.firstOrNull { it.id == id }

    fun upsertBot(bot: Bot) {
        val i = bots.indexOfFirst { it.id == bot.id }
        if (i >= 0) bots[i] = bot else bots.add(0, bot)
    }

    fun upsertDevice(device: Device) {
        val i = devices.indexOfFirst { it.id == device.id }
        if (i >= 0) devices[i] = device else devices.add(0, device)
    }

    fun removeBot(id: String) {
        bots.removeAll { it.id == id }
        drafts.remove(id)
        stack.removeAll { it is Screen.Chat && it.botId == id }
        if (stack.isEmpty()) stack.add(Screen.Home)
    }

    /** 在宽屏分栏模式下点击左侧智能体时直接替换右侧详情，避免返回栈无限增长。 */
    fun openDetail(screen: Screen, splitMode: Boolean = false) {
        if (splitMode && stack.size > 1) {
            stack[stack.lastIndex] = screen
        } else {
            stack.add(screen)
        }
    }

    fun markReadLocally(id: String) {
        val i = bots.indexOfFirst { it.id == id }
        if (i >= 0 && bots[i].unread) bots[i] = bots[i].copy(unread = false)
    }

    fun open(screen: Screen) {
        stack.add(screen)
    }

    fun openAgentsForDevice(deviceId: String?) {
        selectedDeviceFilter = deviceId
        homeTab = HomeTab.Agents
        while (stack.size > 1) stack.removeAt(stack.lastIndex)
    }

    fun replaceTop(screen: Screen) {
        if (stack.isNotEmpty()) stack[stack.lastIndex] = screen else stack.add(screen)
    }

    fun back(): Boolean {
        if (stack.size <= 1) return false
        stack.removeAt(stack.lastIndex)
        if (current == Screen.Home) refreshAll(silent = true)
        return true
    }
}
