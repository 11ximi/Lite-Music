# Lite 2.0：Arc 风格改造

状态：已启动；基建 PR #23、阶段 1 PR #24、阶段 2 PR #25 与阶段 3 PR #26 待合入；阶段 1 至阶段 3 的实现、本地自动验证与截图视觉验收已完成，等待功能 PR 的 CI 与集成。阶段 4 前六批已完成实现、本地检查和截图验收，页面状态适配已收口；阶段 5 播放栏、播放页与桌面歌词三批已完成实现、本地/截图验收，待对应 PR 集成与 Windows 真机验收后整体判断阶段完成。本文是后续功能 PR 的共同依据，自动测试与截图不代表 Windows 真机验收。

## 开发基线与分支

`dev/2.0` 从 `main` 的 `f71bd13`（合并 PR [#22](https://github.com/11ximi/Lite-Music/pull/22)）建立，包含 MyGo 1.0 迁移、自动更新与跨平台 CI 修复。`main` 继续作为默认分支和稳定开发入口。

```text
main ── f71bd13 ──────────────────────────────── 最终整合 PR
           │                                         ▲
           └── dev/2.0 ◄── 功能 PR ── 功能 PR ───────┘
                     ▲                  ▲
              feat/arc-shell    feat/arc-navigation
```

- 2.0 工作从最新 `origin/dev/2.0` 派生 `feat/arc-*`、`fix/arc-*`、`chore/arc-*` 或 `docs/arc-*` 分支，通过 PR 合入 `dev/2.0`。每个 PR 只交付一个可审阅、可验证的完整阶段。
- `main` 和 `dev/2.0` 都启用必需检查：`Check and test`、`Package windows-amd64`、`Package darwin-arm64`，要求分支更新到目标分支最新状态；禁止强推和删除，管理员同样受保护。
- 功能 PR 按仓库约定 squash 合并；创建 PR 不代表授权代理自行合并。当前沿用 `main` 的 required reviews 数 `0`，GitHub 不强制另一名批准者；人工审阅仍是维护流程要求，不宣称已由平台强制。
- 稳定版修复仍通过 PR 合入 `main`，再从最新 `dev/2.0` 切 `chore/arc-sync-main-*`，将 `origin/main` 合入该同步分支并向 `dev/2.0` 提 PR。此类专用同步 PR 使用 merge commit 保留祖先关系，作为功能 PR squash 的例外；不重置或强推集成分支。
- `dev/2.0` 每次集成后也运行 CI，避免只有功能分支通过、集成结果没有验证。
- 完成阶段验收后，`dev/2.0` 通过单独总 PR 合入 `main`；不提前把未验收的阶段混入稳定分支。最终合并后冻结该集成分支，后续迭代从新的 `main` 建分支。

```sh
# 新功能
git fetch origin
git switch -c feat/arc-shell origin/dev/2.0
make check
git push -u origin feat/arc-shell
gh pr create --base dev/2.0 --head feat/arc-shell
```

“2.0”在本阶段是改造代号。当前包版本仍由 `mygo.json` 与 `CHANGELOG.md` 管理；本次不改版本、不打 tag。候选与正式版本在独立 Release Prep PR 中根据届时的公开版本和兼容性决定。开发分支产物通过 Actions Artifacts 验收；发版 tag 必须指向已合入 `main` 的提交，并遵循 [RELEASING.md](../RELEASING.md) 的草稿与人工验收流程。

## 参考与适用边界

| 来源 | 已核对内容 | Lite 的采用方式 |
| --- | --- | --- |
| [ArcMD AGENTS](https://github.com/Ciao1019/ArcMD/blob/9d3c05fe3e2cdb14027394f3de303c9f4ac604d3/AGENTS.md)，本机 `~/ArcMD` | 单一主题入口、主题外壳与内容纸面、侧栏秩序、菜单与浮层一致性、轻量反馈 | 采用结构、层级和工程方法；音乐体验使用 Lite 自身的信息架构 |
| `~/arc-windows-design/SKILL.md` 与 `references/`，token 包版本 `1.0.0` | Windows Arc-inspired 布局、语义 token、组件状态、材质回退、键盘/DPI/可访问性验收 | 以下数值作为 Lite 的候选设计基线；不是 Arc 官方参数 |
| `github.com/egoist/mygo v1.0.0-beta.13` 的 `docs/ui/` | 当前锁定的保留式组件、信号、窗口安全区与无头测试 | 实现前再查对应源码，不使用旧版本 API 印象 |

没有指定 Arc Windows 版本的对照截图，因此目标称为 **Arc-inspired**。ArcMD 中 macOS 的交通灯、Space、编辑器工具栏不能直接当作 Windows 音乐播放器规格。参考目录供本机研究；其他贡献者无需安装它们即可按本文开始实现。复用参考项目源码或资源前另查许可证。

## 产品方向

主要任务是快速找到音乐、开始并管理播放、阅读歌词，同时保留账号、音源与播放队列的真实状态。

布局采用主题外壳、左侧音源与导航、内嵌连续内容面板和可见的常驻播放控制。先完成不透明外壳与内容层级，再在已验证的平台启用材质和短动效。

首轮沿用本地、网易云、QQ 音乐的现有导航与能力；搜索、播放/暂停、切歌、音量、队列与设置保持可发现。低频操作进菜单，常用操作不依赖悬停、右键或快捷键才能找到。

本轮不为模仿浏览器额外引入 Space 数据模型、浏览器标签、自动归档、跨音源收藏语义或分屏播放。命令面板、自定义工作区、自动隐藏侧栏等独立能力需先形成产品提案，不能附带进入换肤 PR。

## 视觉默认值与兼容性

**保留业务行为与用户配置兼容性，视觉默认值按 Arc 目标重新设计。** 先确定主题外壳、侧栏、内容面板和播放控制的整体关系，再定义语义 token；旧值用于分析现状，不作为新设计必须沿用的约束。

首个视觉 PR 就启用经过评审的新基础配色、间距、圆角与文字层级，并在代表性页面和共享组件中验证。可以在同一 PR 内先集中变量再改变数值，但不把“保持旧外观”的机械整理作为独立阶段的交付目标。按完整区域迁移，未迁移页面可暂用兼容映射，每项映射说明对应页面与移除阶段，最终统一新视觉体系。

兼容性按实际用户意图区分：

- 播放状态、队列、音源能力、账号与用户文件安全保持既有语义，视觉改造不得隐式改变这些行为。
- 用户明确选择的壁纸、明暗模式、字号等偏好应保留；尚未设置的项目采用新默认值。
- 如果旧配置没有记录某个值来自用户选择还是历史默认值，不得仅凭“恰好等于旧默认值”就覆盖；先在对应功能 PR 中明确迁移规则，必要时兼容读取并增加验证。
- 旧截图用来核对功能、状态和数据是否遗漏；外观验收以 Arc 目标、可读性和实际可用性为准，不要求与旧界面像素一致。

## 视觉与技术基准

| 项目 | 候选规则与项目适配 |
| --- | --- |
| 四层结构 | 系统窗口边界 → 主题外壳/侧栏 → 主内容面板 → 临时浮层；内容列表保持连续表面 |
| 尺寸 | 主窗 `1180×780` / `880×580`、设置 `780×640` / `640×420` 继续作为回归验收尺寸；新设计的默认窗口尺寸可经评审调整，但不以扩大窗口掩盖布局问题，也不机械套用参考包的 `800×560` |
| 间距与圆角 | 外壳边距/面板间隔候选 `8 DIP`，内容/浮层圆角候选 `14 DIP`，控件圆角候选 `8 DIP`，按主题 token 集中管理 |
| 侧栏 | 候选宽度 `240 DIP`；调宽/折叠作为独立交互候选，实施前单独评审，不能随导航换皮默认加入。若采用，范围参考 `200–320 DIP`，校验最小内容宽度、持久化与键盘恢复 |
| 排版与密度 | 正文候选 `14`、页面标题 `20`、辅助文字 `12`；标准/紧凑行候选 `36/30 DIP`。列表密度和字体回退独立验证，中文与长曲名不能裁切 |
| 颜色 | `internal/app/ui_kit.go` 继续作为 token 入口；区分 shell、content、raised、text、selected、focus、status。外壳配色不强制把播放器品牌改成紫色；错误使用项目的高对比 `p.accent` 与明确文字，不能跟随装饰色任意漂移 |
| 状态 | hover、pressed、selected 与 focus-visible 分开；触及的控件必须有可见键盘焦点。loading/empty/error 位置稳定，失败保留输入和重试入口，页面/分页错误不再使用 `p.muted` |
| 材质 | 稳定不透明内容面板；只让外壳按真实材质状态透明，系统透明关闭/材质不可用时回退实色。现有壁纸、玻璃偏好须保持兼容 |
| 动效 | 按状态与局部因果添加，可中断，遵守 reduced-motion；不以换皮为由增加持续动画、全屏模糊或全列表入场重建 |
| 系统集成 | 保留 MyGo 隐藏标题栏下的系统按钮与安全区、DragWindow、托盘、媒体键、快捷键、桌面歌词；Windows 系统行为以实机为准 |

外壳阶段必须验证最小窗播放栏宽度预算：候选尺寸下内容区约为 `880−16−240−8 = 616 DIP`，当前播放栏三段及内边距约需 `670 DIP`（`ui_player.go`）。实现前选择让播放栏使用完整窗口宽度或让其控制段合理收缩，并以截图与键盘路径确认播放/切歌/进度/队列仍可用；不能只缩内容区后宣称外壳完成。

页面改造同时集中既有 `40 DIP` 页边距、`30 DIP` 通用标题与详情封面尺寸；窄窗以候选 `16 DIP` 页边距和可收缩封面验收，避免把大幅页头挤进最小窗。

视觉改造优先留在 `internal/app` 与必要的显示配置中。`player`、音源、歌词解析等领域逻辑按既有接口工作；必须改变契约或迁移数据时单独提案并增加回归覆盖。新状态仍通过 signal/store/watch 驱动，列表采用稳定键，不缓存 `*ui.Context`，不在建树/Draw 中写 signal。

## 组件核对起点

以下是已核对 beta.13 文档后的候选，不是允许绕过功能 PR 中的 API 核实。

| 需要 | 当前组件/候选 | 裁决与待验证项 |
| --- | --- | --- |
| 外壳、内容面板 | MyGo `Box`/`Row`/`Column` + `style`，现有 `ui_main.go` | 属于结构组合；不引入 Web/CSS 组件库 |
| 可调侧栏 | `ui.Split`、`.Limits`、`.Collapsed`、`.Reset` | 文档已确认拖动、键盘分隔条和收起时焦点处理；避免自写拖拽分隔器 |
| 音源与导航 | 现有 `sourceSwitcher` / sidebar；`ui.Sidebar` 候选 | Sidebar 暴露 tree 语义；只有符合真实分组语义时采用，不能为了外观把普通导航伪装成文件树 |
| 歌曲与队列 | 现有 `ui.List`，需要列能力时再核对 `ui.Table` | 保留虚拟化、行菜单、当前曲目与稳定身份；不为每行添加模糊或独立卡片 |
| 搜索与选择 | 现有搜索/建议、原生 `SearchField` / `SelectBase` | 保留中文 IME、能力限制、取消与迟到结果隔离；统一外观不重写搜索协议 |
| 菜单/弹窗/提示 | 现有共享封装与 MyGo menu / dialog / toast | 核对框架焦点、Esc、菜单键盘与无障碍后统一；不复制每页一套控件 |
| 播放控制与歌词 | 现有 player bar、歌词视图和主题函数 | 保留播放器语义与自绘必要部分；窗口外的音频、媒体键与歌词钩子单独实机验收 |

## 分阶段 PR

| 阶段 | 建议分支 | 最小交付与退出条件 |
| --- | --- | --- |
| 0 开发基建 | `chore/arc-2.0-foundation` | 分支保护、PR 目标、CI 触发、本文与规则同步；不修改界面 |
| 1 Arc 视觉基线与 token | `feat/arc-theme-tokens` | 从 Arc 目标建立语义 token，在共享主题与代表性页面/组件中启用新基础配色、间距、圆角和文字层级；覆盖浅深主题、回归窗口及错误态，保留业务与用户偏好，明确未迁移区域的临时兼容映射，不混入无关领域重构 |
| 2 窗口外壳 | `feat/arc-shell` | 主题外壳、单层内嵌内容、安全区及最小窗播放栏宽度适配；验证拖动/最大化与材质关闭，不能只改圆角颜色 |
| 3 侧栏与导航 | `feat/arc-navigation` | 现有音源切换与导航分组、可见焦点；切源不改收藏/只读能力，回退前进及滚动上下文正确。调宽/折叠按独立提案拆 PR |
| 4 浏览与详情 | `feat/arc-library`，按页面拆 PR | 首页、搜索、歌单/专辑/歌手/播客的统一标题与连续列表；覆盖无权限、空态、失败和长列表 |
| 5 播放体验 | `feat/arc-player`，按面板拆 PR | 播放栏、播放页、歌词与队列的层级和样式；保留播放不中断、定位、音量及待播管理 |
| 6 设置与浮层 | `feat/arc-settings`，按组件拆 PR | 设置、登录、菜单、弹窗、Toast 统一；最小设置窗口内错误和关键操作可见，焦点返回正确 |
| 7 平台与收尾 | `fix/arc-platform-*` | 材质、短动效、可访问性与性能验收，Windows 真机冒烟；修复后总 PR 回 `main` |

阶段 1 是首个实际 UI 功能 PR，必须形成可见的新设计基线；变量集中本身不等于完成 Arc 改造。后续按完整区域逐步迁移，每次开始前说明本次范围、依赖阶段和核心路径，由产品经理预审；截图验收结束前不得把阶段标记完成。

## 阶段 1 实施记录

实现 PR：[#24](https://github.com/11ximi/Lite-Music/pull/24)，分支 `feat/arc-theme-tokens`；携带尚未合并的基建 PR [#23](https://github.com/11ximi/Lite-Music/pull/23) 作为依赖，目标分支仍为 `dev/2.0`。

- 新默认值：暖玫瑰灰外壳、中性纸面与暖红操作色，框架控件、设置卡片、分段、音量浮层与 Toast 共用 `ui_kit.go` 的颜色；正文改用系统界面字体。歌词舞台和桌面歌词保留独立注册的 `0xProto Nerd Font`，不改播放/音源逻辑或用户配置。
- 几何基线：代表性首页/歌单使用标准/窄窗 `24/16 DIP` 有效页边距、`22/600` 页标题、`16/600` 分区标题、`176/144 DIP` 歌单封面、`14/8 DIP` 面板/控件圆角；骨架同步。现有播放栏缩小间距与中央最小宽度，窗口和侧栏尺寸不变。
- 状态：导航显式区分选中和焦点，整页/分页错误使用强调色；壁纸错误占据预留的两行槽位，不推动下方控件或重建整张设置卡片。高对比度强化次级文字与边界，主题更新不写回用户偏好。

临时兼容映射及迁移范围：

| 旧入口 | 当前含义 | 后续处理 |
| --- | --- | --- |
| `palette.bg` / `sidebar` | 内容纸面 / 外壳底色；仍接入原有壁纸与透明度逻辑 | 阶段 2 统一外壳与不透明内嵌内容的归属；阶段 4 完成其余页面适配 |
| `text` / `muted` / `faint` | 主文字 / 次级文字；时长等有效信息不使用低对比度灰 | 阶段 4–6 按页面/控制用途消费语义角色 |
| `hairline` / `controlBorder` | 装饰分隔 / 识别控件的边界 | 阶段 4–6 清理局部控件的历史覆盖 |
| `popoverColors` | 音量和菜单沿用的接口，已统一使用 raised、controlBorder 与主题文字色 | 阶段 6 完成其余浮层整合；不再保留独立硬编码调色板 |
| 其余播放页、详情页的旧几何 | 颜色随新主题更新，局部布局尚未整体迁移 | 阶段 4–6 按完整区域迁移，不能把本次验收当作后续阶段已完成 |

验证记录：新增 `TestArc*` 覆盖主题对比度、主题/高对比切换与偏好保留、最小播放栏和键盘静音、壁纸错误不挤布局，连续 `-count=5` 通过；独立 `make check`（全量测试、Go/MyGo vet、六平台编译）及 actionlint 通过。首次并行验证遇到 `TestArtCacheSharesCoverAcrossSizes: nothing was posted` 的 2 秒等待失败，随后单独 `-count=3` 与全量复核通过，未放宽测试。

截图由 `MM_FRAMES=/tmp/lite-arc-stage1/after go test -run '^TestArcThemeFrames$' ./internal/app` 生成，改造前同场景保存在 `/tmp/lite-arc-stage1/before`。产品经理逐张检查 22 张阶段截图与 4 张 Toast 后，给出“验收通过，适用于阶段 1 的截图视觉范围”。可另运行 `TestWallpaperFrames`、`TestVolumePopoverFrames`、`TestShortcutFrames` 检查共享主题的既有场景。

限制：Windows 材质、DPI、中文字体回退与系统可访问性仍待真机；最小窗定位浮钮接近时长是旧基线已有问题，后续浏览/播放区域改造处理。此记录不代表完整 Arc 外壳、侧栏重组或阶段 2–7 完成，也不代表已经合入集成分支。

## 阶段 2 实施记录

实现 PR：[#25](https://github.com/11ximi/Lite-Music/pull/25)，目标 `dev/2.0`；分支 `feat/arc-shell`，携带尚未合并的基建 PR [#23](https://github.com/11ximi/Lite-Music/pull/23) 与阶段 1 PR [#24](https://github.com/11ximi/Lite-Music/pull/24) 作为依赖。

- 外壳与纸面：`ui_shell.go` 将外缘、侧栏、间隙统一为同一外壳表面（外缘/间隙 `8 DIP`，侧栏保持 `232 DIP`）；主内容为单层 `14 DIP` 圆角、`1 DIP` 细边框的不透明纸面，页头与播放栏都位于面板内。`palette.paper()` 固定内容纸面 `A=255`，圆角外露出外壳。
- 安全区与材质：按当前 `TitleBar.Height/Bottom/Left/Right` 在窗口坐标动态避让，不新增全宽标题栏，全屏零安全区自动撤销；空白页头保留拖动区域。材质不透明度只作用于外壳，壁纸仅在外壳与间隙显示并通过主题染色保持次级文字可读；`ReduceTransparency` / `HighContrast` 回退实色且不写回用户材质配置。
- 最小窗与反馈：播放栏中央最小宽度降至 `260 DIP`，两处时钟使用 `52 DIP` 槽位并单行不收缩，修复 `1000:00` 折行；`260` 宽下进度条仍高于最小预算并保留键盘操作。Toast 按内容面板居中、避开播放栏；浮层不被面板圆角裁切；材质/主题切换与缩放不重置播放、队列和滚动。
- 回归范围：新增 `TestArcShell*` 覆盖动态 `TitleBar` 与拖动、Windows 全部播放入口、长音频与键盘进度/音量、Toast 对齐、材质/高对比回退、圆角与空闲帧预算、高反差壁纸对比度、缩放后的封面动画起点；重写 `glass_test.go` / `material_test.go` 为双向像素隔离检查，确认外壳响应材质而内容纸面不变。

验证记录：阶段 2 新增/相关 UI 测试连续 `-count=5` 通过；独立 `make check`（全量测试、Go/MyGo vet、六平台交叉编译）通过。截图由 `MM_FRAMES=/tmp/lite-arc-stage2/after go test -run '^TestArcShellFrames$' ./internal/app` 生成，共 42 张，前状态对照在 `/tmp/lite-arc-stage2/before` 与已验收阶段 1 截图 `/tmp/lite-arc-stage1/after`。产品经理首轮检查发现最小窗与宽窗的 `1000:00` 折为两行；修复并补强宽度/像素断言后复验五张关键截图，明确“阶段 2 截图视觉验收通过”。

限制：Windows 真机材质、DPI、中文字体回退与系统交互仍待验证；本阶段不包含阶段 3–6 的侧栏、页面与播放体验重组。最小窗定位浮钮遮挡当前行时长仍是既有基线问题，留给阶段 4；播放页剩余时长标签对比度留给阶段 5。此记录不代表阶段 2 已合入集成或后续阶段完成。

## 阶段 3 实施记录

实现 PR：[#26](https://github.com/11ximi/Lite-Music/pull/26)，目标 `dev/2.0`；分支 `feat/arc-navigation`，携带尚未合并的基建 PR [#23](https://github.com/11ximi/Lite-Music/pull/23)、阶段 1 PR [#24](https://github.com/11ximi/Lite-Music/pull/24) 与阶段 2 PR [#25](https://github.com/11ximi/Lite-Music/pull/25) 作为依赖。

- 音源切换器：仅多音源时显示，高 `36 DIP`、填满侧栏内宽 `204 DIP`、水平 `10 DIP`、间距 `8 DIP`、圆角 `8 DIP`；名称 `13.5/600`、`p.text`、单行省略，文本子节点使用 `TooltipTruncated`，触发器向无障碍描述当前源名。沿用 `SelectBase`，键盘确认/取消后焦点回触发器；切源时保持触发器身份，选择当前源不写历史、不重置滚动。
- 导航与分组：保留一个主导航组与音源自带 `Navigation` 顺序、能力过滤，不新增 Discover/Library 或“导航/播放列表”总标题，也不改造成树；侧栏滚动区暴露 `RoleNavigation`。导航行 `36` 高、`padding 10`、`gap 10`、图标 `17 DIP`；歌单行 `34` 高、`22 DIP` 封面；账号行 `40` 高。所有行名称单行省略，选中态统一 `p.selected`，导航图标 `p.accent`、文字 `p.text`，并通过 `AccessSelected` 暴露状态；文本子节点提供截断 Tooltip，完整无障碍名称由 `Label` 读取。
- 焦点与分区：删除歌单行与账号行的 `FocusRing(false)`，统一主题 `2 DIP` 焦点环；焦点可与选中底色并存。维持已有“自建歌单 / 收藏歌单”标题与折叠语义，组前间距 `16 DIP`、标题行 `26 DIP`、标题 `12/600`、`p.muted`、标题下间距 `6 DIP`；账号区与滚动区总间隔 `8 DIP`。折叠仅重建歌单行，标题按钮保留焦点；创建按钮 `26×26` 焦点环不被滚动区裁切。
- 历史与上下文：`historyEntry` 为每次访问保存独立的 `pageScroll` / `trackListScroll` 状态指针；普通新导航分配新状态从顶部开始并清空前进历史，后退/前进复用对应访问状态并恢复虚拟列表行位置。同源切页与后退保留 `navScroll`，实际换源（含跨源后退）重置侧栏到顶部；异步内容加载完成后由框架重绑恢复，列表缩短时夹到有效范围，迟到内容不改写当前页面滚动。关闭播放页仍优先于后退且不改底层上下文；切源保留账号、收藏、固定歌单只读属性、当前播放与队列，只读源不获得写入入口。

验证记录：新增 `internal/app/arc_navigation_test.go` 覆盖切换器几何与焦点返回、确认/取消/选择当前源、Tab 与 Enter 路径、选中+焦点同时存在及焦点环像素、折叠焦点保留、创建按钮与账号键盘路径、中英文长标签省略与无障碍名、同一路由多次访问的独立滚动、跨源后退与原库能力/队列恢复、导航侧栏重置、只读测试源写接口计数为 0、QQ 只读“喜欢”与导航顺序、异步内容恢复与短列表夹取、迟到内容不影响新页。阶段 3 UI 测试连续 `-count=5` 通过；独立 `make check`（全量测试、`go vet`、`go tool mygo vet`、六平台交叉编译）通过。

截图由 `MM_FRAMES=/tmp/lite-arc-stage3/after go test -run '^TestArcNavigationFrames$' ./internal/app` 生成，共 25 张；前状态对照在 `/tmp/lite-arc-stage2/after`。产品经理首轮确认 19 张无视觉缺陷，要求补齐歌单选中/选中聚焦与创建按钮焦点证据；补充 `nav-selected-playlist-*`、`nav-focus-selected-playlist-*`、`nav-focus-new-playlist-*` 六张与对应 `Selected`/像素断言并复验后，明确“阶段 3 截图视觉验收通过”。焦点 Tooltip 已移至文本子节点，键盘焦点不弹瞬时浮层，鼠标悬停截断文本仍由 `TooltipTruncated` 显示完整名称；该悬停行为未现场操作验证。

限制：Windows 真机 DPI、中文字体回退、可访问性朗读与系统焦点仍待验证；鼠标悬停 Tooltip 仅依赖 MyGo 组件并有截图/无障碍检查，未做真实指针悬停测试。本阶段不包含侧栏调宽/折叠提案、页面或播放页重组；切源弹层最大宽 `sidebarWidth+60` 与歌单 3 DIP 文本偏移保持现状。此记录不代表阶段 3 已合入集成或后续阶段完成。

## 阶段 4 首批实施记录

实现 PR：[#27](https://github.com/11ximi/Lite-Music/pull/27)。本批范围为共享页头、详情页与列表可用性，分支 `feat/arc-library`，目标 `dev/2.0`；依赖尚未合并的 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#26](https://github.com/11ximi/Lite-Music/pull/26)。首页推荐结构、大集合卡片虚拟化及其余页面状态继续按页面拆后续 PR，阶段 4 不据此标记完成。

- 共享详情：`ui_library.go` 为歌单、专辑、歌手、播客、喜欢和推荐分区统一 `176/144 DIP` 封面、`20 DIP` 间距、`22/600` 两行标题和 `24 DIP` 页头后间距；歌手保留圆形，其他封面圆角 `14 DIP`。副信息 `13`、描述 `12.5` 最多两行，文本子节点提供截断 Tooltip 与完整无障碍名。喜欢封面采用主题色。
- 动作与文本：详情文字的显式 DIP 字号通过 `libraryTextSize` 跟随系统文本缩放；测试确认 150% 下标题实际增高，覆盖 125%/150%/200% 截图。动作保留原有能力与顺序，整颗按钮不收缩并可折行；宽度不足时移到页头全宽。空歌单显示说明并禁用播放/随机播放，保持当前队列；权限待确认沿用禁用行为。
- 对齐与焦点：卡片页有效边距统一 `24/16 DIP`，消除搜索切换类型时的 `12 DIP` 横移并对齐播客详情；移除收藏/已购专辑的重复补偿。共享卡片与播客行恢复主题焦点，长文本在文本节点显示截断提示，播客时长使用单行、不收缩的 `52 DIP` 槽位。
- 定位与骨架：删除列表右下悬浮定位按钮，歌曲与浏览列表在播放栏上方统一预留 `36 DIP` 工具槽，仅匹配同源当前曲目时显示 `32 DIP` 图标文字按钮。入口在列表视口外，滚动后始终可见且不遮挡行时长；点击只滚动当前列表，焦点、路由、队列与播放不变。骨架采用同一可用高度与裁切边界，工具槽保持空白，不透到播放栏后方。

组件核对基于锁定的 MyGo `v1.0.0-beta.13`：媒体页头以 Row/Column/Text 组合结构；动作沿用 ButtonBase，采用 Wrap 而非会收起动作的 Toolbar 溢出菜单；列表保留官方 `ui.List` 虚拟化与 `TrackScroll`，卡片页沿用 ScrollView，搜索类型沿用 Segmented，截断反馈沿用 TooltipTruncated。未引入新依赖或复制输入、菜单、滚动处理。

验证：`TestArcLibrary*` 覆盖六类封面几何、真实文本放大、长标题/完整动作、五类搜索对齐、骨架与实页封面一致、骨架底部像素隔离、定位工具槽及上下焦点环、定位不改变播放/焦点、空歌单不清队列、千行虚拟列表与卡片焦点。新增 UI 测试连续 `-count=5` 通过；`make check`（全量测试、Go/MyGo vet、六平台纯 Go 编译）通过，日志 `/tmp/lite-arc-stage4/make-check-final.log`，退出码为 0。

截图：`MM_FRAMES=/tmp/lite-arc-stage4/after CGO_ENABLED=0 go test -run '^TestArcLibraryFrames$' ./internal/app` 生成 `library-*.png` 共 70 张，另导出原有 Catalog/ArcTheme/Skeleton 回归图。相同矩阵前图在 `/tmp/lite-arc-stage4/before`，基于阶段 3 提交 `4dfb75a` 的隔离工作树生成。产品经理首轮检查 70 张，要求修复四张骨架图底部越界；修复并增加浅深主题、歌单/歌手两类的底部逐像素隔离断言后，产品经理复看四张骨架图与对应实页，明确“阶段4首批截图视觉验收通过”。

限制：本批仅完成阶段 4 的首批范围；Windows DPI、中文字体回退、系统焦点、真实悬停和朗读仍待实机验证，PNG 与交叉编译不代替实机。未改版本号或创建 tag。

## 阶段 4 第二批实施记录

实现 PR：[#28](https://github.com/11ximi/Lite-Music/pull/28)（分支 `feat/arc-home`，目标 `dev/2.0`，基于批次依赖 [#27](https://github.com/11ximi/Lite-Music/pull/27)）。本批范围为首页推荐卡与默认首页集合，仍不标记阶段 4 完成；其余集合卡片页、列表分页与页面状态继续按批处理。

- 推荐卡：`ui_daily.go` 改用 `p.raised` 单一表面、`p.hairline` 细边和 `14 DIP` 圆角；封面在可用宽 `620 DIP` 起采用 `112`，否则 `88 DIP`，内边距同时取 `20/16 DIP`。标题基础 `16/600` 两行、摘要 `13` `p.muted` 两行，显式字号经 `libraryTextSize` 跟随文本缩放；删除渐变、模糊图、巨日期、唱片叠放、滑出、反光、沟槽和持续旋转。保留卡片打开原分区/MorePage、独立播放/暂停/恢复、登录入口、宽窗三首推荐曲目及原有曲目菜单。
- 响应式与动作：`homeFeatureGeometry` 在可用宽 `1040 DIP` 起显示三首曲目；文本列不足 `320×TextScale` 时整个动作区移到封面/文字行下方，右侧 `236×TextScale` 曲目列无法与 `320×TextScale` 文本共存时整列移到下方。动作按钮不收缩、最小高 `36 DIP`，整颗按钮可折行，播放按钮按最长状态标签预留宽度；`Play` 使用 `accent/onAccent`，登录使用主题次级表面与识别边框。
- 无障碍与状态：整卡打开按钮改为与动作、曲目并列的背景兄弟控件，内容列 `PassThrough` 而不嵌套交互控件，避免 MyGo ButtonBase 将内部动作从无障碍树中隐藏。卡片、播放、登录与曲目各有独立可见主题焦点和 `AccessSelected` 状态；当前曲目使用 `p.selected`、`p.accent` 标题/播放标记。不可播曲目保留 `Disabled` 语义，使用 `style.Disabled(Opacity 1)`、`p.accent` 原因文字与 `Tooltip` 描述，不靠灰化文字表达错误；全部不可播时推荐播放按钮同样禁用并显示原因。
- 默认首页与虚拟列表：`ui_home.go` 用轻量 `homeRow` 描述问候、最近播放最多 8 首、自建→收藏歌单及按列分组的卡片行，复用 `ui.List` 只在视口构建卡片；不把 `GridView` 或第二层滚动容器嵌进页面。默认首页始终保留 `36 DIP` 空工具槽，不显示定位按钮；自定义首页仍保持 `browseRows` 定位行为。列数与有效页边距由 `ui.NewMemo` 驱动，`homeRowKey` 以分组与歌单身份稳定标识；普通未重分列历史沿用每次访问独立的 `ScrollState` 像素位置。
- 骨架：`homeSkeleton` 在 `listSurface` 内保留真实问候，默认首页给出最近 5 行歌曲和歌单卡占位，自定义首页按新推荐卡几何绘制封面/标题/摘要/动作/曲目列及下一分区与歌单占位；底部裁切在工具槽与播放栏上方。

组件核对基于锁定的 MyGo `v1.0.0-beta.13`：推荐卡用 Box/Column/Row/Text 与 ButtonBase 兄弟层，列表复用官方 `ui.List` 的分行动态绑定与 `TrackScroll`，未新增依赖或复制滚动处理。`state.ScrollTo`/`TrackScroll` 的公开行内偏移只提供像素 Y；重分列时本批把原首个可见歌单行重新对齐到视口顶部，保留歌单身份但会丢失该行被裁掉的部分纵向偏移（≤一行高度），测试以行距为容差，待 MyGo 公开行内偏移后收口。

验证：新增 `internal/app/arc_home_test.go` 共 7 个 `TestArcHome*`，覆盖三宽度×三缩放推荐卡几何与 `p.raised` 像素、文本缩放增高、动作/曲目断点、键盘播放不导航、登录、曲目当前 `Selected`、不可播 `Disabled`+Description、只读源写 API 为 0、布局/主题/缩放/焦点不改队列、1000 个歌单视口构建与顺序/末项身份/工具栏边界、重分列身份锚点与返回、暂停/悬停/焦点零装饰帧及骨架。`TestArcHome*` 连续 `-count=5` 通过；`make check` 通过（格式、版本、模块、Go/MyGo vet、全量 `CGO_ENABLED=0` 测试与六平台交叉编译），日志 `/tmp/lite-arc-home-make-check.log`，退出码 0。

截图：`MM_FRAMES=/tmp/lite-arc-home-try go test -run '^TestArcHomeFrames$' ./internal/app` 生成 46 张，覆盖 `880×580/1180×780/1500×900`、浅深主题、125%/150%/200% 长中英文、卡片/播放/曲目/末歌单焦点、不可播、默认首页 top/scroll/bottom、推荐/默认骨架、失败与空态。相同数据与矩阵前图在 `/tmp/lite-arc-home-before`，由提交 `0f111c8` 的隔离工作树导出。产品经理逐张检查前后图后结论：“阶段4第二批截图视觉验收通过”，无阻塞；记录的非阻塞观察为宽窗三曲目左侧留白较大、功能骨架歌单段落间距比实页偏大 25–30px，留待后续整体对齐。

限制：重分列/返回锚点仅保留原首个可见歌单行身份与行距内位置，不能保留行内被裁切的精确纵向偏移；Windows 真机 DPI、中文字体回退、系统焦点与真实滚动条行为仍待验证，无头 PNG 与交叉编译不代替实机。阶段 4 后续集合页面仍待继续分批，未改版本号或创建 tag。

## 阶段 4 第三批实施记录

实现 PR：[#29](https://github.com/11ximi/Lite-Music/pull/29)（分支 `feat/arc-collections`，目标 `dev/2.0`，基于 [#28](https://github.com/11ximi/Lite-Music/pull/28)）。本批覆盖搜索的歌手/专辑/歌单/播客结果、收藏/已购专辑、歌手专辑标签、订阅播客与电台集合；阶段 4 仍不整体标记完成，剩余页面状态适配与集成验收继续按计划处理。

- 共享集合视口：`ui_collections.go` 使用官方 `ui.List`、`ui.NewMemo` 和 `TrackScroll`，将页头、网格卡片行、单列节目行和页脚拆为虚拟行；千项集合仅构建视口及预取范围，保留歌曲搜索的原虚拟列表、导航、账号与只读能力、播放/队列行为。集合页不预留定位工具槽，底部为播放栏和内容尾部留白；左右有效边距 `24/16 DIP`，列宽下限为歌手 `132`、专辑/歌单/电台 `156`、订阅播客 `150 DIP`，列间距 `20`、非末卡片行间距 `28 DIP`，末行不足列时保持原列宽并靠左对齐。
- 分页与反馈：复用 `pageFoot` 的下一页条件、`Loading…`、强调色错误与 Retry，页脚高 `56 DIP`，末页保留空行；空态合并进该固定槽位。首载与分页沿用原 offset、去重、缓存和迟到响应隔离；已购刷新仍清空旧记录并使用 generation。用户滚离底部后抵达的分页错误只额外显示一次主题错误 Toast，重试入口保留在页脚；可见页脚错误、首载失败和清空后刷新失败不增加重复 Toast。通知去重记录存在 `paged` 中，随分页缓存一起释放。
- 骨架与边界：搜索非歌曲类型按实际圆形歌手/方形卡片/单列节目绘制骨架；收藏与已购在空集合、未 loaded 且 loading 时补齐骨架，已有数据的分页只显示页脚加载文案。订阅播客与电台沿用真实页头和骨架反馈。骨架与实页共享列数及有效边距，裁切在播放栏上缘；减少动态效果下骨架保持静止。
- 电台横幅：改为 `p.raised`、`p.hairline`、`14 DIP` 圆角、`20/16 DIP` 内边距和自然高度，移除硬编码深色、渐变、固定高度、大阴影与封面旋转/弹跳。封面 `176/144 DIP`，下一张封面仅静态偏移 `8 DIP`；文字随系统文本缩放，主动作使用 `accent/onAccent`，缓冲用次级文字、错误用强调色。保留开始收听/调频中、播放/暂停、下一首、喜欢、账号引导，以及少量电台切换和多电台网格。播放器测试夹具增加 `Buffer` / `Fail` 用于独立生成缓冲/失败状态，不触发真实音频输出。
- 历史与缩放：网格列数动态绑定，重分列按原首个可见项目行重新对齐，沿用第二批允许的行内偏移限制；歌手 Songs/Albums 切换显式回顶部，保留标签与缓存。分页追加保持可见项目位置，普通未重分列历史有实际卡片 Y 坐标恢复断言；虚拟列表估计总高度变化时 `ScrollState.Y` 数值可能变化，验收按屏幕中的项目位置判断。

组件核对：基于 MyGo `v1.0.0-beta.13`，多种高度的页头、网格与页脚需要共用一个滚动视口，采用已有 `ui.List` 分行能力；`GridView` 的固定单元高度不适合本批混合内容，也未嵌套到 ScrollView。沿用 ButtonBase、Segmented、Tooltip 与既有卡片/菜单组件；迁移后移除已无调用者的 `scrollPage`、`albumGrid` 和旧集合骨架分支，未新增依赖、放宽既有测试或更改 CI。

验证：`TestArcCollections*` 与 `TestArcRadioBanner*` 连续 `-count=5` 通过；覆盖九种集合、`1180/880` 两宽、各 1000 项的按视口构建与首末项可达/点击身份、共享左边距、行间距/末行/焦点、分页不重入/失败保留/原 offset 重试/离屏 Toast/追加位置、重分列与历史、空态、歌手切标签回顶、骨架几何与底部逐像素隔离、减少动态效果与空闲帧预算，以及电台主题表面、200% 文本、控制入口和只读隔离。补充的普通历史位置测试亦连续 `-count=5` 通过。最终 `make check` 通过，包含全量纯 Go 测试、Go/MyGo vet 和六平台编译；日志 `/tmp/lite-arc-collections-make-check.log`，退出码记录 `/tmp/lite-arc-collections-make-check.exit` 为 `0`。

Windows 原生自动验证：首轮 CI 的 Windows amd64 在电台背景像素断言失败（[日志](https://github.com/11ximi/Lite-Music/actions/runs/50247208599/job/154974343627)），原采样位置落在 200% 文本布局中的播放按钮上。本机 Windows 测试程序复现后，在断言前滚动展示自然高度横幅，保留背景颜色和文字/控件边界断言；修复后 Windows 原生 `internal/app` 全量测试与新增集合测试 `-count=5` 均通过。Windows 测试程序位于 `D:\tmp\LiteArcCollections\collections-after.test.exe`，全量日志 `/tmp/lite-arc-collections-windows-test.log`。这是原生无窗口自动测试，不代表交互界面、DPI 或音频输出已实机验收。

截图：`MM_FRAMES=/tmp/lite-arc-collections-after CGO_ENABLED=0 go test -run '^TestArcCollectionsFrames$' ./internal/app` 生成 123 张，覆盖浅深主题、两种主窗尺寸、长中英文、200% 文本、正常/加载/空/失败/分页错误/Retry 焦点、长集合顶部/中部/末项焦点、电台少量/多台/播放/暂停/缓冲/错误。相同矩阵前图在 `/tmp/lite-arc-collections-before`，由提交 `db900a3` 的隔离工作树及临时截图夹具生成。产品经理逐张检查后结论：“阶段4第三批截图视觉验收通过”，无阻塞；该结论不代表阶段 4 已合入或 Windows 实机验收。

限制与非阻塞观察：重分列不能保留首行被裁掉的精确纵向偏移；卡片仍使用已有基础字号，200% 场景主要验证页头与电台横幅的放大和边界，不据此声称所有共享卡片文字均支持放大。部分骨架与真实卡片行距有 3–5px 微差；电台播放时无封面的叠卡暂为空白，首屏失败保留原居中恢复入口。截图中的少数账号行只有图标与箭头，前图同样存在，尚未定位。Windows DPI、中文字体回退、系统焦点、真实滚动条与悬停仍待实机验证。未改版本号、创建 tag 或发布 Release。

## 阶段 4 第四批实施记录

实现 PR：[#30](https://github.com/11ximi/Lite-Music/pull/30)（分支 `feat/arc-media-cards`，目标 `dev/2.0`，基于第三批提交 `42dd725`，依赖 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#29](https://github.com/11ximi/Lite-Music/pull/29)）。本批统一共享媒体卡片及其文字缩放、独立动作与骨架，并处理播客搜索行；阶段 4 仍不整体标记完成，不包含阶段 5 播放页、阶段 6 设置或 `trackRow`。

- 共享媒体卡：新增 `ui_media_card.go`，统一 Playlist、Album/Artist 专辑、Podcast、Radio 与 Browse 链接卡片，删除重复的 `coverCard` / `coverCardWith` / `coverPlayButton`、外层 `.OnClick`、负 margin、封面抬升、大阴影与滑入/缩放过渡。保留各调用方原有打开、播放、登录、能力和队列回调；Album、Artist 与浏览链接仍只有打开动作。
- 组件与表单状态：基于锁定的 MyGo `v1.0.0-beta.13`，采用非交互 `Box.Group()` 稳定键容器，背景兄弟 `ButtonBase` 打开，独立兄弟 `ButtonBase` 播放；视觉内容 `PassThrough`，保留截断 Tooltip 与辅助技术子内容。打开按钮名称为完整标题，播放按钮名称为 `Play %s` 并配置 `Play` Tooltip 与简体中文译文。播放钮固定 38×38 DIP、距封面右/下各 10 DIP；静止隐藏，整卡 hover、`GroupFocusWithin` 或自身 `FocusVisible` 时即时显示，不做透明过渡。Tab 顺序为打开→播放→下一卡，Enter/Space 执行单一动作；指针进入隐藏位置时先揭示播放按钮再处理点击，不误触打开。
- 文字与几何：方形封面 1:1、10 DIP 圆角（歌手圆形），封面到 caption 10 DIP；标题 13/500、1.35 行高、最多两行并统一预留两行槽高，短标题与长标题均从槽顶对齐；meta 12/1.3 单行、仅在有内容时显示；标题到 meta 4 DIP。尺寸经 `libraryTextSize` 随系统文本缩放，歌手名称水平居中，截断文本保留 `TooltipTruncated`。悬停细轮廓与主题焦点环绘制在卡片内容几何之外，不覆盖底部文字、不改变列宽/列距 20/行距 28 或无障碍边界。
- 播客搜索行与骨架：`showRow` 标题 14/600、最多两行，meta 单行，描述最多两行，均为主题/系统缩放字号并带截断提示；保留 64 封面、14 间距与 10/12 内边距，行高最小 84 并随实际文字自然增长，无描述时移除描述和间距。网格与首页歌单骨架复用 `mediaCaptionSkeleton` 的两行标题槽、行高与 gap；播客单行骨架使用缩放后的标题/meta/描述几何，底部仍裁切在播放栏上方。

验证：`TestArcMedia*` 在 Linux 连续 `-count=5` 通过，Windows amd64 原生测试程序连续 `-count=5` 与 Windows 原生 `internal/app` 全量通过。新增测试覆盖独立无障碍名称、Tab/Shift+Tab 顺序、Enter/Space 单次动作、隐藏位置指针揭示、悬停/离开显隐、打开/播放焦点与主题环、截断 Tooltip、短/长标题同槽对齐、125%/150%/200% 文本与字形测量、播客行像素边界/自然增高/无描述回收、长中英文及无空格名称、1000 项仅构建首屏，以及只读源写 API 为 0、打开/播放/队列/导航语义。受影响的 `TestArcCollections*` 及既有 Arc 回归测试连续 `-count=5` 通过；歌手骨架像素采样点适配标题槽增高，未放宽几何断言。最终 `make check` 通过（格式、版本、模块校验、Go/MyGo vet、全量测试与六平台交叉编译），日志 `/tmp/lite-arc-media-cards-make-check.log`，退出码文件为 `0`；首次运行的唯一失败为既有间歇性 `internal/player TestNextSongComesInAhead: still loading`，与本次改动无关，重跑通过。Windows 原生测试全量日志 `/tmp/lite-arc-media-cards-windows-app-test.log`，测试程序位于 `D:\tmp\LiteArcMediaCards`。

截图：`MM_FRAMES=/tmp/lite-arc-media-cards/after CGO_ENABLED=0 go test -count=1 -run '^TestArcMediaCardFrames$' ./internal/app` 生成 158 张；相同数据与矩阵的正常/骨架/悬停前图在 `/tmp/lite-arc-media-cards/before` 共 138 张，由 `42dd725` 的隔离工作树及临时截图夹具导出，后图额外的 20 张为此前不存在独立焦点环的打开/播放焦点。Windows 原生无窗口 PNG 158 张位于 `/mnt/d/tmp/LiteArcMediaCards/frames`；首页骨架后图另导出到 `/tmp/lite-arc-media-cards/home`。矩阵覆盖 playlist、album、artist、podcast、station、link、show-row，880×580/1180×780，浅深主题，100%/125%/150%/200%，长中英文、无空格长名称、缺封面、骨架、悬停与打开/播放焦点。产品经理实现前预审并逐张/抽帧检查前后截图，结论为“阶段 4 第四批截图视觉验收通过（无必须修复项）”。

限制与非阻塞观察：本批只覆盖共享媒体卡片、播客搜索行与对应骨架，不改 `trackRow` 或播放页剩余文字；不声称所有内页正文均已支持缩放。`collectionListSkeletonRow` 使用缩放后的三行代表行，200% 长内容实页自然行高可能大于骨架；首页与网格骨架复用实卡标题槽。播客行 200% 下 64 封面和 10/12 内边距保持既定规格；深色 1 DIP 悬停轮廓较淡，播放钮即时揭示为主反馈。人为先滚动再聚焦首行时焦点环上沿可能被视口裁切，属于现有列表可见区行为（前图同样存在）。重分列锚点、分页协议与骨架既有约束继续保留；Windows 真机 DPI、中文字体回退、系统焦点/辅助技术朗读与真实悬停仍待实机验证。未改版本号、创建 tag、发布 Release 或自行合并 PR。

## 阶段 4 第五批实施记录

实现 PR：[#31](https://github.com/11ximi/Lite-Music/pull/31)（分支 `feat/arc-tracks`，目标 `dev/2.0`，基于第四批 `69e11d5`，依赖 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#30](https://github.com/11ximi/Lite-Music/pull/30)）。本批统一歌曲行、播客单集行及对应骨架；不改播放器协议、队列、`firstPlayable`、空/错/权限状态、卡片、分页协议或阶段 5/6。

- 布局与缩放：`ui_track_row.go` 按 `libraryTextSize` 计算标题/副信息槽，`trackRow` 高度 `max(54, 16+3+两行槽高)`，标题 14/500、副信息 12.5，序号槽 `26×scale`、时长槽 `52×scale`、封面固定 38×38；副信息始终保留两行槽，空内容不跳动。播客 `episodeRow` 标题 13.5、日期 12，最小高 60，固定 40 封面与 20 DIP 播放指示槽，时长槽 `52×scale`。宽窗且非专辑页保留专辑列，专辑页隐藏；预算不足 `60×scale` 时只隐藏封面。全部行内文字单行省略并保留 Tooltip/完整名称。
- 独立动作与可访问性：每行根为稳定键 `Group`，绝对铺满的 `ButtonBase` 负责播放，内容层 `PassThrough`，歌手/专辑链接与喜欢按钮成为独立焦点；根承接落在非交互文字上的点击。Tab 顺序为主播放→歌手→专辑→喜欢→下一行；Enter/Space 单次执行，链接只导航，播放与喜欢不改路由/不互相触发。`likeButton` 增加可选列表上下文，名称为 `Like/Unlike 曲名`，未喜欢时静止透明但保留 Tab，聚焦或行 Hover 时显现并恢复指针命中，保留原点击/弹层/爆发动画逻辑；新增 `Like %s`、`Unlike %s` 中文。
- 状态与菜单：不可播歌曲/单集使用 `Disabled`、`Disabled(Opacity 1)`、原因 Tooltip/Description 与强调色副信息，不再整行 0.42 灰化；歌曲保留独立专辑列，歌手链接被原因替代。根节点挂一次右键菜单，标题、链接、喜欢与不可播行共用；点击不可播行不播放、不改队列。
- 骨架与系统按键：`trackSkeleton`/`homeTrackSkeletonRow` 共用 `trackRowMetricsFor`，新 `episodeSkeleton` 复用 `episodeRowMetricsFor` 并对齐节目页头、`Episodes` 标题与 `listSurface` 播放栏上方裁切。移除完整 app 中重复的 `root.OnShortcut`，聚焦按钮 Space 激活自身，普通焦点 Space 仍切换播放，文本输入/弹窗仍不抢占；媒体卡根节点补点击回退，修复点击卡片截断标题未打开的问题。

验证：非截图 `TestArcTrackRow*` / `TestArcEpisode*` 在 Linux 连续 `-count=5` 通过，覆盖独立控件/键盘顺序/Enter/Space、隐藏爱心聚焦显现与指针切换、右键菜单去重、不可播原因与 Disabled、长中英文/无空格、缩放行高/列宽/时长槽、1005 行底部四位序号与 `1000:00`、骨架像素扫描、播放栏上缘裁切与零帧。原有全量 `internal/app` 测试通过。Windows amd64 原生测试目标 `-count=5` 通过，Windows 原生 `internal/app` 全量测试通过（`/tmp/lite-arc-track-rows-windows-app-test.log`）。`make check` 通过（全量测试、Go/MyGo vet、六平台交叉编译；`/tmp/lite-arc-track-rows-make-check.log`，退出码 0）。最终提交 `a4daa40` 远端 CI 全部成功（`Check and test`、Windows/macOS/Linux amd64/arm64 打包）。这是无窗口自动验证，不代表真机 UI 验收。

截图：前后各 248 张，后图 `/tmp/lite-arc-track-rows/after`，前图 `/tmp/lite-arc-track-rows/before` 由 `69e11d5` 隔离工作树及同一临时夹具导出。覆盖 playlist/album/artist/search/liked/browse/home/show × `880×580/1180×780` × 浅深 × 100/125/150/200%，骨架 100/150/200%，以及 Hover、播放态、播放焦点、点击播放、歌手/专辑/喜欢焦点、右键菜单、640×420@200% 极端窄窗、千行底部四位序号与 `1000:00`。产品经理最终逐张/抽帧检查 80 张后图并对照 11 张前图后结论：“阶段 4 第五批截图视觉验收通过，可交付，无必须修复项”。结论只覆盖本批范围，不代表阶段 4 整体完成。

限制与非阻塞观察：640×420@200% 极端兜底中标题仅剩少量文字，是保留操作与完整时长的可接受折中；该尺寸播放栏右端裁切在前图同样存在，属于本批范围外。无头播放态由 `Cue`+`Hold` 模拟且无真实音频，`nowPlayingBars` 仅显示短横线，不能证明实机音频电平动画。骨架为代表行而非预测长内容行数。Windows 真机 DPI、中文字体回退、系统焦点/辅助技术朗读与真实悬停仍待实机验证。未改版本号、创建 tag、发布 Release 或自行合并 PR。

## 阶段 4 第六批实施记录

实现 PR：[#32](https://github.com/11ximi/Lite-Music/pull/32)（分支 `feat/arc-states`，目标 `dev/2.0`，基于第五批 `c6be1ae`）。本批统一浏览与详情页空态、首载失败、信息与无权限恢复状态，作为阶段 4 页面状态适配的收口批次；不改领域/播放器/队列、已交付卡片/歌曲行、分页协议与 collection footer，不改阶段 5/6。

- 共享组件：新增 `ui_state.go` 的 `pageState` 与动作按钮，支持错误、普通空、信息、登录前置与扫描中，及整页和详情紧凑两种布局。整页 64/16 DIP 图标底、28 图标、标题 20/600、正文 14/1.45、最大宽 `min(520, 可用宽度)`；安全区内居中，外层安全区 Column 约束 ScrollView 裁剪在标题栏与播放栏上沿之间，内容超过视口时可滚动到底并给焦点环留白。紧凑状态 40/10 DIP 图标底、20 图标、标题 14/600、上下 16，位于页头之后且不撑满余高。字号经 `libraryTextSize` 随 TextScale，图标/间距保持 DIP，无卡片边框阴影。
- 语义与文案：错误态标题 `p.text`（新增通用 `Unable to load`）、完整原错误串仅出现一次且 `p.accent`，图标 `iconX`/`p.selected`；有 Sign In / Music Sources remedy 时其为主操作（`iconUser`/`iconSettings`），否则 Retry 为主操作（`iconRefresh`），次级操作使用主题表面与 `controlBorder`，保留 `sign-in/setup/retry/add-folder` 键与顺序。普通空/信息/登录前置/扫描中分别使用内容图标或 `iconUser`/文件夹图标、中性前景/底与 `p.text` 标题，不把不支持或明确需登录渲染成错误。按钮最小高 36、自然增高、标签可折行，动作行 Wrap 居中，无动作时省略动作区。
- 调用点：`emptyHome` 的扫描中/无目录/无音乐/云未登录/默认空全部复用整页状态；`centered` 与旧 `empty` 改适配；`purchasedAlbumsPage` 不支持改信息态、明确需登录改登录前置态且不加 Retry；`sectionPage` 缺失分区改信息态。Playlist/Album/Liked/Show 使用紧凑空态，新增 Album `No songs`；liked/show 仅在 loaded 成功终态为空、非 loading、无 err、无 more 时显示空态，其余保留 pageFoot Loading/错误/Retry 互斥不叠高；Artist 双空、搜索与收藏空保持 collection footer。
- 恢复与状态边界：详情/首页/电台/订阅播客/已购等首载加载器开始时保留旧错误、成功时清理；重试中保留错误正文与状态容器，Retry 显示 `Loading…` 且通过 `AccessDisabled`+0.5 Opacity 与移除 OnClick 阻止重入同时保持焦点，失败后回到 Retry 焦点，成功后不跳侧栏或播放器。已有数据刷新失败继续保留数据与页头。首载失败仍整页展示，不伪造详情页头；扫描中不提前显示无音乐，权限待确认不宣告空歌单；不改现有队列、只读或迟到响应隔离。新增 `No songs`、`Unable to load` 中文并保留所有既有文案。

验证：新增 `TestArcState*` 覆盖整页长标题/无空格长错误/长动作标签在 880×580@200% 换行与滚动底部、主次按钮颜色/顺序、Tab/Shift+Tab、Sign In 弹窗取消后状态/焦点、重试失败/成功/禁用防重入与不跳侧栏播放器、album 空与权限待确认、liked/show footer 互斥、home 各状态、只读/队列不变、静态零帧及 640×420@200% 聚焦动作滚入安全区。非截图测试连续 `-count=5` 通过；Windows amd64 原生目标 `-count=5` 与 Windows 原生 `internal/app` 全量测试通过（`/tmp/lite-arc-states-windows-target.log`、`/tmp/lite-arc-states-windows-app-test.log`）。`make check` 通过（全量纯 Go 测试、Go/MyGo vet、六平台交叉编译；`/tmp/lite-arc-states-make-check.log`，退出码 0）。

截图：前后各 210 张，后图 `/tmp/lite-arc-states/after`，前图 `/tmp/lite-arc-states/before` 由 `c6be1ae` 隔离工作树及同一临时夹具导出。覆盖 11 个整页状态 × `880×580/1180×780` × 浅深 × 100/200%，五种 tone 的 125/150%，playlist/album/liked/show 紧凑空态，artist/search/saved/权限回归，Retry/SignIn/MusicSources/AddFolder 焦点、重试 Loading 与 640×420@200% 动作折行/滚动底部。产品经理首轮抽帧发现 setup-error 640×420@200% 首屏动作进入播放栏，修复为安全区视口裁剪并保留底部滚动/焦点留白；复验八张窄窗首屏/底图及 22 张回归后结论：“阶段 4 第六批验收通过可交付，无剩余必须修复项”。结论仅覆盖本批，不等于阶段 4 整体自动完成或实机验收。

限制与非阻塞观察：setup-error 在 640×420@200% 首屏主按钮需滚动后完整操作，顶部图标滚动离屏可接受；长服务名在部分分数缩放下可能出现单字尾行。Windows 真机 DPI、字体回退、系统焦点/辅助技术朗读及真实滚动行为仍待实机验证。未改版本号、创建 tag、发布 Release 或自行合并 PR。

## 阶段 5 首批实施记录

实现 PR：[#33](https://github.com/11ximi/Lite-Music/pull/33)，分支 `feat/arc-player-bar`，目标 `dev/2.0`，基于 `a7fffba`，依赖尚未合并的 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#32](https://github.com/11ximi/Lite-Music/pull/32)。本批完成底部播放栏及其进度/专属音量弹层，播放页、歌词正文、舞台、队列面板、桌面歌词窗口与阶段 6 设置/其它浮层继续后续批次；不改播放器、音源或队列协议。

- 两排与安全区：新增 `ui_player_bar.go`，上排为信息/独立 Like、180 DIP transport、140 DIP工具区，下排为完整已播放/总时长及全宽进度。100/125/150/200% 文字缩放下总高为 84/84/88/104 DIP，上下 padding4、左右16；上排段间距按内容宽800断点取12/8，按钮32（播放36）、封面48不收缩。时钟槽52×scale，字号12×scale、tabular numbers、固定行高ceil(15×scale)、单行；标题13.5/600、副信息12随缩放并保留截断 Tooltip。列表、集合、骨架、整页状态和 Toast 统一用 `playerBarHeightOf` 预留真实高度，封面展开实际/估算起点跟随上排。
- 表面与独立动作：固定不透明纸面+主题顶边，删除底栏 `glass.ScrollEdge`、滚动边缘透明动画、封面黑罩/投影、按钮与播放图标的缩放。信息区封面按钮、标题点击回退、歌手链接、Like 独立命中与可访问，官方 `Painter.FocusRing` 绘制整个信息区焦点。底栏 Like 仍调用原喜欢/失败回滚逻辑，只保留颜色反馈；其它 pane 的 `likeButton`、`roundButton`、transport 外观不变。工具区保持 Desktop Lyrics / Lyrics或About This Episode / Queue / Volume，无平台能力保留桌面歌词空槽；模式及实际活动pane用选中表面和强调色，无当前曲目/无时长/只读按能力禁用或不构建写入口。
- 进度与烟迹：复用 beta.13 `SliderBase` 的指针/键盘/无障碍和原 Seek 提交/取消/末尾保护，可选底栏外观提供28 DIP命中区与稳定焦点环、hover/held/focus轨道6/滑块12、两端留6，主题accent/controlBorder，无黑阴影。其它调用方仍用旧 scrubber。底栏 Smoke 保留默认与保存值，最多12缕主题色短烟迹、播放头后24与上下6范围、最高透明度0.35与30fps；仅正常前台播放且未拖动时运行，停/缓冲/失焦120ms消散，关闭或减少动态效果静态；其它播放页烟雾不变。
- 音量完整路径：沿用 `PopoverBase` 与原音量静音/滚轮/捕获/持久化/零值恢复，宽64/74/84/104随文字缩放，百分比12×scale、32×124滑杆、20滑块，主题raised/controlBorder/cardShade，Offset与EdgeMargin8。删除硬编码黑阴影/边框，指针桥连接8 DIP间隙；键盘聚焦按钮可展开但不抢焦点，Tab进滑杆、Home/End/箭头调节，Esc返回按钮并抑制恢复焦点导致的重开，真正离开后的新焦点周期可再次展开。

组件核对：锁定 MyGo `v1.0.0-beta.13`，`ButtonBase`、`SliderBase`、`PopoverBase` 已承担输入、焦点、捕获和辅助技术；Row/Column只组织结构。自绘属于控件表面，继续沿用已有进度预览/松手提交，不复制滑杆手势；Smoke只是已有用户偏好的局部绘制。未新增依赖或放宽CI。

验证：`TestArcPlayerBar*` 在 Linux 连续 `-count=5`，含截图连跑5次；覆盖两窗口四缩放的真实边界/目标/时钟/进度、独立喜欢/歌手、只读/空态、实际活动pane、Seek/拖出、音量键盘/悬停桥/Esc/新焦点周期、Smoke偏好及暂停零装饰帧。保留原 Volume/Control/ArcShell/Space 等回归；Windows amd64 原生目标 `-count=5` 和 `internal/app` 全量通过（`/tmp/lite-arc-bar-windows-target.log`、`/tmp/lite-arc-bar-windows-app.log`）。最终 `make check` 通过，包含格式/版本/模块、Go/MyGo vet、全量纯Go测试、六平台编译，日志 `/tmp/lite-arc-player-bar-make-check.log`、退出文件0。Windows字体时钟使用官方FixedLineHeight对齐槽高；旧时钟下方像素检查止于主面板圆角内，保留单行、宽度、边界和进度最小宽断言。

截图：Linux前后各208张，`/tmp/lite-arc-player-bar/before` 为 `a7fffba` 隔离工作树及相同夹具，`/tmp/lite-arc-player-bar/after` 为后图；Windows原生同名208张位于 `/mnt/d/tmp/LiteArcPlayerBar/frames`。每场景含整窗与底栏原尺寸裁切，覆盖880×580/1180×780、浅深、100/125/150/200%，播放/暂停/缓冲/错误/空/长文/无空格/播客、只读/已喜欢/桌面歌词、焦点、两端、hover/held、壁纸/高对比和Smoke开/关/暂停/减少动态效果四个时间点。产品经理初轮抽查128张，发现Esc恢复焦点重开与Shuffle截图误中页头同名按钮；修复关闭时序抑制，改从底栏Like按Tab进入Shuffle并断言实际焦点位置，相关目标连跑30次，重生前后及Windows图。复验12张和最终日志后结论：“阶段5第一批验收通过可交付，无剩余必须修复项”。结论不代表阶段5整体完成。

限制：880最小窗200%下标题/歌手省略较多，是保留全部常用入口与完整时钟的取舍；640×420不属于本批主窗验收。无头Smoke夹具没有真实音频，不能替代真机音频/电平。Windows真实窗口、混合DPI、字体回退、系统读屏与媒体键待实机验证；未改版本、创建tag、发布Release或自行合并PR。

## 阶段 5 第二批实施记录

实现 PR：[#34](https://github.com/11ximi/Lite-Music/pull/34)，分支 `feat/arc-now-playing`，目标 `dev/2.0`，基于 `feat/arc-player-bar` 的 `4f3c4b1`，携带尚未合并的依赖链 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#33](https://github.com/11ximi/Lite-Music/pull/33)。本批完成全窗播放页及其歌词、队列、评论、节目/字幕、舞台与封面墙面板；播放器、音源、队列协议、只读能力和用户偏好保持原语义，阶段 5 仍不整体勾选。

- 主题与外壳：根层改为跟随浅/深主题的不透明 `p.paper()` 纸面，Close 与标签栏常驻，顶部保留系统安全区拖动带；删除整屏封面 bloom/backdrop、玻璃磨砂遮罩和投影，统一使用 `text`/`muted`/`surface`/`raised`/`selected`/`accent`/`controlBorder`/`focus`。`ui_nowplaying_layout.go` 统一布局：两窗 `W=848/1132` 时分栏左列 `clamp(240,0.34W,360)`、列间距 `32/40`、封面按高度收缩（96–320）；`W<640`（含 640×420）单列，信息行与上区控制改为独立纵向滚动，面板最小 140 DIP，Tab 聚焦可滚入。文字仅做一次 `libraryTextSize` 缩放：标题 `22S/600` 单槽、歌手 `15S`、时钟 `52S`、transport 180、音量滑杆 28 DIP 命中；标题/歌手行槽为 `ceil(28S)/ceil(22S)`（标题行最小 32）。
- 标签与焦点：标签左对齐分栏面板起点，Stage/Wall 保持同一水平位置；标签按钮 `32 DIP` 高、字号 `13S`、选中 `p.selected + p.accent`；宽度不足时使用单行横向 `ScrollView`（隐藏滚动条），Focus 自动滚动到可见。标签与歌词行/队列播放覆盖层使用 `FocusRingOffset(-2)` 内收焦点环，避免滚动视口裁边；Close 顶部增加到 42 DIP 让焦点环完整。
- 分栏信息与控制：封面保留 GrowFromCover 展开、拖甩切歌与播放方向滑入，删除倾斜反光、呼吸缩放和阴影；Like 通过 `barButton`/原 `toggleLike` 保留失败回滚与只读能力，菜单沿用 `songItems`；进度复用 `SliderBase` 主题外观与 Seek/末尾保护；`npClockTick` 仅在播放时每 250ms 刷新时钟，缓冲文案就地替换剩余时长；音量水平滑杆保留滚轮、静音、零值恢复与持久化。错误在副信息槽以强调色显示并保留原行高。
- 歌词/热评：当前行 `p.accent`、其他行 `p.muted`，保留逐字 `RichText` 进度、翻译、日文 `Lang`、点击 Seek（会刷新播放修订）、静音区热评与 `lyricGlide` 必要滚动缓和；删除行缩放/弹跳/弹簧动画；行按钮暴露 `AccessSelected`。热评卡改为主题 `p.raised` + `p.hairline`；高缩放下正文最大 28px/4 行、元信息最大 16px，`captionsNote` 固定 36 DIP 操作槽避免状态跳动。
- 队列：虚拟 `ui.List` 稳定键，行最小 52 DIP、38 DIP 封面、标题 14S/500、副信息 12.5S、时长 `52S`、独立 28 DIP 菜单按钮；当前行 `p.selected` + `p.accent` 标题与固定 20 DIP 播放标记槽；不可播行禁用播放按钮并在副信息显示强调色原因与 Tooltip，保留右键菜单、只读隔离、清空/定位工具栏与来源标签。队列工具移至标签栏尾部。
- 评论：主题头像/正文/时间/点赞与错误重试，保留分页去重、加载预取、点赞失败回滚；加载失败在同错误字符串下只上报一次视口 Toast（`commentState.reported`），成功清理；错误标题/说明使用 `p.accent`，Retry 键盘聚焦。
- 节目与字幕：`showPane` 使用主题文字/弱化空态并随 S 缩放；`captionsNote` 默认保持 `p.muted`，真实转写失败改用 `p.accent` + 就地 Retry；`captionDone` 仅在首次进入失败时 `showToast` 一次并 `modelChanged`，成功清理失败状态；`captionsNote` 固定操作槽使 Retry/识别中同一中心位置。模型下载卡、进度条、取消/下载/错误重试统一主题。
- 舞台：保留 Flow / Steps / Tilt 排版、Sparks 偏好、当前行/翻译/下一行；删除逐词 blur/glow、随机旋转摇摆、逐词烟花与持续动画；当前行按词的时间离散更新并调度下一个词/行，仅播放时存在定时更新。Sparks 为当前行周围静态主题短线，不请求持续帧。底部控制条改为主题进度/transport/信息。
- 封面墙：保留顶部当前歌曲封面前置信息、Like/菜单、两行静态歌词、虚拟网格、拖动惯性/触控板/点击播放与当前曲目强调环；删除 `glass.Blur` 上下遮罩、黑渐变、行摇摆定时器、悬停抬升与黑投影；悬停说明改为 `p.raised` 不透明条，不可播显示原因；极矮窗口（640×420@200%）放不下完整头部与一行封面时收起头部，底部栏仍保留当前曲目。
- 组件核对与范围：继续使用锁定 MyGo `v1.0.0-beta.13` 的 ButtonBase/SliderBase/ScrollView/List/PopoverBase/Draggable；未引入依赖或 cgo。用户显式选择的唱盘/磁带 `PlayerStyle` 属于独立美术皮肤，保留自身装饰性硬编码颜色（源检查范围排除 `ui_retro.go`）。
- 测试：新增 `internal/app/arc_nowplaying_test.go`：两窗×浅深×100/125/150/200% 几何/像素/单行槽，640×420 100/200% 单列与 Tab 滚入，主题对比与源码禁用 token（`//go:embed` 同步用于 Windows），标签横向滚动/Focus 可见，歌词 Selected/Seek/焦点，焦点环四边像素扫描，字幕失败 Retry 槽位稳定，评论失败 Toast 去重/Retry，1000 行虚拟队列/不可播，Stage/Wall 暂停静止零帧/悬停字幕/点击，封面开合。旧测试更新：单层关闭/滑动使用纸面像素、flick 起点改空白 gap、Wall 静止点击/悬停与封面角色筛选、Backdrop 测试改为断言不建 backdrop。`TestArcNowPlaying*` Linux 连续 `-count=5` 通过，`internal/app` 全量通过，最终 `make check` 退出 0（`/tmp/lite-arc-nowplaying/make-check.log`、`make-check.exit`；全量日志 `/tmp/lite-arc-nowplaying/all-tests3.log`、`new-count5-2.log`）。Windows amd64 交叉测试程序 `/mnt/d/tmp/LiteArcNowPlaying/app.test.exe` 原生运行：`TestArcNowPlaying* -count=5` 通过（`/tmp/lite-arc-nowplaying/windows-arc.log`），复制 `testdata/animated.webp` 后 `internal/app` 全量通过（`/tmp/lite-arc-nowplaying/windows-app.log`）。
- CI 与截图验收：提交 `265cf68` 的[远端 CI](https://github.com/11ximi/Lite-Music/actions/runs/50478236098) `Check and test` 及六平台打包全部通过（Release 准备步骤按功能 PR 跳过）。同夹具前后各 84 张，`/tmp/lite-arc-nowplaying/before`（`4f3c4b1` 隔离工作树）与 `/tmp/lite-arc-nowplaying/after`（`MM_FRAMES=... go test -run '^TestArcNowPlayingFrames$' ./internal/app`）。矩阵覆盖 880×580/1180×780 × 浅深 × 100/125/150/200%、无封面、电台、缓冲、错误、队列（浅深/200%/混合源/不可播/800）、歌词空/焦点/200%、评论列表/空/加载失败/分页失败、节目 About、字幕 model/note/lines/failed 浅深、舞台三样式/Sparks/200%、Wall 300/7 浅深/悬停/200%、640×420 单列与 Stage/Wall 200%、671/672 边界、Close/Queue/Progress/Volume/Like 焦点、热评卡 1180 与 640×420 200%。产品经理首轮检查发现三项必须修复：标题/歌手重复缩放、字幕失败弱色无 Retry、标签/歌词焦点环被滚动容器裁切；修复（单次缩放、`p.accent`+Retry+36 DIP 槽、`FocusRingOffset(-2)`+Close 顶部留白）后复验明确“**验收通过可交付，无剩余必须修复项**”。非阻塞观察：200% 标签横向滚动无渐隐提示、窄窗电台 chip 可换行、评论计数间距可再调、队列行 play 焦点环无独立截图。
- 限制：本批仅覆盖播放页截图视觉与无头/原生自动测试，不代表阶段 5 整体完成；Windows 真实窗口混合 DPI、中文字体回退、系统焦点/读屏、真实悬停/拖甩及音频/转写运行仍待实机；640×420@200% 上区独立滚动需滚动或 Tab 进入控制，热评/电台在高缩放下有字号上限，极矮 Wall 收起头部为已接受取舍。未改版本号、创建 tag、发布 Release 或自行合并 PR。

## 阶段 5 第三批实施记录

实现 PR：[#35](https://github.com/11ximi/Lite-Music/pull/35)，分支 `feat/arc-desktop-lyrics`，基于 `9168d85`，目标 `dev/2.0`，携带尚未合并的 #23–#34。本批完成桌面歌词独立窗口的工具栏、调色与可访问性改造；Windows 平台钩子和设置页控件保持原行为。阶段 5 仍待集成与真机验收，不整体勾选。

- 主题与偏好：按桌面歌词独立 dark/light 外观使用 `paletteFor` + `applyTheme`，Chrome 统一 raised/hairline/controlBorder/text/muted 与 hover/press/selected/focus，工具栏使用界面字体，歌词显式保留 0xProto。900×220 透明窗口、14–48 字号、单双行、三种滚动方式、逐字时序和长句单行缩放不变；预设与自定义内容色不覆写，浅色原有55%压暗保留，锚点改为主题文字色。
- 稳定几何：工具栏/调色条共用居中的748×44底部槽（x76/y166），圆角14、内边距6/10；模式144、分段184、外观64、颜色32、字号组100、Lock64，安静按钮32高/圆角8，字号边界按钮禁用。调色原位替换工具栏，删除另叠面板及上移歌词逻辑；返回32、色点28×28内点14/间距4、hex90、ColorWell32、吸管32、固定错误槽144。
- 输入与焦点：Tab可进入工具栏，控件内焦点保持显示；色点/吸管有独立主题焦点环，颜色Esc/返回恢复触发器，菜单Esc返回模式按钮，隐藏自定义编辑器移出Tab序列。合法hex即时保存，草稿保留旧有效颜色，完整非法值或Enter/失焦仍不完整时在固定槽显示强调色 `Enter #rrggbb`（新增中文），不逐字符Toast；取色取消安静。使用官方ButtonBase/Segmented/PopoverMenuButton/TextInput/ColorWell，仅Row/Column安排结构，无新增依赖。
- 字缘与锁定提示：用紧凑单层 `TextShadow(0,1,2)` 替代旧大阴影，从该外观主题text/raised中选择与实际字色对比更高者、alpha0.9；当前行/下一行/逐字/空态同规则。锁定短提示采用raised/hairline/text，不增加常驻状态框；穿透、解锁热键、拖动/显示器记忆、全屏隐藏、取色钩子未改。
- 验证：新增 `TestArcDesktopLyrics*` 与既有DesktopLyrics/PlayerBarDesktopLyrics连续 `-count=5` 通过，含截图连跑5次；覆盖不移动布局/命中区/字号边界、键盘进入/焦点返回、非法与未完整提交/合法hex、主题隔离/偏好保留、暂停/无歌词零帧和主题阴影。旧Mode/Color/Eyedropper/Window/Snap/Restore/Lock回归保留。完整 `make check` 退出0，包含Go/MyGo vet、全部纯Go测试与六平台编译，日志 `/tmp/lite-arc-desktop/make-check.log`；Windows amd64原生目标count5和全量app通过（`windows-target.log`、`windows-app.log`）。
- CI：提交 `b922819` 的[远端 CI](https://github.com/11ximi/Lite-Music/actions/runs/50481649659) 全部成功，包含Check and test及六平台打包；功能PR未创建Release。
- 截图：相同夹具前后各96张，`/tmp/lite-arc-desktop/before`（9168d85隔离工作树）、`/tmp/lite-arc-desktop/after`；Windows原生同名96张在 `D:\tmp\LiteArcDesktopLyrics\frames`。含旧12场景及两外观×单双行×14/26/48字号长短句、工具栏/菜单/调色/自定义/非法输入/色点与输入焦点/锁定提示/逐字/静止，并合成黑白和高反差背景。旧截图夹具在无音频Seek后补 `playChanged`，断言短句是“等你”且不残留旧长句；前后同样修正，功能断言保留在独立测试。产品经理逐张目检48张（前6/后26/Windows16），明确“验收通过可交付，未发现必须修复的视觉问题”。
- 限制：任意自定义内容色在所有壁纸上仍不能保证对比；Windows原生无窗口测试不替代真实透明、穿透、混合DPI、系统焦点/热键与取色实机验证。无版本/tag/Release或合并动作；设置页与其它浮层继续阶段6。

## 阶段 6 第一批实施记录

实现 PR：[#36](https://github.com/11ximi/Lite-Music/pull/36)，分支 `feat/arc-settings-chrome`，目标 `dev/2.0`，基于 `b83b9a7`，携带尚未合并的 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#35](https://github.com/11ximi/Lite-Music/pull/35)。本批仅覆盖设置窗口与设置页；登录、关闭、歌单命名/删除弹窗、共享菜单/浮层、主窗与设置 Toast 继续后续批次，阶段 6 不整体完成。

- 窗口外壳：改用主题外壳 `8 DIP` 四周/侧栏间隔与 `220 DIP` 侧栏，右侧为不透明 `p.paper()` 圆角纸面、1 DIP hairline；删除旧 `glass.ScrollEdge` 磨砂滚动边缘与独立竖分隔。页标题、快捷键页签/工具栏与固定两行反馈槽在正常布局流固定，内容与侧栏导航各自独立滚动，搜索框固定；切页恢复滚动顶部。
- 响应式与缩放：新增 `ui_settings_layout.go` 按实际行内宽而非窗口宽度判断：普通行在最小窗或控件后不足 `140×S` 时上下排，开关行仅在文字不足 `140×S` 时换行；上下排 Select/Slider 可铺满，按钮保持自然宽度并整颗换行。标题、标签、说明、错误、导航、按钮、来源、快捷键和更新内容统一随 `TextScale` 缩放一次；Select 按最长本地化选项测量并受行宽约束。
- 分段控件：General Appearance、Desktop Lyrics Lines 与 Desktop Lyrics Appearance 改用官方 `ui.Segmented`，字号随 `TextScale`，宽度动态测量并限制到行宽；2 项按最长本地化标签验证等分可容纳后才 `FillEqually`，3 项 Appearance 保留各选项自然宽度，避免 200% 时等分导致 `System` 等被省略。废弃该三处的固定 24 高/13 字号旧分段。
- 来源、快捷键与更新：来源卡删除品牌渐变/黑阴影，统一 `p.surface` tile + `p.accent` 矢量图标与 `p.raised`/hairline，动作在窄窗或放大时移到首行下方并整颗换行、开关不灰化。快捷键反馈改为固定两行槽，显示动作名与简明原因，错误用 `p.accent`、按需 Retry 仍预留同宽槽；全局快捷键多项失败可按焦点行切换原因。更新卡动作槽按最长 Restart/Retry/100% 本地化内容测量，删除固定 92 DIP 槽，状态切换不移动布局。
- 桌面歌词与文案：保留预设+自定义颜色、官方 `ColorWell`、固定两行错误槽与合法 hex 即时保存，不新增吸管；同步补充快捷键/相对文案的中文译文。
- 验证：新增 `TestArcSettings*` 覆盖 128 组页面/尺寸/主题/缩放几何与空闲零帧、响应式与 TextScale（含 640×420@200% Appearance 三项存在及文本不截断）、固定反馈/更新稳定、快捷键冲突/Retry/多失败焦点、桌面歌词分段与 hex 校验、真实来源与偏好保留、固定标题/工具栏滚动。目标测试连续 `-count=5` 通过（`/tmp/lite-arc-settings/arc-count5-final.log`）；Windows amd64 原生无窗口测试 `TestArcSettings* -count=5` 与 `internal/app` 全量通过（`/tmp/lite-arc-settings/windows-target-final.log`、`windows-app-final.log`）；`make check` 通过（格式/版本/模块、Go/MyGo vet、全量纯 Go 测试与六平台交叉编译；`/tmp/lite-arc-settings/make-check-final.log`）。首次远端 CI 暴露控件缩放高度断言在小数倍率下的字体度量舍入差异（31→46 被按 1.5 倍硬比较误判），已改为检查由文字驱动的实际高度增长（`ec295d3`）并重跑本地、Windows 与远端检查，未放宽布局断言或修改生产控件。
- 截图与验收：同夹具前后各 160 张，`/tmp/lite-arc-settings/before` 来自 `b83b9a7` 隔离工作树，`/tmp/lite-arc-settings/after` 为 `MM_FRAMES` 导出；覆盖 8 页 × `780×640/640×420` × 浅深 × 100/125/150/200% 以及搜索、桌面歌词自定义颜色错误/焦点、快捷键冲突/焦点。产品经理首轮逐张检查后指出唯一必须修复项：General → Appearance 仍调用旧 `segmented()`，200% 时 System/Light/Dark 不随字号放大；修复为官方 `ui.Segmented` 并按本地化选项测量/约束后重新导出截图，复验明确“验收通过”，无剩余必须修复项。
- 集成状态：实现提交 `52184a2`、测试阈值提交 `ec295d3`；[远端 CI 50522674519](https://github.com/11ximi/Lite-Music/actions/runs/50522674519) 的 `Check and test` 与六平台打包全部成功，功能 PR 未创建 Release。
- 限制：无头截图和 Windows 原生无窗口测试不替代真实窗口 DPI、中文字体回退、系统焦点/读屏、拖动与 Tooltip 实机验收；Linux 平台过滤下 Window Material 行未在截图中覆盖。非阻塞备注 Window Material 选项英文字面量未走 `i18n.T` 为既有问题，留后续处理。未改版本号、创建 tag、发布 Release 或自行合并 PR。

## 阶段 6 第二批实施记录

实现 PR：[#37](https://github.com/11ximi/Lite-Music/pull/37)，分支 `feat/arc-dialogs`，目标 `dev/2.0`，基于 `a7d9f28`，携带尚未合并的 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#36](https://github.com/11ximi/Lite-Music/pull/36)。本批仅统一四个模态弹窗：登录、关闭主窗确认、歌单新建/重命名与删除确认；共享菜单/浮层与 Toast 体系、其余阶段 6 组件继续后续批次，阶段 6 不整体完成。

- 共享模态壳：新增 `ui_dialog.go`，面板改用不透明 `p.raised`、1 DIP `p.controlBorder`、`14` 圆角与轻量 `{0,8,24,-4:p.cardShade}` 投影；浅/深 scrim 为 0.35/0.50 纯压暗，无模糊、无材质透底。宽度 `min(自然宽 360/420, 视口−32)`、最大高度 `视口−32`；标题 `17×S/700/1.3`、正文/错误 `13×S/1.45`、输入 `14×S`、按钮 `14×S` 且 Auto 高/MinHeight36；全部只用一次 `libraryTextSize` 缩放，删除 `Animate/Enter/Exit` 与按下缩放。
- 滚动与动作层：标题、正文/输入/二维码放入独立 `ScrollView`，底部动作栏固定；溢出时保留可见滚动条并支持滚轮与 PageUp/PageDown/Home/End/Space（焦点停在 Cancel 等动作上时也可滚）；按钮按 `p.accent` 主操作、`p.surface+controlBorder` 次操作、GapX10/GapY8 `Wrap` 自然换行，禁用 50% 且不可聚焦。
- 登录：保留 `signInSettle=250ms`、`effWaiting`、全部字符串与 `inSettings` 归属；错误正文改 `p.accent`，等待/帮助保持 `p.muted`；用不可见帮助文案高度预留正文槽，隐藏 Sign In 时保留同宽占位并把焦点移回 Cancel，避免面板与动作跳动。二维码固定 208×208 白底、静区 14、不随主题染色或缩小；新增 `Sign-in QR Code` 无障碍标签及中文译文。
- 焦点与键盘：关闭/删除/登录初始焦点 Cancel（`AutoFocus(FocusOptions{FocusVisible:true})`），命名保持输入框 AutoFocus；删除与关闭直接 Enter 不执行危险操作，Tab 不逃出模态；Esc/遮罩/Cancel 关闭并返回触发控件（More、侧栏歌单行、New Playlist、设置源卡与账号登录入口均有测试）；登录仅 Cancel 调用 `closeSignInPage`，Esc/遮罩只收起并保留网页；模态打开期间窗口/外部快捷键被拦截。新增 `dialogRev` 只驱动弹窗状态，弹窗开合不再重建主内容，修复 More 触发后焦点丢失。
- 托盘不可用反馈：保留窗口不关闭、不写记住选择；640×420@200% 下原视口 Toast 会遮住 Cancel 中心，改为滚动区与动作栏之间的固定 `p.accent` 错误槽（始终可见、动作仍可点击）；非模态直接托盘关闭仍保留视口 Toast。保留面板/输入/复选框既有 key 与动作顺序。
- 验证：新增 `TestArcDialog*` 覆盖尺寸/圆角/hairline/scrim 无模糊像素与 `p.raised` 不透明、TextScale 增长、QR 固定 208 与顶/底滚动、长中文无空格删除消息换行、初始/Tab/Esc/Enter/焦点返回、登录 250ms 前后与 `p.accent` 错误、托盘失败错误槽、外部快捷键拦截与空闲零帧；目标连续 `-count=5` 通过（`/tmp/lite-arc-dialogs/target-count5.log`）。`make check` 通过（格式/版本/模块、Go/MyGo vet、全量纯 Go 测试与六平台交叉编译；`/tmp/lite-arc-dialogs/make-check-final.log`）。Windows amd64 原生无窗口目标连续 5 次与 `internal/app` 全量通过（`/tmp/lite-arc-dialogs/windows-target.log`、`windows-app-final.log`）。首次远端 Windows CI 暴露测试在异步歌单创建启动前立即断言调用次数（`Enter did not submit once: 0`），改为等待启动通道后复跑；未改生产逻辑（`f97c7bf`）。
- 截图与验收：同夹具前后各 159 张，`/tmp/lite-arc-dialogs/before` 来自 `a7d9f28` 隔离工作树，`/tmp/lite-arc-dialogs/after` 为 `MM_FRAMES` 导出；覆盖主窗 `900×600/640×420`、设置 `780×640/640×420`、浅深 × `100/200%`、150% 抽样，以及登录 idle/等待前后/错误/QR 顶底、关闭普通/remember/Remember 焦点/托盘错误/壁纸/玻璃、命名空/已输入/长名/`Creating…`、删除普通/长空格/长中文无空格顶底/Delete 焦点。产品经理目检 40 余张重点图并对照前图后结论：“验收通过，可交付”。
- 非阻塞观察与限制：640×420@200% 托盘错误出现后 Remember 复选框在滚动区下方需滚动可见（错误与动作始终可见）；`Creating…` 文案使主按钮自然变宽约 30px；极窄 200% 下三个动作换为两行；长重命名在单行输入框内随光标横向滚动，属既有输入行为。Windows 真实 DPI、字体回退、系统焦点/读屏、拖动与 Tooltip 仍待实机验证；也未创建 tag/Release 或合并 PR。
- 集成状态：实现提交 `25e1adc`、测试等待修复 `f97c7bf`；[远端 CI 50529881802](https://github.com/11ximi/Lite-Music/actions/runs/50529881802) 的 `Check and test` 与六平台打包全部成功，功能 PR 未创建 Release。

## 阶段 6 第三批实施记录

实现 PR：[#38](https://github.com/11ximi/Lite-Music/pull/38)，分支 `feat/arc-popovers`，目标 `dev/2.0`，基于 `36c889f`，携带尚未合并的 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#37](https://github.com/11ximi/Lite-Music/pull/37)。本批统一自定义 popover 与原生菜单；Toast 收口、Tooltip（阶段 7）、搜索框本体与其它 `pillButton` 调用方不在本批，阶段 6 仍不整体完成。

- 共享浮层 token：`ui_kit.go` 新增 `popoverPanelAttrs`/`popoverRowAttrs`/`popoverTitleAttrs`/`popoverDividerAttrs`/`popoverPalette`/`popoverInk`/`popoverFont`/`styleMenu`。面板为不透明 `p.raised`、1 DIP `p.controlBorder`、14 DIP 圆角、Padding5/Gap0、单一 `{0,8,24,-4:p.cardShade}` 投影；默认最大高度 `400×S` 并按窗口可用空间（EdgeMargin 8）裁剪，Overflow Scroll；行 MinHeight `30×S`、Padding0,8、Radius8、Gap8，文字/图标/快捷键 `14×S/14×S/12×S`，标题 `11×S/600/p.muted`，分隔线 1 DIP/Margin4,8/`p.hairline`；Hover `p.hover`、Pressed `p.press`、Focused/FocusVisible/Checked `p.selected`、Disabled 透明；全部移除旧黑色阴影、0.5 DIP 边框和固定字号/高度。
- 音源切换、账号菜单、搜索历史/建议接入共享 helper，保留官方 `SelectBase`/`PopoverBase`/`ComboboxBase`；popup placement 加 EdgeMargin8；面板/行颜色用 `style.Dynamic` 跟随当前主题，已打开的账号菜单切深色即时更新。账号菜单 100% 等宽账号行 204 DIP，200% 用 MinWidth 自然加宽至约 263 DIP，避免 `Settings…`/`Ctrl+,` 截断；账号行改由 `dialogsChanged`/`watchDialogs` 驱动，Esc 焦点回账号按钮。
- 搜索：历史最多 10 条 + 分隔线 + 清除行；空查询无历史不弹层；有查询始终至少 `Search for “…”`，加载/失败不加 spinner/横幅；长项单行省略且完整 Label 保留。输入框 `OnKey` 在弹层打开时把 PageUp/PageDown 滚到首/末建议，Home/End 与折叠态完全透传；MyGo beta.13 `ComboboxParts` 未导出高亮 setter，PageUp/PageDown 只滚动不迁移内部高亮，产品经理已接受该公开 API 边界。
- 原生菜单：`styleMenu` 应用于歌曲右键/More、歌单 More/侧栏右键、队列/清除待播与舞台样式菜单：raised 面板、1 DIP 边框、14 圆角、Padding5、token 阴影、行 MinHeight30×当前S/Padding0,8/Radius8、hairline 分隔线；保留 MyGo 高亮 Accent 满填充与 Danger 可读回退，保留禁用项语义；未新增动画，空闲零帧。
- 验证：新增 `TestArcPopoverSurfaceContrastAndPixels`、`TestArcPopoverRowsScaleAndUpdateTheme`、`TestArcSearchHistoryAndSuggestionPopup`、`TestArcNativeMenuThemeAndKeyboard`、`TestArcPopoverFocusAndIdle`，覆盖像素表面/边框/圆角、正文/次级文字/边框对比度、TextScale 行高与标签增长、打开态切主题、历史 10 项与滚动/清除行、PageUp/PageDown 滚动与 Home/End/输入、失败仅 query 行、五类原生菜单 raised 像素与 900/640 两窗、行高与键盘高亮/Esc 回焦、空闲零帧；目标连续 `-count=5` 通过（`/tmp/lite-arc-popovers/target-count5.log`）。`make check` 通过（`/tmp/lite-arc-popovers/make-check.log`）；Windows amd64 原生目标连续 5 次与 `internal/app` 全量通过（`windows-target.log`、`windows-app.log`）；`TestVolumePopoverFrames` 与 `TestDesktopLyricsFrames` 回归通过（`regression-volume`、`regression-desktop`）。
- 截图与验收：同夹具前后各 111 张，`/tmp/lite-arc-popovers/before` 来自 `36c889f` 隔离工作树，`/after` 为 `MM_FRAMES` 导出；覆盖音源/账号/历史/建议/仅 query、歌曲右键/歌单 More/侧栏右键/队列/清除待播/舞台菜单 × `900×600/640×420` × 浅深 × `100/200%`、150% 抽样、底部滚动、键盘焦点与高亮、壁纸/玻璃。产品经理首轮指出 900×600@100% 历史/建议因 MaxHeight 320 被迫滚动并切掉 Clear 行/第 10 条建议；将共享 MaxHeight 提到 400×S 并补 900×600@100% 自然高度/清除行可见断言后重新导出，复验明确“验收通过，可交付”。
- 非阻塞与限制：原生菜单高亮保持 MyGo Accent 满填充；PageUp/PageDown 仅滚动弹层；640×420@200% 下 Clear 行单行省略为 `Clear Recent Sear…`（Label 完整）；无头帧中部分原生菜单贴窗口边缘的裁切为 MyGo 放置/测试帧限制，需 Windows 实机确认真实多屏边缘避让；真实 DPI/字体/系统焦点读屏/悬停滚轮仍待实机。
- 集成状态：实现提交 `ea771c2`；[远端 CI 50536828633](https://github.com/11ximi/Lite-Music/actions/runs/50536828633) 的 `Check and test` 与六平台打包全部成功，功能 PR 未创建 Release。

## 阶段 6 第四批实施记录

实现 PR：[#39](https://github.com/11ximi/Lite-Music/pull/39)，分支 `feat/arc-toasts`，目标 `dev/2.0`，基于 `cd37063`，携带尚未合并的 [#23](https://github.com/11ximi/Lite-Music/pull/23)–[#38](https://github.com/11ximi/Lite-Music/pull/38)。本批仅收口主窗与设置 Toast，并修正播放页 Toast 对底部控制条的遮挡；Tooltip 留阶段 7，菜单、弹窗与业务触发条件/去重语义不在本批重做，阶段 6 不整体完成。

- 统一表面与文本：`ui_kit.go` 的 `appToastViewport` 改为不透明 `p.raised`、1 DIP `p.controlBorder`；错误面为 `p.raised` 混 `p.accent`（浅 5%/深 8%）、1 DIP 实线 `p.accent` 边框与 6×6 强调圆点，圆点顶部按 `12.5×S×1.4` 首行居中；标题 `12.5×S/500/1.4` 使用 `p.text`，删除进出场/颜色动画与固定字号，文字与面板随系统 `TextScale` 实时缩放；`pal()` 同时读取 `c.Theme()` 与高对比偏好，囊括 opened toast 的主题/对比度更新且不重建、不重置计时。长文本 `Shrink+MinWidth(0)+BreakAll` 自动换行/增高。
- 视口与滚动：Toast 视口绝对锚定窗口安全区，宽度上限 `min(420 主窗 / 380 设置, 可用宽−32)`，高度上限 `H−bottom−8`，`Overflow Scroll`、垂直滚动条、`FollowEnd()` 与 8 DIP 间距；长无空格与多条溢出只在窗口内滚动，不越界。
- Action：`ActionButton` 改透明背景、`p.accent` 文本、`Height Auto`、`Padding(2,8)`、`Radius 6`、`NoShrink`、`MaxWidth` 为限宽的 40%、`BreakAll` 与居中；hover/press 用 `p.hover/p.press`，焦点环显式 `p.focus`、2 DIP、offset 2 并随主题动态更新；保留鼠标、Enter/Space、Esc、点击后关闭与聚焦/悬停暂停计时。
- 设置页：`settingsBottomPad(c)` 由 60 常量改为 `max(60, 24+18+ceil(12.5×S×1.4))`；另以 `toastH` 实测当前提示层可见高度，底部 padding 取 `max(公式, toastH+16)`，让滚到底的最后一张卡片连同底部内边距/圆角完整留在 Toast 上方。设置 Toast 的 ID 改为消息文本，与主窗一致：同消息原位重置时间，不同消息堆叠最新三条（`c.AddToast` 本身保留最新三条上限）。
- 播放页避让：新增 `nowPlayingToastBottom`。split 模式按居中左列实际布局计算 `controlsTop`，Toast 底边位于 `controlsTop−8` 之上，避开进度、时钟、transport 与音量行；Stage/Wall 位于 `npBottomPad+bottomBarH+8` 的底栏上方；640 单列保持 bottom 28，位于标签栏下方与歌词面板内，不压标签栏/控制区。Tag 栏/Close 与各控件通过可见控件矩形两两不相交断言。
- 验证：新增 `arc_toasts_test.go` 覆盖 `TestArcToastThemeGeometryAndScale`、`TestArcToastScaleAndLivePreferences`、`TestArcToastMultiHoverAndScroll`、`TestArcToastFocusAndBadgeColors`、`TestArcToastActionKeyboardTimerAndLayout`、`TestArcToastNowPlayingClearance`、`TestArcToastSettingsBottomClearance`、`TestArcToastIdleAndReducedMotion`、`TestArcToastWallpaperGlassOpaque`：主题面/边框/填充像素、文本与标题缩放增长、BreakAll 无横向溢出、动态深色/高对比/缩放不重置计时、同消息重置、主/设置多 Toast 顺序与栈内滚动、Action 鼠标/Enter/Space/Esc/长标签/焦点环像素、1180/880/640 × 100/200% × Lyrics/Stage/Wall 控件避让、设置滚到底卡片留白、壁纸/glass 不透明对比与空闲/关闭零帧。目标 `TestArcToast*` 连续 `-count=5` 通过（`/tmp/lite-arc-toasts/target-count5-final.log`）；`make check` 通过（格式/版本/模块、Go/MyGo vet、全量纯 Go 测试与六平台交叉编译；`/tmp/lite-arc-toasts/make-check-final.log`，退出码 0）；Windows amd64 原生无窗口 `TestArcToast* -count=5` 与 `internal/app` 全量通过（`/tmp/lite-arc-toasts/windows-toast-final.log`、`windows-app-final.log`）。
- 截图与验收：同夹具前后截图，`/tmp/lite-arc-toasts/before-full` 172 张来自 `cd37063` 隔离工作树，`/after-full` 177 张为 `MM_FRAMES` 导出（含新增 5 张 action 场景）。覆盖主窗 `1180×780/880×580/640×420`、设置 `780×640/640×420` × 浅/深/高对比 × `100/150/200%`，含 info/error、长无空格、主/设置多 Toast、壁纸/glass、reduced-motion、action 长标签/焦点、Stage/Wall 以及设置滚动到底。产品经理逐图验收结论“验收通过（可交付 PR，附 3 条非阻塞建议）”；采纳其设置卡片完整露出建议改为 `toastH+16`，并补 Stage/Wall 截图与断言后复导出。
- 非阻塞观察与限制：`BreakAll` 仍可能产生词内断行或句号孤行，属 MyGo 当前公开换行能力（前评审已接受）；880 split 宽度下 Toast 仍可瞬时覆盖信息行 Like/More（测试显式排除，底部控制条均已避开）；无头截图与 Windows 原生无窗口测试不替代真实 DPI、字体回退、系统焦点/读屏与悬停滚轮验收；未改版本号、未创建 tag 或发布 Release，也未自行合并 PR。
- 集成状态：实现提交 `16085a9`；[远端 CI 50544171681](https://github.com/11ximi/Lite-Music/actions/runs/50544171681) 的 `Check and test` 与六平台打包（Windows amd64/arm64、macOS amd64/arm64、Linux amd64/arm64）全部成功，功能 PR 未创建 Release。

## 全局底座与代表页面（中性基线）

按 ArcMD 源码重新落一轮底座，不沿用前期逐页定制框架：

- 外壳与侧栏：保留 8 DIP 外缘与 232 DIP 侧栏；窗口外层与侧栏共用中性灰壳面，导航选中改为白色/主题承载面胶囊，图标用强调色，未选中图标降为次级文字色；歌单选中同规则。
- 工具栏与纸面：顶部上下文栏从内容上的半透明遮罩改为纸面外的独立工具栏（`mainHeaderHeight` 46 DIP 起，含安全区与空白拖动带、返回/前进与 `来源 / 标题`），移除 `glass.ScrollEdge`；内容区是一张圆角 12 DIP 的不透明纸面卡片（1 DIP hairline、轻阴影、统一裁剪），播放栏仍浮于纸面底部并保留原预留；底栏内部恢复早期三段式布局（左曲目信息/喜欢、中间传输与进度、右工具区），较窄时隐藏时间并收缩中间列。页面 `insets` 顶部改为纸面内边距，不再为标题栏额外留空。
- 配色与设置窗口：`paletteFor` 改为中性灰白/深灰表面（浅色纸面 `#fbfaf8`、壳面 `#f1f0ec`；深色纸面 `#232220`、壳面 `#1b1a18`），保留单一强调色；设置窗口右面板圆角 12 DIP、轻阴影，导航选中为承载面胶囊，分组卡使用主题 `surface` 与 hairline，设置行间距略收紧。设置仍是独立窗口，不改为主窗内模态。
- 代表页面（首页）：通过共享 `pageHeader` 排版日期与问候，作为后续页面迁移的样板。
- 页面铺开：首页自定义分区的每日推荐卡改为中性 `surface` 卡片（标题/歌手/播放与登录/可选前三首/封面，移除渐变底、唱片堆叠、扫光与持续动画）；分区详情页头改用普通封面；详情、搜索、专辑/歌手、歌单、电台、播客、已购、状态与骨架继续复用共享 `pageHeader`、`detailHeader`、卡片与行组件，不再保留页面级专用外观框架。设置仍沿用独立窗口的 modal 式壳面与嵌纸布局。
- 其他页面收口：详情页头统一为紧凑中性布局（封面 112/96 DIP、10 DIP 圆角、hairline 边框、无重阴影、说明文字用次级色），歌单/专辑/歌手/播客/喜欢/分区共用；搜索类型、歌手 Songs/Albums、少量电台切换从旧自绘胶囊改为 MyGo 官方 `ui.Segmented`，与设置页控件密度一致；喜欢页封面改为主题表面与心形图标。
- 设置侧栏分组：按「偏好设置（通用/播放/桌面歌词）」「内容与音源（音源/播客/缓存）」「高级（快捷键/实验性功能）」排列，组间用 1 DIP hairline 与次级小标题分隔，平台能力项仍按条件显示，文案走 `i18n.T`。
- 外壳玻璃与层次：中性色板改为偏冷的灰白/深灰纸面，玻璃外壳带青灰染色并与纸面明显区分；纸面与设置面板圆角增至 14 DIP、阴影加深；侧栏选中/悬停/搜索框改用半透明外壳状态，不再用实色卡片盖住玻璃。默认窗口材质改为 `glass`（系统材质/Acrylic），设置版本升到 2，旧版默认 `opaque` 配置升级为玻璃并保留自定义不透明度。

验证与截图：`make check` 通过（格式、版本、模块校验、Go/MyGo vet、全量纯 Go 测试与六平台交叉编译；`/tmp/lite-make-check.log`）。`MM_FRAMES=/tmp/lite-arc-base-frames` 导出 188 张（首页、歌单、空/错/加载态、键盘焦点、浅深主题、`1180×780/880×580/640×420`、设置页全页与缩放矩阵、工具栏上下文），人工检查首页与设置浅深/窄窗及歌单页；底栏三段式调整后另导出 `/tmp/lite-bar-frames` 22 张并复制到 `D:\\tmp\\LiteArcBarFrames` 与 `~/tmp/LiteArcBarFrames`。未做 200% 与极端窄窗的新专项断言，也不代表 Windows 真机视觉/DPI 验收。

## 验收与最终合入条件

改动跑通相关测试与构建，涉及共用 UI/发布前再跑 `make check` 并保留必需 CI；新交互用针对性 Tester 测试覆盖，不再强制 `-count=5` 或多分辨率/文本缩放矩阵。`tt.Untracked()`、`tt.OwnedWrites()`、`tt.StaticEffects()` 仍要求无异常。界面变化导出默认窗口的 `MM_FRAMES` 截图目检即可；文档与工作流改动不假造界面截图。

界面改造以默认窗口、默认字号和浅/深主题截图目检为主，有前后对照即可；除非用户明确要求，不做多分辨率、DPI、125/150/200% 文本缩放矩阵，也不把极端窄窗或单个控件的像素/尺寸断言当作验收门槛。正常功能状态、键盘焦点、滚动与空闲零帧仍用相关 Tester 测试覆盖。普通文本对比度目标 `4.5:1`，关键边界和焦点 `3:1`；透明表面检查实际合成结果。

回归路径至少包含：

1. 选择音源 → 首页/搜索 → 打开歌单 → 播放 → 切歌/暂停/跳转/音量 → 切源浏览，当前播放及队列仍正确。
2. 歌曲列表 → 下一首播放/追加队列 → 移除/调序/清空待播 → 定位当前曲目，源歌单不被意外写回。
3. 设置 → 改主题/壁纸/材质 → 修改快捷键或制造错误 → 滚动 → 修复/关闭，反馈可见、布局稳定、焦点不丢失。
4. Windows 主窗/托盘 → 桌面歌词 → 锁定/恢复 → 最小化/退出，既有系统行为与资源释放保持正确。

总 PR 回 `main` 前还需：同步稳定分支修复，必需检查通过，计划交付页面按默认窗口完成目检，记录兼容性和设置迁移，完成 Windows 11 安装包基本播放/托盘/快捷键/桌面歌词冒烟。标题栏拖动/最大化/Snap、多屏、透明关闭、高对比度、reduced-motion 等按实际支持范围给出结果；不再单独要求 DPI 或文本缩放矩阵。macOS/Linux 只有 CI 证据时仍标注实验性；编译或 PNG 不能代替真机验证。

当前阶段 1 至阶段 3 已完成实现和本地/截图验收，阶段 0–3 的集成状态以各自 PR 为准；阶段 4 前六批已完成实现、本地检查与截图验收，页面状态适配已完成，待各 PR 集成与真机验收后整体判断阶段完成；阶段 5 播放栏、播放页与桌面歌词三批均已实现并通过本地/截图验收，待 PR 集成与 Windows 真机验收后整体判断阶段完成；阶段 6 第一批设置窗口与设置页、第二批模态弹窗、第三批共享菜单与浮层、第四批 Toast 收口均已实现并通过本地/Windows 无窗口检查与前后截图验收，待 PR 集成与 Windows 真机验收，阶段 7 待实施。本轮未改包版本或创建发布 tag。
