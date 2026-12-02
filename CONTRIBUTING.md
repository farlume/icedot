# Contributing to Icedot

Thank you for your interest in contributing to **Icedot**! Whether you are fixing a bug, improving the chat experience, hardening security, or building new Connectors, your help is welcome.

## Development Setup

### Requirements

- **Server & Device Daemon**: Go 1.26+
- **Client Apps (KMP + Compose Multiplatform)**: JDK 17+
  - Android builds require Android SDK (API 36)
  - iOS builds require macOS, Xcode, and [XcodeGen](https://github.com/yonaskolb/XcodeGen)

### Running Locally

1. **Start the server**:
   ```bash
   cd server
   cp .env.example .env
   # For local single-user dev, either set REGISTRATION=open in .env
   # or generate an invite code with: go run ./cmd/ice-server invite new
   ./scripts/build-ice.sh
   go run ./cmd/ice-server
   ```

2. **Run the desktop client**:
   ```bash
   ICEDOT_SERVER_URL=http://127.0.0.1:8081 ./gradlew :composeApp:run
   ```

## Testing & Verification

Before opening a pull request, please run the relevant test suites:

```bash
# Go server & device daemon
cd server && go vet ./... && go test -race ./...

# Kotlin Multiplatform shared + Compose tests
./gradlew :shared:jvmTest :composeApp:jvmTest

# Android build verification (when changing UI/client code)
./gradlew :androidApp:assembleDebug
```

## Pull Request Guidelines

- Keep PRs focused and minimal; avoid unrelated refactoring in feature/bugfix PRs.
- Add or update unit tests for behavioral changes and security fixes.
- Update documentation (`README.md`, `README.zh-CN.md`, `docs/api.md`, `server/README.md`) when adding endpoints, configuration options, or user-facing features.
- Never commit personal domains, secrets, `.env` files, databases, or log files.
- Follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Areas Where Contributions Are Especially Welcome

- **Connectors**: Designing and implementing pluggable connectors (OAuth / API key / remote MCP integrations) for personal productivity tools.
- **Client Polish**: Android, iOS, and Desktop UX refinements, accessibility, and native secure credential storage (Keychain / EncryptedSharedPreferences).
- **Testing & Documentation**: Automated tests, deployment guides, and translations.
