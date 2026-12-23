# Changelog

Lite Music 的变更记录在这里。版本遵循 [Semantic Versioning](https://semver.org)。

## [Unreleased]

## [0.5.2] - 2026-12-23

### Added

- Windows 安装包改为自研原生图形安装器与卸载器：与主程序一致的浅/深主题、中英切换、升级识别、安装目录选择、快捷方式开关、运行中冲突提示与重试、完成页立即启动；卸载默认保留用户设置/缓存与音乐文件，可选同时删除设置与缓存。静默安装/卸载继续兼容 `/S` 与 `/D=`。
- 纯 Go 安装/卸载引擎：按受管清单原子安装与原地升级、清理旧版本文件与旧卸载器、纯 Go 写注册表卸载项与快捷方式；卸载优先自移动快速清理，失败回退 worker。

### Changed

- Windows 构建关闭跨包内联并使用最高压缩生成便携 zip、SVG 图标按需懒解析，显著减小发布二进制与安装包体积（Windows amd64 实测：二进制约 -7%，安装包约 -15%，便携 zip 约 -16%）。
- 降低运行内存：隐藏到托盘期间暂停非必要 UI 采样与重建，延迟裁剪工作集；调整 GC 目标与软内存上限、主题与过渡缓存、拆分每秒时钟刷新、缓存歌词排版。Windows 11 实测启动后稳定态专用工作集与工作集明显下降。

### Fixed

- 修复卸载临时副本在路径含空格时可能残留的问题。
- 修复安装器完成页勾选立即启动时新窗口继承隐藏状态的问题。

## [0.5.1] - 2026-12-23

Lite Music 更名与仓库迁移后的首个发布版本。

### Changed

- 应用名统一为 Lite Music / `LiteMusic`：Windows 主程序 `LiteMusic.exe`、macOS `LiteMusic.app`，应用 ID 为 `io.lite-music.desktop`。
- Go module、自动更新源与语音转写资源地址迁移至 `github.com/11ximi/lite-music`。
- Windows 安装目录改为 `%LOCALAPPDATA%\Programs\LiteMusic`，数据目录改为 `%APPDATA%\Lite Music` / `%LOCALAPPDATA%\Lite Music`。
- 开发期 CI 不再随 PR 打包；六平台打包仅在 tag 与手动触发时运行，自动更新不生成增量补丁。

### Notes

- 旧版本与旧数据目录不迁移；Windows 安装包未签名，macOS 包未公证，首次打开请按系统提示放行。
