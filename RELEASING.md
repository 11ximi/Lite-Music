# 版本与发布流程

Lite Music 使用统一工作流 [`.github/workflows/build.yml`](.github/workflows/build.yml) 与纯 Go 打包工具 [`tools/ci`](tools/ci/main.go) 完成 CI 检查、全平台打包、SHA-256 校验与 GitHub Draft Release 准备。**tag 流水线只准备草稿，不会把版本自动公开**；维护者下载并验收产物后再执行公开步骤。

## 版本规则（SemVer）

遵循 [Semantic Versioning 2.0.0](https://semver.org)（`MAJOR.MINOR.PATCH`，预发布可带 `-alpha.N` / `-beta.N` / `-rc.N`）：

- **三处强一致**：[`mygo.json`](mygo.json) 的 `version`、[`CHANGELOG.md`](CHANGELOG.md) 中第一条版本标题 `## [X.Y.Z] - YYYY-MM-DD`、以及 Git tag `vX.Y.Z` 必须完全一致（CI 自动校验；`## [Unreleased]` 可保留在最前）。
- **不跳号、不重写公开标签**：已发布的 `v*` tag 禁止删除重打或覆盖（工作流拒绝覆写已公开的 Release）；发现问题直接发下一补丁号。
- 版本与日志只通过独立的 Release Prep PR（`chore/release-X.Y.Z`）更新，不与功能改动混在一起。

## 日常开发与 PR 流程

1. 稳定版开发基于 `origin/main` 切出新分支（`feat/...`、`fix/...`、`chore/...`、`docs/...`）。Arc 2.0 改造基于 `origin/dev/2.0` 派生功能分支，PR 目标为 `dev/2.0`；分期和稳定版修复同步见 [Arc 2.0 开发计划](docs/arc-2.0.md)。
2. 提交前在本地跑通 `make check`（覆盖 `gofmt --check`、`tools/ci version`、`go mod verify`、`go vet`、`go tool mygo vet .`、全量测试与六平台交叉编译）。
3. 推送分支并创建 PR。CI 自动运行 `Check and test`；六平台打包只在 `v*` tag 和手动 `workflow_dispatch` 时运行。需要 PR / 分支安装包做真机冒烟时，在 Actions 页面手动运行工作流并从 Actions Artifacts 下载（保留 14 天）。未配置签名 Secrets 时，这些包为 ad-hoc / 未签名构建，仅用于测试。
4. 审阅通过后，功能 PR 以 squash 合入其目标分支（稳定版为 `main`，Arc 改造为 `dev/2.0`）；`main` 同步到 `dev/2.0` 的专用 PR 用 merge commit 保留祖先关系。两分支的必需检查为 `Check and test`，打包不阻塞合并。

## Arc 2.0 集成与发布边界

`main` 保持默认分支；`dev/2.0` 通过功能 PR 积累改造，push 和 PR 运行 `Check and test`，不自动打包六平台。需要开发测试包时手动触发 `workflow_dispatch` 并从 Actions Artifacts 下载，不为每次集成创建 tag 或 Release。

“2.0”为开发代号，本阶段保持当前包版本；期间稳定版发补丁后，通过同步 PR 带回版本与日志。界面和平台验收完成后，以单独总 PR 将 `dev/2.0` 合入 `main`，随后再用独立 Release Prep PR 确定版本。发版 tag 必须指向已经合入 `origin/main` 的提交，CI 检查祖先关系以阻止未集成的开发提交直接产出 Release 草稿。

## Tag 发版流程

1. 提交并合并发版准备 PR（`chore/release-X.Y.Z`）：
   - 更新 [`mygo.json`](mygo.json) 的 `version`；
   - 在 [`CHANGELOG.md`](CHANGELOG.md) 顶部新增 `## [X.Y.Z] - YYYY-MM-DD` 条目（含 `### Added` / `### Changed` / `### Fixed` / `### Notes`，章节内小标题从 `###` 起步）。
2. 在同步到最新 `origin/main` 后打标签并推送：
   ```sh
   git checkout main && git pull --ff-only origin main
   git tag vX.Y.Z
   git push origin vX.Y.Z
   ```
3. 观察自动流水线：
   ```sh
   gh run watch
   ```
   流水线会自动执行：
   - `Check and test`：依赖校验、版本与 `CHANGELOG.md` 校验、格式、静态检查、全量测试、六平台交叉编译与 `actionlint`；检查签名凭据是否完整（部分配置会直接失败），缺签名时继续并标记草稿为未签名构建。
   - `Package <target>`：构建 6 个桌面平台（`windows/amd64`、`windows/arm64`、`darwin/arm64`、`darwin/amd64`、`linux/amd64`、`linux/arm64`），同时生成 Windows 便携 `.zip` 与各平台 `SHA256SUMS-<target>.txt`；配置 `MYGO_UPDATER_PRIVATE_KEY` 时还生成更新清单 `update-<target>.json`。配置 Apple 签名凭据时 macOS 校验 Developer ID、hardened runtime、公证与 App / DMG 的 stapler；未配置时为 ad-hoc 未公证构建。
   - `Prepare GitHub release`：下载全部平台产物，逐一 `sha256sum --check` 并合并 `SHA256SUMS.txt`，创建或复用 **Draft** Release 并上传全部资产，**停在草稿等待验收**；未签名或未启用更新清单时在草稿说明中自动标注。
4. 下载草稿产物完成安装与核心路径真机冒烟（尤其 Windows 11），核对签名与更新清单后手动公开：
   ```sh
   # 正式版
   gh release edit vX.Y.Z --draft=false --latest
   # 预发布
   gh release edit vX.Y.Z --draft=false --prerelease --latest=false
   ```

> 若发版流水线在**公开前**失败且 Release 仍为 Draft，可修复合入 `main` 后删除草稿与未公开 tag 再重打；一旦已公开，只能递增补丁号发新版本。

## 可选的签名与自动更新 Secrets

当前仓库还没有代码签名证书，**未配置以下 Secrets 也可以打 tag 并生成 Draft 安装包**；此时 macOS 为 ad-hoc 未公证构建、Windows 安装包未签名、发布不含自动更新清单，草稿说明会自动标明。以后在 GitHub Secrets 配齐后无需改代码即自动启用完整签名与更新流程；Apple 五项必须同时配置，部分配置会让流水线直接失败：

| Secret | 用途 |
| --- | --- |
| `MACOS_CERTIFICATE`、`MACOS_CERTIFICATE_PASSWORD` | macOS Developer ID Application 证书（Base64 `.p12`）与密码；工作流按 `APPLE_TEAM_ID` 选取身份并仅在该 runner 的 `mygo.json` 中启用签名与公证 |
| `APPLE_ID`、`APPLE_TEAM_ID`、`APPLE_APP_PASSWORD` | Apple 公证凭据（`notarytool`）；五项必须同时配置 |
| `MYGO_UPDATER_PRIVATE_KEY` | MyGo 自动更新 Ed25519 私钥；应用已通过 `mygo.json` 的 `updates` 段启用 GitHub 更新源（`publicKey` 与 `github`），tag 构建会产出各平台签名清单、更新归档与增量补丁，随 Release 一并上传 |

Windows 代码签名暂未接入，Windows 安装包会带 SmartScreen 提示；正式公开前仍须人工验收并在说明中如实标明。
