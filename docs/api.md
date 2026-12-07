# Icedot API Contract

Server: [`server/`](../server/) (Go 1.26), default listen address `:8081`.
All API endpoints live under `/api` and use `snake_case` JSON.
Unless noted otherwise, requests require `Authorization: Bearer <token>` (user session token, or a `dev_` device token when `cli_enabled` is true). File downloads (`/api/files/{id}`) also accept `?access_token=<token>` for image loaders.

## Error Envelope

All non-2xx responses return:

```json
{
  "error": {
    "code": "stable_error_code",
    "message": "Human-readable message"
  }
}
```

Common error codes: `invalid_request`, `unauthorized`, `invalid_credentials`, `username_taken`, `not_found`, `bot_busy`, `device_offline`, `device_required`, `invalid_device`, `cli_disabled`, `too_large`, `unsupported`, `too_many_attempts`, `invite_required`, `invalid_invite`, `registration_closed`, `invalid_pairing`, `github_not_connected`, `github_auth_failed`, `github_revoked`, `oauth_unconfigured`, `internal`.

## Auth, Profile & Real-Time Events

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/auth/options` | Returns `{ "registration": "invite" \| "open" \| "closed" }` |
| `POST` | `/api/auth/register` | Create user `{ username, password, display_name?, invite_code? }` → `201 { token, user }` |
| `POST` | `/api/auth/login` | Authenticate `{ username, password }` → `200 { token, user }` (rate-limited) |
| `POST` | `/api/auth/logout` | Revoke current session token → `204` |
| `GET` | `/api/me` | Current user profile (includes `device` when authenticated via device token) |
| `GET` | `/api/events` | User-wide SSE stream (`device_enrolled`, `device_status`, `device_capabilities`, `bot_changed`) |
| `GET` | `/api/notifications` | Unread finished replies for client background notifications |
| `GET` | `/api/version` | `{ server_version, latest_cli_version }` |
| `GET` | `/healthz` | Health check `{ status, db, version, online_devices, uptime_seconds }` |

## Assistants (`/api/bots`) & Multi-Session Threads

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/bots` | List all assistants with live `busy`, `device_online`, and `env_keys` |
| `POST` | `/api/bots` | Create assistant `{ name, shape, color, device_id, provider, model?, permission_mode?, device_dir?, instructions?, github_repo?, github_branch?, init_script?, env?, run_setup? }` |
| `GET` | `/api/bots/{id}` | Fetch assistant by ID or name |
| `PATCH` | `/api/bots/{id}` | Update assistant settings, model, permission mode, encrypted env vars (`clear_env` to clear) |
| `DELETE` | `/api/bots/{id}` | Delete assistant and its sessions/messages |
| `GET` | `/api/bots/{id}/env` | List decrypted environment variable keys/values for editing |
| `GET` | `/api/bots/{id}/git-status` | Live `git status` RPC on the assistant's device workspace |
| `GET` | `/api/bots/{id}/memories` | List cross-session long-term memories for an assistant |
| `POST` | `/api/bots/{id}/memories` | Add a long-term memory `{ content }` (auto-injected into turns) |
| `DELETE` | `/api/bots/{id}/memories/{mid}` | Delete a long-term memory |
| `POST` | `/api/bots/{id}/setup` | Trigger workspace clone + `init_script` execution on the device |
| `GET` | `/api/bots/{id}/setup/stream` | SSE stream of live workspace setup logs (`setup_start`, `setup_log`, `setup_done`) |
| `GET` | `/api/bots/{id}/sessions` | List conversation threads + `active_session_id` |
| `POST` | `/api/bots/{id}/sessions` | Create a new session thread `{ title?, activate? }` |
| `PATCH` | `/api/bots/{id}/sessions/{sid}` | Rename or switch active session thread |
| `DELETE` | `/api/bots/{id}/sessions/{sid}` | Delete a session thread and its messages |

Supported avatar `shape` values (13): `round`, `cloud`, `square`, `spark`, `flower`, `bean`, `puff`, `drop`, `pill`, `tri`, `gem`, `star`, `hex`.
Supported `provider` values: `claude`, `codex`, `pi`, `agy` (Antigravity CLI).

## Chat, Streaming & Search

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/bots/{id}/messages` | Paginated message history (`?session_id=&before=&limit=`) |
| `POST` | `/api/bots/{id}/messages` | Send message `{ text, attachment_ids?, session_id?, queue? }` → SSE stream |
| `GET` | `/api/bots/{id}/stream` | Re-attach to an in-progress turn with full event replay (or `204` if idle) |
| `POST` | `/api/bots/{id}/stop` | Cancel the currently running turn |
| `POST` | `/api/bots/{id}/new_session` | Create and switch to a fresh session thread |
| `POST` | `/api/bots/{id}/read` | Mark assistant messages as read |
| `GET` | `/api/bots/{id}/search` | Full-text search within one assistant (`?q=`) |
| `GET` | `/api/search` | Full-text search across all assistants (`?q=`) |

Chat SSE events: `user_message`, `queued`, `assistant_start`, `text_delta`, `tool_call`, `tool_start`, `tool_result`, `assistant_end`, `error`, `done`.

## Scheduled Automations

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/schedules` | List all scheduled tasks across all assistants |
| `DELETE` | `/api/schedules/{id}` | Cancel a scheduled task by ID |
| `GET` | `/api/bots/{id}/tasks` | List scheduled tasks for a specific assistant |
| `POST` | `/api/bots/{id}/tasks` | Create Cron, interval, or one-shot scheduled task |
| `DELETE` | `/api/bots/{id}/tasks/{task}` | Cancel a scheduled task under an assistant |

## Connectors (Remote MCP & GitHub)

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/connectors` | List user's configured remote MCP connectors (with discovered tools, never plaintext secrets) and built-in presets |
| `POST` | `/api/connectors` | Create a remote MCP connector `{ slug?, name, url, token?, headers?, test? }` (encrypted with AES-256-GCM) |
| `POST` | `/api/connectors/oauth/start` | Start MCP OAuth 2.1 browser flow (RFC 9728 / RFC 8414 discovery + RFC 7591 DCR + PKCE) → `{ url }` |
| `PUT` | `/api/connectors/{id}` | Update connector name, URL, or encrypted credentials (`clear_secret` to clear) |
| `POST` | `/api/connectors/{id}/test` | Run Streamable HTTP MCP handshake (`initialize` + `tools/list`) and persist discovered tools |
| `POST` | `/api/connectors/{id}/call` | Proxy a tool call `{ tool, arguments }` through the server (auto-refreshing OAuth tokens; used by `ice connector call` for Pi and other engines) |
| `DELETE` | `/api/connectors/{id}` | Delete a connector and its encrypted credentials |
| `GET` | `/api/github/status` | GitHub connection status, username, OAuth availability |
| `POST` | `/api/github/oauth` | Start browser OAuth flow (PKCE) → `{ url }` |
| `PUT` | `/api/github/token` | Save and verify a GitHub Personal Access Token (AES-256-GCM encrypted) |
| `DELETE` | `/api/github` | Disconnect GitHub and delete stored token |
| `GET` | `/api/github/repos` | List accessible GitHub repositories |
| `GET` | `/api/oauth/callback` | Public OAuth callback endpoint validated by one-time PKCE state |

## Files

| Method | Path | Purpose |
|---|---|---|
| `POST` | `/api/uploads` | Multipart `file` upload (images ≤ 10 MB, other files ≤ 50 MB) |
| `GET` | `/api/files/{id}` | Authenticated file download (`Content-Security-Policy: sandbox`, `nosniff`) |

## Devices, Pairing & Self-Hosted Installers

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/devices` | List user's devices with online state, capabilities, and `latest_cli_version` |
| `POST` | `/api/pairings` | Generate a single-use 15-minute pairing token and install commands |
| `GET` | `/api/pairings/{id}` | Poll pairing status (`pending` \| `enrolled` \| `expired`) |
| `PATCH` | `/api/devices/{id}` | Rename device or toggle `cli_enabled` |
| `DELETE` | `/api/devices/{id}` | Remove device and disconnect active stream |
| `POST` | `/api/devices/{id}/probe` | Ask an online device to re-detect installed engines & models |
| `GET` | `/api/devices/{id}/dirs` | Browse directories on an online device (`?path=`) |
| `GET` | `/api/devices/{id}/logs` | Fetch recent daemon log lines (`?lines=50`) |
| `POST` | `/api/devices/enroll` | Public enrollment using a valid single-use `pair_` token → `{ device, token }` |
| `GET` | `/install.sh` | macOS / Linux one-line installer script |
| `GET` | `/install.ps1` | Windows PowerShell installer script (`?token=pair_...`) |
| `GET` | `/downloads/{name}` | Prebuilt device daemon binaries (`ice-{darwin,linux,windows}-{amd64,arm64}`) |

## Device Daemon Protocol (`Bearer dev_...`)

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/device/stream` | Long-lived SSE channel delivering `turn`, `stop`, `probe`, `setup`, `list_dirs`, `get_logs`, `git_status` |
| `POST` | `/api/mcp/google` | Built-in Streamable HTTP MCP endpoint for Google Workspace (Gmail, Calendar, Drive) |
| `POST` | `/api/device/capabilities` | Report OS/host info and detected local engines & models |
| `POST` | `/api/device/turns/{turn}/events` | Deliver batched turn events (`session`, `text`, `tool_begin`, `tool_call`, `tool_result`, `message_end`, `alive`, `result`) |
| `POST` | `/api/device/turns/{turn}/files` | Deliver a local file (≤ 100 MB) into an active turn |
| `POST` | `/api/device/setups/{setup}/events` | Deliver live workspace setup logs and completion status |
| `POST` | `/api/device/rpc/{req}` | Return response for a pending synchronous device RPC (ownership verified) |
| `GET` | `/api/device/files/{id}` | Download user-uploaded attachments needed for a turn |

## Quick Prompts, Interactive Approvals & Web Companion

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/bots/{id}/prompts` | List per-assistant one-tap quick prompts |
| `POST` | `/api/bots/{id}/prompts` | Add a quick prompt (`{ label, prompt }`) |
| `DELETE` | `/api/bots/{id}/prompts/{pid}` | Delete a quick prompt |
| `POST` | `/api/bots/{id}/approvals` | Create a Human-in-the-Loop approval card (`{ kind, summary, wait, timeout_seconds }`) |
| `GET` | `/api/approvals/pending` | List pending approvals for the current user |
| `POST` | `/api/approvals/{aid}/decision` | Approve or deny a pending approval (`{ approve: true\|false }` or `{ decision: "approved"\|"denied" }`) |
| `GET` | `/` | Embedded lightweight Web Companion (PWA) |
| `GET` | `/manifest.json` | Web App Manifest for PWA installation |
