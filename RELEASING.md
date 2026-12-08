# 发布

发布由 [`.github/workflows/release.yml`](.github/workflows/release.yml) 构建。推送 `v*` 标签或手动运行工作流会创建草稿 Release，包含 macOS、Windows 和 Linux 的构建与安装包；检查后手动发布。

Lite 当前未配置自动更新源，Release 只提供下载，已安装的应用不会自动更新。

## 发布步骤

1. 确认 `main` 干净且测试通过：

   ```bash
   go test ./internal/...
   ```

2. 在 [`CHANGELOG.md`](CHANGELOG.md) 顶部添加新版本一节，并在末尾补上比较链接。只记录用户可见的变更。

3. 修改 [`mygo.config.ts`](mygo.config.ts) 中的 `version`。

4. 提交、打标签并推送：

   ```bash
   git commit -am "0.2.0"
   git tag v0.2.0
   git push origin main v0.2.0
   ```

   标签必须与 `mygo.config.ts` 中的版本一致，否则工作流会停止。也可以手动运行 `gh workflow run release.yml`，工作流会按配置中的版本补打标签。

5. 等待工作流完成（`gh run watch`）。它创建**草稿** Release，说明取自 `CHANGELOG.md` 对应版本的一节，并上传各平台构建与安装包。

6. 检查草稿的说明和附件，然后发布：

   ```bash
   gh release edit v0.2.0 --draft=false --latest
   ```

## Secrets

工作流使用以下仓库 secrets：

| Secret | 用途 |
| --- | --- |
| `MACOS_CERTIFICATE`, `MACOS_CERTIFICATE_PASSWORD` | Developer ID 证书（base64 编码的 `.p12`），用于签名 macOS 应用 |
| `APPLE_ID`, `APPLE_TEAM_ID`, `APPLE_APP_PASSWORD` | 公证 macOS 磁盘镜像 |
| `MYGO_UPDATER_PRIVATE_KEY` | 签名自动更新；仅在启用更新源后使用，当前 `mygo.config.ts` 未配置 |

## 字幕库

sherpa-onnx 字幕库单独发布为 `sherpa-onnx-<version>` prerelease，只在版本变化时更新。构建方法见 README。
