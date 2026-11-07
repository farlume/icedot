# icedot server

Go API + 自研 agent 循环。契约见 [../docs/api.md](../docs/api.md)。

## 运行

```sh
cd server
cp .env.example .env   # 填 LLM_API_KEY；不填则使用离线模拟模型
go run ./cmd/icedot-server
```

默认监听 `:8080`，数据（SQLite + 上传图片）存放在 `./data`。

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
| `PUBLIC_URL` | 空 | 浏览器访问服务端的地址（如 `https://icedot.example.com`），OAuth 回调用 `$PUBLIC_URL/api/oauth/callback` |
| `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET` | 空 | GitHub App 的 Client ID / Secret。和 `PUBLIC_URL` 一起配置后，`github` 连接应用改为在浏览器里授权；不配时用户粘贴 fine-grained 令牌 |
| `GITHUB_APP_SLUG` | 空 | GitHub App 的 URL 名（`github.com/apps/<slug>`）。授权后用户还没安装过这个 App 时，引导去选择仓库 |
| `FIGMA_CLIENT_ID` / `FIGMA_CLIENT_SECRET` | 空 | Figma OAuth 应用。和 `PUBLIC_URL` 一起配置后，`figma` 连接应用改为在浏览器里授权；不配时用户粘贴个人访问令牌 |
| `MAX_STEPS` | `50` | 每轮最多调用模型次数（最后一次禁止调用工具，让模型总结进度） |
| `TURN_TIMEOUT` | `20m` | 单轮总时长上限（Go duration 格式），超时后停止并标记为「已超时」 |
| `ICEDOT_ADDR` / `ICEDOT_DATA_DIR` | `:8080` / `./data` | |
| `REGISTRATION` | `invite` | `invite`：注册需要邀请码；`open`：任何人可注册；`closed`：关闭注册 |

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
- 端口只绑定 `127.0.0.1:8080`（`ICEDOT_PORT` 可改），前面用 Lucky/Caddy/nginx 做 TLS 反代。
- `stop_grace_period` 为 3 分钟，比 `SHUTDOWN_GRACE` 长，`docker compose down`/重建时正在进行的回复能跑完。
- 不要同时在宿主机上直接运行另一个 icedot-server 使用同一个 `data/`。
- 国内构建可加镜像源：`docker compose build --build-arg GOPROXY=https://goproxy.cn,direct --build-arg APK_MIRROR=mirrors.ustc.edu.cn server`。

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

镜像（约 3.1GB）内有 Python 3.12（weasyprint、python-pptx、python-docx、openpyxl、matplotlib、pandas、pypdf 等）和 uv、Node.js 22（npm、pnpm、yarn）、gcc/g++/make、git、curl、ripgrep、fd、sqlite3、pandoc、ffmpeg、imagemagick、Playwright + Chromium（Python 和 Node 共用同一版本的浏览器）、Noto CJK 字体，以及出口代理 `egress.py`。根文件系统只读，pip / npm -g / uv 的安装和缓存都放在工作区（`.pydeps`、`.npm-global`、`.cache`），所以会一直保留。`NPM_REGISTRY` 构建参数同时成为运行时 npm/pnpm/yarn 的默认源。服务启动时会创建内部网络 `icedot-sandbox` 并（重新）启动代理容器 `icedot-egress`。工作区在 `$ICEDOT_DATA_DIR/workspaces/<bot id>`。

内置技能：`pdf`（Markdown → PDF）、`pptx`（JSON → PPT）、`short-video`（分镜 → 逐镜生成 → ffmpeg 拼接，需要 `VIDEO_MODEL`）、`travel-planner`、`weekly-report`、`meeting-minutes`；连接应用：`deepwiki`（GitHub 项目文档）、`amap`（高德地图，用户填自己的 Key）、`figma`（看设计稿、导出图片：内置连接器，配置了 Figma OAuth 应用时在浏览器里授权，否则填个人访问令牌）、`github`（读写自己的仓库：配置了 GitHub App 时在浏览器里授权，否则用户填 fine-grained 令牌，见 docs/api.md「OAuth 授权」）。技能目录里放 `.mcp.json` 就能连接远程 MCP 服务器，见 docs/api.md「连接应用」。新增内置技能：在 `skills/` 下建目录写符合 Agent Skills 规范的 `SKILL.md`（可带 `scripts/` 等），重启服务即可。用户也可以在对话里让 bot 自己安装技能（GitHub 地址，或让 bot 自己写），装在 `$ICEDOT_DATA_DIR/skills/<用户>/` 下，见 docs/api.md「技能」。
