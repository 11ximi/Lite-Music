# 功能 TODO

更新日期：2026年12月24日。

记录当前工作、待验证事项与已完成摘要；除明确标注的 Arc 2.0 主线外，排列顺序不表示优先级或发布时间。维护规则见 [AGENTS.md 的 TODO 维护规范](AGENTS.md#todo-维护规范)。详细设计与验证记录放在对应文档，历史验收不自动覆盖 MyGo 1.0 或 Arc 新界面。

## Arc 风格 2.0（已集成并发布，待真机验收）

Arc 风格改造实现已随总 PR [#41](https://github.com/11ximi/lite-music/pull/41) 合入 `main`（2026-12-22，merge commit `bb8e004`），已随 `0.4.0` 发布并在 `0.4.1` 完成发布后审计修复（[#51](https://github.com/11ximi/lite-music/pull/51)、[#52](https://github.com/11ximi/lite-music/pull/52)、[#53](https://github.com/11ximi/lite-music/pull/53)）。设计、兼容性与分期记录统一见 [Arc 2.0 开发计划](docs/arc-2.0.md)。

- [x] 阶段 0–6 实现与集成：完成 MyGo 1.0 保留式 UI、主题外壳/侧栏/纸面、浏览与详情页、播放栏/播放页/桌面歌词、设置/弹窗/菜单/Toast 统一、自动更新接入与跨平台 CI；后续修复见 [#46](https://github.com/11ximi/lite-music/pull/46)、[#47](https://github.com/11ximi/lite-music/pull/47)。已通过 Linux/Windows 原生无窗口测试、六平台 CI 与默认窗口截图验收（[实施记录](docs/arc-2.0.md)）；这些结果不代表 Windows 真机验收。
- [ ] 阶段 7 真机与发布验收：`0.4.0`、`0.4.1`、`0.4.2` 与 `0.4.3` 已完成 Windows 安装包静默安装到 `D:\Lite`、可执行文件哈希核对与启动响应冒烟（2026-12-22 / 2026-12-23）；`0.4.3` Draft 产物已核对 `SHA256SUMS.txt` 与六个平台更新归档/增量补丁的 Ed25519 签名。Windows 11 基本播放/托盘/快捷键/桌面歌词、设置 v2/v3 迁移、材质/壁纸、窗口拖动、升级设置以及自动更新检查→下载→验签→安装→重启的真实路径仍待完成；Windows arm64、macOS、Linux 实机范围按实际结果标注。

## 待验证与后续工作

### 性能与 Windows 安装器（来源：用户 2026-12-23 需求）

- [x] 共享 lite-kit 实现与开机自启：安装/卸载引擎、自动更新状态机、打包 CI、原子写盘、主题/字体/i18n、空闲内存裁剪与系统材质判定改为复用 `github.com/11ximi/lite-kit v0.5.0`，`internal/setup` 仅保留本应用配置适配；安装器界面重排为应用图标与 Switch 选项行（560×480，新增开机自启，升级沿用现有注册表状态），设置页 General > Behavior 新增开机自启开关，非壁纸玻璃改用中性表面并支持减少动效偏好，移除 `internal/theme` 经典主题表但保留旧配置深浅外观迁移。已验证 Linux 全量测试、`go vet`/`go tool mygo vet`、六平台交叉编译与 MM_FRAMES 截图；Windows 实机安装器、开机自启注册表与自动更新路径待验收。来源：用户 2026-12-24 需求，见 [#70](https://github.com/11ximi/lite-music/pull/70)。
- [x] 共享 lite-ui 控件与开机静默启动：设置页语言/外观/开机自启/更新卡片与安装/卸载窗口迁移到 `github.com/11ximi/lite-ui v0.5.1`（`languageui`、`appearanceui`、`startupui`、`updateui`、`setupui` 与统一 token）；新增开机静默启动（设置页与安装器联动开关，`HKCU\...\Run` 携带 `--minimized`，启动后仅驻留托盘，托盘不可用时回退显示主窗口）；修复更新卡片在视图体内写信号的 MyGo 违规。已验证 Linux 全量测试、六平台交叉编译与安装器/设置页/更新卡片 `MM_FRAMES` 截图；Windows 实机静默启动、托盘驻留与安装器开关待验收。来源：用户 2026-12-24 需求，见 [#73](https://github.com/11ximi/lite-music/pull/73)、[#74](https://github.com/11ximi/lite-music/pull/74)。

- [x] 打包体积优化：Windows 构建启用 `-gcflags=all=-l`（保留 `-B` 与默认边界检查）、便携 zip 最高压缩、SVG 图标按需懒解析；Windows amd64 实测二进制约 -7.1%、安装包 -15.1%、便携 zip -16.1%，数据与校验和见[打包、安装器与内存验证](docs/windows-setup-performance.md)。未使用 UPX。
- [x] 运行内存优化：隐藏到托盘延迟裁剪工作集并暂停非必要 UI 采样、主题/过渡/舞台排版缓存、拆分每秒时钟刷新、收紧 GC 目标与软内存上限；Windows 11 实测启动 17 秒后 WorkingSet64 62.3→13.6 MiB、任务管理器工作集 28.2→4.7 MiB，恢复 2 秒后仍低于基线，见[验证记录](docs/windows-setup-performance.md)。
- [x] 自研原生图形安装器与卸载器：共享主程序设计系统与 i18n，原地升级识别、进程占用提示、快捷方式与注册表通过纯 Go 实现，极薄 NSIS 自解压壳仅负责解压与拉起；已在隔离沙箱验证 Windows amd64 静默安装约 1.0–1.5 s（基线 2.8–3.1 s）、替换旧文件与 legacy 键升级、运行中冲突不强杀、默认/删除数据卸载及真机卸载窗口渲染，见[验证记录](docs/windows-setup-performance.md)。Windows arm64 仅交叉编译，macOS/Linux 不提供该安装器。
- [ ] 在有系统托盘的 Windows 桌面会话补测真实关闭到托盘 5 秒后的工作集与恢复曲线；本次沙箱无托盘，`OnHide` 调度与取消由 `internal/app/performance_test.go` 覆盖。

### 播放稳定性

- [x] 播放稳定性：用户于 2026-12-23 确认已完成播放稳定性测试；原录音转写场景得到缓解，具体断音机制尚未直接观测，依据见[卡顿排查](docs/audio-stutter-investigation.md)。本次未重复用户实测，具体环境与时长以用户验收为准。

### 桌面歌词

- [ ] 验证 Win10 透明、穿透与焦点，以及 Win11 多屏混合 DPI、跨屏拖动和热插拔。历史 Win11 23H2 单屏 96 DPI 验收及资源短测见[桌面歌词验证记录](docs/desktop-lyrics-validation.md)，不能据此勾选本项。

关闭后的工作集未回到冷启动基线，完整播放器长期资源趋势仍待观察。macOS/Linux 只有旧版后端研究，桌面歌词继续仅开放 Windows。

### 全局快捷键

- [ ] 验证锁屏、独占全屏应用与不同中文输入法激活时的行为。改键、冲突检测、失败提示与按需重试已实现，本项只保留尚未完成的 Windows 实机验收。

### 页面加载与资源预算

- [ ] 以一致流程验证首批可用、完整内容、热进入与请求情况，补齐长歌单和旧页图片请求阻塞新页的场景。
- [ ] 在真实连续浏览中复核专用工作集、CPU、交互及长期退化；自动导航结果不能代替真实点击。历史测量口径和限制见[加载与内存验证](docs/loading-performance.md)。

### MV 播放（待评估）

- [ ] 增加歌曲关联的 MV 入口，先核实各音源的关联、播放地址、账号权限及有效期，明确无可播放资源时的反馈。
- [ ] 完成单路视频原型，验证播放、暂停、定位、音量、全屏与退出，再接在线音源。
- [ ] 明确歌曲与 MV 切换规则，只保留一路声音；不同剪辑不默认共用时间位置。
- [ ] 统一媒体键、切歌、切源、关闭到托盘与退出行为，避免残留音频或解码任务。
- [ ] 评估缓存、请求头、资源释放、硬件解码、包体及运行时依赖，不影响普通音乐播放。
- [ ] 实测目标平台音画同步、CPU/GPU、内存与故障恢复后确定交付范围。

[MV 技术预研](docs/mv-feasibility.md)仅作历史研究基线，API 和平台结论需重新核实；建议验收数字不代表已完成测试。

## 已完成摘要

以下摘要保留原有实现与验证范围，不表示本次重新进行了实机验收。实现细节和排查过程不在 TODO 重复展开。

| 事项 | 已完成结果与证据 |
| --- | --- |
| 播放栏音量 | 悬停显示、滚轮调节、单击静音及低音量恢复；已有交互、帧预算和截图验收记录。测试见 [volume_test.go](internal/app/volume_test.go)、[volume_scroll_test.go](internal/app/volume_scroll_test.go)。 |
| 快捷键与设置入口 | 应用内/全局页签、改键与冲突检测、录入隔离、失败提示及按需重试已实现，历史截图覆盖最小设置窗口；系统场景待验收项见上文。测试见 [shortcuts_test.go](internal/app/shortcuts_test.go)。 |
| 网易云已购专辑 | 独立购买记录、分页/刷新/重试及账号隔离，复用专辑播放权限；真实账号仅验证空记录，非空数据与播放路径由自动测试覆盖。见[已购专辑说明](docs/purchased-albums.md)。 |
| Windows 桌面歌词 | 独立窗口、单/双行、样式/颜色、拖动与位置记忆、锁定穿透及解锁、暂停/无歌词帧预算已实现；历史单屏实测与其余限制见[验证记录](docs/desktop-lyrics-validation.md)。 |
| 转写期间播放卡顿 | 增加诊断，Lite 在 Windows 使用 AboveNormal 优先级；用户复测目标场景未再卡顿，无需更改第三方程序。证据支持调度争用，具体断音机制未直接观测。见[排查记录](docs/audio-stutter-investigation.md)。 |
| 透明材质调节 | 不透明度滑杆、模式边界、壁纸与主题回退已实现并有自动测试/历史截图；Windows DWM 与 macOS 原生观感仍需实机复核。见 [material_test.go](internal/app/material_test.go)。 |
| 加载与内存优化 | 首页请求并行/提前发布、歌单权限隔离、封面磁盘缓存、空闲堆及纹理回收已实现；历史版本数据、验证方法与未覆盖场景见[加载与内存验证](docs/loading-performance.md)。 |
| 歌曲列表与播放队列 | 区分浏览与本次播放安排，补齐下一首/追加、移除、调序、清空待播和定位；已有行为、帧预算及截图验收，Windows 原生菜单观感仍待实机复核。见[队列职责说明](docs/queue-roles.md)。 |
