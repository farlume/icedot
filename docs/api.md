# icedot API 契约

服务端：`server/`（Go），默认监听 `:8081`。所有接口前缀 `/api`，JSON 使用 snake_case。
除注册/登录外都需要 `Authorization: Bearer <token>`。文件下载额外接受 `?access_token=<token>`（方便图片加载器）。

## 错误

非 2xx 响应体：`{"error": {"code": "<stable_code>", "message": "<人类可读>"}}`

稳定错误码：`invalid_request`、`unauthorized`、`invalid_credentials`、`username_taken`、`not_found`、`default_bot`（默认 bot 不能删除）、`bot_busy`（该 bot 正在回复）、`too_large`、`unsupported_media`、`too_many_attempts`（登录或邀请码失败过多，429）、`invite_required`、`invalid_invite`（邀请码无效、已用完或已过期）、`registration_closed`（403）、`internal`。客户端按 code 分支，不按 message。

## 模型

```jsonc
// User
{ "id": "u_xxx", "username": "alice", "display_name": "Alice", "created_at": "2026-11-06T10:00:00Z" }

// Bot
{
  "id": "b_xxx",
  "name": "Ice",
  "shape": "round",          // 见下方形状列表
  "color": "#111111",        // #RRGGBB
  "instructions": "",        // 系统设定，可为空
  "skills": ["travel-planner"], // 该 bot 可用的技能名
  "is_default": true,
  "unread": false,           // 有用户尚未看过的 assistant 消息
  "busy": false,             // 正在生成回复
  "last_message_preview": "…", // 可为 null
  "last_message_at": "…",      // 可为 null
  "created_at": "…",
  "updated_at": "…"
}

// Attachment —— 用户上传的图片，或 bot 交付的产物（任意类型）
{ "id": "f_xxx", "name": "成都三天预算表.csv", "mime": "text/csv", "size": 1326,
  "url": "/api/files/f_xxx", "width": 1024, "height": 1024 }  // width/height 仅图片

// Message
{
  "id": "m_xxx",                 // 同一 bot 内按 id 字典序 == 时间序
  "bot_id": "b_xxx",
  "role": "user" | "assistant" | "tool",
  "text": "…",
  "attachments": [Attachment],
  "tool_calls": [{ "id": "call_1", "name": "get_current_time", "arguments": "{}" }],  // 仅 assistant
  "tool_call_id": "call_1",      // 仅 tool
  "tool_name": "get_current_time", // 仅 tool
  "status": "complete" | "streaming" | "error" | "cancelled" | "timeout",
  "duration_ms": 1234,   // 可选：assistant 为本次模型调用耗时，tool 为工具执行耗时
  "created_at": "…"
}
```

形状（`shape`）固定 13 种：`round` `cloud` `square` `spark` `flower` `bean` `puff` `drop` `pill` `tri` `gem` `star` `hex`。
颜色固定调色板（12 种）：`#111111` `#8B5E3C` `#F0384B` `#FF6A13` `#FF9F0A` `#16C784` `#13B8A6` `#1E88FF` `#8E5CF7` `#F03FA6` `#7A7A7A` `#5B6CFF`。
服务端只校验 shape 在列表中、color 为 `#RRGGBB`。

## 认证

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/auth/options` | – | `200 {registration}`：`invite` / `open` / `closed` |
| POST | `/api/auth/register` | `{username, password, display_name?, invite_code?}` | `201 {token, user}` |
| POST | `/api/auth/login` | `{username, password}` | `200 {token, user}` |
| POST | `/api/auth/logout` | – | `204` |
| GET | `/api/me` | – | `200 User` |
| GET | `/api/notifications` | – | `200 {items: [{key, bot_id, bot_name, title, text}]}`：要提醒用户的事：已结束本轮、有未读回复的 bot（`key` = `reply:<最新回复 id>`），以及等待确认的操作（`key` = `approval:<id>`）。`key` 在出现新事件前保持不变，客户端每个 key 只提醒一次；用户读过（`POST /read`）或确认后不再出现。客户端在后台轮询它来发本地通知（不依赖推送服务） |
| GET | `/api/usage?days=30` | – | `200 {today:{tokens,images,videos}, limits:{tokens,images,videos}, days:[{day,calls,prompt_tokens,completion_tokens,cached_tokens,images,videos}]}`。`tokens` 计入额度的口径是输入 − 缓存命中 + 输出；`limits` 为 0 表示不限。达到每日 token 上限后发消息返回 `429 quota_exceeded` |

username：3–32 位 `[a-zA-Z0-9_.-]`；password ≥ 6 位。注册方式由服务端 `REGISTRATION` 决定，默认 `invite`：必须带有效的 `invite_code`（不区分大小写，`ABCD-EFGH` 和 `abcdefgh` 都行；同一 IP 10 分钟内填错 5 次锁定）。邀请码在服务端命令行生成（`icedot-server invite new`）。用户名被占用时不消耗邀请码。注册时自动创建默认 bot（名为 `Ice`，shape `round`，color `#111111`）。

## Bot

| 方法 | 路径 | 请求 | 响应 |
|---|---|---|---|
| GET | `/api/bots` | – | `{bots: [Bot]}`（默认 bot 在前，其余按最近活跃倒序） |
| POST | `/api/bots` | `{name, shape, color, instructions?, skills?}` | `201 Bot` |
| GET | `/api/bots/{id}` | – | `Bot` |
| PATCH | `/api/bots/{id}` | `{name?, shape?, color?, instructions?, skills?}` | `Bot` |
| DELETE | `/api/bots/{id}` | – | `204`；默认 bot → `409 default_bot` |

name：1–40 字符。

skills：字符串数组＝只启用这些技能（`[]` 表示不用技能）；`null`＝启用全部技能（内置的和用户自己安装的，包括以后新增的），这是默认值；不传则不改。未知技能名 → `400 invalid_request`。

## 技能

| 方法 | 路径 | 响应 |
|---|---|---|
| GET | `/api/skills` | `{skills: [{name, title, description, source, license?, compatibility?, connector?, connected?}]}`（按 name 排序）。`source`：`builtin` 内置，`user` 当前用户安装的。带连接的技能（见下文「连接应用」）有 `connector: {servers: [{name, host}], credentials: [{name, title, help?, url?, oauth?}]}` 和 `connected`（当前用户是否已填好所需凭证，OAuth 令牌过期且无法刷新时为 false；不需要凭证的恒为 true）；可以在浏览器里授权连接的，另有 `oauth`（提供方显示名，如 `"GitHub"`） |
| DELETE | `/api/skills/{name}` | 删除当前用户安装的技能，`204`；内置技能 → `400` |
| PUT | `/api/skills/{name}/connection` | 请求 `{values: {"AMAP_KEY": "…"}}`。服务端先用这些值连接每个 MCP 服务器并列出工具，成功才加密保存，响应 `{skill}`；缺值或连接失败 → `400 connect_failed`（message 是可直接展示的原因） |
| DELETE | `/api/skills/{name}/connection` | 删除当前用户为该技能保存的凭证，`204` |
| POST | `/api/skills/{name}/oauth` | 开始浏览器授权（技能带 `oauth` 时）：`{url}`，客户端用系统浏览器打开。未配置 → `400 invalid_request` |
| GET | `/api/oauth/callback` | 授权服务器的回调，**不需要登录**（一次性 `state` 标识用户和技能，15 分钟有效）。换取令牌、连接验证、加密保存后返回一个 HTML 结果页；GitHub App 安装页回跳（`setup_action`）也落在这里 |

技能采用开放的 [Agent Skills 规范](https://agentskills.io/specification)：每个技能一个目录，内含 `SKILL.md`。YAML front matter 必填 `name`（与目录同名，小写字母、数字、单个连字符，≤64 字符）和 `description`（做什么 + 什么时候用，≤1024 字符），可选 `license`、`compatibility`、`metadata`、`allowed-tools`；icedot 用 `metadata.title` 作中文显示名。正文是给模型的说明；`scripts/`、`references/`、`assets/` 放脚本、参考资料和模板，正文里用相对路径引用。可用 `uvx --from skills-ref agentskills validate <目录>` 校验。

两类来源：
- **内置**：服务端 `SKILLS_DIR`（默认 `./skills`），启动时加载，所有用户可见，沙箱里挂载在 `/skills/<目录名>`。
- **用户安装**：bot 把工作区里的技能目录（自己用 `git clone`/`curl` 下载的，或自己写的）用 `install_skill` 提交，**用户在聊天里的确认卡片上点「安装」后才生效**，存在 `$ICEDOT_DATA_DIR/skills/<用户>/<name>/`，只对该用户的所有 bot 可见，沙箱里挂载在 `/user-skills/<name>`。不能与内置技能重名；拒绝符号链接，单文件 ≤5MB、总计 ≤20MB、≤300 个文件。

### 连接应用（技能 + MCP）

技能目录里可以放一个 `.mcp.json`（与 Claude Code / Codex 插件相同的格式），声明它要连接的远程 [MCP](https://modelcontextprotocol.io) 服务器。这样一个技能就成了「插件」：`SKILL.md` 写怎么用，`.mcp.json` 写连哪里。

```json
{
  "mcpServers": {
    "amap": {"type": "http", "url": "https://mcp.amap.com/mcp?key=${AMAP_KEY}", "headers": {}, "autoApprove": ["*"]}
  },
  "credentials": {
    "AMAP_KEY": {"title": "高德 Web 服务 Key", "help": "…", "url": "https://console.amap.com/dev/key/app"}
  }
}
```

- 只支持远程服务器（Streamable HTTP，`type` 为 `http` 或省略）；`command` 类本地服务器会被拒绝。服务器名：小写字母、数字、`-`、`_`。
- `url` 和 `headers` 里的 `${VAR}` 是用户要填的凭证；`credentials` 可选，给每个变量写显示名、说明和获取地址。用户在 App「技能与应用 → 连接应用」里填写，服务端用 AES-GCM 加密存进数据库（密钥：`ICEDOT_SECRET_KEY`，未设置时自动生成 `$ICEDOT_DATA_DIR/secret.key`）。凭证不进沙箱、不发给模型；错误信息里的 URL 和凭证会被抹掉。
- 服务端代为调用 MCP，只连公网地址（与沙箱代理相同的规则，`SANDBOX_ALLOW_CIDRS` 里的网段视为公网），防止通过技能访问服务器所在内网。
- 系统提示里，未连接的技能标注「［用户尚未连接］」。模型 `load_skill` 后，结果末尾附上连接状态和工具清单；从下一步起该技能的工具以 `<服务器名>__<工具名>` 出现在工具列表里（只在本会话加载过该技能后出现，避免工具过多）。
- 工具标注了 `readOnlyHint: true`，或列在 `autoApprove` 里（`"*"` 表示全部）的，直接执行；其余工具每次调用都要用户确认：工具消息先以 `approval: {id, kind:"mcp_call", status:"pending", tool:{skill, skill_title, server, host, tool, title, description, arguments}}` 推送（`tool_result` 事件），这一轮**原地等待**用户在卡片上允许或拒绝（最长 10 分钟），之后同一条工具消息再次推送最终结果。回复已结束（停止、重启）后再确认 → `approval.status = failed`。

#### OAuth 授权

凭证可以写 `"oauth": "<提供方>"`，让用户在浏览器里授权而不是粘贴密钥：

```json
"credentials": {"GITHUB_TOKEN": {"title": "GitHub 访问令牌", "oauth": "github", "help": "…", "url": "…"}}
```

- 提供方在服务端配置（Client ID/Secret 来自环境变量，不在技能里），目前内置 `github` 和 `figma`。条件：技能只有这一个凭证、提供方已配置、设置了 `PUBLIC_URL`，且所有用到该变量的服务器主机都在提供方的白名单里（github：`api.githubcopilot.com`、`api.github.com`；figma：`figma.icedot.internal`），防止技能把用户的令牌发到别处。不满足时退回手填。
- 流程：客户端 `POST /api/skills/{name}/oauth` 拿到授权地址 → 系统浏览器打开 → 用户同意 → 浏览器回到 `/api/oauth/callback` → 服务端用授权码（带 PKCE）换令牌，像手填一样先连接验证再加密保存 → 客户端每 2 秒拉一次 `/api/skills`，`connected` 变 true 即完成。
- 令牌带过期时间的（GitHub App 的用户令牌 8 小时），服务端在过期前 5 分钟内使用时用 refresh token 自动续期；续期被拒（用户撤销了授权、refresh token 过期）时删除凭证，技能变回未连接，模型会提示用户重新连接。
- 手填的方式仍然可用（`PUT .../connection`），比如没有公网地址的自建部署。

配置 GitHub App（个人账号：Settings → Developer settings → GitHub Apps → New GitHub App）：
- **Callback URL**：`$PUBLIC_URL/api/oauth/callback`；勾选 **Expire user authorization tokens**（推荐，配合自动续期）；**不要**勾选 Request user authorization (OAuth) during installation。
- **Setup URL**（可选）：同样填 `$PUBLIC_URL/api/oauth/callback`，并勾选 Redirect on update，用户装完 App 后看到「已设置好」页面。
- **Webhook**：取消 Active。
- **Repository permissions**：Contents、Issues、Pull requests 选 Read and write（Metadata 自动只读）；**Where can this GitHub App be installed** 选 Any account。
- 创建后生成 Client secret，把 Client ID、Client secret 和 App 的 URL 名（`github.com/apps/<slug>`）填进 `GITHUB_CLIENT_ID`、`GITHUB_CLIENT_SECRET`、`GITHUB_APP_SLUG`。
- GitHub App 的用户令牌只能访问用户安装了这个 App 的仓库。授权后服务端检查用户的安装数，为 0 且配置了 `GITHUB_APP_SLUG` 时，结果页给出「选择仓库」按钮，跳到安装页。用户以后要增减仓库，在 GitHub 的 Settings → Applications → Installed GitHub Apps 里调整。
- 也可以用 OAuth App 代替（同样的 Client ID/Secret，不填 `GITHUB_APP_SLUG`），但 OAuth App 的令牌不过期、权限按 scope 而不是按仓库，且默认没有 scope，只能读公开信息，不推荐。

#### 内置 Figma 连接器

Figma 官方的远程 MCP 服务器（`mcp.figma.com`）只接受它白名单里的客户端，自建的 OAuth 应用拿不到 `mcp:connect` 权限，所以 icedot 自带一个只读的 Figma MCP 服务器（`internal/figma`），用 REST API 实现三个工具：`get_file`（页面和顶层画板）、`get_nodes`（图层树、文字、字号、纯色）、`export_images`（渲染成 PNG/JPG/SVG/PDF，返回 30 天有效的地址，模型在沙箱里下载后 `deliver_file`）。

- `skills/figma/.mcp.json` 指向 `https://figma.icedot.internal/mcp`。这个主机不走网络：连接器的 HTTP 客户端把它路由给进程内的处理器，其余照常（凭证填充、缓存、确认）。处理器再用公网限制的客户端调 `api.figma.com`。
- 凭证：OAuth 令牌（`Authorization: Bearer`），或用户粘贴的个人访问令牌（`figd_` 开头，改用 `X-Figma-Token` 头）。列工具时先调 `/v1/me` 校验令牌，连接时就能发现无效令牌。
- 配置 OAuth：在 https://www.figma.com/developers/apps 新建应用，**Callback URL** 填 `$PUBLIC_URL/api/oauth/callback`，**Scopes** 勾 `current_user:read`（连接时校验令牌用）和 `file_content:read`；把 Client ID / Secret 填进 `FIGMA_CLIENT_ID`、`FIGMA_CLIENT_SECRET`。Figma 的令牌接口只接受 Basic 认证头传客户端凭证，刷新走 `/v1/oauth/refresh`（`oauth.Figma` 已处理）。

内置示例：`deepwiki`（GitHub 项目文档，无需账号）、`amap`（高德地图，需要用户的 Web 服务 Key）、`figma`（看设计稿、导出图片，见下文「内置 Figma 连接器」）、`github`（读写用户自己的仓库，连 GitHub 官方远程 MCP，凭证放在 `Authorization` 头里，用户填 fine-grained 令牌；`X-MCP-Toolsets` 头限定只开 context/repos/issues/pull_requests，控制工具数量）。

技能只是数据：能力来自技能里的说明和脚本，服务端只提供通用的沙箱执行能力。技能目录在沙箱里只读挂载为 `/skills/<目录名>`，模型按技能说明用 `run_command` 运行其中的脚本（例如 `skills/pdf` 用 Markdown 生成 PDF，`skills/pptx` 用 JSON 生成 PPT）。新增能力只需新增技能目录，不改服务端代码。

## 会话（每个 bot 只有一个持续会话）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/bots/{id}/messages?before={message_id}&limit=50` | 返回 `{messages: [Message] (升序), has_more}`。不带 `before` 时返回最新一页，并把该 bot 标为已读。只返回 user/assistant/tool 消息。 |
| POST | `/api/bots/{id}/messages` | 请求 `{text, attachment_ids: [], queue?: bool}`，响应为 SSE 流（见下）。同一 bot 已在回复中 → `409 bot_busy`；带 `queue: true` 时改为追加到进行中的这一轮：`202`，SSE 只含一个 `queued` 事件 `{queue_id}` 后结束。消息先由服务端暂存，在下一步模型调用前写入会话（不会插在工具调用和结果之间），这一轮随即发出带同一 `queue_id` 的 `user_message`；模型本要结束这一轮时会继续回应追加的消息。这一轮若恰好结束，则按普通发送开始新的一轮（200 流）。这一轮出错或被停止时，暂存的消息仍会写入会话。服务端正在重启（等进行中的回复跑完）→ `503 restarting`，稍后重发。 |
| POST | `/api/bots/{id}/stop` | 取消正在进行的回复，`204`。 |
| POST | `/api/bots/{id}/read` | 标为已读，`204`。 |
| GET | `/api/bots/{id}/search?q=` | 在该 bot 的会话中查找，`{messages: [Message]}`（倒序，最多 50 条）。 |
| GET | `/api/bots/{id}/tasks` | `{schedules: [{id, prompt, next_at, next_text, every_minutes, repeat_text, max_runs, runs, last_run_at?, status, created_at}], jobs: [{id, title, command, status, status_text, detail, exit_code?, started_at, ended_at?, notify}]}`：生效中的定时任务（按下次时间）和最近 20 个后台任务。`*_text`/`detail` 是服务端格式化好的中文。后台任务 `status`：`running`/`done`/`failed`/`timeout`/`stopped`/`lost` |
| DELETE | `/api/bots/{id}/tasks/{task}` | 取消定时任务（`sch_…`）或停止运行中的后台任务（`job_…`）→ `204`；不存在或已结束 → `404` |
| GET | `/api/search?q=` | 全局搜索：`{bots: [Bot], messages: [Message]}`。 |

### SSE（`Content-Type: text/event-stream`）

每个事件：`event: <name>\ndata: <json>\n\n`。一轮回复可能包含多条 assistant 消息（工具调用之间）。

| event | data |
|---|---|
| `user_message` | `{message: Message, queue_id?}` 已保存的用户消息。带 `queue_id` 的是这一轮进行中追加的消息（见上），客户端用它替换本地占位；重放时不要据此清空后续消息。 |
| `assistant_start` | `{message: Message}` status=streaming，text 为空 |
| `text_delta` | `{message_id, delta}` |
| `tool_call` | `{message_id, tool_call: {id, name, arguments}}` |
| `assistant_end` | `{message: Message}` 最终内容（含 attachments、tool_calls、status）。同一条消息可能再次收到 `assistant_end`（例如补挂交付物），按 id 覆盖。 |
| `tool_start` | `{message_id, tool_call_id, limit_ms?}` 工具开始执行；`limit_ms` 为该工具自身的超时上限（如 run_command） |
| `tool_result` | `{message: Message}` role=tool，带 `duration_ms` |
| `error` | `{code, message}`。`code=cancelled` 表示用户主动停止，客户端不提示错误；`code=timeout` 表示超过单轮时间上限（`TURN_TIMEOUT`），未完成的工具消息状态为 `timeout`；其余 code 的 message 可直接展示。 |
| `done` | `{}` 本轮结束（总是最后一个事件）。聊天页仍打开时，客户端收到后调用 `/read`。 |

客户端断线不会中断服务端的回复；重新拉取 messages 即可看到结果。服务端每 15 秒发送 `: ping` 注释行保活。

## 设备（转发到用户电脑上的 Claude Code）

设备 bot 的每一轮不走服务端的 agent 循环，而是交给用户电脑上的 `icedot-device`，由它启动 Claude Code。对 App 来说它和普通 bot 用同一套会话接口和 SSE 事件；区别只有：

- Bot 对象多了 `device_id`、`device_dir`（电脑上的工作目录，空 = 主目录）和 `device_online`（电脑当前是否连着）。
- 工具名是 Claude Code 的：`Bash`、`Read`、`Edit`、`Write`、`Glob`、`Grep`、`WebSearch`、`WebFetch`、`Task`、`mcp__icedot__send_file`（把电脑上的文件发给用户）等；`tool_call.arguments` 是 Claude Code 的原始参数。工具结果超过约 12KB 会截断。
- 消息一交给电脑就发 `assistant_start`（空的 streaming 消息），每批工具结果回来后也立刻再发一条，不等 Claude Code 的第一个字：Claude Code 启动加模型出字至少要几秒，这段时间 App 靠它显示「回复中」。这条占位消息最后什么都没写进去时，会以 `assistant_end`（complete、空）收尾并从历史里删掉。
- 模型在调用工具前说的话单独成一条 assistant 消息（先 `assistant_end`），工具调用放进下一条：和 Claude Code 自己的界面一样，文字是回复，不混进工具步骤里。
- 电脑不在线、被移除或中途断开时，本轮以 `error` 事件结束（`code: internal`，`message` 可直接展示），并留下一条 `status: error` 的 assistant 消息说明原因。
- 回复进行中追加的消息（`queue: true`）在当前这一轮结束后作为下一轮发给同一个 Claude Code 会话。
- `skills`、长期记忆、历史压缩、用量额度对设备 bot 不起作用；`instructions` 会附加到 Claude Code 的系统提示里。

用户侧（登录令牌）：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/devices` | `{devices: [{id, name, platform, created_at, last_seen_at, online}]}` |
| POST | `/api/devices` | 登记一台电脑并创建绑定它的第一个 bot。请求 `{name, platform?, bot_name?, dir?}`，响应 `201 {device, token, bot}`；`token`（`dev_…`）只在这里出现一次，由 `icedot-device login` 保存 |
| DELETE | `/api/devices/{id}` | 移除电脑：令牌失效、连接断开；它的 bot 和历史保留，但发消息会报「电脑已被移除」 |

电脑侧（`Authorization: Bearer dev_…`，只有 `icedot-device` 使用）：

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/device/stream` | SSE 长连接。事件 `turn`（`{turn_id, bot_id, prompt, dir, session_id, system, files: [{id, name, mime, size}]}`）和 `stop`（`{turn_id}`）；每 15 秒一条 `: ping`。同一台电脑的新连接会顶掉旧连接 |
| POST | `/api/device/turns/{turn_id}/events` | `{events: [...]}`，按顺序上报这一轮发生的事。`410 turn_over` 表示服务端已结束这一轮，电脑应停止 |
| POST | `/api/device/turns/{turn_id}/files?name=` | 请求体是文件内容：把文件作为这一轮的交付物发给用户，`201` 返回附件对象 |
| GET | `/api/device/files/{id}` | 下载用户随消息发来的文件 |
| GET / POST | `/api/device/bots` | 列出 / 新增绑定这台电脑的 bot（`{name, dir}`） |

上报的事件（`type`）：`session`（`session_id`：Claude Code 会话）、`text`（`text`：回复的增量）、`tool_call`（`id`、`name`、`input`）、`message_end`（一条 assistant 消息结束）、`tool_result`（`id`、`text`、`is_error`）、`alive`（运行中每 20 秒一次；服务端 90 秒收不到任何事件就判定连接已断）、`result`（本轮结束，`is_error` 时 `text` 是原因）。

## 文件

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/uploads` | multipart，字段 `file` → `201 Attachment`。图片（png/jpeg/webp/gif，按内容识别）≤ 10MB，发给模型看；其他任意文件 ≤ 50MB，发消息时复制到 bot 工作区 `uploads/<文件名>`（同名覆盖），附件带 `workspace_path`，模型在消息里看到路径，用 `read_file`/`run_command` 处理。没有沙箱时，≤64KB 的文本文件直接附在消息里。超限 → `413 too_large` |
| GET | `/p/{token}/{path}` | 网页预览（无需登录，知道链接即可访问）。bot 用 `publish_preview` 发布的工作区目录，每次请求从工作区读取，改了文件刷新即可。`path` 为空时打开入口文件，目录返回其 `index.html`；不会跳出发布的目录（含符号链接）。响应带 `Content-Security-Policy: sandbox allow-scripts allow-forms allow-popups allow-modals allow-downloads`（页面脚本是不透明源，碰不到 API 和本域存储）、`X-Content-Type-Options: nosniff`、`Cache-Control: no-cache`。需要配置 `PUBLIC_URL`。 |
| GET | `/api/files/{id}` | 返回文件内容；只有所有者能访问。图片 `Content-Disposition: inline`，其余 `attachment; filename*=UTF-8''…`（HTML/SVG 也按附件下载） |

## 内置工具（服务端 agent 循环）

- `get_current_time`：当前时间与时区。
- `remember` / `forget`：写入/删除 bot 的长期记忆（每次请求注入系统提示）。
- `fetch_url`：抓取网页正文（截断）。
- `deliver_file`：把成品（文档、代码、表格等文本文件）作为文件交付。
- `generate_image`：配置了 `IMAGE_MODEL` 时启用。
- `run_command` / `write_file` / `read_file`：配置了沙箱时启用。每个 bot 有一个持久工作区（容器内 `/workspace`），命令在一次性 Docker 容器里执行：网络见下、非 root、只读根文件系统、限制 CPU/内存/进程数，单条命令最长 120 秒。删除 bot 时工作区一并删除。
  网络（`SANDBOX_NETWORK`）：默认 `public`——容器在一个没有出口的内部网络上，唯一出口是代理容器 `icedot-remote-egress`，只放行 80/443 端口的公网地址，拒绝内网、本机、链路本地（云元数据）、Docker 宿主机等非公网地址，因此 `git clone`、`curl`、`pip install`（装到工作区 `.pydeps`）可用但碰不到服务器所在网络；`none` 完全断网。
- `deliver_file`：除 `filename + content` 交付文本外，有沙箱时可用 `path` 交付工作区文件（PDF、DOCX、XLSX、PPTX、ZIP、图片或文本；二进制文件须与扩展名的文件头一致）。有沙箱时每个交付的文件都会在沙箱里打开检查，工具结果附「交付检查」报告给模型：PDF 页数、页面尺寸、空白页、未嵌入字体、中文缺字体；PPTX 每页标题、文字量、图片/图表/表格、空页、超出页面的元素；DOCX 段落、标题、表格、图片；XLSX 工作表、公式、错误值；CSV 行列、列数不一致、编码；音视频时长、编码、分辨率、帧率、有无音轨；图片尺寸；ZIP 完整性；JSON 格式。有问题的行以 ⚠ 开头，模型被要求对照用户要求核对，修好后同名重新交付（替换同一轮里的旧文件）。
- `view_image`（`paths` 最多 4 张，单张 ≤4MB，png/jpg/webp/gif）：需要沙箱。让模型亲眼看工作区里的图片（PDF/PPT 渲染页、网页截图、视频抽帧）。图片放在这一步工具结果之后的一条 user 消息里发给模型，只在当前这一轮、最近 3 次调用的范围内保留，之后的轮次只剩文字记录。
- `install_skill`：把工作区 `path` 里的技能（多技能目录用 `skill` 指定）校验后暂存，并在工具消息上附带 `approval`（`{id, kind:"install_skill", status:"pending", skill:{name,title,description,compatibility,license,from,files,connects,replaces}}`；`connects` 是技能 `.mcp.json` 里服务器的主机名）。暂存的是当时的副本，之后工作区再改也不影响要安装的内容。
- `uninstall_skill`：删除用户技能；只在用户明确要求时使用。
- `schedule_task`（`prompt`，`at` 本地时间 `2006-01-02 15:04` 或 `in_minutes`，可选 `every_minutes` ≥30、`max_runs`）/ `list_tasks` / `cancel_task`（`id`）：定时任务。到点时服务端以 bot 主人的身份发起一轮，用户消息为 `⏰ 定时任务：<prompt>`（bot 正忙时稍后重试；服务停机期间错过的只补跑一次）。每个 bot 最多 20 个生效中的定时任务。
- `start_job`（`command`、`title`，可选 `notify` 默认 true）/ `job_status`（`id`）：需要沙箱。在独立容器里后台运行长命令（隔离与 `run_command` 相同，最长 `JOB_TIMEOUT`，每个 bot 同时最多 3 个），输出写到工作区 `.jobs/<id>.log`。容器不依赖服务端进程，重启不中断。结束后（`notify` 时）服务端发起一轮，用户消息为 `⚙️ 后台任务结束：「<title>」<状态>（<id>）`。
- `search_history`（`query` 空格分隔多个词须同时出现，或 `around` 消息 id 看上下文）：在这个 bot 的完整会话里查原文（包括已经被压缩进摘要的部分），最多 12 条。
- `publish_preview`（`path` 目录或 .html 文件）/ `unpublish_preview`：需要沙箱和 `PUBLIC_URL`。把工作区里的静态网页发布成 `PUBLIC_URL/p/<token>/<入口>` 链接；同一目录重复发布链接不变。只能运行纯前端页面。
- `update_instructions`：bot 提议修改自己的设定（`instructions`，传修改后的完整文本，≤4000 字，附 `reason`）。不会立即生效，工具消息附带 `approval`（`{id, kind:"update_instructions", status:"pending", instructions:{old, new, reason}}`），这一轮不等待。用户确认时若设定已不是 `old`（期间被手动改过）→ `failed`，不覆盖。

### 用户确认

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/approvals/{id}` | 请求 `{approve: true|false}`，响应 `{message}`（更新后的工具消息，`approval.status` 为 `approved`/`rejected`/`failed`）。已处理过 → `409 conflict`。三种 `kind`：`install_skill`（确认安装后，若该 bot 用的是显式技能列表，会自动加入新技能）、`mcp_call`（连接应用的写操作，见「连接应用」）和 `update_instructions`（确认后写入 bot 的 `instructions`）。 |
- `load_skill` / `read_skill_file`：系统提示里只列出技能的名字和描述，模型判断任务相符时用 `load_skill` 读取完整说明，用 `read_skill_file` 读取技能附带的模板等文件。客户端把 `load_skill` 显示为「使用技能 · 标题」。

### 交付产物

一轮中工具产出的文件（`deliver_file`、`generate_image`）是这一轮的交付物，统一挂在**该轮最后一条 assistant 消息**的 `attachments` 上，跟 bot 的总结回复一起出现；tool 消息不带附件。轮次因出错或停止提前结束时，已产出的文件同样挂到该轮最后一条 assistant 消息上。

客户端渲染：`image/*` 用叠放卡片 +「N 张图片」；其余渲染为文件卡片（类型图标、文件名、大小），点击预览（文本类）或下载、用系统方式打开或分享。
