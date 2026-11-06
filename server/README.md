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
| `CONTEXT_TOKENS` | `128000` | 未压缩历史超过此估算值时，把较早部分合并进摘要 |
| `MAX_STEPS` | `8` | 每轮最多调用模型次数（最后一次不给工具，强制作答） |
| `ICEDOT_ADDR` / `ICEDOT_DATA_DIR` | `:8080` / `./data` | |

## 结构

- `internal/agent`：每个 bot 一个持续会话。同一 bot 同时只跑一轮；一轮在后台运行，与 HTTP 连接解耦（客户端断开不会中断回复）。上下文 = 系统提示（基础设定 + bot 设定 + 长期记忆 + 历史摘要）+ 摘要之后的全部消息。超出预算时在用户消息边界处压缩，保证工具调用和结果不被拆开。被中断的工具调用会补一条“被中断”的结果，保证历史合法。
- `internal/llm`：`Provider` 接口；`OpenAI`（流式、并行工具调用、回传 `reasoning_content`）和离线 `Fake`。
- `internal/store`：SQLite（modernc，纯 Go）。消息 ID 按时间有序，分页和未读都靠 ID 比较。
- `internal/httpapi`：路由、鉴权、SSE、登录防爆破（同一用户名 10 分钟内失败 5 次即锁定）。

## 测试

```sh
go vet ./... && go test -race ./...
```
