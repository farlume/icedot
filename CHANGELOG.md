# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Planned
- More native personal productivity connectors (calendars, notes, messaging).

## [0.5.0] - 2026-12-08

### Added
- **Antigravity (`agy`) Local Engine**: Pair a computer running the Antigravity CLI and create assistants backed by it (`provider: agy`). The daemon probes `agy --version` plus the account's real model list (`agy models`), streams `--output-format stream-json` turns (text deltas, tool calls/results, token usage) into the unified timeline, and resumes conversations through `--conversation`.
  - Permission modes map to `--dangerously-skip-permissions` (default `bypassPermissions`), a session-scoped `--settings {"toolPermission":"accept-edits"}` preset for `acceptEdits`, and `--mode plan` for `plan`.
  - Known limitation: agy exposes MCP servers only through its global `agy mcp` config, so Icedot's per-turn remote MCP connectors are not injected for this engine yet; system instructions are prepended to the first turn of a conversation (agy has no `--append-system-prompt`).
  - Tool chips translate agy's snake_case tool names and PascalCase parameters (`Path` / `Command` / `Query`) into readable labels in the client timeline.

## [0.4.1] - 2026-12-03

### Changed
- **Compact Connector Cards**: Collapse MCP tool lists by default in the Connectors Center (tap the status row to expand/collapse) and prevent connector slug badges from wrapping onto multiple lines.
- **Release Signing**: Sign Android Release APKs with a persistent release keystore in CI so future updates install in-place without signature conflicts.
- **Repository & Architecture Docs**: Migrated repository and Go module path to `farlume/icedot` and upgraded README architecture diagrams to vector SVGs.

## [0.4.0] - 2026-12-02

### Added
- **Quick Prompts**: Per-assistant one-tap prompt shortcuts (`GET/POST/DELETE /api/bots/{id}/prompts`) with a horizontal quick-prompt chip bar and management dialog in `ChatScreen` and the Web Companion.
- **Interactive Approval Cards (Human-in-the-Loop)**: Request and decide approvals (`POST /api/bots/{id}/approvals`, `GET /api/approvals/pending`, `POST /api/approvals/{aid}/decision`) with optional blocking wait (`wait=true`) and interactive "允许执行 / 拒绝" cards in both mobile/desktop and Web clients.
- **Lightweight Web Companion (PWA)**: Zero-dependency responsive Web App embedded directly in `ice-server` (`/` and `/manifest.json`) supporting login/register, assistant switching, SSE streaming chat, quick prompts, interactive approval cards, and one-tap "Remember".
- **README Visual Showcase**: Added 4 headless-rendered mobile screenshots (`docs/screenshots/`) and a reproducible `ScreenshotGeneratorTest`.

## [0.3.0] - 2026-12-02

### Added
- **Connectors Center & MCP OAuth 2.1**: Manage built-in presets (GitHub, Google Workspace, DeepWiki, Context7, Notion, Linear, Amap) and custom Streamable HTTP MCP servers with one-click browser OAuth 2.1 (RFC 9728/8414 discovery + RFC 7591 DCR + PKCE + auto-refresh), encrypted credential storage, per-assistant binding, and automatic injection into Claude Code / Codex.
- **Built-in Google Workspace Connector**: One-click Google OAuth 2.0 + in-process `/api/mcp/google` exposing 8 tools across Gmail (search, read, draft, send), Google Calendar (list, create), and Google Drive (search, read docs).
- **Cross-Session Long-Term Memory**: Per-assistant persistent memory API (`/api/bots/{id}/memories`), automatic system prompt injection, in-app memory management sheet, one-tap "Remember" action on replies, and autonomous `ice memory add` support.
- **Android Voice Input & Share Sheet**: Native speech-to-text microphone button in the chat input bar and `ACTION_SEND` text sharing from other Android apps directly into an assistant's chat input.
- **Native Mobile Token Security**: Session tokens are now protected with AndroidKeyStore AES-256-GCM on Android and iOS Keychain on iOS (with seamless migration from legacy preferences).
- **Real-Time Push Webhooks (`NOTIFY_WEBHOOK_URL`)**: Optional out-of-band push notifications on reply and scheduled-task completion with automatic formatting for ntfy, Feishu/Lark, Slack/Discord, and generic JSON webhooks.
- **GHCR Multi-Arch Docker Workflow**: Automated `linux/amd64` and `linux/arm64` image publishing via GitHub Actions.
- **Cleaner Mobile UI**: Streamlined the "Me" tab device cards and Home assistant list into compact, distraction-free layouts.

### Planned
- More native personal productivity connectors (calendars, notes, messaging).
- Interactive mobile approval cards for sensitive actions.
- Web (PWA) companion client.

## [0.2.0] - 2026-12-02

### Added
- **Self-Hosted Personal AI Assistant Platform**: Go 1.26 relay server (`ice-server`) with pure-Go SQLite (WAL), SSE real-time hub, AES-256-GCM secret encryption, invite-only registration, and scheduled SQLite backups.
- **Cross-Platform Clients**: Kotlin Multiplatform + Compose Multiplatform app for Android, iOS, and Desktop with dark/light themes, multi-session threads, full-text search, tool execution timelines, and background notifications.
- **Local Agent Engine Support**: Pair macOS, Linux, and Windows machines with one-line setup and run **Claude Code**, **Codex**, or **Pi** locally.
- **Smooth Streaming & Reading Experience**: Adaptive frame-paced text reveal, incremental streaming Markdown rendering, and sticky-bottom auto-scroll with zero-drift scroll lock when reading earlier content.
- **Scheduled Automations**: Cron, interval, and one-shot scheduled prompts per assistant.
- **Built-in GitHub Connector**: OAuth and Personal Access Token support, repository browsing, and automatic workspace cloning via transient `GIT_ASKPASS`.
- **Bidirectional File Exchange**: Upload images/documents from the app and receive deliverables from paired devices (including MCP `send_file`).
- **Deployment Profiles**: Docker Compose setup with optional Caddy HTTPS, Cloudflare Tunnel, and Tailscale Serve/Funnel support.
- **Configurable Default Server**: Support `ICEDOT_SERVER_URL` across Android, iOS, and Desktop builds instead of hardcoded hosts.

### Security
- Hardened `baseURL()` proxy header handling to trust `X-Forwarded-*` only from loopback or private proxy networks and validate Host values.
- Hardened `/install.sh` and `/install.ps1` script rendering with strict shell/PowerShell single-quote escaping.
- Added `git clone` argument validation and `--` separator to prevent option injection.
- Enforced device ownership checks in `Hub.ResolveRPC`.
- Defaulted server `REGISTRATION` mode to `invite`.
