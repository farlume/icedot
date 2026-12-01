# Ice

在手机上随时管理你的开发机与本地 Coding Agent（**Claude Code** / **Codex** / **Pi**），并在本机通过统一命令行 `ice` 操作全部平台能力。

## 核心能力

- **一键接入设备**：「我的 → 添加设备」生成一行安装脚本（`curl -fsSL <server>/install.sh | sh -s -- --token <pair_xxx>`），在 macOS / Linux 开发机运行即可自动下载 `ice` 二进制、免密完成设备配对、探测本机已安装的 Coding Agent 与模型、安装并启动后台守护进程，App 实时显示上线状态。
- **创建即对话的智能体**：
  - 自定义名称与矢量头像（13 种形状 × 12 种配色）
  - 选择目标设备、Provider（Claude Code / Codex / Pi）与对应模型（支持自定义 Model ID）
  - 在线浏览设备目录设置工作目录，或绑定 GitHub 仓库与分支（支持 OAuth 或 PAT，使用临时 `GIT_ASKPASS` 克隆，不将凭据写入 `.git/config`）
  - 配置初始化脚本与 AES-256-GCM 加密存储的环境变量，创建完成直接进入对话界面并实时流式展示克隆/初始化日志
- **统一 `ice` CLI**：安装脚本自动将 `ice` 注册到 `~/.local/bin/ice`，复用当前设备令牌，可在终端或本地 Agent 内直接操作平台全部能力（可在 App「我的 → 设备卡片」随时开关该设备的 CLI 权限）。
- **定时任务**：支持 5 字段 Cron、固定间隔、单次延时调度，自动向指定智能体发送任务。

## 目录结构

- `server/` — Go 1.26 纯设备中继服务 `ice-server`（SQLite WAL + AES-256-GCM 凭据加密 + 设备 SSE Hub）与统一 CLI/守护进程 `ice`
- `shared/` — Kotlin Multiplatform 共享数据模型、API 客户端与 SSE 解码器
- `composeApp/` — Compose Multiplatform 共享 UI（Android / iOS / Desktop）
- `androidApp/` — Android 入口应用
- `iosApp/` — iOS XcodeGen 工程配置与 Swift 入口

## 快速启动

### 1. 构建并启动服务端

```bash
cd server
cp .env.example .env

# 编译 4 个平台的 ice CLI 二进制到 ./dist（供 /install.sh 自动下载）
./scripts/build-ice.sh

# 启动 ice-server（默认监听 :8081）
go run ./cmd/ice-server
```

或使用 Docker Compose（镜像构建时自动交叉编译 4 平台 `ice` 二进制）：

```bash
cd server
cp .env.example .env
docker compose up -d --build
```

> 若通过反向代理对外提供服务，请在 `.env` 中设置 `PUBLIC_URL=https://your-domain.com`，使 App 生成的一行安装脚本自动使用公网地址。

### 2. 运行客户端 App

```bash
# Desktop 预览
./gradlew :composeApp:run

# 构建 Android Debug APK
./gradlew :androidApp:assembleDebug

# 运行单元测试
./gradlew :shared:jvmTest :composeApp:jvmTest
```

### 3. 接入设备并使用 `ice` CLI

在 App 中注册登录后，进入 **「我的 → 添加设备」** 复制一行脚本到你的电脑或开发机执行：

```bash
curl -fsSL http://<server>:8081/install.sh | sh -s -- --token pair_xxx
```

安装完成后，即可直接使用 `ice` 命令：

```bash
ice whoami                              # 查看当前用户、服务器与本机在线状态
ice daemon status                       # 查看后台守护进程状态（start/stop/restart/logs）

ice device list                         # 查看所有设备及已安装的 Agent
ice device probe                        # 重新探测本机安装的 Claude Code / Codex / Pi

ice agent list                          # 查看智能体列表
ice agent create --name backend --device <id> --provider claude --model claude-sonnet-4-6 --dir ~/code/api
ice agent setup <agent_id>              # 触发并流式查看仓库克隆与初始化日志

ice chat send <agent_id> "帮我跑一下单测"  # 向智能体发消息并流式查看回复
ice chat history <agent_id>             # 拉取历史会话
ice chat new-session <agent_id>         # 重置会话上下文

ice schedule list                       # 查看定时任务
ice schedule create --agent <id> --cron "0 9 * * 1-5" --prompt "总结昨日提交"

ice file upload <path>                  # 上传文件
ice github status                       # 查看 GitHub 绑定状态与仓库列表
```
