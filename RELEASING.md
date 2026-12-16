# 版本与发布流程

Lite 使用统一工作流 [`.github/workflows/build.yml`](.github/workflows/build.yml) 与纯 Go 打包工具 [`tools/ci`](tools/ci/main.go) 完成 CI 检查、全平台打包、SHA-256 校验与 GitHub Release 自动发布。

## 版本规则（SemVer）

遵循 [Semantic Versioning 2.0.0](https://semver.org)（`MAJOR.MINOR.PATCH`，预发布可带 `-alpha.N` / `-beta.N` / `-rc.N`）：

- **三处强一致**：[`mygo.json`](mygo.json) 的 `version`、[`CHANGELOG.md`](CHANGELOG.md) 顶部 `## [X.Y.Z] - YYYY-MM-DD` 标题、以及 Git tag `vX.Y.Z` 必须完全一致（CI 自动校验）。
- **已公开标签不可重写**：已发布的 `v*` tag 禁止删除重打或覆盖（CI 会拒绝覆写已公开的 Release）；发现问题直接发下一补丁号。

## 日常开发与 PR 流程

1. 基于 `origin/main` 切出新分支（`feat/...`、`fix/...`、`chore/...`、`docs/...`）。
2. 提交前在本地跑通：
   ```sh
   ./tools/gofmt --check .
   go run ./tools/ci version
   go vet ./...
   CGO_ENABLED=0 go test -count=1 ./...
   ```
3. 推送分支并创建 PR。CI 自动运行 `check` + Windows / macOS / Linux 测试与 6 平台打包；**PR 阶段即可从 Actions Artifacts 下载安装包（保留 14 天）做真机冒烟**。
4. 审阅通过后以 squash 合入 `main`。

## Tag 自动发版流程

1. 提交并合并发版准备 PR（`chore/release-X.Y.Z`）：
   - 更新 [`mygo.json`](mygo.json) 的 `version`；
   - 在 [`CHANGELOG.md`](CHANGELOG.md) 顶部新增 `## [X.Y.Z] - YYYY-MM-DD` 条目（含 `### Added` / `### Changed` / `### Fixed` / `### Notes`，章节内小标题从 `###` 起步）。
2. 在同步到最新 `origin/main` 后打标签并推送：
   ```sh
   git checkout main && git pull --ff-only origin main
   git tag vX.Y.Z
   git push origin vX.Y.Z
   ```
3. 观察自动发版流水线：
   ```sh
   gh run watch
   ```
   流水线会自动执行：
   - `check`：依赖校验、版本与 `CHANGELOG.md` 校验、`gofmt`、`go vet`、全量测试、跨平台编译与 `actionlint`。
   - `package`：构建 6 个桌面平台（`windows/amd64`、`windows/arm64`、`darwin/arm64`、`darwin/amd64`、`linux/amd64`、`linux/arm64`），同时生成 Windows 便携 `.zip` 与各平台 `SHA256SUMS-<target>.txt`。
   - `release`：下载全部平台产物，逐一 `sha256sum --check` 并合并 `SHA256SUMS.txt`；先建 Draft Release 并上传全部资产，确认无误后**自动公开**（正式版标记 `--latest`，带 `-` 的预发布版标记 `--prerelease`）。

> 若发版流水线在**公开前**失败且 Release 仍为 Draft，可修复合入 `main` 后删除草稿与未公开 tag 再重打；一旦已公开，只能递增补丁号发新版本。

## 可选签名与自动更新 Secrets

以下 Secrets 均可选；未配置时自动降级（macOS 走 ad-hoc 签名并跳过公证；未配置 `MYGO_UPDATER_PRIVATE_KEY` 时构建只产出安装包，不产出更新清单，已安装应用不会自动更新），配置后自动生效：

| Secret | 用途 |
| --- | --- |
| `MACOS_CERTIFICATE`、`MACOS_CERTIFICATE_PASSWORD` | macOS Developer ID Application 证书（Base64 `.p12`）与密码 |
| `APPLE_ID`、`APPLE_TEAM_ID`、`APPLE_APP_PASSWORD` | Apple 公证凭据（`notarytool`） |
| `MYGO_UPDATER_PRIVATE_KEY` | MyGo 自动更新 Ed25519 私钥；应用已通过 `mygo.json` 的 `updates` 段启用 GitHub 更新源（`publicKey` 与 `github`），配置私钥后 `mygo build` 会产出各平台签名清单、更新归档与增量补丁，随 Release 一并上传 |
