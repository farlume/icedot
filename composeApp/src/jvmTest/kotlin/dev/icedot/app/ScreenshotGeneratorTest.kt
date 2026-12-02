package dev.icedot.app

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.unit.Density
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.LifecycleRegistry
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.sun.net.httpserver.HttpServer
import dev.icedot.shared.KeyValueStore
import dev.icedot.shared.SessionStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import org.jetbrains.skia.EncodedImageFormat
import java.io.File
import java.net.InetSocketAddress
import kotlin.test.Test

class ScreenshotGeneratorTest {

    @Test
    fun generateScreenshots() {
        if (System.getenv("GENERATE_SCREENSHOTS") != "1") return

        val server = startDemoServer()
        val baseUrl = "http://127.0.0.1:${server.address.port}"
        val outDir = File("../docs/screenshots").apply { mkdirs() }

        try {
            val memStore = object : KeyValueStore {
                private val map = mutableMapOf(
                    "server_url" to baseUrl,
                    "token" to "demo-token",
                    "theme_mode" to "light",
                )
                override fun get(key: String): String? = map[key]
                override fun set(key: String, value: String?) {
                    if (value == null) map.remove(key) else map[key] = value
                }
            }
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
            val app = AppController(SessionStore(memStore), scope)
            runBlocking {
                // Verify all demo endpoints deserialize cleanly before rendering.
                app.api.me()
                app.api.devices()
                app.api.bots()
                app.api.bot("bot-1")
                app.api.messages("bot-1")
                app.api.connectors()
                app.api.memories("bot-1")
                app.refreshAll(silent = true)
                app.refreshConnectors(silent = true)
            }

            val fakeLifecycleOwner = object : LifecycleOwner {
                private val reg = LifecycleRegistry.createUnsafe(this).apply {
                    currentState = Lifecycle.State.RESUMED
                }
                override val lifecycle: Lifecycle get() = reg
            }

            fun renderTo(filename: String, mode: ThemeMode = ThemeMode.Light, content: @androidx.compose.runtime.Composable () -> Unit) {
                val scene = ImageComposeScene(
                    width = 780,
                    height = 1688,
                    density = Density(2f),
                ) {
                    CompositionLocalProvider(LocalLifecycleOwner provides fakeLifecycleOwner) {
                        IcedotTheme(mode = mode) {
                            content()
                        }
                    }
                }
                try {
                    // Pump frames so LaunchedEffect HTTP fetches settle and animations finish.
                    var nanoTime = 0L
                    repeat(25) {
                        scene.render(nanoTime)
                        Thread.sleep(40)
                        nanoTime += 40_000_000L
                    }
                    val image = scene.render(nanoTime)
                    val bytes = image.encodeToData(EncodedImageFormat.PNG)!!.bytes
                    File(outDir, filename).writeBytes(bytes)
                } finally {
                    scene.close()
                }
            }

            renderTo("home.png", ThemeMode.Light) {
                HomeScreen(app = app)
            }
            renderTo("chat-light.png", ThemeMode.Light) {
                ChatScreen(app = app, screen = Screen.Chat(botId = "bot-1"))
            }
            renderTo("chat-dark.png", ThemeMode.Dark) {
                ChatScreen(app = app, screen = Screen.Chat(botId = "bot-1"))
            }
            renderTo("connectors.png", ThemeMode.Light) {
                ConnectorsScreen(app = app)
            }

            scope.cancel()
        } finally {
            server.stop(0)
        }
    }

    private fun startDemoServer(): HttpServer {
        val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        fun json(path: String, body: String) {
            server.createContext(path) { ex ->
                val bytes = body.toByteArray(Charsets.UTF_8)
                ex.responseHeaders.add("Content-Type", "application/json; charset=utf-8")
                ex.sendResponseHeaders(200, bytes.size.toLong())
                ex.responseBody.use { it.write(bytes) }
            }
        }

        json("/api/me", """{"id":"u-1","username":"alex","created_at":"2026-12-01T08:00:00Z"}""")
        json("/api/github/status", """{"configured":true,"connected":true,"login":"alex"}""")
        json("/api/devices", """{"devices":[
            {"id":"dev-1","name":"MacBook Pro","online":true,"engines":["claude","codex","pi"],"last_seen":"2026-12-02T13:10:00Z","created_at":"2026-12-01T08:00:00Z"}
        ]}""")

        val bot1 = """{
            "id":"bot-1","user_id":"u-1","name":"Personal Assistant","provider":"claude",
            "shape":"round","color":"#3B6FE0",
            "device_id":"dev-1","device_name":"MacBook Pro","device_online":true,
            "device_dir":"/Users/alex/workspace","connectors":["conn-notion","conn-google"],
            "last_message_preview":"已整理好今天的 Notion 待办和下午日程：14:00 产品评审，16:30 发布检查。",
            "last_message_at":"2026-12-02T13:12:00Z","unread":false,"created_at":"2026-12-01T08:00:00Z"
        }"""
        val bot2 = """{
            "id":"bot-2","user_id":"u-1","name":"Code Reviewer","provider":"codex",
            "shape":"square","color":"#10A37F",
            "device_id":"dev-1","device_name":"MacBook Pro","device_online":true,
            "device_dir":"/Users/alex/projects/icedot","connectors":[],
            "last_message_preview":"PR #42 的安全审计已完成，发现 1 处边界条件建议补充单测。",
            "last_message_at":"2026-12-02T11:40:00Z","unread":false,"created_at":"2026-12-01T08:00:00Z"
        }"""
        val bot3 = """{
            "id":"bot-3","user_id":"u-1","name":"Research & Notes","provider":"pi",
            "shape":"drop","color":"#7C3AED",
            "device_id":"dev-1","device_name":"MacBook Pro","device_online":true,
            "device_dir":"/Users/alex/notes","connectors":["conn-notion"],
            "last_message_preview":"已将 3 篇 MCP OAuth 2.1 规范摘要写入 Notion 知识库。",
            "last_message_at":"2026-12-02T09:25:00Z","unread":false,"created_at":"2026-12-01T08:00:00Z"
        }"""

        json("/api/bots", """{"bots":[$bot1,$bot2,$bot3]}""")
        json("/api/bots/bot-1", bot1)
        json("/api/bots/bot-1/sessions", """{"sessions":[]}""")
        json("/api/bots/bot-1/messages", """{"has_more":false,"messages":[
            {
                "id":"m-1","bot_id":"bot-1","role":"user",
                "text":"帮我整理一下今天 Notion 里的待办事项，并看看下午有什么日程。",
                "status":"complete","created_at":"2026-12-02T13:11:30Z"
            },
            {
                "id":"m-2","bot_id":"bot-1","role":"assistant",
                "text":"",
                "tool_calls":[
                    {"id":"tc-1","name":"mcp__notion__search","args":"{\"query\":\"今日待办\"}"},
                    {"id":"tc-2","name":"mcp__google__calendar_list","args":"{\"date\":\"today\"}"}
                ],
                "status":"complete","created_at":"2026-12-02T13:11:34Z","duration_ms":820
            },
            {
                "id":"m-3","bot_id":"bot-1","role":"tool","tool_call_id":"tc-1","tool_name":"mcp__notion__search",
                "text":"Found 2 active tasks in Product Roadmap",
                "status":"complete","created_at":"2026-12-02T13:11:35Z","duration_ms":340
            },
            {
                "id":"m-4","bot_id":"bot-1","role":"tool","tool_call_id":"tc-2","tool_name":"mcp__google__calendar_list",
                "text":"2 events found for today afternoon",
                "status":"complete","created_at":"2026-12-02T13:11:36Z","duration_ms":290
            },
            {
                "id":"m-5","bot_id":"bot-1","role":"assistant",
                "text":"已为你同步今天的 **Notion 待办** 与 **Google 日历**：\n\n### 待办事项（高优先级）\n- **v0.3.0 开源发布检查**：确认 Docker 镜像与 Release 资产全部构建通过\n- **审阅连接器文档**：补充 Notion OAuth 2.1 一键授权说明\n\n### 下午日程\n- **14:00 – 14:45** 产品体验评审（会议室 A）\n- **16:30 – 17:00** 版本发布前最终确认\n\n需要我帮你把这 2 条待办同步成日历提醒吗？",
                "status":"complete","created_at":"2026-12-02T13:11:42Z","duration_ms":1450
            }
        ]}""")
        json("/api/bots/bot-1/memories", """{"memories":[
            {"id":"mem-1","bot_id":"bot-1","content":"回复尽量简洁，优先用中文和要点列表","created_at":"2026-12-01T09:00:00Z","updated_at":"2026-12-01T09:00:00Z"},
            {"id":"mem-2","bot_id":"bot-1","content":"主力 Notion 空间：Product Roadmap & Weekly Notes","created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-01T10:00:00Z"}
        ]}""")

        json("/api/connectors", """{
            "connectors":[
                {
                    "id":"conn-notion","slug":"notion","name":"Notion","preset":"notion",
                    "transport":"http","url":"https://mcp.notion.com/mcp","auth_type":"oauth",
                    "has_secret":true,"status":"connected","tools":["search","fetch","create-pages","update-page"],
                    "tool_count":60,"created_at":"2026-12-01T08:00:00Z","updated_at":"2026-12-02T13:00:00Z"
                },
                {
                    "id":"conn-google","slug":"google","name":"Google Workspace","preset":"google",
                    "transport":"http","url":"__ICE_SERVER__/api/mcp/google","auth_type":"oauth",
                    "has_secret":true,"status":"connected","tools":["gmail_list","gmail_send","calendar_list","drive_search"],
                    "tool_count":8,"created_at":"2026-12-01T08:00:00Z","updated_at":"2026-12-02T13:00:00Z"
                }
            ],
            "presets":[
                {"id":"notion","slug":"notion","name":"Notion","description":"搜索、读写 Notion 页面与数据库","transport":"http","url":"https://mcp.notion.com/mcp","auth_type":"oauth","oauth_ready":true},
                {"id":"google","slug":"google","name":"Google Workspace","description":"Gmail、Google 日历与 Google Drive","transport":"http","url":"__ICE_SERVER__/api/mcp/google","auth_type":"oauth","oauth_ready":true},
                {"id":"github","slug":"github","name":"GitHub","description":"管理仓库、Issue 与 Pull Request","transport":"http","url":"https://api.githubcopilot.com/mcp/","auth_type":"bearer","oauth_ready":false},
                {"id":"linear","slug":"linear","name":"Linear","description":"追踪项目 Issue 与迭代进度","transport":"http","url":"https://mcp.linear.app/mcp","auth_type":"oauth","oauth_ready":true}
            ]
        }""")

        server.start()
        return server
    }
}
