# GitHub Metadata, Topics & Release Notes (`v0.2.0`)

Ready-to-use GitHub repository metadata and release copy for **Icedot**.

---

## 1. Repository Description

**English (Recommended for GitHub About)**:
> An open-source, self-hosted personal AI assistant for Android, iOS, and Desktop — powered by local agent engines (Claude Code, Codex, Pi, Antigravity) on your own devices.

**中文简介**：
> 开源、自托管的个人 AI 助理（Android / iOS / Desktop），连接你自己的电脑与本地 Agent 引擎（Claude Code、Codex、Pi、Antigravity），支持多助理、定时任务与持续扩展的连接器生态。

---

## 2. GitHub Topics (16 curated topics)

```text
personal-assistant
ai-assistant
ai-agent
self-hosted
claude-code
codex
antigravity
open-source
kotlin-multiplatform
compose-multiplatform
golang
android
ios
desktop-app
mcp
sqlite
automation
```

Optional CLI command (once ready to apply via `gh`, keeping the repository private until you choose to publish):

```bash
gh repo edit farlume/icedot \
  --description "An open-source, self-hosted personal AI assistant for Android, iOS, and Desktop — powered by local agent engines (Claude Code, Codex, Pi) on your own devices." \
  --add-topic personal-assistant,ai-assistant,ai-agent,self-hosted,claude-code,codex,open-source,kotlin-multiplatform,compose-multiplatform,golang,android,ios,desktop-app,mcp,sqlite,automation
```

---

## 3. GitHub Release Draft (`v0.2.0`)

**Tag**: `v0.2.0`
**Title**: `Icedot v0.2.0 — Open-Source Self-Hosted Personal AI Assistant`

### Release Body (Copy & Paste)

```markdown
## Icedot v0.2.0

First open-source release of **Icedot (Ice)** — a self-hosted personal AI assistant for Android, iOS, and Desktop backed by your own devices and local agent engines.

### Highlights

- **Personal AI Assistants in Your Pocket**: Create multiple dedicated assistants with custom avatars, instructions, models, workspaces, and independent multi-session threads.
- **Powered by Your Own Devices**: One-line device pairing for macOS, Linux, and Windows, delegating tasks to local **Claude Code**, **Codex**, or **Pi** engines with full workspace and file access.
- **Smooth, Distraction-Free Chat Experience**:
  - Adaptive frame-paced streaming text reveal and incremental Markdown rendering.
  - Sticky-bottom auto-scroll that locks with zero drift the moment you scroll up to read earlier content.
  - Live tool-step timelines, bidirectional image/file exchange (including MCP `send_file`), full-text search, dark/light themes, and background notifications.
- **Scheduled Automations**: Run recurring (Cron / interval) or one-shot assistant prompts automatically.
- **Built-in GitHub Connector (More Connectors Coming Next)**: Connect GitHub via OAuth or Personal Access Token, browse repositories, and auto-clone workspaces using transient `GIT_ASKPASS` without writing tokens to `.git/config`.
- **Self-Hosted & Hardened by Default**:
  - Single Go 1.26 relay server + pure-Go SQLite (WAL) + AES-256-GCM secret encryption.
  - Docker Compose deployment with ready-to-use Caddy automatic HTTPS, Cloudflare Tunnel, and Tailscale profiles.
  - Invite-only registration by default (`REGISTRATION=invite`), hardened installer scripts and reverse-proxy header handling, and configurable default client server URL via `ICEDOT_SERVER_URL`.

### Quick Start

```bash
git clone https://github.com/farlume/icedot.git
cd icedot/server
cp .env.example .env
docker compose up -d --build
docker compose exec server ice-server invite new
```

Then install the Android APK from the release assets (or run Desktop/iOS from source) and pair your computer from **Me → Add Device**.

### Security Notice

Please read [SECURITY.md](https://github.com/farlume/icedot/blob/main/SECURITY.md) before exposing `ice-server` publicly: keep `REGISTRATION=invite` or `closed`, always put HTTPS in front of the server, and review device permission modes (`bypassPermissions` vs `acceptEdits`).

### What's Next

- **Pluggable Connectors** to bring external apps, calendars, notes, messaging, and remote MCP services into your personal assistants.
- Native Keychain (iOS) & EncryptedSharedPreferences (Android) token storage.
```
