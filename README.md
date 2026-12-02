<div align="center">

# Icedot (Ice)

**An open-source, self-hosted personal AI assistant for Android, iOS, and Desktop.**

*Chat with multiple specialized assistants from your pocket — backed by your own devices, local agent engines, files, and connectors.*

[English](README.md) · [简体中文](README.zh-CN.md)

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Server-Go%201.26-00ADD8?logo=go&logoColor=white)](server/go.mod)
[![Kotlin Multiplatform](https://img.shields.io/badge/Client-Kotlin%20Multiplatform-7F52FF?logo=kotlin&logoColor=white)](composeApp/build.gradle.kts)
[![Platforms](https://img.shields.io/badge/Platforms-Android%20%7C%20iOS%20%7C%20Desktop-222222)](docs/client.md)

<br />

<table>
  <tr>
    <td align="center"><img src="docs/screenshots/home.png" width="195" alt="Assistants Home" /><br /><sub><b>Assistants</b></sub></td>
    <td align="center"><img src="docs/screenshots/chat-light.png" width="195" alt="Chat (Light)" /><br /><sub><b>Chat · Light</b></sub></td>
    <td align="center"><img src="docs/screenshots/chat-dark.png" width="195" alt="Chat (Dark)" /><br /><sub><b>Chat · Dark</b></sub></td>
    <td align="center"><img src="docs/screenshots/connectors.png" width="195" alt="Connectors Center" /><br /><sub><b>Connectors</b></sub></td>
  </tr>
</table>

</div>

---

## Why Icedot?

Most AI assistant apps trap your workflows inside a hosted chat box with no access to your real environment, files, or long-running tasks.

**Icedot** turns your own computers into a private, always-available personal assistant hub:

- **Multiple Personal Assistants**: Create dedicated assistants for different roles — daily briefing, research, coding, writing, or operations — each with its own avatar (13 shapes × 12 colors), custom instructions, model, workspace, and independent multi-session threads.
- **Powered by Your Own Devices**: Connect your Mac, Linux, or Windows computer in one step from the app. Icedot runs local agent engines (**Claude Code**, **Codex**, or **Pi**) right where your files and tools live, so your assistant can actually get work done instead of just giving advice.
- **Built for Everyday Chat**: Smooth frame-paced streaming replies, incremental Markdown rendering, zero-drift reading scroll lock when scrolling up, transparent tool-step timelines, image & file exchange, full-text search, dark/light themes, and background notifications.
- **Proactive Scheduled Tasks**: Set up Cron, fixed-interval, or one-shot schedules so your assistants check status, summarize updates, or remind you automatically.
- **Extensible Connectors (Growing Ecosystem)**: Built-in **GitHub** integration (OAuth or PAT, repository picker, automatic workspace cloning without saving tokens to `.git/config`) and local file delivery today — with **pluggable third-party Connectors** (external services, tools, and remote MCP integrations) next on the roadmap.
- **Self-Hosted & Private**: Single lightweight Go relay server + pure-Go SQLite (WAL) + AES-256-GCM encryption for stored credentials and agent environment variables. Your conversations and data stay under your control.

---

## Architecture

```mermaid
flowchart LR
    subgraph Clients["Personal Clients (Compose Multiplatform)"]
        A["Android / iOS / Desktop App"]
    end

    subgraph Server["Self-Hosted Relay Server (Go + SQLite)"]
        S["ice-server<br/>Auth · Sessions · Schedules · SSE Hub<br/>AES-256-GCM Secrets · Files"]
    end

    subgraph Devices["Your Paired Devices (macOS / Linux / Windows)"]
        D["Background Daemon (ice)"]
        P["Local Agent Engines<br/>Claude Code · Codex · Pi"]
        D --> P
    end

    subgraph Connectors["Connectors & Integrations"]
        GH["GitHub (Built-in)"]
        MC["Upcoming Connectors<br/>Apps · Services · MCP"]
    end

    A <-->|"HTTPS / SSE"| S
    S <-->|"Device SSE & Events"| D
    S -.->|"OAuth / API"| GH
    S -.->|"Roadmap"| MC
```

---

## Quick Start

### Prerequisites

- **Server host**: Docker & Docker Compose (recommended), or Go 1.26+
- **Paired computer**: macOS, Linux, or Windows with at least one local agent engine installed (`claude`, `codex`, or `pi`)

### 1. Start the Server

Using Docker Compose (builds the server and all 6 device-daemon binaries automatically):

```bash
cd server
cp .env.example .env
# Edit .env as needed (e.g., set PUBLIC_URL=https://your-domain.com)
docker compose up -d --build
```

Registration defaults to `invite` for safety. Create your first invite code (or set `REGISTRATION=open` in `.env` for private LAN setup):

```bash
docker compose exec server ice-server invite new
```

For remote access from your phone, `server/docker-compose.yml` includes ready-to-use profiles for:
- **Caddy automatic HTTPS**: `cp Caddyfile.example Caddyfile && docker compose --profile caddy up -d`
- **Cloudflare Tunnel (no open ports)**: set `CLOUDFLARED_TOKEN` in `.env` and run `docker compose --profile tunnel up -d`
- **Tailscale Serve / Funnel**: `tailscale serve --bg 8081`

See [server/README.md](server/README.md) for source builds, environment variables, backups, and advanced options.

### 2. Run the Client App

You can configure the default server URL at build/launch time via `ICEDOT_SERVER_URL`, or edit it anytime on the login screen:

```bash
# Desktop (macOS / Linux / Windows)
ICEDOT_SERVER_URL=http://127.0.0.1:8081 ./gradlew :composeApp:run

# Android Debug APK
ICEDOT_SERVER_URL=https://your-domain.com ./gradlew :androidApp:assembleDebug
```

For iOS (XcodeGen + Swift host) and test commands, see [docs/client.md](docs/client.md) and [iosApp/README.md](iosApp/README.md).

### 3. Pair Your Computer & Create an Assistant

1. Sign up and log in on the app.
2. Open **Me → Add Device** and copy the one-line pairing command (macOS/Linux `curl | sh` or Windows PowerShell).
3. Run it once on your computer — it installs the background daemon, pairs your device without asking for your account password, and detects installed local engines & models.
4. Tap **+** on the home screen to create your first personal assistant and start chatting.

---

## Connectors & Roadmap

Icedot is designed to grow into a unified personal assistant connected to the tools you use every day:

- **Available Now**
  - [x] Multi-device pairing & live online status (macOS / Linux / Windows)
  - [x] Multiple local engines: Claude Code, Codex, and Pi
  - [x] Multi-session conversation threads, cross-session **Long-Term Memory**, full-text search, Android voice input & Share Sheet, and smooth streaming UI
  - [x] Native mobile credential security (**AndroidKeyStore AES-256-GCM** & **iOS Keychain**)
  - [x] Scheduled automations (Cron, interval, one-shot) & background notifications
  - [x] Built-in **GitHub** & **Google Workspace** (Gmail, Calendar, Drive) connectors
  - [x] **Pluggable Remote MCP Connectors** — built-in presets (DeepWiki, Context7, Notion, Linear, Amap) + custom Streamable HTTP MCP servers with one-click **MCP OAuth 2.1** (PKCE + Dynamic Client Registration + auto-refresh) and per-assistant enablement
  - [x] Bidirectional image & file delivery (including MCP `send_file`)
  - [x] Multi-arch GHCR Docker images (`linux/amd64`, `linux/arm64`)
- **Planned Next**
  - [ ] **More Native Connectors** — deeper calendar, notes, messaging, and workflow integrations
  - [ ] **Interactive Approval & Permission Cards** — finer-grained approval prompts from your phone for sensitive actions
  - [ ] **Web Client (PWA)** — lightweight browser companion alongside native apps

---

## Security Notice

Because Icedot delegates tasks to local agent engines running on your paired computers, please review [SECURITY.md](SECURITY.md) before exposing a server to the public internet:

- Keep `REGISTRATION=invite` (default) or `closed` on public instances.
- Always terminate TLS (Caddy, Cloudflare Tunnel, or Tailscale) when accessing over untrusted networks.
- Understand device permission modes: the daemon defaults to `bypassPermissions` for hands-free execution; tighten to `acceptEdits` if you want stricter boundaries.

---

## Project Structure

| Path | Description |
|---|---|
| [`server/`](server/) | Go 1.26 relay server (`ice-server`), SQLite store, SSE hub, and lightweight device daemon (`ice`) |
| [`shared/`](shared/) | Kotlin Multiplatform shared models, API client, SSE parser, and Markdown parser |
| [`composeApp/`](composeApp/) | Compose Multiplatform shared UI (Android / iOS / Desktop) |
| [`androidApp/`](androidApp/) | Android entry app & background notification worker |
| [`iosApp/`](iosApp/) | iOS XcodeGen project & Swift host |
| [`docs/`](docs/) | [API Contract](docs/api.md) · [Client Guide](docs/client.md) |

---

## Contributing & License

Contributions, bug reports, and connector ideas are welcome! Please read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).

Released under the [MIT License](LICENSE).
