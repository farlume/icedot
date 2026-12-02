## Summary

<!-- Briefly explain what this PR changes and why. -->

## Type of Change

- [ ] Bug fix
- [ ] New feature / Connector
- [ ] Security hardening
- [ ] Documentation update
- [ ] Refactoring / chore

## Verification

- [ ] `cd server && go vet ./... && go test -race ./...`
- [ ] `./gradlew :shared:jvmTest :composeApp:jvmTest`
- [ ] `./gradlew :androidApp:assembleDebug` (if client UI/shared code changed)

## Checklist

- [ ] No hardcoded personal domains, credentials, `.env`, `.db`, or log files
- [ ] Added/updated unit tests where applicable
- [ ] Updated relevant docs (`README.md`, `README.zh-CN.md`, `docs/`, `SECURITY.md`)
