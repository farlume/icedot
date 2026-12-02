# Client Apps (Kotlin Multiplatform + Compose Multiplatform)

Modules: `shared` (data models, HTTP/SSE API client, Markdown parser, local preferences) → `composeApp` (shared Compose UI) → `androidApp` / `iosApp` / Desktop (`composeApp` JVM entry).

## Configuring Default Server URL

All platforms support configuring the default server URL via `ICEDOT_SERVER_URL`, and users can always change the server address on the in-app login screen:

| Platform | Environment / Build Configuration | Fallback Default |
|---|---|---|
| Desktop (JVM) | `ICEDOT_SERVER_URL=... ./gradlew :composeApp:run` (or `-Dicedot.serverUrl=...`) | `http://127.0.0.1:8081` |
| Android | `ICEDOT_SERVER_URL=... ./gradlew :androidApp:assembleDebug` (or `-Picdot.serverUrl=...`) | `http://10.0.2.2:8081` |
| iOS | `ICEDOT_SERVER_URL` Xcode build setting or scheme environment variable (see [../iosApp/README.md](../iosApp/README.md)) | `http://127.0.0.1:8081` |

## Running & Building

| Platform | Command |
|---|---|
| Desktop | `./gradlew :composeApp:run` |
| Android Debug APK | `./gradlew :androidApp:assembleDebug` |
| Android Install | `./gradlew :androidApp:installDebug` |
| iOS | `cd iosApp && xcodegen generate && open Icedot.xcodeproj` |

## Verification & Tests

```bash
# Shared & Compose JVM tests (includes streaming & scroll behavior tests)
./gradlew :shared:jvmTest :composeApp:jvmTest

# Multi-target compilation check
./gradlew :androidApp:assembleDebug :composeApp:compileKotlinJvm

# iOS framework compilation (macOS only)
./gradlew :composeApp:compileKotlinIosSimulatorArm64
```

Session state (server URL, login token, theme preference) is stored per platform in Android `SharedPreferences`, iOS `NSUserDefaults`, and Desktop `java.util.prefs.Preferences`.
