# icedot iOS 宿主

Compose 界面编译成静态 framework `IcedotApp`，这里只是一层 UIKit 宿主。

```bash
cd iosApp
xcodegen generate        # 生成 Icedot.xcodeproj（已在 .gitignore 中忽略）
open Icedot.xcodeproj    # 选择模拟器运行；构建前会自动执行 ./gradlew :composeApp:embedAndSignAppleFrameworkForXcode
```

- 默认服务器 `http://mac.tue.dev:8080`（DDNS 指向开发机），登录页可修改。
- 真机运行需在 Xcode 中为 target `Icedot` 选择自己的开发团队。
- 登录 token 当前保存在 NSUserDefaults（MVP），后续应迁到 Keychain。
