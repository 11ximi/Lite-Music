# Changelog

Lite Music 的变更记录在这里。版本遵循 [Semantic Versioning](https://semver.org)。

## [Unreleased]

## [0.6.3] - 2026-12-24

### Changed

- 升级共享 UI 库至 `github.com/11ximi/lite-ui v0.6.1`，与 `lite-wsl` 保持同一版本基线。

### Fixed

- 拆分细粒度 `opacityRev` 信号驱动材质不透明度与壁纸可见度滑杆（`changedOpacity`），拖动滑杆不再递增全局 `modelRev` 重建背后主内容区，也不再在设置搜索同时命中音源/播客页时中途销毁滑杆。
- 缓存底层窗口上次写入的 `Vibrancy` 与 `BackgroundColor`，避免滑杆拖动或修改无关设置时重复触发底层 DWM 重绘。
- 统一玻璃侧栏与设置导航按钮的按下态底色为半透明 `shellActive()`，避免在透明侧栏上闪出不透明色块；补全设置搜索关键词使「玻璃 / 透明 / 不透明」可直接检索到窗口材质。
- 修复无窗口测试环境下切换主题模式误调 `mygo.Theme.SetSource` 阻塞的问题，并新增滑杆拖动与设置弹窗稳定性回归测试。

## [0.6.2] - 2026-12-24

### Changed

- 升级到 `Go 1.27.4`、`github.com/egoist/mygo v1.0.0-beta.15` 与 `github.com/11ximi/lite-ui v0.6.0`，与 `lite-ui`、`lite-wsl` 保持同一工具链版本。
- 设置页「窗口材质（玻璃 / 透明 / 不透明）」与「材质不透明度（50%–95%）」迁移至共享 `lite-ui/appearanceui.MaterialRows`。

### Fixed

- 通过 `lite-ui v0.6.0` 修复 Windows 11 安装/卸载窗口右上角三键重影、首次打开安装器时「更改…」按钮处于禁用态的问题，并在通过目录选择器选择父目录或盘符根目录时自动追加 `LiteMusic` 子目录。
- 适配 MyGo `v1.0.0-beta.15` 滚轮减速至底部的行为，修正 `TestArcCollectionsGeometryAndVirtualization` 滚动到底判断条件。

### Notes

- 已在 Linux 完成全量自动测试、`go vet`、`go tool mygo vet .` 与 Windows amd64 交叉编译；Windows 实机安装器标题栏三键与目录选择弹窗仍需下载 Draft 产物人工验收。

## [0.6.1] - 2026-12-24

### Added

- 新增 Windows 开机静默启动：设置页“开机自动启动”下新增“静默启动”联动开关，安装器同步提供“Launch at startup”与“Start minimized”选项并在升级时沿用现有注册表状态；`HKCU\...\Run` 携带 `--minimized`，主程序隐藏主窗口仅驻留托盘，托盘不可用时回退显示主窗口。

### Changed

- 设置页语言、外观、开机自启与软件更新卡片，以及安装/卸载窗口迁移到共享 `github.com/11ximi/lite-ui v0.5.1`（`languageui`、`appearanceui`、`startupui`、`updateui`、`setupui` 与统一设计 token）；`internal/app` 保留本应用配置、引擎桥接与材质配色。
- 更新卡片改用细粒度下载进度信号刷新；语言设置搜索覆盖全部可选语言名称（English / 简体中文）。
- 安装器界面文案与交互由共享 `setupui` 提供，保留 0.6.0 的卸载完成即关闭与进行中防关闭行为。

### Fixed

- 修复 `settingsUpdateBlock` 在视图重建期间写更新信号的问题：下载进度只在主线程更新事件中同步，阶段文案随界面语言重建，不再触发 MyGo 视图内信号写入违规。

### Notes

- 已在 Linux 完成全量自动测试、`go vet`、`go tool mygo vet`、六平台交叉编译与安装器/设置页/更新卡片 `MM_FRAMES` 截图目检；Windows 实机静默启动、托盘驻留、安装器开关与自动更新完整路径仍需下载 Draft 产物人工验收。
- Windows 安装包未签名、macOS 包为 ad-hoc 签名且未公证；发布产物包含各平台更新清单与更新归档。

## [0.6.0] - 2026-12-24

### Added

- Windows 安装器与设置页新增“开机自动启动”开关（写入 HKCU Run 项）；安装器升级时沿用现有开机自启状态，卸载时清理。
- 安装器界面重排：使用应用图标与 Switch 选项行，窗口调整为 560×480，新增卸载进行中进度页，选择磁盘根目录时自动安装到其下的 `LiteMusic` 子目录。
- 安装目录新增 `Uninstall.exe` 卸载入口，按文件名直接进入卸载界面。

### Changed

- 安装/卸载引擎、自动更新状态机、发布打包 CI、原子写盘、主题/字体/i18n 辅助、空闲内存裁剪与系统材质判定统一复用 `github.com/11ximi/lite-kit v0.5.0`，`internal/setup` 仅保留本应用配置适配。
- 移除 `internal/theme` 经典主题表，旧配置中的经典主题 ID 仍会一次性迁移为对应浅/深外观；界面继续使用 Arc 中性配色。
- 非壁纸玻璃材质改用中性半透明表面并降低纸面不透明度，避免给整窗桌面染色；弹窗过渡遵循系统“减少动效”偏好。
- 设置开关写入失败时立即回到实际状态并就地提示。

### Fixed

- 修复卸载完成后卸载窗口卡在卸载页、无法关闭的问题：主动关闭前清除进行中状态，窗口关闭拦截只在真正的进行中工作生效，并在卸载期间显示进度页。
- 修复 `tools/ci` 迁移后丢失 `build` 子命令别名、`notes` 版本参数与 Windows `-gcflags=all=-l` 注入导致 tag 打包流水线失效的问题。
- 修复打包工具传给 `mygo build -o` 的输出目录多拼了一层 `<target>`，导致各平台打包任务找不到安装包与可执行文件的问题。

### Notes

- 已在 Linux 完成全量自动测试、`go vet`、`go tool mygo vet`、六平台交叉编译与安装器/设置页 MM_FRAMES 截图目检；Windows 实机安装器、开机自启注册表与自动更新完整路径仍需下载 Draft 产物人工验收。
- Windows 安装包未签名、macOS 包为 ad-hoc 签名且未公证；发布产物包含各平台更新清单与更新归档。

## [0.5.3] - 2026-12-23

### Changed

- 自定义壁纸保持清晰，不再叠加整窗模糊；壁纸上的中性玻璃跟随壁纸平均明暗选择浅色或深色，并只混入少量壁纸均色协调画面。暗色壁纸在浅色模式下自动使用深色玻璃与浅色文字，亮色壁纸在深色模式下切换为浅色玻璃，移除了浅色过曝发白与深色偏蓝。壁纸可见度默认提高到 0.6、滑杆范围扩展到 0–1，旧设置按原范围自动迁移；设置模态与悬浮播放栏同步透出壁纸，降低透明与高对比继续保持实色回退。

### Fixed

- 修复账号行、评论与热评头像在图片异步加载完成后不刷新的问题；图片未加载或失败时显示用户图标占位。
- 修复自定义壁纸选择后即时预览不明显与设置模态遮挡壁纸的问题。

### Notes

- 已在 Linux 全量自动测试、六平台交叉编译与 Windows 无窗口渲染截图中验证；Windows 实机安装、托盘与系统交互仍需下载草稿产物人工验收。
- Windows 安装包未签名、macOS 包为 ad-hoc 签名且未公证；本次已配置自动更新私钥，发布产物包含各平台更新清单与更新归档。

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
