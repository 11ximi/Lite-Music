# Changelog

Lite Music 的变更记录在这里。版本遵循 [Semantic Versioning](https://semver.org)。

## [Unreleased]

## [0.5.1] - 2026-12-23

Lite Music 更名与仓库迁移后的首个发布版本。

### Changed

- 应用名统一为 Lite Music / `LiteMusic`：Windows 主程序 `LiteMusic.exe`、macOS `LiteMusic.app`，应用 ID 为 `io.lite-music.desktop`。
- Go module、自动更新源与语音转写资源地址迁移至 `github.com/11ximi/lite-music`。
- Windows 安装目录改为 `%LOCALAPPDATA%\Programs\LiteMusic`，数据目录改为 `%APPDATA%\Lite Music` / `%LOCALAPPDATA%\Lite Music`。
- 开发期 CI 不再随 PR 打包；六平台打包仅在 tag 与手动触发时运行，自动更新不生成增量补丁。

### Notes

- 旧版本与旧数据目录不迁移；Windows 安装包未签名，macOS 包未公证，首次打开请按系统提示放行。
