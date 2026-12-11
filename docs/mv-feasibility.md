# 播放器内 MV 播放技术预研

研究日期：2026年12月10日。仓库提交基线：`386017b2f7914ad02af885e40c52bf40cdecaafb`；本报告分析时的依赖为 **MyGo v0.9.0**，2026年12月12日项目已升级到 v0.11.1，接入前需按新版本重新核实 `ui/video` 的接口与行为。本报告包含源码分析和接入建议，尚未实现 MV 或运行媒体性能测试。

证据标记：**已核实**指读到的仓库代码或上游原文；**推论/建议**指据此提出的设计；**待验证**指必须在目标系统实测才能成立的结论。下文所有验收数字均为**建议门槛，不是测量结果或现有性能承诺**。本次环境是 Linux/WSL2，未启动播放器，未验证任何目标平台的硬解、音画同步、功耗或安装包体积。

## 1. 结论与范围

**有条件可行，建议先复用 MyGo v0.9.0 已有的 `ui/video`，以一个引擎播放 MV 自身的音轨和画面，独占应用内的有声播放权。** 首期范围宜限定为本地或可直接访问的 SDR MP4、H.264 + AAC、最高 1080p30、单个活动 MV。先验证系统解码和音频交接，再接入有权限、已验证的在线 MV 数据。若系统缺少能力，保留歌曲播放入口并明确说明 MV 不可用。

不建议为此先引入 `unitedrhino/audio`：它解决音频帧的编解码、重采样和 PTS 连续性，不提供视频解码、画面嵌入、音视频统一时钟或声音设备输出。[A1–A4] 本仓库已有音乐解码和输出；增加该库仍要另外完成整条视频链路，还会增加依赖及 AAC 来源许可核查。

主要难点已经从“有没有视频控件”转为：

1. 现有音源没有 MV 契约和 MV 解析实现；服务是否返回可播放地址、账号/地域限制均未实测。
2. `video.OpenURL` 只有 URL 参数，不能直接传递 `music.Stream.Headers`；受 Cookie/Referer 等保护的 MV 不能假定可直连。
3. 现有音乐输出有提前混音，MV 引擎另行输出声音；必须验证交接时残留缓冲、媒体键路由和失败恢复。
4. 硬解由系统、驱动、插件及素材共同决定；Linux 当前路径还包含 CPU 平面复制与 GPU 上传。
5. MyGo 的视频状态与可视视图有关，关闭/隐藏视图并不等于关闭有声 MV；应用必须拥有完整生命周期。

因此，**适合开展有门槛的技术原型，现有证据不足以宣布三平台 MV 功能已经可交付**。若后续要求统一所有容器、分离音视频清单、DRM、HDR 或无条件硬解，需要重新评估；这些不属于首期范围。

## 2. 资料方法与可信边界

按要求先检索 Context7：

- 查询 `unitedrhino/audio`，只返回不同项目 `/xaionaro-go/audio`，没有找到目标库；未把该结果当作目标库事实。改读指定项目固定提交的 README、`go.mod`、`transcode/transcode.go`、`aac/doc.go` 和 LICENSE。[A1–A5]
- 查询 `/egoist/mygo` 的 `0.9.0`，服务明确表示没有该版本索引，返回邻近 **v0.9.2**。它只用于定位资料；关于本项目的判断逐项回到本地模块缓存的 **v0.9.0 原始源码**核实。[M1–M9]
- 查询 `/mpv-player/mpv`，用于备选方案的 render API、硬解选项和许可。其结果是滚动上游资料，不代表已选定可发布的二进制版本；另读官方 `render.h` 核对。[X1–X3]

Context7 检索没有覆盖完整的系统 SDK、全部 GStreamer 插件及其许可组合；这部分采用 MyGo 固定版本源码、Microsoft/GStreamer/FFmpeg 官方原文，并在相关处说明边界。[X4–X6] 外部查询只发送公开库名、版本和公共技术问题，没有上传本仓库代码、账号、Cookie、签名地址或其他私密数据。没有执行下载的外部代码，也没有采信 README 的性能数字为本项目结果。

## 3. 参考项目 `unitedrhino/audio` 能借鉴什么

公开参考固定为提交 `8c23c85201bbebd21c436774ed5ecaddeb9c7443`（提交日期 2026-12-07），避免 `main` 后续变化。[A1]

**已核实：**该项目面向实时音频编解码与流式转码；`transcode.New(Config)` 创建流水线，`Push(payload, pts)` 输出带时间信息的音频 `Frame`。它按输入样本累计计算期望时间戳，校验时间连续性，处理采样率转换、编码延迟及尾帧有效样本。README 明确把容器、RTSP/RTP 打包和播放排除在其范围外。[A1、A3]

可借鉴的是样本计数驱动 PTS、显式记录 codec delay、对时间戳间断设定错误语义，以及用独立参考素材验证解码正确性的做法。**音频帧 PTS 正确不等于声音已经在扬声器播放，也不等于视频帧已经在屏幕呈现**；移植时间戳计算仍解决不了显示队列、设备缓冲和系统时钟同步。

`go.mod` 写明 Go 1.27.0，直接依赖包括 `mediacommon/v2 v2.9.6`、固定提交的 `waxflow`、`purego v0.10.1`、`simd v1.14.0`；部分 Opus 实现以内部代码形式携带。不能仅凭 require 列表判断全部来源，也不能因为核心零 cgo 就认定不存在原生运行时依赖：README 区分纯 Go Opus 和可选 Linux `purego`/系统 libopus 路径。[A1、A2]

许可方面，根 LICENSE 是 Apache-2.0；README 逐项列出第三方来源，尤其说明 AAC 数值表源自 FFmpeg 的 `aactab.c`（上游称 data-only artifact），相关摘取及再分发义务仍待确认。`aac/doc.go` 记录来源提交和校验值，并明确不评估 AAC 专利许可。[A1、A4、A5] 这不是认定其违规，但足以说明不能把“Apache-2.0 / 纯 Go”简化成无需进一步核查。首期不增加该依赖。

## 4. 本仓库当前架构与改动边界

### 4.1 Source：当前只提供音频

**已核实：**[ `music.go`](../internal/music/music.go) 的 `Track` 没有 MV ID、MV 可用性或版本关系；`Stream` 表达音频 URL、Type、Quality、Size、Gain/Peak、Headers；`Source.Stream(id, quality)` 的注释和实现用途均为音频。`Source.Can` 是即时能力查询，应用 [sources.go](../internal/app/sources.go) 的 `capabilities` 列表没有 MV。

| 音源 | 已读证据与当前支持 | MV 数据结论 |
| --- | --- | --- |
| 网易云 | [source.go](../internal/netease/source.go)、[convert.go](../internal/netease/convert.go)、[playback.go](../internal/netease/playback.go)；`trackOf` 转成统一歌曲模型 | 没有 MV 能力或解析方法，转换没有保留 MV 关联。未核验服务当前是否返回关联字段或可播放 URL |
| QQ 音乐 | [source.go](../internal/qqmusic/source.go)、[api.go](../internal/qqmusic/api.go)、[playback.go](../internal/qqmusic/playback.go)；`tracks` 维护歌曲和音频 media MID | 当前 media MID 用于音频，不能据此作为 MV VID；没有 MV 列表、详情或播放地址解析 |
| 酷狗 | [source.go](../internal/kugou/source.go)、[convert.go](../internal/kugou/convert.go)、[catalog.go](../internal/kugou/catalog.go) | 搜索提示请求含 `MVTipCount` 只说明请求了该类提示，不能证明支持 MV；歌曲 ID 编码、播放路径均未接入 MV |
| 本地 | [scan.go](../internal/local/scan.go)、[formats.go](../internal/local/formats.go)；扫描扩展名是 mp3/flac/ogg/wav/m4a/aac | 当前没有 MP4/MKV 等视频扫描入口。读取 M4A 的音轨不代表提供视频支持 |

这里能证明的是**本项目尚未暴露 MV 支持**，不是这些服务没有 MV。没有使用真实账号调用在线接口，不能承诺任一源首期可接入，更不能根据歌曲同名搜索自动认定对应 MV。

**建议契约（尚未实现）：**使用可选 MV Provider 接口和 `Can("mv")`，避免把必选 `Source` 接口扩大到所有源。区分“源支持查询”“此曲有候选”“当前账号可播放”；MV 有独立 ID、标题、版本/演出类型、时长、封面、分辨率/码率/编码、资源种类（完整 MP4 或清单）、过期信息及请求头。允许一首歌对应零个或多个 MV；歌曲时长、MV 时长、音频 quality 均不可互相代替。解析操作支持取消、超时、源代次检查，源关闭/退出登录后旧结果不再生效。

源接入前逐一留存脱敏样本：无 MV、单/多版本、无权播放、登录过期、区域限制、403、过期 URL、带请求头、重定向、Range 和错误 MIME。只在有可验证的授权数据链路后启用入口。

### 4.2 Player：有队列和音乐输出，没有统一媒体所有权

**已核实：**[player.go](../internal/player/player.go) 的 `Player` 在主线程维护队列、随机/循环、电台、播放意图和代次 `gen`；后台加载通过 `post` 回主线程，过期流会关闭。`open` 调 `Source.Stream`，打开缓存/下载，交给音频解码后创建 `audio.NewPlayer`。`Position` 基于音频输出位置；`Seek` 有淡出和代次处理；系统 `NowPlaying` 命令直接进入音乐 Player。

`New` 设置 `audio.LatencyPlayback`；`stop` 暂停后延迟 100 ms 关闭旧播放器。MyGo v0.9.0 的混音提前量配置为 250 ms，`Pause` 修改播放标志，`Close` 关闭该 voice；公共接口没有“返回时所有已提交设备样本都已播放完”的交接确认。[M8] **100 ms 是当前资源关闭策略，不是已验证的静音等待时间；250 ms 也不是每台设备的残留声精确值。**

[ahead.go](../internal/player/ahead.go) 还会下载下一首，[stream.go](../internal/player/stream.go) 在无磁盘目标时累积下载到内存；32 MiB 只是初始预分配上限，并非总下载内存硬上限。[cache.go](../internal/player/cache.go) 的键、类型校验与淘汰是歌曲语义。把大 MV 直接塞进这条路径，会放大内存、磁盘和网络风险。

**建议：**在应用与具体后端之间引入单一播放协调者，统一处理音乐/MV 的 Play、Pause、Seek、Volume、Next、媒体键和 NowPlaying。保留现有音乐队列语义，MV 单独维护当前资源与时间线；首期 MV 结束停留在末帧，不自动遍历候选 MV，不重复计入歌曲播放记录。切歌则关闭 MV 后进入歌曲，退出 MV 恢复进入前歌曲的保存位置和播放意图，恢复播放需按交接策略进行。

歌曲和 MV 可能有片头、现场片段或不同剪辑；默认从 MV 的 0 开始，退出回到歌曲原保存位置，不声称无缝切换到相同时间。只有明确有版本映射和经过测试时才做位置互转。

## 5. MyGo v0.9.0 已有视频能力与平台差异

**已核实：**本地模块已有 `ui/video/video.go`、`avf_darwin.go`、`mf_windows.go`、`gst_linux.go`。`video.Open(path)`、`OpenURL(url)`、`OpenData(data)` 返回 `*ui.VideoPlayer`，由 `ui.Video` 嵌入原生 UI。支持暂停、定位、音量、静音、速率、时长/位置、Ready、Buffering、Ended、Err、Close。[M1–M3]

| 平台 | v0.9.0 源码中的实现 | 可交付前必须验证 |
| --- | --- | --- |
| Windows 10 | `IMFMediaEngine` frame-server；独立 D3D11 设备，通过 DXGI device manager 使用系统解码；将帧转换/复制到 BGRA 纹理环，以 NT handle 和 keyed mutex 共享给窗口 | Win10 22H2 实机、普通版与 N/缺少媒体功能环境、驱动、双 GPU/设备丢失、100%/150%/200% DPI。Media Foundation 支持 MP4/H.264/AAC 有官方依据，但这不保证每台机器硬解或每个 profile/码流都可播 [M5、X4] |
| macOS | AVFoundation `AVPlayer` 同时负责音轨和时钟；`AVPlayerItemVideoOutput` 产生 NV12 `CVPixelBuffer`/IOSurface，由 Metal 使用 | 本仓库配置最低 macOS 13；分别测 Intel 与 Apple Silicon，缩放/遮挡/主题切换、休眠和设备切换。硬解可用性及实际复制路径需观测 [M4] |
| Linux | 动态加载 GStreamer 1.x、gstapp、gstvideo、GLib/GObject；`playbin` + NV12 `appsink`，音频和时钟交 GStreamer；将采样平面拷到 Go ring，再交 OpenGL 上传 | 发行版插件与驱动、X11/Wayland（含所经显示兼容路径）、PulseAudio/PipeWire、无 H.264/AAC decoder 的情况。VA-API 只在适合的插件/驱动被选中时可用；源码没有承诺必选硬解 [M6] |

**硬解和零拷贝要分开判断。** macOS 源码设计使用 IOSurface/Metal；Windows 有一次 GPU 内部转换/复制；Linux `gstEngine.take` 明确 `gstBufferMap` 后逐行 `copy` NV12 到 Go 内存，不能称为端到端零拷贝。`appsink` 设 max-buffers=1 和 drop=true 限制积压，但并不消除带宽成本，也不能据此给出掉帧率。[M4–M6]

以偶数尺寸、紧密排列估算，1080p NV12 每帧约 3.11 MB（1920×1080×1.5），30 fps 单次平面数据量约 93.3 MB/s；RGBA 同尺寸每帧约 8.29 MB、30 fps 约 248.8 MB/s。**这只是格式字节数计算，不是内存总量、实测带宽或 CPU 开销**；实际含 stride、多个缓冲、解码器/渲染器/驱动资源。4K60 相对 1080p30 像素吞吐是 8 倍，首期宜禁用自动升到此档。

画面嵌入优先直接使用 `ui.Video` 的布局、裁剪和圆角，避免自建 HWND/NSView 子窗口。后者要额外处理遮挡层级、弹窗、裁剪、缩放、输入焦点及 Wayland 限制。首期限制一个 `VideoPlayer` 只在一个 `ui.Video` 中显示（上游有明确约束）；主窗口、迷你窗口、全屏之间采用所有权转移，不能把同一个播放器同时画在两处。[M1、M2]

上游 `video_test.go` 仅以 64×48、10 fps、1.2 s、无 B 帧的样片做功能验证，并可能在缺框架或缺解码器时 skip；不能当作本项目的三平台 1080p 性能验收。上游还记录 Windows ARM MPEG-4 reader 忽略 edit list、B 帧素材可能画面滞后数帧的问题。发布矩阵已有 Windows ARM64，必须单独测含 B 帧素材；源 MV 无法要求全部重新编码，不能用换测试样片掩盖该问题。[M1、M9]

## 6. 音视频时钟、输出交接和状态隔离

### 6.1 一个 MV 交给一个引擎管理

**推荐：**让系统视频引擎同时播放 MV 自身音轨与画面，UI 使用该引擎的位置和时长；暂停、缓冲、定位都对同一会话生效。[M3–M7] 不用歌曲原音频配 MV 静音画面，也不用 Go ticker 每隔一段时间把两个独立播放器 Seek 到一起。两种素材可能不是相同剪辑，双输出还有不同设备延迟和长期漂移，固定 offset 无法解决。

MyGo 的 `ui.VideoDecoder` 是顺序图片解码接口，`NewVideoPlayer` 这条路径不提供外部音频同步；自定义压缩视频解码后用 Bitmap/UpdateYUV 仍需要另外建设 PTS/DTS、B 帧重排、音频设备时钟、漂移校正、seek flush、掉帧和生命周期。不能把已有 GIF/APNG 接口误当作完整 MV 音视频后端。[M1、M2]

### 6.2 有声播放权必须串行交接

建议状态：`Music → PreparingMV → DrainingMusic → MVPaused/MVPlaying → ClosingMV → Music`，每个异步结果带会话 generation。MV 预备阶段保持暂停或静音；保存歌曲身份/队列位置/播放意图，暂停音乐并停止不必要的预取，确认交接条件后才允许 MV 发声。返回音乐时先关闭 MV，再恢复原歌曲；如果用户已换曲或换源，旧恢复动作失效。

现有 `Pause`/`Close` 不提供设备 drain 完成通知，因此**如何确认音乐残留声结束是原型的阻断项**。先用双音轨录音测交接；可以允许短静音窗，不能直接把固定 100 ms 或 250 ms 当跨平台正确性保证。如果公共 API 无法满足不双声门槛，再研究小范围上游输出交接接口或可验证的保守静音窗；不在每次切换时盲目重开全局音频设备。Windows 现有音频是 WASAPI shared 输出，不能把问题简单描述为“第二个播放器必然抢不到独占设备”；更实际的风险是双声、分离音量、设备路由与旧缓冲。[M8]

统一控制者必须处理：Space/系统媒体键、拖动进度条释放、音量滚轮、下一首、电台离开、切源/退出登录、关闭窗口到托盘、应用退出。MV 音量沿用用户音量感知映射，但不能把歌曲的 ReplayGain 直接应用到不同 MV 音轨。错误或取消只恢复一次，旧的播放结束事件不能推动现有歌曲队列，也不能覆盖新会话的 NowPlaying。

### 6.3 视图消失不是停止

`engine_video.go` 对静音视频在不可见/减少动态效果时 hold，对有声视频允许后台继续播放；`Close` 才关闭引擎。[M7] 因而建议首期规则为：离开 MV 页面或隐藏主窗口暂停 MV，退出 MV 模式显式 Close；关闭到托盘保持 MV 暂停，由用户明确选择回到音乐。不要继承背景装饰视频的自动规则来决定有声播放。

另一个待验证细节是：`VideoPlayer` 的缓存状态在视图 `advance` 中读取，`Ready` 也依赖取得首帧；只在后台创建然后等待 `Ready`，可能没有显示帧推动状态。协调者须在实际宿主视图推动准备阶段，同时保持暂停/静音，并设置超时。后台结束或错误也不能只依赖可见控件刷新来收尾。[M3、M7]

## 7. 在线地址、缓存与依赖包体

### 7.1 请求头与 seek 的网络语义

`ui/video` 的 source 只有 URL/data，公开 `OpenURL` 没有 Headers、Cookie 会话或自定义 reader 参数。[M3] 本仓库音乐下载却显式传入 Headers，并借 `music.HeadersStay` 限制重定向时请求头的传播。不能把带鉴权的音频请求路径等价替换成系统 URL 加载。

建议按复杂度逐步验证：

1. 先使用无额外请求头的受控本地文件/HTTPS MP4 验证后端。
2. 在线源若提供足够有效期、无需额外头的签名 URL，可在源授权范围内直连；过期时重新解析，禁止把完整 URL/签名写进日志或持久会话。
3. 需要 Cookie/Referer 的资源再评估应用内回环代理：仅监听 loopback、会话随机凭据、短生命周期；上游地址由已解析资源限定，不能成为任意 URL 开放代理。凭据不跨域转发、不进持久日志。
4. 代理要正确支持 Range/206、Content-Range、取消、超时和错误；MP4 尾部 moov 与随机 seek 都不能假定是顺序 GET。HLS 还需覆盖清单相对 URL、重定向、分片和可能的密钥请求，不能只代理第一个 m3u8。首期可排除 HLS，待三平台另行验收。

代理只是解决请求语义的一种方案，不是 DRM、版权或账号权限绕过方法。清单/多轨/DRM 资源在首期遇到时应明确不支持。

### 7.2 MV 与音乐缓存隔离

建议 MV 首期不持久缓存完整文件、不预取下一个 MV，最多一个活动网络资源和有上限的播放缓冲；确需代理缓存则独立目录和配额，磁盘回压、取消清理、不在禁用磁盘缓存时退化为整段内存下载。键至少包含源、MV ID、清晰度、媒体种类与版本，不能复用歌曲 `source-ID-quality`。不缓存带长期账号凭据的流描述，退出登录要撤销相关会话。

### 7.3 安装包和运行时

本仓库 [release.yml](../.github/workflows/release.yml) 构建 darwin/windows/linux 的 amd64/arm64；[mygo.config.ts](../mygo.config.ts) 设 macOS 13、Linux `webview: false`。**构建矩阵不等于最低操作系统运行验收**，`windows-latest` 尤其不能证明 Win10 可用。

| 路线 | 新增依赖和包体影响 | 决策 |
| --- | --- | --- |
| MyGo 自带 `ui/video` | 新链接 Go 视频代码；Windows/macOS 利用系统框架；Linux 需要 GStreamer 核心、base 和实际编解码插件/驱动。现有音乐的纯 Go AAC decoder 不会自动成为 GStreamer 的 AAC 插件 | 首选。测量导入前后压缩包、安装后目录、RSS 和启动时间；不得宣称“0 MB 增量” |
| libmpv | 要锁定原生二进制及其 FFmpeg/图形/音频等实际依赖，逐 OS/架构构建分发；render API 与 MyGo 渲染设备/线程仍需接桥 | 系统后端无法满足经验证需求时再做独立原型 [X1–X3] |
| 自建 FFmpeg 解码 + MyGo 图像显示 | 需要原生库/子进程，自己承担同步、设备和纹理生命周期；CPU RGBA 回传容易放大内存带宽 | 首期不推荐 [X6] |
| WebView 视频 | 本应用当前是原生 UI，Linux 明确关闭 WebView；新增另一渲染宿主、媒体支持和分发验证面 | 无证据表明比已有原生视频路径更省工作，首期不选 |

libmpv 当前上游 `render.h` 有 D3D11/OpenGL/software API，没有独立 Metal API；渲染有严格线程约束，不能在 wakeup/update 回调里直接做 render 调用。不能因为它能打开视频，就假定能直接共享 MyGo 所有平台的纹理。[X2] 本报告未选定 libmpv 发布版本，不承诺这些滚动上游能力在任意现有预编译包里都存在。

## 8. 许可证与发布门槛

- 本仓库根 [LICENSE](../LICENSE) 是 **AGPL-3.0**；MyGo v0.9.0 根许可证是 MIT，分发保留相应声明。[M0] 不因复用视频模块就移除项目及内置源已有的许可文件。
- `unitedrhino/audio` 的根 Apache-2.0 不覆盖成“所有内容均单一许可”；AAC 表来源等问题见第 3 节。它也不为 H.264 视频或 AAC 专利提供授权。[A1、A4、A5]
- GStreamer 官方说明核心使用 LGPL，插件及依赖必须分别核查。[X5] 使用系统安装与随安装包携带的义务不同；若打包 `gstreamer1.0-libav` 或其他插件，登记其准确版本、构建配置、依赖、许可证、声明和对应源码，不把插件集合名称当许可证结论。
- mpv 官方默认 GPLv2-or-later，可用 `-Dgpl=false` 构建为 LGPLv2.1-or-later；不能假定从网上下载的 libmpv DLL 就是 LGPL 变体。[X1] 与本项目组合分发仍须核对最终版本及兼容性，不以“动态加载”或“另开进程”自动推断免除义务。
- FFmpeg 官方区分默认 LGPL、启用可选 GPL 组件后的 GPL 和 nonfree 配置的分发限制。[X6] 要查最终二进制实际构建选项和链接依赖，不能只写“用了 FFmpeg，所以是 LGPL”。
- 系统编解码器、驱动及媒体功能的可用性不等于本项目获得任意素材的分发权；编解码专利与开源代码许可是不同事项。发布只使用权利清楚的测试素材；如果要携带编解码二进制，在发布前完成依赖清单与许可证核验。

**待验证：**未生成 SBOM、未审计所有传递依赖、未测新增包体，也未完成法律评审。因此当前只能得出“优先复用已有系统后端可减少新增分发面”，不能得出任何路线已经获得完整许可结论。

## 9. 性能和故障隔离

| 风险 | 证据/原因 | 建议隔离与降级 |
| --- | --- | --- |
| 解码拖慢 UI | 硬解未必选中；网络/加载状态与主线程交互 | 解码交系统后端，解析和代理 I/O 在后台；主线程只做短状态/控件操作；超时关闭会话，不无限转圈 |
| 画面吞吐和 GPU 竞争 | Linux NV12 内存复制；Windows 纹理共享；现有界面还可能有舞台/背景效果 | MV 模式停止无关的舞台/墙/频谱动画；固定单路，默认1080p30，上限内可回落720p；关闭后释放纹理，不维持隐藏解码器 |
| 空闲 CPU/唤醒 | macOS `watch` 有 25 ms ticker；Linux pull 有 20 ms 等待、bus 有 50 ms 等待 [M4、M6] | 这些是源码轮询间隔，不是实测 CPU。暂停可能仍有线程唤醒，长时离开应 Close；分别观察视图帧数和进程唤醒，不能只看 FPS |
| 内存/缓存失控 | MV 比歌曲大；当前内存下载没有总硬上限 | MV 独立缓存预算，禁止整段无界内存下载；限制活动会话/资源数，切换时取消上游并清理临时文件 |
| 音频残留/路由冲突 | 两套输出、提前混音、设备切换 | 单一有声所有权；双音轨录音验交接；耳机拔插/默认设备切换后检查两端均不会残留 |
| 旧回调覆盖新播放 | 源解析、结束、超时、关闭异步到达 | 会话 generation + 源 generation，结果不匹配则释放；同一次退出/恢复幂等 |
| 原生崩溃或驱动挂起 | purego/COM/系统插件运行在同一进程 | Go 接口/恢复逻辑不构成崩溃隔离；首期记录失败并关功能，若出现稳定可复现原生崩溃，再考虑独立媒体进程 |

可选的独立媒体进程能把解码器崩溃与主 UI 分离，但跨进程画面嵌入会引入共享 GPU 资源/IPC/重启、macOS 签名及三平台差异。用原始帧经管道回传还会增加复制和带宽。不能只写“用子进程”便宣称实现了低成本进程内嵌入。若走这条路线，控制消息、会话 ID、帧队列、超时、退出回收、音频所有权都要独立验收；它不是首期必需前置。

## 10. 可测验收阈值（全部为建议值，未实测）

### 10.1 固定条件和记录方法

每次结果必须记录提交、OS/架构、CPU/GPU/驱动、显示刷新率/DPI、音频设备与连接方式、插件/解码器版本、素材哈希/码率/帧率/profile/B 帧/edit list/时长、供电模式、后台负载及实际解码路径。固定发布构建，以同机同配置的“纯音乐/空闲”作为基线。

功能首轮在 Win10 22H2 x64、macOS 13+ Intel/Apple Silicon、Linux x64 的目标发行版及 X11/Wayland 会话实机运行；发布的其余 ARM64 组合必须补测后才能标为支持。增加缺媒体框架/插件的机器验证降级。WSL2 和 CI 的缺解码器 skip 不能代替这些结果。

受控首期素材为 10 分钟以上 SDR H.264/AAC MP4、1080p30 和 720p30，含有 B 帧/edit list、可识别的声画同步标记及静音/有声片段。首帧和 seek 各至少30次，记录 p50/p95、最差值和失败次数；稳态数据在预热30秒后连续采10分钟，泄漏/漂移另跑30分钟。首次加载框架的冷启动与已初始化后的热启动分开统计。

网络测试用受控服务器/代理，固定 50 ms RTT、20 Mbit/s 可用吞吐、无丢包和不高于5 Mbit/s的素材码率；另测断网/慢网/403/过期资源。不能用公网 CDN 偶发耗时作为可重复门槛。时间测量从用户事件到实际状态/呈现，不只测解析函数返回。

| 验收项 | 建议通过门槛 | 测量/判定方式 |
| --- | --- | --- |
| 本地首帧 | 冷启动 p95 ≤2 s，热启动 p95 ≤1 s，30次无失败 | 点击打开至首个可见有效视频帧；不能只用 Open 返回时间 |
| 受控网络首帧 | p95 ≤3 s；加载10 s仍无可播帧即超时收尾 | 网络固定如上，分解解析/连接/缓冲/首帧；超时后可返回歌曲 |
| 定位 | 本地 p95 ≤500 ms，受控网络 p95 ≤2 s；最终偏差 ≤250 ms | 随机定位30次含前后跳和暂停态；从释放进度条到目标画面/声音稳定，以素材时间标记核验；不同 GOP 可导致不通过，不能用 UI 数值提前更新充数 |
| 音画同步 | 稳态绝对偏差 p95 ≤80 ms、最大≤150 ms；30分钟首尾漂移变化≤40 ms | 用可识别声画标记及外部音视频采集，同一测量链路；报告采集自身误差。不以两个 Position 相等作为同步证明 |
| 掉帧 | 稳态1080p30遗漏/重复导致的异常呈现帧占比≤1%，无≥250 ms连续画面停滞 | 从呈现时间戳/带帧号素材计算；排除明确定义的加载、seek区间；内部无计数器时使用外部采集，不能填0 |
| UI 响应 | MV中打开菜单/拖动窗口/暂停输入，处理到界面反馈 p95 ≤100 ms；持续30秒操作无>200 ms主线程阻塞 | 实际窗口事件与帧时间；界面反馈与声音真正停止分别测量 |
| 有声所有权 | 100次音乐↔MV切换无可检测双音轨重叠；正常交接静音窗≤750 ms | 两端不同可分辨测试音，同一输出回环录音；分析10 ms窗、以各轨单播参考的−50 dB为检测门槛。网络加载时间另列，不能提前停止音乐后无限静音 |
| CPU/GPU | 1080p30稳态进程CPU均值≤1个逻辑核的50%，且增加量≤同机纯音乐基线+40个百分点；降档后仍超限则该配置不支持 | 约定100%=占满1逻辑核，所有平台换算一致。用系统工具记录GPU video decode/3D和实际解码器；不能仅由CPU低推断硬解 |
| 内存 | 单路1080p30相对纯音乐RSS增量≤200 MiB；50次开关后等30 s，进程RSS相对预热后基线残留≤30 MiB且后半程无单调增长 | 同时记录Go heap、系统原生内存/GPU资源；RSS缓存不能直接判作泄漏，超限需解释并修订实现或支持范围 |
| 资源释放 | 退出MV后1 s内不再有该会话音频/活动请求；临时代理和文件句柄5 s内关闭；50次开关无资源数趋势增长 | 会话ID日志、服务器连接记录、句柄/文件描述符和录音联合观察；原生Close卡主线程同样算失败 |
| 帧预算 | 关闭MV且无其他动画时，2 s稳定后额外MV视图构建为0；可见30 fps素材无交互时平均窗口帧率≤35 fps | 相对相同页面基线统计实际构建/呈现，纳入After定时器；暂停长驻额外MV构建≤1次/s，后端线程唤醒单列 |
| 包体/启动 | 首选系统后端路线压缩发布包增量≤5 MiB、安装后增量≤10 MiB；关闭MV时启动p95增加≤100 ms | 同OS/架构/构建选项对比。系统需额外安装的GStreamer插件/驱动单列下载和磁盘量，不能从总成本隐去；超预算需明确再评审 |
| 故障和权限 | 缺框架/decoder、损坏文件、超时、403、取消、切源后，界面可操作、无崩溃/双声，旧回调不恢复错误歌曲 | 每类至少10次，100%满足状态不变量；设备切换/休眠另测恢复或可解释错误，不无限重试 |

CPU、内存和包体数字是用于尽早发现方向性问题的原型预算，须先选定并记录最低支持硬件。不能事后为掩盖失败更换机器或静默修改门槛；如果目标硬件合理但不达标，应记录证据、优化/降档，或明确缩小支持范围。

### 10.2 自动化与人工/实机分工

未来应自动测试应用自己的播放所有权、旧结果丢弃、错误恢复、取消、媒体键路由、点击/键盘/拖动状态，以及代理 Range/凭据跨域行为；使用 fake MV backend、fakeSource 和可控调度，不依赖墙钟。按 [AGENTS.md](../AGENTS.md) 以 `newTestApp` + `ui.NewTester` 验证交互和状态，帧预算放 `perf_test.go`，计入 After/Painter.After 触发的实际构建；新 UI 测试跑 `-count=5`，实现阶段跑 `go test ./internal/...`。

不重复测试 MyGo 自己的暂停/动画机制，不用界面文案或默认行顺序断言代替行为，也不把视频画面的外观做脆弱快照断言。硬解、真实声画偏差、设备切换、驱动、功耗、缩放/弹窗覆盖等必须使用实机集成与人工观察；原生层缺库时应该记为“未验收/不支持”，不能凭自动测试 skip 宣称成功。

本次没有新增测试或运行这些验收；文档研究不能产出可用的性能结果。

## 11. 推荐实施顺序与停止条件

1. **先定契约和产品边界。** 明确独立 MV 时间线、结束/退出恢复行为和单一播放所有权；音源 MV 接口做可选能力，不改写歌曲 ID 或音频 Stream 语义。产出状态转换和失败场景清单。
2. **只做系统视频技术原型。** 后续实施时用现有 MyGo v0.9.0 播本地受控MP4，在三平台验证嵌入、B帧同步、音频交接、缩放、关闭回收。先跑第10节的关键门槛；此阶段不接真实账号、不添加转码库。
3. **补齐应用级协调。** 接媒体键/NowPlaying、切源/切曲、托盘和退出行为；隔离音乐队列、预取、缓存和MV会话；用可控fake覆盖取消与旧事件竞态。尤其验证Ready/Ended/Err在页面不可见时的收尾。
4. **逐源做数据验证。** 每源单独证明关联ID、版本、账号权限、URL有效期、请求头和Range；选择第一条真实可用的链路。需要代理才增加代理，优先完整MP4；HLS另设平台矩阵，不默认通用。
5. **完成预算与发布验证。** 冷/热启动、30分钟漂移、50次开关、100次声音交接、缺库降级、Win10及各发布架构、包体/依赖许可证清单。结果明确分“通过/失败/未测”，再决定是否默认开启。
6. **有证据再扩大后端。** 若系统后端确实无法播放必要且有权限的源、ARM同步无法达标、或原生崩溃不可接受，再单独评估libmpv/媒体进程，锁定版本和依赖后重跑全部验收；不在第一次实现中同时维护多个后端。

阻断交付的条件包括：任一承诺平台音画同步不达标；不能消除双声；缺库使整个音乐应用无法启动；MV退出后持续解码或资源增长；必须依赖未核清可分发性的二进制；音源只能提供无法验证权限/有效期的地址。此时保留音乐功能，MV按平台/源禁用或继续原型，不能以“理论支持”替代验收。

## 12. 引用索引

仓库链接均为相对路径，读取基线见文首；并行工作可能使后续行号变化，因此引用文件和符号。MyGo原文以v0.9.0固定标签为准，本次实际读取的是本机模块缓存中的相同版本文件。

- **A1** [unitedrhino/audio README，固定提交](https://github.com/unitedrhino/audio/blob/8c23c85201bbebd21c436774ed5ecaddeb9c7443/README.md)：用途、已知限制、依赖路径、许可和性能证据范围。
- **A2** [audio go.mod](https://github.com/unitedrhino/audio/blob/8c23c85201bbebd21c436774ed5ecaddeb9c7443/go.mod)：精确依赖与工具链。
- **A3** [audio transcode/transcode.go](https://github.com/unitedrhino/audio/blob/8c23c85201bbebd21c436774ed5ecaddeb9c7443/transcode/transcode.go)：Config/Frame/Push、PTS和音频输出帧。
- **A4** [audio aac/doc.go](https://github.com/unitedrhino/audio/blob/8c23c85201bbebd21c436774ed5ecaddeb9c7443/aac/doc.go)：AAC范围、上游及表来源。
- **A5** [audio LICENSE](https://github.com/unitedrhino/audio/blob/8c23c85201bbebd21c436774ed5ecaddeb9c7443/LICENSE)：Apache-2.0原文。
- **M0** [MyGo v0.9.0 LICENSE](https://github.com/egoist/mygo/blob/v0.9.0/LICENSE)：MIT。
- **M1** [MyGo v0.9.0 docs/ui/video.md](https://github.com/egoist/mygo/blob/v0.9.0/docs/ui/video.md)：系统支持、播放语义、平台路径及Windows ARM限制。
- **M2** [MyGo v0.9.0 ui/video.go](https://github.com/egoist/mygo/blob/v0.9.0/ui/video.go)：VideoDecoder、VideoPlayer、单视图和主线程约束。
- **M3** [MyGo v0.9.0 ui/video/video.go](https://github.com/egoist/mygo/blob/v0.9.0/ui/video/video.go)：Open/OpenURL/OpenData与source字段。
- **M4** [MyGo v0.9.0 ui/video/avf_darwin.go](https://github.com/egoist/mygo/blob/v0.9.0/ui/video/avf_darwin.go)：AVFoundation、IOSurface、watch/poll。
- **M5** [MyGo v0.9.0 ui/video/mf_windows.go](https://github.com/egoist/mygo/blob/v0.9.0/ui/video/mf_windows.go)：Media Foundation、D3D11和共享纹理。
- **M6** [MyGo v0.9.0 ui/video/gst_linux.go](https://github.com/egoist/mygo/blob/v0.9.0/ui/video/gst_linux.go)：动态加载、playbin/appsink、take复制、pull/messages循环。
- **M7** [MyGo v0.9.0 ui/engine_video.go](https://github.com/egoist/mygo/blob/v0.9.0/ui/engine_video.go)：状态刷新、静音/不可见策略、Close和After调度。
- **M8** [MyGo v0.9.0 audio/audio.go](https://github.com/egoist/mygo/blob/v0.9.0/audio/audio.go)、[docs/audio.md](https://github.com/egoist/mygo/blob/v0.9.0/docs/audio.md)、[output_windows.go](https://github.com/egoist/mygo/blob/v0.9.0/audio/output_windows.go)：混音提前量、Pause/Close/Position、共享音频输出。
- **M9** [MyGo v0.9.0 ui/video/video_test.go](https://github.com/egoist/mygo/blob/v0.9.0/ui/video/video_test.go)：小样片测试范围及skip条件。
- **X1** [mpv README](https://github.com/mpv-player/mpv/blob/master/README.md)、[Copyright](https://github.com/mpv-player/mpv/blob/master/Copyright)：默认GPL和LGPL构建条件。滚动上游，非已选发布版本。
- **X2** [mpv render.h](https://github.com/mpv-player/mpv/blob/master/include/mpv/render.h)：render API和线程约束。本次查阅的滚动上游声明D3D11/OpenGL/SW，不能据此推断旧版二进制能力。
- **X3** [mpv options.rst](https://github.com/mpv-player/mpv/blob/master/DOCS/man/options.rst)：hwdec选择与软解回退说明，实际可用性依赖构建和硬件。
- **X4** [Microsoft：Supported Media Formats in Media Foundation](https://learn.microsoft.com/en-us/windows/win32/medfound/supported-media-formats-in-media-foundation)：MP4/H.264/AAC系统支持，不是硬解保证。
- **X5** [GStreamer：Licensing](https://gstreamer.freedesktop.org/documentation/application-development/appendix/licensing.html)：核心LGPL、插件和组合分发问题。
- **X6** [FFmpeg：Legal](https://ffmpeg.org/legal.html)：LGPL/GPL/nonfree构建、再分发和专利边界。
