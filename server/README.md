# icedot server

Go API + 自研 agent 循环。契约见 [../docs/api.md](../docs/api.md)。

## 运行

```sh
cd server
cp .env.example .env   # 填 LLM_API_KEY；不填则使用离线模拟模型
go run ./cmd/icedot-server
```

默认监听 `:8081`，数据（SQLite + 上传图片）存放在 `./data`。

| 变量 | 默认 | 说明 |
|---|---|---|
| `LLM_BASE_URL` | `https://api.deepseek.com` | 任意 OpenAI 兼容的 `/chat/completions` |
| `LLM_API_KEY` | – | 为空时用离线模拟模型 |
| `LLM_MODEL` | `deepseek-flash` | DeepSeek-V4.1-Flash |
| `IMAGE_MODEL` / `IMAGE_BASE_URL` / `IMAGE_API_KEY` / `IMAGE_SIZE` | – | 配置后启用 `generate_image`（OpenAI 兼容 `/images/generations`） |
| `SEARCH` | `bing` | `web_search` 的搜索源：`bing` 抓取 Bing 结果页（免 Key，但页面改版或被限流时会失败）；`off` 关闭 |
| `VIDEO_MODEL` / `VIDEO_BASE_URL` / `VIDEO_API_KEY` | – / 同 IMAGE_* | 方舟 Seedance 模型或接入点 ID（ep-…），配置后启用 `generate_video`（异步任务，单次最长 8 分钟，生成的 mp4 自动交付并复制到工作区 `videos/`） |
| `ICEDOT_SECRET_KEY` | 自动生成 | 加密用户连接凭证的 32 字节密钥（base64）；不设置时自动生成并保存在 `$ICEDOT_DATA_DIR/secret.key`，丢失后已保存的凭证需要重新连接 |
| `VIDEO_AUDIO` | `true` | 视频模型能否出声音。Seedance 1.x 不能，设为 `false`，工具会说明是无声视频 |
| `CONTEXT_TOKENS` | `128000` | 未压缩历史超过此估算值时，把较早部分合并进摘要。估算偏小导致模型报「上下文超长」时，本轮会强制再压缩一次后重试 |
| `SKILLS_DIR` | `./skills` | 技能目录，每个子目录一个 `SKILL.md`（见 docs/api.md「技能」），启动时加载 |
| `SANDBOX_IMAGE` | `icedot-sandbox:3` | 执行 `run_command` 和技能脚本的 Docker 镜像；`off` 关闭沙箱。镜像不存在或 Docker 不可用时自动关闭并打日志 |
| `SANDBOX_NETWORK` | `public` | `public`：经代理访问公网 80/443，拒绝内网/本机/云元数据等地址；`none`：断网 |
| `SANDBOX_ALLOW_HOSTS` | 空 | 只允许访问这些域名（逗号分隔，含子域名）；空＝任意公网 |
| `SANDBOX_ALLOW_CIDRS` | 空 | 额外当作公网的地址段。本机 DNS 是代理软件的 fake-IP 模式（域名解析到 198.18.x）时设为 `198.18.0.0/15`，代价是代理软件背后的真实地址检查不到 |
| `SHUTDOWN_GRACE` | `2m` | 收到 SIGTERM 后，正在进行的回复最多再跑多久：这段时间里新消息返回 `503 restarting`，跑完的正常结束，到时还没完的记为被中断。新进程会等旧进程退出（数据目录锁）再开始服务 |
| `PUBLIC_URL` | 空 | 浏览器访问服务端的地址（如 `https://icedot.example.com`），OAuth 回调用 `$PUBLIC_URL/api/oauth/callback`；bot 发布的网页预览链接为 `$PUBLIC_URL/p/<token>/`（不配则没有 publish_preview 工具） |
| `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET` | 空 | GitHub App 的 Client ID / Secret。和 `PUBLIC_URL` 一起配置后，`github` 连接应用改为在浏览器里授权；不配时用户粘贴 fine-grained 令牌 |
| `GITHUB_APP_SLUG` | 空 | GitHub App 的 URL 名（`github.com/apps/<slug>`）。授权后用户还没安装过这个 App 时，引导去选择仓库 |
| `FIGMA_CLIENT_ID` / `FIGMA_CLIENT_SECRET` | 空 | Figma OAuth 应用。和 `PUBLIC_URL` 一起配置后，`figma` 连接应用改为在浏览器里授权；不配时用户粘贴个人访问令牌 |
| `MAX_STEPS` | `40` | 每轮最多调用模型次数（最后一次禁止调用工具，让模型总结进度） |
| `JOB_TIMEOUT` | `72h` | 后台任务（`start_job`）最长运行时间，到时被停止 |
| `SANDBOX_RUNTIME` | 空 | 沙箱命令使用的 Docker 运行时。设为 `runsc` 用 gVisor，在 bot 代码和宿主机内核之间多一层隔离（需先在宿主机安装 gVisor 并注册到 Docker；未安装时沙箱会关闭并打日志）。开放注册前建议启用 |
| `BACKUP_DIR` | `$ICEDOT_DATA_DIR/backups` | 备份位置。默认和数据在同一块盘上，只防误删和损坏，**建议改到另一块盘或同步盘**（Docker 部署时要把它挂进容器，路径与宿主机一致） |
| `BACKUP_INTERVAL` | `24h` | 自动备份间隔；`off` 关闭。也可手动执行 `icedot-server backup` |
| `BACKUP_KEEP` | `7` | 保留几份备份 |
| `BACKUP_WORKSPACES` | `false` | 是否同时备份 bot 工作区（可能很大；未变化的文件与上一份硬链接，不重复占空间） |
| `DAILY_TOKEN_LIMIT` | `0` | 每个用户每天可用的模型 token（输入 − 缓存命中 + 输出）；用完后发消息返回 `429 quota_exceeded`，进行中的回复在下一步停止。`0` 不限 |
| `DAILY_IMAGE_LIMIT` / `DAILY_VIDEO_LIMIT` | `0` | 每个用户每天可生成的图片 / 视频数；`0` 不限 |
| `TURN_TIMEOUT` | `20m` | 单轮总时长上限（Go duration 格式），超时后停止并标记为「已超时」 |
| `DEVICE_TURN_TIMEOUT` | `1h` | 设备 bot（转发到用户电脑上的 Claude Code）单轮的时长上限 |
| `ICEDOT_ADDR` / `ICEDOT_DATA_DIR` | `:8081` / `./data` | |
| `REGISTRATION` | `invite` | `invite`：注册需要邀请码；`open`：任何人可注册；`closed`：关闭注册 |

## 设备 bot：转发到自己电脑上的 Claude Code

这个项目是 icedot 的一份拷贝，多了一种 bot：它的每一轮对话都交给**用户自己电脑上的 Claude Code** 去做，服务端只负责转发和记录。在手机上给它发消息，就等于在那台电脑的某个目录里用 Claude Code。原来的 bot（服务端 agent 循环）照旧可用。

```
手机 App ──HTTPS/SSE──▶ icedot-server ◀──（电脑主动连出）── icedot-device ──▶ claude -p …
```

电脑上需要：装好并登录的 Claude Code，以及这个仓库里的 `icedot-device`：

```sh
cd server
go build -o bin/icedot-device ./cmd/icedot-device          # 本机
GOOS=windows GOARCH=amd64 go build -o bin/icedot-device.exe ./cmd/icedot-device   # 给别的电脑

icedot-device login -server https://你的服务器 -user 用户名 -dir ~/Projects/foo   # 一次：登记电脑并创建 bot
icedot-device run                                         # 保持运行
icedot-device bot -name 网站 -dir ~/Projects/site         # 可选：每个项目目录再加一个 bot
icedot-device status
```

- **连接**：电脑主动连服务器（一条 SSE 长连接收任务，结果用普通 POST 发回），不需要公网地址或端口映射，断线自动重连。电脑不在线时，发给这个 bot 的消息会立刻得到「电脑不在线」。
- **会话**：每个 bot 对应 Claude Code 在那个目录下的一个会话（`--resume`），上下文和压缩都由 Claude Code 自己管；服务端存的消息只用于在 App 里显示。会话文件没了会自动开新会话。
- **默认是自由模式，没有审批**：Claude Code 以 `--permission-mode bypassPermissions` 运行，执行命令、改文件都不需要确认，bot 能做这台电脑上你这个系统用户能做的任何事。这等于让能登录这个 icedot 账号的人（以及服务器被攻破时的攻击者）在这台电脑上执行任意命令，所以账号密码和服务器要看好。权限由电脑决定，服务端改不了：想收紧就在 `login` 时加 `-permission-mode acceptEdits`（只自动允许改工作目录里的文件，其他命令要在 `~/.claude/settings.json` 的 `permissions.allow` 里放行，否则被拒绝并由 bot 说明），或直接改配置文件里的 `permission_mode`；`~/.claude/settings.json` 里的 `permissions.deny` 在自由模式下仍然生效。
- **文件**：随消息发的图片和文件会下载到电脑的临时目录，路径写进给 Claude Code 的消息里；Claude Code 用 `send_file` 工具把电脑上的文件（包括截图）发回聊天，类型限制和 `deliver_file` 相同，单个不超过 100MB。
- **停止**：App 里点停止会中断电脑上的 Claude Code（连同它启动的命令）。
- **其他参数**：配置文件（路径见 `login` 的输出）里的 `claude_args` 会加到每次调用后面，例如 `["--model", "sonnet"]`；`claude` 可以指定可执行文件的位置。
- **移除电脑**：`DELETE /api/devices/{id}`（见 docs/api.md「设备」），令牌随即失效。
- 服务端的 `DEVICE_TURN_TIMEOUT`（默认 `1h`）是设备 bot 单轮的时长上限。

和原项目并存：默认端口改成了 `8081`，App 的包名是 `dev.icedot.remote`（显示为 icedot remote），Docker 的项目名、服务端镜像名、沙箱网络和代理容器名都带 `icedot-remote` 前缀，两套可以装在同一台手机、跑在同一台机器上。

## 用 Docker 部署

```sh
cd server
cp .env.example .env    # 填好配置
docker compose --profile build build   # 构建服务端镜像和沙箱镜像
docker compose up -d
docker compose logs -f server
```

- 服务端通过挂载的 Docker socket 启动沙箱容器。能访问 socket 等于拥有宿主机 root，只用自己构建的镜像。
- 沙箱的 `docker run -v` 路径由宿主机的 Docker 解析，所以 `data/` 和 `skills/` 在容器里挂在**与宿主机相同的绝对路径**（`ICEDOT_DIR`，默认是当前目录）。在 systemd 等没有 `PWD` 的环境里启动时，在 `.env` 里写上 `ICEDOT_DIR=/绝对路径/server`。
- 端口只绑定 `127.0.0.1:8081`（`ICEDOT_PORT` 可改），前面用 Lucky/Caddy/nginx 做 TLS 反代。
- `stop_grace_period` 为 3 分钟，比 `SHUTDOWN_GRACE` 长，`docker compose down`/重建时正在进行的回复能跑完。
- 不要同时在宿主机上直接运行另一个 icedot-server 使用同一个 `data/`。
- 国内构建可加镜像源：`docker compose build --build-arg GOPROXY=https://goproxy.cn,direct --build-arg APK_MIRROR=mirrors.ustc.edu.cn server`。

## 备份

服务端每 `BACKUP_INTERVAL` 在 `BACKUP_DIR` 下建一个带时间的目录，包含数据库（运行中一致复制）、`secret.key`、`files/`、用户安装的技能，以及可选的工作区；没变的文件和上一份硬链接。`secret.key` 丢了，用户保存的连接凭证就都解不开，务必让备份离开这块盘。

```sh
icedot-server backup        # 立即备份
icedot-server backup list   # 查看备份
```

恢复：停掉服务，把某份备份里的 `icedot.db`、`secret.key`、`files/`、`skills/`（和 `workspaces/`）复制回数据目录，删掉旧的 `icedot.db-wal`、`icedot.db-shm`，再启动。

## 用量

每次模型调用的 token（含缓存命中数）、每张图片和每个视频按用户、bot、日期记账。用户可通过 `GET /api/usage` 查看自己的用量和额度；运营者用：

```sh
icedot-server usage -days 7   # 各用户最近 7 天
```

## 回归评测

`eval/cases.json` 是一组从真实对话里整理的用例（查证再回答、交付文件、网页预览、上传表格分析、不编造历史、做不到就说……）。改提示词或工具前后各跑一遍对比：

```sh
./bin/icedot-server eval                 # 全部用例，并发 3
./bin/icedot-server eval -only 查证,PDF   # 只跑名字含这些词的
```

`report` 字段用正则匹配 `deliver_file` 返回的交付检查报告（如 `页数 1，页面 210×297mm`、`时长 6.0 秒`、`1280x720`），用来检查交付的文件本身对不对。

每个用例在临时数据目录里用一个全新的 bot 跑（真实模型、沙箱和搜索，会消耗额度，跑完删除）。检查分两类：确定性的（调用了哪些工具、交付了什么扩展名的文件、回复是否匹配正则、字数）和可选的模型评审（按 `judge` 里写的标准打分，能看到工具调用记录，用来判断 bot 说的是否属实）。结果打印成表格，详细内容（回复、工具、tokens）写到 `eval/results/<时间>.json`。用例字段见 `cmd/icedot-server/eval.go` 的 `evalCase`。

## 邀请码

```sh
./bin/icedot-server invite new                 # 生成一个只能用 1 次、不过期的邀请码
./bin/icedot-server invite new -uses 5 -days 7 -note 朋友们
./bin/icedot-server invite list
./bin/icedot-server invite revoke ABCD-EFGH
```

和服务用同一个 `ICEDOT_DATA_DIR`（或 `.env`）；服务运行中也可以执行。

## 结构

- `internal/agent`：每个 bot 一个持续会话。同一 bot 同时只跑一轮；一轮在后台运行，与 HTTP 连接解耦（客户端断开不会中断回复）。上下文 = 系统提示（基础设定 + bot 设定 + 长期记忆 + 历史摘要）+ 摘要之后的全部消息。超出预算时在用户消息边界处压缩，保证工具调用和结果不被拆开。被中断的工具调用会补一条“被中断”的结果，保证历史合法。
- `internal/device`、`internal/deviceagent`、`cmd/icedot-device`：设备 bot。`device` 是服务端和电脑共用的协议、在线设备的路由（Hub）和 Claude Code 输出（stream-json）的解析；`deviceagent` 是电脑上的程序；服务端这一侧的转发在 `internal/agent/device.go`，接口在 `internal/httpapi/devices.go`。
- `internal/llm`：`Provider` 接口；`OpenAI`（流式、并行工具调用、回传 `reasoning_content`）和离线 `Fake`。
- `internal/store`：SQLite（modernc，纯 Go）。消息 ID 按时间有序，分页和未读都靠 ID 比较。
- `internal/httpapi`：路由、鉴权、SSE、登录防爆破（同一用户名 10 分钟内失败 5 次即锁定）。

## 测试

```sh
go vet ./... && go test -race ./...
```

## 沙箱（技能脚本的运行环境）

```bash
# 构建一次（国内网络可加镜像参数）
docker build -t icedot-sandbox:3 server/sandbox \
  --build-arg APT_MIRROR=mirrors.ustc.edu.cn \
  --build-arg PIP_INDEX=https://mirrors.aliyun.com/pypi/simple \
  --build-arg NODE_MIRROR=https://npmmirror.com/mirrors/node \
  --build-arg NPM_REGISTRY=https://registry.npmmirror.com \
  --build-arg PLAYWRIGHT_DOWNLOAD_HOST=https://cdn.npmmirror.com/binaries/playwright
```

镜像（约 3.1GB）内有 Python 3.12（weasyprint、python-pptx、python-docx、openpyxl、matplotlib、pandas、pypdf 等）和 uv、Node.js 22（npm、pnpm、yarn）、gcc/g++/make、git、curl、ripgrep、fd、sqlite3、pandoc、ffmpeg、imagemagick、Playwright + Chromium（Python 和 Node 共用同一版本的浏览器）、Noto CJK 字体，以及出口代理 `egress.py`。根文件系统只读，pip / npm -g / uv 的安装和缓存都放在工作区（`.pydeps`、`.npm-global`、`.cache`），所以会一直保留。`NPM_REGISTRY` 构建参数同时成为运行时 npm/pnpm/yarn 的默认源。服务启动时会创建内部网络 `icedot-remote-sandbox` 并（重新）启动代理容器 `icedot-remote-egress`。工作区在 `$ICEDOT_DATA_DIR/workspaces/<bot id>`。

内置技能：`pdf`（Markdown → PDF）、`pptx`（JSON → PPT）、`short-video`（分镜 → 逐镜生成 → ffmpeg 拼接，需要 `VIDEO_MODEL`）、`travel-planner`、`weekly-report`、`meeting-minutes`；连接应用：`deepwiki`（GitHub 项目文档）、`amap`（高德地图，用户填自己的 Key）、`figma`（看设计稿、导出图片：内置连接器，配置了 Figma OAuth 应用时在浏览器里授权，否则填个人访问令牌）、`github`（读写自己的仓库：配置了 GitHub App 时在浏览器里授权，否则用户填 fine-grained 令牌，见 docs/api.md「OAuth 授权」）。技能目录里放 `.mcp.json` 就能连接远程 MCP 服务器，见 docs/api.md「连接应用」。新增内置技能：在 `skills/` 下建目录写符合 Agent Skills 规范的 `SKILL.md`（可带 `scripts/` 等），重启服务即可。用户也可以在对话里让 bot 自己安装技能（GitHub 地址，或让 bot 自己写），装在 `$ICEDOT_DATA_DIR/skills/<用户>/` 下，见 docs/api.md「技能」。
