# Icedot 项目级工作规范

> 本文件叠加在用户级 `AGENTS.md` 之上，冲突时以本文件为准。

## 强制文档同步（完成定义的一部分）

**凡是新增、修改或删除以下任一内容，必须在同一轮改动中同步更新对应文档，未同步文档不得视为完成：**

- **HTTP / SSE / 设备协议接口**：同步更新 `docs/api.md`
- **环境变量 / 部署配置**：同步更新 `server/.env.example` 与 `server/README.md`
- **用户可见的新功能或重大交互改动**：同步更新 `README.md`、`README.zh-CN.md` 与 `CHANGELOG.md`（`[Unreleased]`）
- **安全边界或默认安全策略变更**：同步更新 `SECURITY.md`

每次准备汇报前，先用 `git diff --name-only` 自检是否遗漏文档，并在汇报中明确说明文档同步情况。

## 验证命令

- 服务端：`cd server && go vet ./... && go test -race -count=1 ./...`
- 客户端：`./gradlew :shared:jvmTest :composeApp:jvmTest :androidApp:assembleDebug`（macOS 上同步跑 `:composeApp:compileKotlinIosSimulatorArm64`）

## 开源卫生红线

- 严禁提交任何个人域名、私网 IP、密钥、`.env`、`.db`、`.log` 或未脱敏的测试凭据。
- 客户端默认服务器地址通过环境变量 `ICEDOT_SERVER_URL` 注入，禁止硬编码私域地址。
