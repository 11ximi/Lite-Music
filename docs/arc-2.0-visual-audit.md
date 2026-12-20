# Arc 2.0 当前版本与 main 逐页视觉质检

日期：2026-12-20  
比较对象：当前 `dev/2.0`（PR [#41](https://github.com/11ximi/Lite-Music/pull/41)，包含 `39c2f3c`）与 `origin/main`。  
结论：**当前不能交付，不能把 PR #41 合入 `main`。**

这份审计以真实渲染 PNG 为主要证据。当前版本重新运行了：

```sh
MM_FRAMES=/tmp/lite-arc-current-full go test -count=1 -timeout 1200s -run 'Frames' ./internal/app
```

生成 2146 张截图；`origin/main` 同样运行截图夹具生成 209 张基线图。当前截图目录是 `/tmp/lite-arc-current-full`，main 基线目录是 `/tmp/lite-main-full`。两位评审实际读取了两套目录中的代表性截图，并检查了浅色、深色、640×420、880×580、1180×780、1500×900、150% 和 200% 字体缩放。

## 结论分级

- **阻塞**：真实截图已经证明页面在目标尺寸或状态下截断、重叠、操作不可达、对比度失效，不能交付。
- **重要**：主要流程可用，但页面仍有明显半成品观感或状态不完整，需要在最终合入前处理。
- **可接受**：相对 main 有明显改善，当前截图没有发现会阻止主流程使用的问题；仍需真机验证的部分单独列出。

## 逐页审计

### 1. 主窗外壳、顶部栏与首页

相对 main，当前版本增加了统一 Arc 外壳、侧栏、页面上下文栏、固定前进/后退槽位、内嵌内容纸面和悬浮播放栏。首页的列表密度、导航层级和播放入口比 main 清楚，首页每日精选恢复了封面配色、叠放封套、唱片和动效。

当前状态：**可接受，但首页仍有完成度问题。**

证据：

- 当前首页：[arc-home-1180x780-light.png](/tmp/lite-arc-current-full/arc-home-1180x780-light.png)、[arc-home-card-1180x780-s1-light.png](/tmp/lite-arc-current-full/arc-home-card-1180x780-s1-light.png)、[arc-home-card-880x580-s1-light.png](/tmp/lite-arc-current-full/arc-home-card-880x580-s1-light.png)。
- 当前顶部栏：[arc-topbar-home-light-1180x780.png](/tmp/lite-arc-current-full/arc-topbar-home-light-1180x780.png)、[arc-topbar-minimum-dark-640x420.png](/tmp/lite-arc-current-full/arc-topbar-minimum-dark-640x420.png)。
- main 首页基线：[home-complete-1180x780-dark-false.png](/tmp/lite-main-full/home-complete-1180x780-dark-false.png)、[home-ready-1180x780-dark-false.png](/tmp/lite-main-full/home-ready-1180x780-dark-false.png)。

仍需处理：

- 首页只有一个 hero 时，主内容下方留下大面积空白；`arc-home-card-1180x780-s1-light.png` 和 `arc-home-card-1500x900-s1-light.png` 的主体下方没有足够的次级内容层级。
- 首页日期、hero eyebrow、侧栏账号入口和 hero Sign In 存在信息重复；中英文混排也没有统一语言策略。
- 880 宽 hero 已修复光晕偏移，但窄窗封套/唱片的退化策略仍应明确为“等比缩小”或“隐藏完整装饰”，不能依赖占位矩形。

### 2. 侧栏导航、搜索与搜索建议

相对 main，当前版本增加了音源切换、分组导航、历史/建议弹层、清除搜索和页面上下文，功能明显完整。

当前状态：**阻塞。**

证据：

- 当前搜索长文本：[arc-topbar-search-long-880x580.png](/tmp/lite-arc-current-full/arc-topbar-search-long-880x580.png)。长查询与清除按钮重叠的问题已经修复。
- 当前建议弹层：[arc-menu-search-suggest-640x420-light-200-bottom.png](/tmp/lite-arc-current-full/arc-menu-search-suggest-640x420-light-200-bottom.png)。
- main 搜索基线：[search-darkfalse-typedtrue.png](/tmp/lite-main-full/search-darkfalse-typedtrue.png)。

必须处理：

- 640×420@200% 的搜索建议弹层会撑出窗口或遮挡底部内容，建议项/清除行无法稳定完整显示。弹层需要按窗口安全区做上下翻转、最大高度和滚动，不能只靠静态高度。
- 搜索页面存在 breadcrumb、eyebrow 和大号查询标题重复呈现的问题；`arc-topbar-search-long-880x580.png` 同一查询在三个位置出现，信息层级过重。
- 侧栏文字和图标没有跟随正文 TextScale 一致增长。当前 200% 截图中正文已经明显放大，侧栏仍保持较小字号，造成外壳和内容层级反转。

### 3. 歌单、专辑、歌手、播客和电台集合

相对 main，当前版本使用统一卡片、列表行、主题表面和独立播放动作，结构更接近完整桌面播放器。

当前状态：**可接受，但密度不统一。**

证据：

- [library-playlist-1180-light.png](/tmp/lite-arc-current-full/library-playlist-1180-light.png)
- [library-album-1180-light.png](/tmp/lite-arc-current-full/library-album-1180-light.png)
- [library-artist-1180-light.png](/tmp/lite-arc-current-full/library-artist-1180-light.png)
- [library-podcast-1180-light.png](/tmp/lite-arc-current-full/library-podcast-1180-light.png)
- [col-radio-many-light.png](/tmp/lite-arc-current-full/col-radio-many-light.png)

仍需处理：

- 播客和电台集合页在内容较少时空白比例仍然很大，卡片密度没有与专辑/歌手页统一。
- 头图占位状态仍不统一：部分媒体卡使用音符占位，部分页面使用没有语义的纯色空块，见 `library-album-1180-light.png` 与 `library-podcast-1180-light.png`。
- 这些页面的 640×420@200%、真实中文字体回退和长标题仍需要 Windows 实机复核。

### 4. 歌曲行、搜索结果、队列与播放栏

相对 main，当前版本增加了来源、不可播放原因、选中态、独立操作、定位入口和悬浮播放栏，业务信息比 main 更完整。

当前状态：**重要问题。**

证据：

- [rows-state-playing-light.png](/tmp/lite-arc-current-full/rows-state-playing-light.png)
- [rows-search-1180-s1.5-light.png](/tmp/lite-arc-current-full/rows-search-1180-s1.5-light.png)
- [np-queue-640x420-light-200.png](/tmp/lite-arc-current-full/np-queue-640x420-light-200.png)
- [player-1180-s1-light.png](/tmp/lite-arc-current-full/player-1180-s1-light.png)
- [player-error-s2-light-bar.png](/tmp/lite-arc-current-full/player-error-s2-light-bar.png)

必须处理：

- 640×420@200% 下长标题、来源、时长和队列底部行互相争夺空间，部分标题只能留下很短的省略结果。需要重新定义标题/来源/时长的弹性列和最小可见宽度。
- 队列在最小窗口下底部行被播放栏和视口边界裁切，不能只依靠用户滚动才能确认当前队列。
- 播放栏错误副文案在 `player-error-s1-light.png`、`player-error-s2-light-bar.png` 中过早省略，错误本身不可读。短错误应保留完整文本，长错误应使用 Toast 或独立 Retry 操作。
- 播放栏的 transport、Like、歌词、队列等工具语义层级仍然相近，静音强调色容易被理解成错误状态。

### 5. Now Playing：歌词页

相对 main，当前版本增加了完整播放页、歌词滚动、当前行选中、译文、逐字进度、焦点和空歌词状态。最新歌词修复已经补上中英文空格、顶部留白、上下渐隐和未唱词正文色。

当前状态：**重要，窄窗仍未完成。**

证据：

- [np-matrix-1180x780-light-100.png](/tmp/lite-arc-current-full/np-matrix-1180x780-light-100.png)
- [np-matrix-1180x780-light-200.png](/tmp/lite-arc-current-full/np-matrix-1180x780-light-200.png)
- [np-matrix-880x580-light-200.png](/tmp/lite-arc-current-full/np-matrix-880x580-light-200.png)
- [np-single-640x420-light-100.png](/tmp/lite-arc-current-full/np-single-640x420-light-100.png)
- [np-single-640x420-light-200.png](/tmp/lite-arc-current-full/np-single-640x420-light-200.png)
- [np-lyrics-empty-1180x780-light.png](/tmp/lite-arc-current-full/np-lyrics-empty-1180x780-light.png)
- [np-lyrics-hotcomment-640x420-light-200.png](/tmp/lite-arc-current-full/np-lyrics-hotcomment-640x420-light-200.png)
- main 播放页基线：[nowplaying-lyrics-light.png](/tmp/lite-main-full/nowplaying-lyrics-light.png)（如存在于基线夹具）。

仍需处理：

- 640×420@200% 下歌曲标题、标签栏、歌词正文和底部控制区仍然挤在一起，部分状态只能依靠裁切保留内容。需要明确单列窄布局：上方歌曲信息可滚动、标签横向滚动、歌词区保留固定安全高度。
- 200% 下首行或当前行靠近标签下划线，渐隐虽已加入，仍可能把可读的整行裁成半行；滚动应吸附到完整行，而不是只保证当前行中心点。
- 歌词页在空态、热评态和正常态的垂直定位不一致，需统一内容区的安全边距和 Toast 避让。

### 6. Now Playing：Stage / 律动

相对 main，当前版本恢复了 Flow、Steps、Tilt、逐词/逐字入场、火花和间奏呼吸，并且已在 Windows 关闭通用动画效果时确认律动仍运行。

当前状态：**功能已恢复，但视觉完成度仍需重新定义。**

证据：

- [np-stage-flow-1180x780-light.png](/tmp/lite-arc-current-full/np-stage-flow-1180x780-light.png)
- [np-stage-flow-motion-light.png](/tmp/lite-arc-current-full/np-stage-flow-motion-light.png)
- [np-stage-tilt-sparks-1180x780-dark.png](/tmp/lite-arc-current-full/np-stage-tilt-sparks-1180x780-dark.png)
- [np-stage-flow-640x420-light-200.png](/tmp/lite-arc-current-full/np-stage-flow-640x420-light-200.png)

当前仍像半成品的地方：

- Flow 在某些帧只显示当前词或少数词，未唱词隐藏、旋转和间距变化让画面像渲染残留；需要产品明确是“当前词舞台”还是“整行歌词舞台”。如果是前者，必须加强舞台的运动因果和视觉焦点；如果是后者，必须保留整行可预读文本。
- Steps/Tilt 的大字在 640×420@200% 下接近标签和底部字幕安全线，需保证整行落在舞台安全区。
- “律动效果”菜单、Flow/Steps/Tilt 的选择和 reduced-motion 行为虽然有测试，但真实 Windows 字体、DPI 和音频播放仍未完成实机验收。

### 7. Now Playing：Queue

相对 main，当前版本有来源列、不可播放状态、清空/定位工具和虚拟队列。

当前状态：**阻塞。**

证据：[np-queue-640x420-light-200.png](/tmp/lite-arc-current-full/np-queue-640x420-light-200.png)、[np-queue-640x420-dark-200.png](/tmp/lite-arc-current-full/np-queue-640x420-dark-200.png)、[np-queue-880x580-light-200.png](/tmp/lite-arc-current-full/np-queue-880x580-light-200.png)。

- 640×420@200% 虽已让五个标签完整出现，但队列内容的底部仍被视口截断，长标题/来源/时长列仍挤压。
- 清空与定位图标在不同窗口宽度下会压缩标签可用空间；需要统一“标签优先、工具折叠或移入菜单”的规则。
- 队列行需要明确当前曲、来源、不可播放原因、时长和更多操作的优先级，不能在窄窗同时保留所有列。

### 8. Now Playing：Wall、评论、节目和字幕

相对 main，当前版本补齐了 Wall 网格、评论列表/错误/空态、播客 About、字幕模型/失败/行内容。

当前状态：**重要问题。**

证据：

- [np-wall-300-1180x780-light.png](/tmp/lite-arc-current-full/np-wall-300-1180x780-light.png)
- [np-wall-7-640x420-light-200.png](/tmp/lite-arc-current-full/np-wall-7-640x420-light-200.png)
- [np-comments-list-1180x780-light.png](/tmp/lite-arc-current-full/np-comments-list-1180x780-light.png)
- [np-comments-error-1180x780-light.png](/tmp/lite-arc-current-full/np-comments-error-1180x780-light.png)
- [np-show-1180x780-dark.png](/tmp/lite-arc-current-full/np-show-1180x780-dark.png)
- [np-captions-lines-1180x780-light.png](/tmp/lite-arc-current-full/np-captions-lines-1180x780-light.png)
- [np-captions-failed-1180x780-light.png](/tmp/lite-arc-current-full/np-captions-failed-1180x780-light.png)

必须处理：

- Wall 在短队列/窄窗下会留下半张卡片贴在左缘，网格没有吸附到完整卡片；需要裁切或重新居中到整卡边界。
- 640×420@200% 的 Wall 网格、头部、底部播放条互相争空间，当前只保证局部可见，不是完成的窄窗布局。
- Wall 标签在宽窗时停在右侧内容区，而网格横向铺满，页面主轴不一致。
- 评论、节目和字幕 1180 宽基本可用，但没有证明最小窗、200%、长评论、失败 Retry 与底部播放条避让全部完成。

### 9. 设置各页

相对 main，当前版本提供统一设置外壳、独立导航、主题/壁纸/材质、播放、桌面歌词、快捷键、缓存、播客、实验功能和错误反馈。

当前状态：**阻塞。**

证据：

- [arc-settings-general-780x640-light-100.png](/tmp/lite-arc-current-full/arc-settings-general-780x640-light-100.png)
- [arc-settings-general-780x640-light-200.png](/tmp/lite-arc-current-full/arc-settings-general-780x640-light-200.png)
- [arc-settings-cache-640x420-light-200.png](/tmp/lite-arc-current-full/arc-settings-cache-640x420-light-200.png)
- [arc-settings-podcasts-640x420-light-200.png](/tmp/lite-arc-current-full/arc-settings-podcasts-640x420-light-200.png)
- [arc-settings-shortcuts-640x420-light-200.png](/tmp/lite-arc-current-full/arc-settings-shortcuts-640x420-light-200.png)
- [arc-settings-desktop-lyrics-640x420-light-200.png](/tmp/lite-arc-current-full/arc-settings-desktop-lyrics-640x420-light-200.png)

必须处理：

- 640×420@200% 下导航侧栏换行，内容底部和开关/卡片内容不可见；必须把最小窗当作独立布局，而不是把 780×640 布局缩放到更小窗口。
- Toast 会覆盖设置内容或错误槽，设置页需要为 Toast、底部卡片圆角和滚动条预留稳定安全区。
- 桌面歌词自定义颜色控件已修复 200% 宽度，但全设置页仍需要实际滚动到底截图证明最后一行可达。
- 暗色设置页二级说明文字对比度不足，不能只依赖主题默认 muted。

### 10. 桌面歌词

相对 main，当前版本增加了完整工具栏、滚动模式、单/双行、字号、颜色预设、自定义颜色、错误状态、锁定提示和取色交互。

当前状态：**重要问题。**

证据：

- [desktop-light-toolbar-white.png](/tmp/lite-arc-current-full/desktop-light-toolbar-white.png)
- [desktop-light-karaoke-white.png](/tmp/lite-arc-current-full/desktop-light-karaoke-white.png)
- [desktop-light-invalid-white.png](/tmp/lite-arc-current-full/desktop-light-invalid-white.png)
- [desktop-dark-singletrue-size48-long-contrast.png](/tmp/lite-arc-current-full/desktop-dark-singletrue-size48-long-contrast.png)
- [desktop-light-lock-notice-white.png](/tmp/lite-arc-current-full/desktop-light-lock-notice-white.png)
- main 基线：[desktop-single-true-long.png](/tmp/lite-main-full/desktop-single-true-long.png)。

已修复：

- CJK 与英文之间的空格已恢复。
- ColorWell 已调整为 46 DIP，并与输入框和取色按钮对齐。

仍未完成：

- 壁纸对比截图中背景纹理直接穿透歌词，浅色文字的可读性依赖偶然背景；需要稳定的对比保护策略，而不是只加文字阴影。
- 禁用取色按钮在部分主题下几乎不可见，应该保留清楚的禁用边界和 Tooltip。
- 深色外观叠加浅色壁纸时，主题色和阴影的对比不足。
- 桌面歌词是真实窗口、置顶、穿透、混合 DPI、多屏和字体回退场景，当前只有无头截图和交叉编译证据，不能宣称完成。

### 11. 菜单、弹窗、Toast、材质和壁纸

相对 main，当前版本建立了统一 raised 面板、scrim、Toast、错误强调色和菜单行样式。

当前状态：**重要问题。**

证据：

- [arc-menu-song-menu-640x420-light-200.png](/tmp/lite-arc-current-full/arc-menu-song-menu-640x420-light-200.png)
- [arc-menu-search-suggest-640x420-light-200-bottom.png](/tmp/lite-arc-current-full/arc-menu-search-suggest-640x420-light-200-bottom.png)
- [arc-dialog-delete-nospace-640x420-light-200-bottom.png](/tmp/lite-arc-current-full/arc-dialog-delete-nospace-640x420-light-200-bottom.png)
- [arc-dialog-close-tray-error-640x420-light-200.png](/tmp/lite-arc-current-full/arc-dialog-close-tray-error-640x420-light-200.png)
- [arc-dialog-signin-qr-640x420-light-200.png](/tmp/lite-arc-current-full/arc-dialog-signin-qr-640x420-light-200.png)
- [arc-toast-main-error-640x420-light-200.png](/tmp/lite-arc-current-full/arc-toast-main-error-640x420-light-200.png)
- [arc-toast-nowplaying-error-1180x780-light-200.png](/tmp/lite-arc-current-full/arc-toast-nowplaying-error-1180x780-light-200.png)
- [arc-wallpaper-error-640x420-dark.png](/tmp/lite-arc-current-full/arc-wallpaper-error-640x420-dark.png)

必须处理：

- 长菜单和搜索建议在最小窗 200% 下会贴边或被裁，必须统一使用窗口 rect + EdgeMargin 的高度钳制和翻转。
- 删除弹窗长正文、关闭托盘错误、登录 QR 在最小窗 200% 下依赖滚动或发生挤压；错误区、正文滚动区、QR 和固定动作栏需要明确分区。
- Toast 长错误会在 Now Playing 空态上方遮挡主要文案；Toast 需要固定在内容安全区并限制最大行数/关闭入口。
- 材质/壁纸模式不能让文字对比度随背景纹理变化到不可读。



## 设计师复核补充

UI 设计师基于当前 2146 张截图和 main 基线进一步确认了以下问题：

- 当前版本是结构性重做，主壳、侧栏、播放器、Now Playing、设置和错误状态已经形成统一 Arc 骨架，不能简单归类为“只换皮”。但骨架完整不等于页面完成。
- 首页 `Playlists` 区域在 [arc-home-1180x780-light.png](/tmp/lite-arc-current-full/arc-home-1180x780-light.png) 只有标题，没有列表、加载 skeleton、空态或 `View All`，而侧栏已有歌单。这是明确的半成品状态。
- 播放栏 tooltip 在 [player-focus-Open Now Playing-light-bar.png](/tmp/lite-arc-current-full/player-focus-Open%20Now%20Playing-light-bar.png) 被窗口上边界切掉，Tooltip 需要根据窗口边界翻转。
- 菜单焦点在 [arc-menu-source-focus-640x420-dark-200.png](/tmp/lite-arc-current-full/arc-menu-source-focus-640x420-dark-200.png) 主要依赖填充色，selected、hover、keyboard focus 区分不足，必须统一 2px focus ring。
- 资源页在 200% 下同样受窄窗约束影响：[arc-settings-sources-real-640x420-light-200.png](/tmp/lite-arc-current-full/arc-settings-sources-real-640x420-light-200.png) 路径被截断且没有全文查看机制；[arc-settings-cache-640x420-dark-200.png](/tmp/lite-arc-current-full/arc-settings-cache-640x420-dark-200.png) 后续内容被大字号推到窗口外；[arc-settings-shortcuts-780x640-light-200.png](/tmp/lite-arc-current-full/arc-settings-shortcuts-780x640-light-200.png) 底部快捷键行被切掉。
- Comments 当前有列表、空态和失败态，但截图没有发表评论/回复/登录后动作；必须明确它是只读评论页，或补齐交互闭环。
- Captions 页面已有正常行和失败 Retry，但 [np-captions-note-1180x780-light.png](/tmp/lite-arc-current-full/np-captions-note-1180x780-light.png) 的内容密度偏低，缺少 processing、unsupported、retrying 等完整状态。
- 低优先级但真实存在：深色 segmented active 对比不足、长标题只有省略没有更强的全文发现机制、Wall 键盘操作发现性弱、桌面歌词 toolbar 需要更明显的首次使用提示。

当前版本完成了大量 Arc 视觉基础设施，相比 main 在页面统一性、列表密度、播放页结构、设置层级、无障碍语义和错误反馈上都有真实改进。但当前仍有以下未完成的 Arc 核心验收条件：

1. 640×420 最小窗口可用。
2. 200% TextScale 下所有页面无截断、重叠和不可达操作。
3. Now Playing 的歌词、队列、Wall、评论、节目和字幕保持完整窄窗布局。
4. 设置内容和错误反馈不被 Toast 或窗口边界遮挡。
5. 菜单、弹窗、Toast 根据窗口安全区动态钳制。
6. 桌面歌词在壁纸、深浅外观和真实窗口环境下保持稳定对比。
7. Windows 实机 DPI、字体回退、置顶、穿透、多屏、拖动、媒体键和全局快捷键完成验收。

因此，PR #41 当前应继续保持未合并状态。下一阶段应按上述阻塞项建立独立修复批次，每批完成真实截图矩阵、产品经理/UI 设计复验和 `make check` 后再继续最终合入。
