<div align="center">

# Icedot (Ice)

**开源、自托管的个人 AI 助理（支持 Android / iOS / Desktop）。**

*把真正能干活的个人助理装进口袋 —— 连接你自己的电脑、本地 Agent 引擎、文件与各类连接器。*

[English](README.md) · [简体中文](README.zh-CN.md)

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Server-Go%201.26-00ADD8?logo=go&logoColor=white)](server/go.mod)
[![Kotlin Multiplatform](https://img.shields.io/badge/Client-Kotlin%20Multiplatform-7F52FF?logo=kotlin&logoColor=white)](composeApp/build.gradle.kts)
[![Platforms](https://img.shields.io/badge/Platforms-Android%20%7C%20iOS%20%7C%20Desktop-222222)](docs/client.md)

<br />

<table>
  <tr>
    <td align="center"><img src="docs/screenshots/home.png" width="195" alt="助理列表" /><br /><sub><b>多角色助理</b></sub></td>
    <td align="center"><img src="docs/screenshots/chat-light.png" width="195" alt="对话（浅色）" /><br /><sub><b>流式对话 · 浅色</b></sub></td>
    <td align="center"><img src="docs/screenshots/chat-dark.png" width="195" alt="对话（深色）" /><br /><sub><b>流式对话 · 深色</b></sub></td>
    <td align="center"><img src="docs/screenshots/connectors.png" width="195" alt="连接器中心" /><br /><sub><b>连接器中心</b></sub></td>
  </tr>
</table>

</div>

---

## 为什么做 Icedot？

大多数 AI 助理停留在云端聊天框里，既看不到你的真实工作区与文件，也难以承接跨设备的持续任务。

**Icedot** 将你自己的电脑变成私有、随时在线的个人助理底座：

- **多角色个人助理**：按场景创建多个专属助理（日常简报、资料调研、写代码、写作、运维巡检等），每个助理拥有独立头像（13 种形状 × 12 种配色）、系统设定、模型、工作目录与多会话线程。
- **连接你的真实设备与引擎**：在 App 里一键配对 macOS / Linux / Windows 电脑，调用本机已安装的 **Claude Code**、**Codex** 或 **Pi** 引擎，直接操作真实工作区与文件，而不只是纸上谈兵。
- **为日常聊天打磨的体验**：自适应帧步进平滑流式出字、增量 Markdown 渲染、上滑回看零漂移锁定、透明的工具执行时间线、图片与文件双向收发、全文搜索、深浅主题与后台通知。
- **主动定时任务**：支持 Cron、固定间隔与单次定时调度，让助理按时汇报、巡检或提醒。
- **可扩展连接器生态（持续演进）**：已内置 **GitHub 连接器**（支持 OAuth 与 PAT、仓库浏览、临时 `GIT_ASKPASS` 无痕克隆）及本地文件交付能力；后续将持续扩展**可插拔连接器（Connectors）**，把日历、笔记、消息与更多外部服务接入你的个人助理。
- **自托管与隐私优先**：轻量级单二进制 Go 中继服务 + 纯 Go SQLite（WAL）+ AES-256-GCM 凭据加密，默认邀请制注册，数据与密钥完全掌握在自己手里。

---

## 架构概览

```mermaid
flowchart LR
    subgraph Clients["多端客户端（Compose Multiplatform）"]
        A["Android / iOS / Desktop App"]
    end

    subgraph Server["自托管中继服务（Go + SQLite）"]
        S["ice-server<br/>账号鉴权 · 多会话 · 定时任务 · SSE Hub<br/>AES-256-GCM 加密 · 文件中转"]
    end

    subgraph Devices["你的已配对设备（macOS / Linux / Windows）"]
        D["后台守护进程 (ice)"]
        P["本地 Agent 引擎<br/>Claude Code · Codex · Pi"]
        D --> P
    end

    subgraph Connectors["连接器与集成"]
        GH["GitHub（已内置）"]
        MC["后续连接器<br/>第三方服务 · 应用 · MCP"]
    end

    A <-->|"HTTPS / SSE"| S
    S <-->|"设备 SSE 与事件回传"| D
    S -.->|"OAuth / API"| GH
    S -.->|"Roadmap"| MC
```

---

## 快速开始

### 前置条件

- **服务端主机**：Docker 与 Docker Compose（推荐），或 Go 1.26+
- **被连接的电脑**：macOS、Linux 或 Windows，并已安装至少一个本地 Agent 引擎（`claude`、`codex` 或 `pi`）

### 1. 启动服务端

推荐使用 Docker Compose（构建镜像时自动交叉编译 6 平台设备守护进程）：

```bash
cd server
cp .env.example .env
# 按需编辑 .env（公网反代请配置 PUBLIC_URL=https://your-domain.com）
docker compose up -d --build
```

出于安全考虑，默认注册模式为 `invite`（邀请制）。生成首个邀请码（若仅在内网单人使用，也可在 `.env` 中设为 `REGISTRATION=open`）：

```bash
docker compose exec server ice-server invite new
```

外网访问支持三种即用方式（已内置在 `server/docker-compose.yml`）：
- **Caddy 自动 HTTPS**：`cp Caddyfile.example Caddyfile && docker compose --profile caddy up -d`
- **Cloudflare Tunnel（免公网端口）**：在 `.env` 中配置 `CLOUDFLARED_TOKEN` 后运行 `docker compose --profile tunnel up -d`
- **Tailscale Serve / Funnel**：`tailscale serve --bg 8081`

源码运行、环境变量、备份与守护进程高级说明见 [server/README.md](server/README.md)。

### 2. 运行客户端 App

默认服务端地址可通过环境变量 `ICEDOT_SERVER_URL` 注入，也可以在 App 登录页随时修改：

```bash
# Desktop（macOS / Linux / Windows）
ICEDOT_SERVER_URL=http://127.0.0.1:8081 ./gradlew :composeApp:run

# 构建 Android Debug APK
ICEDOT_SERVER_URL=https://your-domain.com ./gradlew :androidApp:assembleDebug
```

iOS（XcodeGen + Swift 宿主）构建与测试说明见 [docs/client.md](docs/client.md) 和 [iosApp/README.md](iosApp/README.md)。

### 3. 配对电脑并创建助理

1. 在 App 中完成注册登录。
2. 进入 **「我的 → 添加设备」**，复制生成的一行配对命令（支持 macOS/Linux 与 Windows PowerShell）。
3. 在你的电脑终端执行一次，即可自动安装后台守护进程、免密绑定设备并探测本机已安装的引擎与模型。
4. 回到首页点 **+** 创建你的第一个个人助理，即可开始对话。

---

## 连接器与路线图

Icedot 的目标是成为连接你日常工具的统一开源个人助理：

- **已实现**
  - [x] 多设备一键配对与实时在线状态（macOS / Linux / Windows）
  - [x] 多本地引擎支持：Claude Code、Codex、Pi
  - [x] 多会话线程、跨会话 **长期记忆（Memory）**、全局搜索、Android 原生语音输入与系统分享入口（Share Sheet）、平滑流式渲染与零漂移阅读锁定
  - [x] 移动端原生凭据安全（**AndroidKeyStore AES-256-GCM** 与 **iOS Keychain**）
  - [x] 定时自动化任务（Cron / 固定间隔 / 单次延时）与后台通知
  - [x] 内置 **GitHub** 与 **Google 全家桶**（Gmail / Google 日历 / Google Drive）连接器
  - [x] **可插拔远程 MCP 连接器中心**：内置常用预设（DeepWiki、Context7、Notion、Linear、高德地图）与自定义远程 MCP，支持 **MCP OAuth 2.1 一键浏览器授权**（PKCE + 动态客户端注册 + 自动刷新）及按助理粒度启用
  - [x] 双向图片与文件收发（含 MCP `send_file`）
  - [x] 多架构 GHCR 预构建 Docker 镜像（`linux/amd64`、`linux/arm64`）
- **后续计划**
  - [ ] **更多原生连接器**：日历、笔记、消息与更多日常效率服务深度集成
  - [ ] **移动端交互式审批卡片**：对敏感操作在手机端二次确认
  - [ ] **Web 端（PWA）**：在任意浏览器中随时访问你的个人助理

---

## 安全提示

由于 Icedot 会将任务委托给运行在你电脑上的本地 Agent 引擎，公网部署前请务必阅读 [SECURITY.md](SECURITY.md)：

- 公网服务请保持 `REGISTRATION=invite`（默认）或 `closed`。
- 跨公网访问务必使用 HTTPS（Caddy / Cloudflare Tunnel / Tailscale）。
- 留意设备权限模式：守护进程默认使用 `bypassPermissions` 以支持无人值守执行，如需收紧权限可在配对或配置中切换为 `acceptEdits`。

---

## 目录结构

| 路径 | 说明 |
|---|---|
| [`server/`](server/) | Go 1.26 中继服务（`ice-server`）、SQLite 存储、SSE Hub 与设备后台守护进程（`ice`） |
| [`shared/`](shared/) | Kotlin Multiplatform 共享模型、API 客户端、SSE 与 Markdown 解析器 |
| [`composeApp/`](composeApp/) | Compose Multiplatform 共享 UI（Android / iOS / Desktop） |
| [`androidApp/`](androidApp/) | Android 宿主应用与后台通知 Worker |
| [`iosApp/`](iosApp/) | iOS XcodeGen 配置与 Swift 宿主 |
| [`docs/`](docs/) | [API 契约](docs/api.md) · [客户端开发指南](docs/client.md) |

---

## 参与贡献与开源协议

欢迎提交 Issue、PR 或分享连接器想法！请阅读 [CONTRIBUTING.md](CONTRIBUTING.md) 与 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

本项目基于 [MIT License](LICENSE) 开源。
