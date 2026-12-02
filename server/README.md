# Icedot Server (`ice-server`) & Device Daemon (`ice`)

Go 1.26 relay server and cross-platform device daemon powering **Icedot**. See [../docs/api.md](../docs/api.md) for the HTTP & SSE API contract.

## Quick Start

### Option 1: Docker Compose (Recommended)

The image builds `ice-server` together with all 6 cross-compiled `ice` device daemon binaries (`darwin`/`linux`/`windows` × `amd64`/`arm64`) served for one-line device pairing (`/install.sh` and `/install.ps1`).

```bash
cd server
cp .env.example .env
# Edit .env as needed (e.g. set PUBLIC_URL=https://your-domain.com)
docker compose up -d --build
```

Create an invite code (required under the default `REGISTRATION=invite` mode):

```bash
docker compose exec server ice-server invite new
```

Optional remote-access profiles in [docker-compose.yml](docker-compose.yml):

```bash
# Automatic HTTPS with Caddy
cp Caddyfile.example Caddyfile   # replace example domain
docker compose --profile caddy up -d --build

# Zero-port Cloudflare Tunnel
# Set CLOUDFLARED_TOKEN=... and PUBLIC_URL=https://your-domain.com in .env
docker compose --profile tunnel up -d --build

# Or host-level Tailscale Serve / Funnel
tailscale serve --bg 8081
```

### Option 2: Run From Source

```bash
cd server
cp .env.example .env

# Cross-compile the 6 device daemon binaries into ./dist
./scripts/build-ice.sh

# Start ice-server (defaults to :8081)
go run ./cmd/ice-server
```

## Configuration (`.env`)

| Variable | Default | Description |
|---|---|---|
| `ICE_ADDR` | `:8081` | HTTP listen address (fallback: `ICEDOT_ADDR`) |
| `ICE_DATA_DIR` | `./data` | SQLite database (`ice.db`), uploaded files, `secret.key`, and backups (fallback: `ICEDOT_DATA_DIR`) |
| `ICE_BIN_DIR` | `./dist` | Directory containing prebuilt `ice-{os}-{arch}` binaries served at `/downloads/{name}` |
| `REGISTRATION` | `invite` | `invite` (invite code required, recommended), `open` (anyone can register), or `closed` |
| `ICE_SECRET_KEY` | auto-generated | 32-byte base64 AES-256-GCM key for encrypting stored GitHub tokens and assistant env vars; auto-generated at `$ICE_DATA_DIR/secret.key` if unset (fallback: `ICEDOT_SECRET_KEY`) |
| `PUBLIC_URL` | empty | Public base URL used by `/install.sh`, `/install.ps1`, and GitHub OAuth callbacks (inferred from trusted proxy / `Host` header when empty) |
| `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET` / `GITHUB_APP_SLUG` | empty | Optional GitHub App / OAuth App credentials; when unset, users can still connect GitHub with a Personal Access Token |
| `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | empty | Optional Google Workspace OAuth 2.0 Web Client (Gmail, Calendar, Drive); callback URL: `$PUBLIC_URL/api/oauth/callback` |
| `NOTIFY_WEBHOOK_URL` | empty | Optional real-time push webhook on reply/schedule completion (auto-formats for ntfy, Feishu/Lark, Slack/Discord, or generic JSON) |
| `DEVICE_TURN_TIMEOUT` | `1h` | Wall-clock limit for a single assistant turn |
| `SETUP_TIMEOUT` | `15m` | Wall-clock limit for workspace cloning and init scripts |
| `SHUTDOWN_GRACE` | `2m` | Grace period on `SIGTERM` so in-flight turns finish cleanly |
| `BACKUP_DIR` | `$ICE_DATA_DIR/backups` | SQLite snapshot destination (recommended: mount a separate disk) |
| `BACKUP_INTERVAL` | `24h` | Automatic snapshot interval (`off` / `0` disables) |
| `BACKUP_KEEP` | `7` | Number of backup snapshots retained |

## Server Maintenance Commands

```bash
# Invite codes
ice-server invite new                     # single-use, never expires
ice-server invite new -uses 5 -days 7 -note "family"
ice-server invite list
ice-server invite revoke ABCD-EFGH

# Manual SQLite backup
ice-server backup
```

## Device Daemon (`ice`)

Normally installed and managed automatically via **Me → Add Device** in the mobile/desktop app (`/install.sh` on macOS/Linux, `/install.ps1` on Windows).

Supported local agent engines on paired devices:
- **Claude Code** (`claude`)
- **Codex** (`codex`)
- **Pi** (`pi`)

Daemon permission modes:
- `bypassPermissions` (default): autonomous execution without interactive approval prompts.
- `acceptEdits`: tighter permissions when pairing (`ice enroll --permission-mode acceptEdits`) or via daemon config. See [../SECURITY.md](../SECURITY.md).

Common daemon lifecycle commands on a paired computer:

```bash
ice daemon status    # check launchd / systemd / background service & online state
ice daemon restart   # restart the daemon
ice daemon logs      # view recent daemon logs
ice update           # download latest `ice` binary from the server and restart
```

> Power users can also interact with their Icedot server from a terminal (`ice --help`), which can be toggled per device in **Me → Devices**.

## Package Layout

- `cmd/ice-server` — HTTP/SSE relay server, invite & backup subcommands
- `cmd/ice` — Device daemon, background service installer (`launchd` / `systemd` / Windows), self-updater, MCP `send_file` bridge, and optional companion CLI
- `internal/agent` — Turn lifecycle, SSE replay/fan-out, workspace setup streaming, scheduled tasks
- `internal/device` — Shared server/device protocol, online device Hub & RPC routing, output parsers (`claude`, `codex`, `pi`)
- `internal/deviceagent` — Local engine execution, provider probing, workspace cloning (`GIT_ASKPASS`), MCP file delivery
- `internal/httpapi` — REST & SSE endpoints, auth/throttling, GitHub OAuth/PAT, installer scripts
- `internal/store` — Pure-Go SQLite (`modernc.org/sqlite`) schema & queries
- `internal/secret` — AES-256-GCM credential encryption
- `internal/files` — Upload & deliverable storage with magic-byte validation
- `internal/backup` — Online SQLite backups

## Testing

```bash
go vet ./... && go test -race ./...
```
