# icedot iOS 宿主

Compose 界面编译成静态 framework `IcedotApp`，这里只是一层 UIKit 宿主。

```bash
cd iosApp
xcodegen generate        # 生成 Icedot.xcodeproj（已在 .gitignore 中忽略）
open Icedot.xcodeproj    # 选择模拟器运行；构建前会自动执行 ./gradlew :composeApp:embedAndSignAppleFrameworkForXcode
```

- 默认服务器 `http://mac.tue.dev:8081`（DDNS 指向开发机），登录页可修改。
- 真机运行需在 Xcode 中为 target `Icedot` 选择自己的开发团队。
- 登录 token 当前保存在 NSUserDefaults（MVP），后续应迁到 Keychain。
- **注意**：`.dev` 域名在 HSTS 预加载列表里，iOS 会把 `http://mac.tue.dev` 强制升级成 HTTPS，服务端只有 HTTP 时会连不上。
  模拟器调试时可在登录页把服务器改为 `http://127.0.0.1:8080`；真机需要服务端提供 HTTPS。
