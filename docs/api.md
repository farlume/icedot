# icedot API 契约

服务端：`server/`（Go），默认监听 `:8080`。所有接口前缀 `/api`，JSON 使用 snake_case。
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
| GET | `/api/skills` | `{skills: [{name, title, description, source, license?, compatibility?, connector?, connected?}]}`（按 name 排序）。`source`：`builtin` 内置，`user` 当前用户安装的。带连接的技能（见下文「连接应用」）有 `connector: {servers: [{name, host}], credentials: [{name, title, help?, url?}]}` 和 `connected`（当前用户是否已填好所需凭证；不需要凭证的恒为 true） |
| DELETE | `/api/skills/{name}` | 删除当前用户安装的技能，`204`；内置技能 → `400` |
| PUT | `/api/skills/{name}/connection` | 请求 `{values: {"AMAP_KEY": "…"}}`。服务端先用这些值连接每个 MCP 服务器并列出工具，成功才加密保存，响应 `{skill}`；缺值或连接失败 → `400 connect_failed`（message 是可直接展示的原因） |
| DELETE | `/api/skills/{name}/connection` | 删除当前用户为该技能保存的凭证，`204` |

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
- 暂不支持 OAuth 授权的服务器（需要公网 HTTPS 回调地址）。

内置示例：`deepwiki`（GitHub 项目文档，无需账号）、`amap`（高德地图，需要用户的 Web 服务 Key）、`github`（读写用户自己的仓库，连 GitHub 官方远程 MCP，凭证放在 `Authorization` 头里，用户填 fine-grained 令牌；`X-MCP-Toolsets` 头限定只开 context/repos/issues/pull_requests，控制工具数量）。

技能只是数据：能力来自技能里的说明和脚本，服务端只提供通用的沙箱执行能力。技能目录在沙箱里只读挂载为 `/skills/<目录名>`，模型按技能说明用 `run_command` 运行其中的脚本（例如 `skills/pdf` 用 Markdown 生成 PDF，`skills/pptx` 用 JSON 生成 PPT）。新增能力只需新增技能目录，不改服务端代码。

## 会话（每个 bot 只有一个持续会话）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/bots/{id}/messages?before={message_id}&limit=50` | 返回 `{messages: [Message] (升序), has_more}`。不带 `before` 时返回最新一页，并把该 bot 标为已读。只返回 user/assistant/tool 消息。 |
| POST | `/api/bots/{id}/messages` | 请求 `{text, attachment_ids: []}`，响应为 SSE 流（见下）。同一 bot 已在回复中 → `409 bot_busy`。 |
| POST | `/api/bots/{id}/stop` | 取消正在进行的回复，`204`。 |
| POST | `/api/bots/{id}/read` | 标为已读，`204`。 |
| GET | `/api/bots/{id}/search?q=` | 在该 bot 的会话中查找，`{messages: [Message]}`（倒序，最多 50 条）。 |
| GET | `/api/search?q=` | 全局搜索：`{bots: [Bot], messages: [Message]}`。 |

### SSE（`Content-Type: text/event-stream`）

每个事件：`event: <name>\ndata: <json>\n\n`。一轮回复可能包含多条 assistant 消息（工具调用之间）。

| event | data |
|---|---|
| `user_message` | `{message: Message}` 已保存的用户消息 |
| `assistant_start` | `{message: Message}` status=streaming，text 为空 |
| `text_delta` | `{message_id, delta}` |
| `tool_call` | `{message_id, tool_call: {id, name, arguments}}` |
| `assistant_end` | `{message: Message}` 最终内容（含 attachments、tool_calls、status）。同一条消息可能再次收到 `assistant_end`（例如补挂交付物），按 id 覆盖。 |
| `tool_start` | `{message_id, tool_call_id, limit_ms?}` 工具开始执行；`limit_ms` 为该工具自身的超时上限（如 run_command） |
| `tool_result` | `{message: Message}` role=tool，带 `duration_ms` |
| `error` | `{code, message}`。`code=cancelled` 表示用户主动停止，客户端不提示错误；`code=timeout` 表示超过单轮时间上限（`TURN_TIMEOUT`），未完成的工具消息状态为 `timeout`；其余 code 的 message 可直接展示。 |
| `done` | `{}` 本轮结束（总是最后一个事件）。聊天页仍打开时，客户端收到后调用 `/read`。 |

客户端断线不会中断服务端的回复；重新拉取 messages 即可看到结果。服务端每 15 秒发送 `: ping` 注释行保活。

## 文件

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/uploads` | multipart，字段 `file`，仅图片（png/jpeg/webp/gif），≤ 10MB → `201 Attachment` |
| GET | `/api/files/{id}` | 返回文件内容；只有所有者能访问。图片 `Content-Disposition: inline`，其余 `attachment; filename*=UTF-8''…`（HTML/SVG 也按附件下载） |

## 内置工具（服务端 agent 循环）

- `get_current_time`：当前时间与时区。
- `remember` / `forget`：写入/删除 bot 的长期记忆（每次请求注入系统提示）。
- `fetch_url`：抓取网页正文（截断）。
- `deliver_file`：把成品（文档、代码、表格等文本文件）作为文件交付。
- `generate_image`：配置了 `IMAGE_MODEL` 时启用。
- `run_command` / `write_file` / `read_file`：配置了沙箱时启用。每个 bot 有一个持久工作区（容器内 `/workspace`），命令在一次性 Docker 容器里执行：网络见下、非 root、只读根文件系统、限制 CPU/内存/进程数，单条命令最长 120 秒。删除 bot 时工作区一并删除。
  网络（`SANDBOX_NETWORK`）：默认 `public`——容器在一个没有出口的内部网络上，唯一出口是代理容器 `icedot-egress`，只放行 80/443 端口的公网地址，拒绝内网、本机、链路本地（云元数据）、Docker 宿主机等非公网地址，因此 `git clone`、`curl`、`pip install`（装到工作区 `.pydeps`）可用但碰不到服务器所在网络；`none` 完全断网。
- `deliver_file`：除 `filename + content` 交付文本外，有沙箱时可用 `path` 交付工作区文件（PDF、DOCX、XLSX、PPTX、ZIP、图片或文本；二进制文件须与扩展名的文件头一致）。
- `install_skill`：把工作区 `path` 里的技能（多技能目录用 `skill` 指定）校验后暂存，并在工具消息上附带 `approval`（`{id, kind:"install_skill", status:"pending", skill:{name,title,description,compatibility,license,from,files,connects,replaces}}`；`connects` 是技能 `.mcp.json` 里服务器的主机名）。暂存的是当时的副本，之后工作区再改也不影响要安装的内容。
- `uninstall_skill`：删除用户技能；只在用户明确要求时使用。

### 用户确认

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/approvals/{id}` | 请求 `{approve: true|false}`，响应 `{message}`（更新后的工具消息，`approval.status` 为 `approved`/`rejected`/`failed`）。已处理过 → `409 conflict`。两种 `kind`：`install_skill`（确认安装后，若该 bot 用的是显式技能列表，会自动加入新技能）和 `mcp_call`（连接应用的写操作，见「连接应用」）。 |
- `load_skill` / `read_skill_file`：系统提示里只列出技能的名字和描述，模型判断任务相符时用 `load_skill` 读取完整说明，用 `read_skill_file` 读取技能附带的模板等文件。客户端把 `load_skill` 显示为「使用技能 · 标题」。

### 交付产物

一轮中工具产出的文件（`deliver_file`、`generate_image`）是这一轮的交付物，统一挂在**该轮最后一条 assistant 消息**的 `attachments` 上，跟 bot 的总结回复一起出现；tool 消息不带附件。轮次因出错或停止提前结束时，已产出的文件同样挂到该轮最后一条 assistant 消息上。

客户端渲染：`image/*` 用叠放卡片 +「N 张图片」；其余渲染为文件卡片（类型图标、文件名、大小），点击预览（文本类）或下载、用系统方式打开或分享。
