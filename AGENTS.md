# AGENTS.md

Lite Music（`LiteMusic`，仓库 `lite-music`）是一个原生桌面音乐播放器，内置本地文件、网易云音乐与 QQ 音乐音源，以及 Windows 桌面歌词与可选播客字幕转写。UI 用 [MyGo](https://github.com/egoist/mygo) 的 **Native UI**（`package ui`）以纯 Go 绘制——没有 HTML、JS、WebView 或 Electron。

本文件是所有 AI 编码代理与贡献者的共同约定；`CLAUDE.md` 引用本文件，规则只在这里维护。

## 技术栈

| 项 | 版本 / 说明 |
| --- | --- |
| Go | 由 `go.mod` 锁定（`1.27.3+`；本地较旧时 `GOTOOLCHAIN=auto` 会自动下载） |
| UI | `github.com/egoist/mygo`（版本由 `go.mod` 锁定，演进目标为 **MyGo 1.0** 保留式 UI）：`mygo`（窗口、菜单、托盘、对话框、全局快捷键、自动更新）、`mygo/ui`（保留式控件与信号）、`mygo/style`、`mygo/audio`（音频输出与纯 Go 解码）与官方插件（`plugins/glass`、`plugins/updater`） |
| cgo | **禁止**。所有代码必须能以 `CGO_ENABLED=0` 构建与测试；Linux 保持纯 Go AAC 解码，不引入 GStreamer 或 FFmpeg 子进程 |
| 平台 | Windows 11 为主力实机平台；Windows（amd64 / arm64）、macOS（amd64 / arm64）与 Linux（amd64 / arm64）六个目标必须能交叉编译通过 |

## 目录结构

```text
main.go               桌面主程序入口，调用 app.Run()
mygo.json             MyGo 应用标识、版本号、图标与各平台打包配置
tools/ci/             纯 Go CI 与打包工具：校验版本/更新日志、打包收集、Windows 便携包与 SHA256SUMS 生成
tools/gofmt           按 go.mod 的 go 指令选择对应版本 gofmt（与 CI 及 .githooks/pre-commit 一致）
.githooks/            本地 Git Hook（运行 git config --local core.hooksPath .githooks 开启提交前格式检查）
internal/app/         UI 层与桌面集成：App 状态、保留式视图、主题与设计 token（ui_kit.go）、材质、桌面歌词、托盘、快捷键、会话与设置
internal/player/      播放引擎：预取、歌曲缓存、流式下载、解码、淡入淡出、响度归一化与音频输出（仅依赖 mygo/audio，不依赖 UI）
internal/music/       统一音源接口与曲目/歌单/专辑/评论/播客模型（不依赖 mygo）
internal/netease/     网易云音乐内置音源、EAPI 与扫码登录（不依赖 mygo）
internal/qqmusic/     QQ 音乐内置音源与网页登录协议（不依赖 mygo）
internal/local/       本地目录扫描、标签读取与本机歌单（仅依赖 mygo/audio 解码器，不依赖 UI）
internal/lyrics/      LRC / 逐字歌词解析与时间轴匹配（不依赖 mygo）
internal/aac/         纯 Go AAC 解码适配（Linux 不引入 GStreamer / FFmpeg，不依赖 mygo）
internal/speech/      播客字幕识别、模型下载与 sherpa-onnx 调度（不依赖 mygo）
internal/i18n/        界面国际化：以英文原文为键查表（zh_cn.go 为简体中文对照表，catalog_test.go 静态校验译文齐全；不依赖 mygo）
docs/                 调研、性能实测与功能设计文档
```

**依赖方向**：`main → internal/app`，`internal/app → {player, music, netease, qqmusic, local, lyrics, speech, i18n}`，`player → {music, lyrics}`，`{netease, qqmusic, local} → music`；`i18n` 与 `music` 不依赖其他项目包。除 `internal/app` 外，其余领域包**不得** import `mygo/ui`（`netease` / `qqmusic` / `music` / `lyrics` / `speech` / `i18n` 也不得 import `mygo`），确保它们可以脱离窗口独立测试。

## 常用命令

```sh
make check                                                # 本地全量自检（与 CI 核心检查一致）
go tool mygo dev                                          # 热重载开发运行
go tool mygo build                                        # 构建原生桌面包
CGO_ENABLED=0 go test -count=1 ./...                      # 全部测试（含 tools/ci 与无窗口 UI 测试）
go vet ./...                                              # Go 静态检查
go tool mygo vet .                                        # MyGo 1.0 保留式 UI 静态检查
go tool mygo migrate-ui .                                 # 检查仍待迁移的 pre-1.0 UI
go run ./tools/ci version                                 # 校验 mygo.json、CHANGELOG.md 与 tag 版本一致
./tools/gofmt --check .                                   # 与 CI 相同，格式有差异时退出失败
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...    # Windows amd64 交叉编译
GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build ./...    # Windows arm64 交叉编译
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...     # macOS arm64 交叉编译
GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build ./...     # macOS amd64 交叉编译
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...      # Linux amd64 交叉编译
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...      # Linux arm64 交叉编译
MM_FRAMES=/tmp/lite-frames go test -run <Test> ./internal/app   # 无窗口渲染界面截图（PNG）用于目检
```

格式化 Go 文件用 `./tools/gofmt -w <文件>`，新克隆可运行一次 `git config --local core.hooksPath .githooks` 开启提交前自动格式检查。

常规改动运行相关测试、`./tools/gofmt --check .`、`go vet ./...` 与 `go tool mygo vet .`；涉及共用组件、发布前或用户要求时再跑 `make check`（含 `go run ./tools/ci version`、`go mod verify`、全量测试与六平台交叉编译）。界面改动按默认窗口、默认字号导出 `MM_FRAMES` 截图并目检即可，不需要反复覆盖多种分辨率、DPI 或 100/125/150/200% 文本缩放矩阵；不要为 200% 文本、极端窄窗或单个控件新增脆弱断言。无头测试无法覆盖的真机行为须在交付说明中标明未验证。

## MyGo 使用约定

- **先查源码，不要凭印象写 API。** MyGo 更新很快，网上资料和旧记忆常常过时。以 module cache 中当前版本为准：
  `go doc github.com/egoist/mygo/ui <Name>`，或用 `go list -m -f '{{.Dir}}' github.com/egoist/mygo` 定位当前源码（`$MYGO/docs/`、`$MYGO/docs/ui/migration.md`、`$MYGO/examples/` 很全）。
- **保留模式（MyGo 1.0）**：窗口挂载时运行视图函数一次。可变的显示状态使用 `ui.Signal` / `ui.Store` / `ui.Memo` 绑定到控件，条件内容使用 `ui.Show` / `ui.Dynamic`，列表使用 `ui.For` / `ui.ForStore`。在事件回调或 `ui.Watch` apply 中更新状态，不在视图体、`Draw` 或 goroutine 中直接写 signal。
- **稳定身份**：列表、循环中创建的控件使用稳定的数据键（`ui.For` 的 key 或元素的 `.Key(id)`），否则焦点、动画、封面与滚动会串；需要操作元素时用 `.Ref(&el)`，不在应用状态中缓存 `*ui.Context`。
- **线程**：View、事件回调与信号写入都在主线程。阻塞或耗时操作（网络请求、音频流下载解码、本地扫描、封面磁盘缓存、语音转写、`mygo.Dialog.*`）放到后台 goroutine，结果用 `c.Post(func(){...})` 或 `win.Update(func(){...})` 回到主线程，并做好取消与代次隔离，丢弃迟到的旧响应。
- **时间与帧预算**：需要延迟执行时用 `c.After(d, fn)` 在窗口线程执行回调，不用 ticker 或 wall-clock 驱动 UI；动画基于时钟而非帧计数。测试用 `Tester.Advance` 推进虚拟时钟，**测试绝不 sleep**；空闲、暂停、无歌词或窗口失焦时保持零帧预算（`tt.FrameRequested() == false`）。
- **窗口外壳与材质**：隐藏标题栏（`TitleBarHidden`）+ 窗口材质（`Vibrancy` / `plugins/glass`）。顶部行用 `c.TitleBar()` 的 `Left` / `Right` / `Height` 让出系统窗口按钮安全区，并加 `DragWindow()`；`c.Vibrancy()` 为真时根背景透明，在透明玻璃与壁纸模式下保障文字与浮层的可读性对比度。
- **测试 UI**：用 `ui.NewTester(view, w, h)`，像用户一样 `Click` / `RightClick` / `Key` / `Drag`，断言状态与关键布局；MyGo 1.0 测试同时确保 `tt.Untracked()`、`tt.OwnedWrites()`、`tt.StaticEffects()` 无异常。新交互必须有 Tester 测试，但不要针对 200% 文本、极端窄窗或单个控件堆砌脆弱的像素/尺寸断言；无头测试无法覆盖的真机渲染、WASAPI 输出与系统交互须在交付说明中标明待实机验证。

## 设计语言

- **Arc 风格 2.0**：改造目标、参考边界、组件选择和分阶段验收统一见 [docs/arc-2.0.md](docs/arc-2.0.md)。当前基线是中性外壳、侧栏与独立工具栏、单张圆角内容纸面；页面只提供内容，不再各自维护页面级框架，播放栏与设置窗口沿用同一套主题表面、token 与控件密度。视觉默认值按该基线重新设计，不把保留旧外观作为阶段目标。保留原生 MyGo、音乐业务行为与用户明确设置的偏好；无法区分历史默认与主动选择时先制定迁移规则，不能直接覆盖。候选尺寸不当作 Arc 官方参数。
- **颜色只来自主题**：`internal/app/ui_kit.go`（`paletteFor`、`useAccent`）与 `c.Theme()` 是唯一的设计 token 入口，其他文件只用这些函数和主题字段，不写死颜色；图标统一走 `internal/app/icons.go`。
- **菜单、弹窗、Toast 与按钮只有一套样式**：
  - 所有文字按钮、下拉菜单、弹窗与 `appToastViewport` 保持统一视觉语言，按所在表面的深浅明暗自动取色，确保深浅主题、透明玻璃与壁纸模式下均清晰可读。
  - 弹窗背景使用压暗遮罩（scrim），不做全窗口实时背景模糊，避免弹窗内交互触发整屏重绘。
  - 交互反馈克制、就地：不堆砌“一切正常”的常驻状态横幅或多余说明框；校验错误在就地预留槽位以强调色展示并配合视口 Toast，不挤动布局跳动、不遮挡播放栏。
- 全局用户配置中的 Web 前端组件库（React、shadcn 等）**不适用**于本项目；其中通用原则（复用设计 token、覆盖各种状态、键盘可达、尊重 reduced-motion、完成后跑检查）仍然适用。

## 数据与文件

- **原子写盘**：设置、会话与登录状态写入走同目录临时文件 + 原子替换，失败保留旧文件；登录凭证文件保持 `0600` 权限。
- **兼容与不覆写**：配置与缓存结构演进时保持向后兼容，遇到无法解析或未知版本不得静默以空配置覆盖用户文件。
- **音源与本地文件安全**：严格区分平台账号收藏、本机收藏与只读喜欢列表；本地音乐目录扫描为只读操作，不得删除或改写用户音频文件。
- **性能与内存预算**：保持低启动占用与空闲内存回收（封面内存 + 磁盘压缩缓存分离、按需加载），播客字幕推理库与模型继续保持按需下载，不影响普通音乐播放启动与延迟。

## 代码规范

- **界面文字走 `i18n.T`**：调用处统一使用英文原文字符串字面量，新增文字时同步在 `internal/i18n/zh_cn.go` 补充简体中文译文，由 `internal/i18n/catalog_test.go` 静态检查齐全性；切语言的测试结束后还原默认语言。
- 注释风格沿用 MyGo：用完整句子解释“为什么”和不变量，不复述代码字面逻辑。
- 新依赖要克制：先查 Go 标准库和 MyGo 官方能力；引入前说明理由，且不得引入 cgo 依赖。
- 每个领域包的公开行为都要有单元测试；文件系统测试用 `t.TempDir()`，网络测试用 `httptest`。

## 分支与 PR 规范

- **新分支按改动内容命名**：例如 `feat/...`、`fix/...`、`docs/...`、`chore/...`，不添加无关工具前缀。
- **保护稳定与集成分支**：禁止直接向 `main` 或 `dev/2.0` 提交或推送功能改动。稳定版修复从 `origin/main` 派生并向 `main` 提 PR；用户指定的 Arc 2.0 改造从 `origin/dev/2.0` 派生独立功能分支，PR 目标为 `dev/2.0`，最终通过总 PR 将 `dev/2.0` 合入 `main`。`main` 仍是默认分支；同步流程见 [docs/arc-2.0.md](docs/arc-2.0.md)。
- **不自行合并 PR**：创建 PR 后等待人工审阅与 CI 通过，除非用户明确要求，否则不要自行合并 PR。
- **PR 与提交信息**：功能 PR 采用 squash 合并；`main` 同步到 `dev/2.0` 的专用 PR 使用 merge commit 保留祖先关系，避免重复同步相同提交。标题简洁清晰说明改了什么，正文说明修改原因、目标分支、验证命令与结果（涉及界面变动时附默认窗口的 `MM_FRAMES` 截图或简要说明，不要求分辨率/字号矩阵；关联 issue 使用 `Closes #123`）；提交信息清晰说明改动与原因，不附带无关的自动生成尾注。
- **提交前自检与红线**：开 PR 前跑通与改动相关的测试与构建，涉及 UI/共用组件时跑 `make check`；不得通过修改 CI 配置绕过检查。正常的视觉改造可以同步删除或放宽过时的边缘缩放、像素布局或单控件断言，但功能行为、键盘可达与数据安全断言仍需保留。

## 更新日志（CHANGELOG.md）编写规范

- 版本号与发布流程以 `RELEASING.md` 为准（SemVer，不跳号、不重写已发布 tag），`mygo.json`、`CHANGELOG.md` 与 Git tag 三处版本号保持一致。
- **CI 截取硬约束**：`.github/workflows/build.yml` 与 `tools/ci` 按 `## [X.Y.Z]` 到下一个 `## ` 自动校验并提取 GitHub Release 说明。每个版本必须以 `## [X.Y.Z] - YYYY-MM-DD` 开头，章节内小标题一律从 `###` 起步（如 `### Added`、`### Changed`、`### Fixed`），不得在版本节内插入其他 `## ` 标题；`## [Unreleased]` 可位于最前，第一条版本化标题必须等于 `mygo.json` 的 `version`。
- **发布门禁**：tag 流水线允许暂缺代码签名与更新密钥，但草稿会自动标注未签名/未公证/无自动更新清单；Apple 签名五项 Secrets 必须同时配置，部分配置直接失败，配齐后自动启用完整校验。流水线只创建 Draft Release，下载产物并完成真机冒烟后由维护者手动公开，不自行公开或合并 PR。
- 仅记录面向用户的实际变化与已验证范围，未在目标平台实机验证的能力须明确标出。

## TODO 维护规范

- **记录可追溯的工作**：新增事项须来自用户明确需求、Issue、已确认缺陷或已接受的设计计划，简述来源并附现有链接；AI 推测只能写为待评估，不能擅自变成承诺、优先级、版本号或截止日期。
- **条目可验收**：每个复选框描述一个可判断的结果与必要范围，避免“全面优化”“持续完善”等无退出条件的表述。部分完成时将已实现结果与剩余工作分开，不把已实现功能继续写成待开发。
- **完成必须有证据**：勾选 `[x]` 时附 PR、测试或验证记录及适用范围；要求合入的阶段必须实际合入后才完成。编译、自动测试、截图和真机验收分别陈述，未验证的平台、旧版本限制与缺少样本不得抹去。
- **TODO 保持简短**：当前任务放前，已完成事项压缩为一两句摘要或表格并链接证据。排查过程、日志、性能数字和历史方案放 `docs/`，不把 TODO 当更新日志或会话流水账。
- **详细规则只维护一份**：里程碑设计、阶段依赖和验收条件维护在对应设计文档，TODO 只保留进度与链接；遵循用户最新决定，不用历史默认值或旧截图冻结新的设计目标。
- **清理不改变结论**：合并重复项时保留未完成工作、用户反馈和验证限制；取消或延后事项注明决定依据，不静默删除。整理文档不代表重新验证实现，也不代表授权开始所有待办工作。

## 本地临时文件

- Windows 构建产物、探针、截图、监控日志和一次性 `.ps1` 脚本统一放在 `D:\tmp` 下（如 `D:\tmp\LiteBuild`、`D:\tmp\LiteProbe`），不要写到 `D:\` 根目录。

## 路线图（下一步）

Arc 2.0 为当前界面改造主线，阶段进度见 [docs/arc-2.0.md](docs/arc-2.0.md) 和 [TODO.md](TODO.md)；以下已有能力与平台验收继续保留。

1. **MyGo 1.0 保留式引擎**：`internal/app` 已迁移到 signal / `ui.Watch` / `ui.For` 并通过 `go tool mygo vet .`、Linux 全量测试与六平台交叉编译；待完成 Windows 实机验收与发布。
2. **官方自动更新**：后台检查、验签与下次启动生效的更新已实现并有单测；正式发版需要 `MYGO_UPDATER_PRIVATE_KEY`，待 Windows 实机验收完整更新流程。
3. **跨音源统一体验**：聚合搜索、统一收藏与混合歌单同步语义、播放/下载任务管理。
4. **长音频与多端完善**：播客进度/倍速/书签、多屏混合 DPI 桌面歌词与 macOS / Linux 实机验收。
