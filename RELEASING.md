# 版本与发布规范

本文档是 Lite 的单一权威发布规范，约束版本号决策、发布准入门禁、标准发布流程、平台声明与事故回滚。所有 GitHub Release 均通过 [`.github/workflows/release.yml`](.github/workflows/release.yml) 构建草稿并在检查后转正；Lite 已配置自动更新源（`updates.github`），`release.yml` 在配置签名密钥后用 `-upload` 上传签名清单，已安装应用据此自更新。

---

## 1. 治理原则与单一数据源

- **禁止拍脑门跳号**：版本号严格由实际对外变更驱动，不得跳过未发布版本直接拔高版本号。
- **禁止重写公开标签**：已经对外发布的 `v*` 标签不可删除重打或强推覆盖；若发现问题，必须发新补丁版本。
- **三处版本强一致**：每次发布必须保证以下三处完全一致：
  1. [`mygo.config.ts`](mygo.config.ts) 中的 `version`（例如 `"0.3.0"`）；
  2. [`CHANGELOG.md`](CHANGELOG.md) 顶部对应版本标题（例如 `## [0.3.0] - YYYY-MM-DD`）；
  3. Git 标签名 `v<version>`（例如 `v0.3.0`）。

---

## 2. 版本号规则（Semantic Versioning）

遵循 [Semantic Versioning 2.0.0](https://semver.org)（`MAJOR.MINOR.PATCH`）：

- **`0.MINOR.0`（功能里程碑版）**：包含面向用户的新功能批次、显著交互/界面重构、配置语义变化、平台支持范围变化或功能移除。
- **`0.MINOR.PATCH`（补丁修复版）**：仅包含缺陷修复、崩溃/性能回归修复、文案与细节打磨，不引入新的功能入口。
- **`1.0.0`（稳定正式版晋升门槛）**：主力桌面平台实机长期稳定、核心播放与音源架构收敛、用户数据目录与 `settings.json` 提供向后兼容承诺、无未关闭的 P0/P1 阻塞缺陷。
- **预发布后缀（Pre-release）**：
  - `0.x.y-alpha.N`：内部/早期原型验证；
  - `0.x.y-beta.N`：功能基本完整、对外征集多环境反馈；
  - `0.x.y-rc.N`：发布候选版，仅做验收与阻塞修复；验收通过后直接去掉后缀发布 `v0.x.y`。

---

## 3. 分支策略与发布节奏

- `main` 为受保护主干，所有改动（含发版准备）均通过 PR 合并，须通过全部必需 CI 检查。
- **发版准备 PR（Release Prep PR）**：发版前单独提交一个只包含 `CHANGELOG.md`、`mygo.config.ts` 及必要发布文档更新的 PR，合入 `main` 后再从 `main` 打标签。
- **节奏建议**：功能版（`0.x.0`）按主题里程碑发布，不为了凑大版本把紧急修复拖住；严重缺陷随时切补丁版（`0.x.y`）。

---

## 4. 发版准入门禁（Go / No-Go Checklist）

门禁分为两段：**构建前门禁**决定能否打标签并生成草稿；**公开前门禁**决定草稿能否转为公开 Release。任一 P0 项未满足即 **NO-GO**。

### 4.1 构建前门禁（打标签 / 触发草稿）

- [ ] `main` 工作区干净，所有待发布 PR 已合入并通过远端 CI。
- [ ] 本地全量测试与静态检查通过：
  ```bash
  go test ./internal/...
  go tool mygo vet .
  CGO_ENABLED=0 GOOS=windows go vet ./internal/...
  ```
- [ ] 本次新增或修改的 UI 交互测试已通过 `-count=5` 无偶发失败。
- [ ] `CHANGELOG.md` 顶部条目已补齐自上个公开版本以来的全部用户可见变更（Added / Changed / Fixed / Removed / Notes），日期为实际发布日，底部链接指向 `https://github.com/11ximi/Lite-Music/...` 且无 404 死链。
- [ ] `mygo.config.ts` 的 `version` 与 `CHANGELOG.md` 顶部版本一致。
- [ ] 未实机验证的平台与已知限制已在 `CHANGELOG.md` 的 `Notes` 段和 `TODO.md` 中诚实标注。
- [ ] `.github/workflows/release.yml` 的 Actions 版本、Go 工具链和 Secrets 配置与当前环境匹配；缺少可选 Apple 证书时允许 ad-hoc 回退。

### 4.2 公开前门禁（草稿转正）

- [ ] `.github/workflows/release.yml` 各平台 Job 全部完成，草稿 Release 中产物齐全（Windows 安装包/可执行文件、macOS 压缩包或磁盘镜像、Linux 归档/包）。
- [ ] 已从草稿 Release 实际下载 Tier 1 平台安装包并在实机完成冒烟：安装 → 启动 → 本地/在线播放 → 桌面歌词 → 快捷键 → 退出/卸载。
- [ ] 草稿 Release 说明与 `CHANGELOG.md` 顶部条目一致；预发布版本保留 `--prerelease` 标记。

## 5. 预发布（Pre-release）与正式版（Latest）区别

| 维度 | 预发布（Pre-release） | 正式版（Latest） |
| --- | --- | --- |
| 标签格式 | `v0.x.y-beta.1` / `v0.x.y-rc.1` | `v0.x.y` |
| GitHub 标记 | `release.yml` 自动附带 `--prerelease`；转正时保持 `--prerelease` | `gh release edit --draft=false --latest` |
| 适用场景 | 首次跑通发版链路、底层框架/打包大改、需要多环境尝鲜验证 | 通过全部 Go/No-Go 门禁与实机冒烟的稳定交付 |

---

## 6. 平台支持分级与 Release Notes 规范

每次发布须按实际验收情况声明平台分级，不把“理论可行”或“CI 编译通过”当作“已实机支持”：

- **Tier 1（已实机验证）**：当前为 **Windows 11（单屏 96 DPI）**。发版前必须完成草稿安装与核心路径冒烟。
- **Tier 2（CI 构建・实验性）**：当前为 **Windows 10、macOS、Linux**。由 CI 产出对应构建，尚未完成完整实机验收；macOS 在未配置 Apple Developer ID 证书时为 ad-hoc 未公证构建，首次打开需手动绕过 Gatekeeper。
- **Tier 3（暂不支持）**：例如非 Windows 平台的独立桌面歌词窗口。

`release.yml` 自动抽取 `CHANGELOG.md` 对应版本段落作为 Release Notes，每个版本条目应包含：
- `### Added` / `### Changed` / `### Fixed` / `### Removed`（仅写用户可见变化）；
- `### Notes`（明确当版已实机验证平台、未验收/实验性范围、未签名或未公证提示）。

---

## 7. 标准发版 SOP

1. 确认 `main` 干净，跑通本地质量门禁：
   ```bash
   go test ./internal/... && go tool mygo vet . && CGO_ENABLED=0 GOOS=windows go vet ./internal/...
   ```
2. 提交并合并 **Release Prep PR**：更新 [`CHANGELOG.md`](CHANGELOG.md) 与 [`mygo.config.ts`](mygo.config.ts) 中的 `version`。
3. 切回 `main` 拉取最新提交后，打标签并推送（或使用 `gh workflow run release.yml` 由工作流按 `mygo.config.ts` 补打标签）：
   ```bash
   git checkout main && git pull --ff-only origin main
   git tag v0.3.0
   git push origin v0.3.0
   ```
4. 观察构建工作流直到完成：
   ```bash
   gh run watch
   ```
   > **重跑警示**：`build` 阶段固定检出对应 tag。若草稿构建因代码或工作流问题失败且**尚未公开发布**，修复合入 `main` 后必须先删除草稿 Release 以及本地和远端的失败 tag（`git tag -d v0.3.0 && git push origin :refs/tags/v0.3.0`），再重新打 tag；若已公开发布则严禁删 tag，改发下一补丁号。
5. 检查草稿 Release 说明与附件，下载 Tier 1 平台产物实机冒烟无误后正式发布：
   - 正式版：
     ```bash
     gh release edit v0.3.0 --draft=false --latest
     ```
   - 预发布版：
     ```bash
     gh release edit v0.3.0-rc.1 --draft=false --prerelease
     ```

### Secrets 说明

| Secret | 是否必填 | 用途 |
| --- | --- | --- |
| `MACOS_CERTIFICATE`, `MACOS_CERTIFICATE_PASSWORD` | 可选 | Developer ID 证书（base64 `.p12`），未配置时自动跳过并按 `mygo.config.ts` 的 `signingIdentity: "-"` 产出未公证包 |
| `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD` | 可选 | 公证 macOS 磁盘镜像；需与证书同时配置，缺省时自动跳过 |
| `MYGO_UPDATER_PRIVATE_KEY` | 是（自动更新） | 签名自动更新包的私钥；缺失时仍能构建安装包，但不产出更新清单，已安装应用不会自动更新 |

### 字幕库

sherpa-onnx 字幕库单独发布为 `sherpa-onnx-<version>` prerelease，只在版本变化时更新。

---

## 8. 发布后观察、回滚与 Hotfix 协议

- **观察窗口**：发布后 T+1h 核验公开页面下载链接与安装包可用性；T+48h 重点跟进首批用户反馈与启动/崩溃/登录类 Issue。
- **事故分级与回滚**：
  - **P0（无法启动、数据损坏、严重崩溃、安装失败）**：严禁重写或强推已公开 tag；第一时间在 Release Notes 顶部添加醒目警告并取消 `--latest`（将上一个稳定版重新标为 `--latest`），随后按 Hotfix 路径发布 `v0.x.(y+1)`。
  - **P1（核心播放/音源/快捷键等主要功能异常但有替代路径）**：纳入近期补丁版 `v0.x.(y+1)` 修复。
- **Hotfix 路径**：
  - 若 `main` 尚未合入下个版本的破坏性大特性，直接在 `main` 提最小修复 PR，更新 `CHANGELOG.md` 与 `mygo.config.ts` 到 `0.x.(y+1)` 后按 SOP 发版；
  - 若 `main` 已进入下个版本开发，从问题 tag 切出 `release/0.x` 分支做最小修复并打 `v0.x.(y+1)` 标签发布，随后将修复 cherry-pick 回 `main`。
- **发版复盘**：每次发版若暴露 CI、打包或实机验收漏点，及时补充到本文档门禁清单中，避免同类问题重复发生。
