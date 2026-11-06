# 客户端（KMP + Compose Multiplatform）

模块：`shared`（API 客户端、模型、SSE 解析、会话存储）→ `composeApp`（共享界面）→ `androidApp` / `iosApp` / Desktop（`composeApp` 的 jvm 入口）。

| 平台 | 运行 |
|---|---|
| Desktop | `./gradlew :composeApp:run` |
| Android | `./gradlew :androidApp:installDebug`（默认连 `http://mac.tue.dev:8080`） |
| iOS | `cd iosApp && xcodegen generate && open Icedot.xcodeproj`，详见 `iosApp/README.md` |

验证：

```bash
./gradlew :shared:jvmTest
./gradlew :androidApp:assembleDebug :composeApp:compileKotlinJvm :composeApp:linkDebugFrameworkIosSimulatorArm64
```

服务器地址在登录页底部“服务器：…”处修改，与 token 一起保存在本地（Android SharedPreferences / Desktop java.util.prefs / iOS NSUserDefaults）。
