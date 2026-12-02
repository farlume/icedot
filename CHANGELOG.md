# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **Connectors Center & MCP OAuth 2.1**: Manage built-in presets (GitHub, DeepWiki, Context7, Notion, Linear, Amap) and custom Streamable HTTP MCP servers with one-click browser OAuth 2.1 (RFC 9728/8414 discovery + RFC 7591 DCR + PKCE + auto-refresh), encrypted credential storage, per-assistant binding, and automatic injection into Claude Code / Codex.
- **Cleaner Mobile UI**: Streamlined the "Me" tab device cards and Home assistant list into compact, distraction-free layouts.

### Planned
- More native personal productivity connectors (calendars, notes, messaging).
- Native mobile Keychain (iOS) and EncryptedSharedPreferences (Android) token storage.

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
