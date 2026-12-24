# 打包体积、安装器与运行内存验证

更新日期：2026年12月23日。基线为本轮优化前的 `main`（`744c353`）；最终数据来自分支 `feat/setup-and-performance` 的 Windows amd64 发布构建。Windows 数据均在隔离沙箱 `D:\tmp\LiteBench` 中采集，没有覆盖正式安装目录，测试前后确认 HKCU 卸载键、开始菜单快捷方式与默认安装目录均不存在。本机为 Windows 11（Administrator，WSL2 宿主）上的同一套环境；不代表 Windows arm64、macOS 或 Linux 的安装器行为。

## 打包体积

Windows 构建通过 `tools/ci build windows/amd64` 生成，保持 `CGO_ENABLED=0`、默认边界检查与 `-B`，未使用 UPX 或任何加壳。Windows 目标注入 `-gcflags=all=-l`（关闭跨包内联以减小二进制），便携 zip 使用 `compress/flate` 最高压缩，SVG 图标按需解析并缓存，单帧渲染基准保持远低于 16.7 ms。

| 产物 | 基线（字节） | 优化后（字节） | 变化 |
| --- | ---: | ---: | ---: |
| `LiteMusic.exe` | 26,138,624 | 24,274,944 | -7.1% |
| 安装包 setup exe | 7,816,326 | 6,637,959 | -15.1% |
| 便携 zip | 10,712,916 | 8,990,933 | -16.1% |

最终文件 SHA-256：

- `LiteMusic.exe`：`0d254eeb444b2e09a757accc28596fffe8b6774cfe1fdc34630064a760762dbe`
- `lite-music-setup-0.5.1-amd64.exe`：`b19014737c82de4da81e6363e4ec643f911bcc9560699b50b3a28bd983e34edc`
- `lite-music-0.5.1-windows-amd64.zip`：`519b6b07c49bed3b404f948e57d60c7cd3ccf9957bbea4e0e45f64c83226a193`

PE 节表（基线 → 最终，单位字节）：

| 节 | 基线虚拟/原始 | 最终虚拟/原始 |
| --- | ---: | ---: |
| `.text` | 11,792,145 / 11,792,384 | 11,071,729 / 11,072,000 |
| `.rdata` | 11,948,200 / 11,948,544 | 10,800,040 / 10,800,128 |
| `.data` | 35,821,912 / 1,826,304 | 35,784,168 / 1,763,328 |
| `.pdata` | 247,368 / 247,808 | 313,752 / 313,856 |
| `.reloc` | 256,808 / 257,024 | 259,032 / 259,072 |

`.data` 的虚拟尺寸包含未提交的零初始化页，不计入磁盘体积；磁盘占用由各节原始大小与文件对齐决定。

## 安装与卸载

### 实现

- 安装包改为极薄 NSIS 自解压壳：`SilentInstall silent`、`SetCompressor /SOLID lzma`、`SetCompressorDictSize 8`，不含 MUI2/nsExec/tasklist/WriteUninstaller；只解压载荷到 `$PLUGINSDIR\payload` 后 `ExecWait` 主程序 `--setup`，退出后删除载荷并透传退出码。`/S` 转为 `--silent`，`/D=` 仍由 NSIS 解析为安装目录，因此静默升级命令保持兼容。
- 安装/卸载引擎现由共享库 `github.com/11ximi/lite-kit/setup` 实现，`internal/setup` 只保留本应用配置适配（exe 名、安装目录、legacy 键与快捷方式、开机自启注册表入口，含 `--minimized` 静默启动参数），仍是纯 Go、不依赖 UI 或 mygo，可在 Linux 单测。安装按 `.mygo-files` 联合清单受管：非 exe 先写、主 exe 最后原子替换，清理历史旧文件名与 legacy 注册表键，保留用户未受管文件，同时刷新安装目录内作为卸载入口的 `Uninstall.exe` 副本；写 HKCU `Uninstall` 项与纯 Go 生成的 `.lnk` 快捷方式，并按需写入 `HKCU\...\Run` 开机自启项。主程序、自动更新状态机、打包工具、原子写盘与主题/字体/i18n 辅助统一复用 lite-kit v0.5.0。
- 卸载优先走快速路径：在安装目录仍可访问时把正在运行的主程序移动到临时目录或安装目录的同卷父目录，原地完成清单/目录/注册表/快捷方式清理，再由延时命令删除临时副本；移动失败时才回退到复制 worker 进程。进程检查使用 Toolhelp32 单遍枚举，排除自身 PID，检测到运行中的主程序或旧版进程会返回友好错误，绝不强杀。
- 图形安装器/卸载器由 `github.com/11ximi/lite-ui/setupui` 提供界面，`internal/app/setup_ui.go` 只做本应用配置与引擎桥接：560×480 无原生标题栏、保留系统三键，浅/深主题跟随设置与系统，支持中英切换、升级识别、目录选择（磁盘根目录自动落到其下的 `LiteMusic` 子目录）、快捷方式与开机自启/静默启动开关、运行中冲突提示与重试、进度与完成页立即启动；设置页语言/外观/开机自启/软件更新分别复用 lite-ui 的 languageui / appearanceui / startupui / updateui 与统一设计 token。`--setup` / `--uninstall` / `--uninstall-worker` 之外的正常启动不注册任何额外路径，携带 `--minimized` 时仅驻留托盘（托盘不可用时回退显示主窗口）。
- macOS、Linux 不提供该自研安装器；这两个平台的发布方式与之前相同，相关行为未在本次验证。

### 实测结果（Windows 11，隔离沙箱）

计时口径：使用 .NET `Process.Start().WaitForExit()` 计安装/卸载进程退出时间；随后以 10 ms 间隔轮询安装目录、HKCU 卸载键和开始菜单快捷方式全部消失的耗时。基线安装/卸载与优化后使用同一套沙箱口径。

| 项目 | 基线 | 优化后 |
| --- | ---: | ---: |
| 静默全新安装（3 次） | 2818 / 3088 / 3064 ms | 1497 / 1397 / 1045 ms（首轮偶发 12 s，未复现） |
| 静默卸载主进程退出 | 108.7 ms | 141 / 127 ms（含全部清理） |
| 卸载后清理耗时 | 74–85 ms | 67 / 35 ms |
| 安装文件 | 10 个，约 26.38 MB | 9 个，24,318,966 字节 |

优化后静默安装预期文件为 `LiteMusic.exe`、`licenses/`、`README.md`、`.mygo-files` 等 9 个文件；安装后 HKCU `io.lite-music.desktop` 项 `DisplayVersion=0.5.1`、`InstallLocation`、`UninstallString` / `QuietUninstallString` 正确，开始菜单快捷方式存在、桌面无快捷方式（静默安装默认不建桌面快捷方式）。

卸载验证结果：

- 默认卸载：退出码 0，安装目录、HKCU 注册表项、开始菜单快捷方式全部清理；`%APPDATA%\Lite Music`、`%LOCALAPPDATA%\Lite Music` 与用户音乐文件保留。
- `--remove-user-data`：额外删除沙箱内设置与缓存目录，用户音乐文件仍保留。
- 临时卸载副本约 2.1 秒后由延时命令删除，无残留；此前修复了 `cmd.exe` 引号转义导致临时 exe 残留的问题。
- 原地升级：预置旧安装布局（`Lite.exe`、`Uninstall.exe`、旧 `.mygo-files`、旧受管文件、legacy HKCU 键与未受管 `keep.txt`）后运行新安装包，退出码 0；旧 exe、旧卸载器、旧受管文件与 legacy 键全部清理，`keep.txt` 保留，新 exe、版本注册表与快捷方式正确。之后静默卸载移除了受管内容并保留 `keep.txt`。
- 运行中冲突：保持主程序运行时，静默安装与静默卸载均返回非 0（安装约 873 ms，卸载约 49 ms），运行中的进程未被结束，安装目录保留；结束进程后重试安装成功（约 961 ms）。
- 真机图形窗口：启动安装后的 `LiteMusic.exe --uninstall`，窗口在约 175 ms 内可见，尺寸 560×420，标题 `Lite Music`；用 `PrintWindow` 抓取到的真实窗口渲染与 headless 截图一致（中文界面、深色主题跟随系统）。受无交互桌面会话限制，未自动点击完成整条 GUI 安装流程；各按钮/校验/进度/语言切换/立即启动由 `internal/app/setup_ui_test.go` 的 Tester 测试覆盖。

### 限制

- 上述 Windows 实测只在 amd64、当前用户（非管理员）范围运行；Windows arm64 仅交叉编译通过，未实机运行安装器。
- 运行中冲突提示的图形化重试路径由 Tester 测试覆盖，真机只验证了静默路径返回失败且不强杀进程。
- 沙箱环境没有可用的系统托盘；`OnHide` 触发的托盘隐藏与工作集裁剪路径由单元测试验证调度与取消，真机内存数据为可见稳态及窗口显示/恢复场景，未在真机实际关闭到托盘后测量。

## 运行内存

### 实现

- 跟踪窗口显隐：`OnShow` / `OnHide` 更新 `visible` 信号；隐藏后主界面阶段歌词、播放栏每秒时钟与播放页 250 ms 采样停止安排下一帧，隐藏 `2.5 s` 后（晚于 MyGo 2 秒空闲纹理回收）可取消地调用 `platform.TrimProcessMemory()`（Windows 为 `SetProcessWorkingSetSizeEx(CurrentProcess(), -1, -1, 0)`），重新显示时取消待执行裁剪。
- 降低常驻分配：收紧 `debug.SetGCPercent(40)` 与 `debug.SetMemoryLimit(48 << 20)`（软预算，非硬上限），启动 12 秒后归还空闲堆；主题令牌按输入缓存并改为结构化比较；共享静态 `*ui.Transition`；收紧快捷键/页面 `DynamicOn` key，每秒时钟拆到独立 `clockRev` 不再唤醒全部 `playRev` 订阅者；舞台逐字歌词排版缓存；SVG 图标懒解析并缓存。
- 音频播放逻辑不因窗口隐藏而停止；隐藏只停止非必要 UI 采样。

### 实测结果（真实 Windows 进程）

便携版 `LiteMusic.exe` 在隔离 `APPDATA`/`LOCALAPPDATA` 沙箱、默认窗口、默认字号下运行。`WorkingSet64`/`PrivateMemorySize64` 取自 `Process`，`taskMgrWS` 为任务管理器口径的 `Win32_PerfFormattedData_PerfProc_Process.WorkingSetPrivate`，单位 MiB。基线脚本在启动约 8 秒采样；优化后补充启动 17 秒（晚于启动 12 秒空闲堆归还）与最小化/恢复采样。

| 场景 | 版本 | WorkingSet64 | PrivateMemorySize64 | taskMgrWS | handles / threads |
| --- | --- | ---: | ---: | ---: | ---: |
| 可见稳态 | 基线（启动约 8 s） | 62.3 | 91.7 | 28.2 | 1219 / 33 |
| 可见稳态 | 优化后（启动 3 s） | 62.4 | 91.1 | 27.8 | 1210 / 32 |
| 可见稳态 | 优化后（启动 17 s，空闲堆归还后） | 13.6 | 90.9 | 4.7 | 1238 / 36 |
| 最小化 5 s | 优化后 | 18.0 | 91.1 | 7.9 | 1251 / 37 |
| 恢复 2 s | 基线（尝试隐藏后恢复） | 65.6 | 92.4 | 29.0 | — |
| 恢复 2 s | 优化后 | 24.4 | 92.4 | 10.2 | 1392 / 39 |

启动 17 秒后的 `WorkingSet64` 相比基线可见稳态下降约 78%，`taskMgrWS` 下降约 83%；最小化后恢复 2 秒的 `WorkingSet64`/`taskMgrWS` 也分别低于基线恢复值。`PrivateMemorySize64` 主要反映 Go 运行时的虚拟地址预留，几乎不变，不能当作物理内存占用比较；峰值与隐藏到托盘的采样仍需在有系统托盘的真实桌面会话补测。

### 单帧基准

`CGO_ENABLED=0 go test ./internal/app -run '^$' -bench BenchmarkListFrame -benchmem -benchtime=200ms -count=3`（Linux amd64，无窗口软件渲染基准）：

| 场景 | 基线 | 优化后（3 次中位） |
| --- | ---: | ---: |
| `browse=false/n=100` | 4923 ns/op | 5255 ns/op，2 B/op，0 allocs/op |
| `browse=true/n=100` | 5275 ns/op | 4447 ns/op，2 B/op，0 allocs/op |

结果仍在微秒级，远低于 16.7 ms 帧预算；无窗口基准的波动来自共享主机调度，不足以判断小幅差异。

## 行为回归与未验证项

- `internal/setup` 适配层与上游 lite-kit/lite-ui 单测覆盖清单校验、原子安装/升级、进程冲突、快捷方式/注册表/开机自启与静默启动、快速自移动卸载与失败回退；`tools/ci` 覆盖薄 NSIS 脚本约束、清单收集、构建参数与本机 `makensis` 编译；`internal/app/setup_ui_test.go` 覆盖安装/升级/目录切换/冲突重试/卸载选项/开机自启开关/语言切换与浅深主题帧图，`internal/app/auto_start_test.go` 覆盖设置页开机自启与静默启动开关、失败回退与帧图。
- `internal/app/performance_test.go` 覆盖隐藏后延迟裁剪只执行一次、重新显示后取消过期裁剪。
- 尚未验证：Windows 实机从托盘恢复后的完整长期内存曲线、多屏 DPI、Windows arm64 安装器、macOS/Linux 安装器（本就不提供）以及真实系统托盘隐藏路径的 Windows 实测。
