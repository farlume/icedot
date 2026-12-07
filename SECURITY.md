# Security Policy

## Trust & Permission Model

Icedot is a **self-hosted personal AI assistant** that bridges your mobile/desktop clients to local agent engines (**Claude Code**, **Codex**, **Pi**, **Antigravity**) running on your own paired computers.

Please understand the security boundary before deploying:

1. **Local Execution Authority**: By default, the device daemon launches local agent engines with `bypassPermissions` (e.g. Claude Code `--permission-mode bypassPermissions`, Codex `--dangerously-bypass-approvals-and-sandbox`, Antigravity `--dangerously-skip-permissions`) so your assistants can complete tasks autonomously while you are away from your desk.
   - **Implication**: Anyone who gains access to your Icedot account or compromises your `ice-server` instance can execute arbitrary commands as the OS user running the daemon on your paired device(s).
   - **Mitigation**: If you want tighter boundaries, configure `permission_mode: acceptEdits` during pairing (`ice enroll --permission-mode acceptEdits`) or in your daemon config, and enforce deny rules in your local engine settings (e.g. `~/.claude/settings.json`).
2. **Encryption at Rest**: Stored GitHub tokens and per-assistant environment variables are encrypted in SQLite using **AES-256-GCM** (`ICE_SECRET_KEY`, or auto-generated at `$ICE_DATA_DIR/secret.key` with mode `0600`). Back up this key securely; losing it renders stored secrets unrecoverable.
3. **Git Credential Hygiene**: Repository cloning uses a temporary mode-`0700` `GIT_ASKPASS` helper that is deleted immediately after `git clone`; tokens are never written to `.git/config`.

## Self-Hosting Hardening Checklist

Before exposing `ice-server` beyond localhost:

- [ ] **Restrict Registration**: Keep `REGISTRATION=invite` (default) or `REGISTRATION=closed` after creating your account. Never leave `REGISTRATION=open` on a public server.
- [ ] **Always Use HTTPS**: Terminate TLS in front of `ice-server` via Caddy (`docker compose --profile caddy`), Cloudflare Tunnel (`--profile tunnel`), or Tailscale Serve/Funnel, and set `PUBLIC_URL=https://your-domain.com`.
- [ ] **Bind to Loopback**: Keep the server port bound to `127.0.0.1:8081` behind your reverse proxy (default in `server/docker-compose.yml`).
- [ ] **Limit Device Scope**: Use a dedicated non-root OS user or restrict sensitive directories on paired machines. Disable remote companion CLI access per device in **Me → Devices** if you do not need it.
- [ ] **Off-Disk Backups**: Point `BACKUP_DIR` to a separate disk or encrypted backup destination.

## Known MVP Trade-offs

We document current trade-offs transparently and track them on our roadmap:

- **Mobile Cleartext HTTP Support**: Android (`usesCleartextTraffic="true"`) and iOS (`NSAllowsArbitraryLoads=YES`) currently allow plain HTTP so self-hosters can connect over private LANs without custom CAs. Public deployments must always use HTTPS.
- **Mobile Token Storage**: Client session tokens are protected using **AndroidKeyStore AES-256-GCM** on Android (`allowBackup="false"`) and **iOS Keychain** (`kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`) on iOS, with automatic migration from legacy plaintext preferences. Desktop uses `java.util.prefs`.

## Reporting a Vulnerability

**Please do not open a public GitHub issue for security vulnerabilities.**

Instead, please report security issues privately using **GitHub Private Vulnerability Reporting** on this repository (`Security → Advisories → Report a vulnerability`), including:

- A clear description of the vulnerability and affected component (`server`, `deviceagent`, `shared`, `composeApp`, `androidApp`, or `iosApp`)
- Steps to reproduce or proof of concept
- Potential impact and suggested mitigation (if any)

We will acknowledge reports within 72 hours and work with you on a coordinated fix and disclosure timeline.
