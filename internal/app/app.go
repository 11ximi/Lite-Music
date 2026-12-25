package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"sync/atomic"
	"time"

	kitplatform "github.com/11ximi/lite-kit/platform"
	kitupdater "github.com/11ximi/lite-kit/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/local"
	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/netease"
	"github.com/11ximi/lite-music/internal/platform"
	"github.com/11ximi/lite-music/internal/player"
	"github.com/11ximi/lite-music/internal/qqmusic"
)

type pageKind int

const (
	pageHome pageKind = iota
	pagePlaylist
	pageSearch
	pageStations
	pageArtist
	pageAlbum
	pageShow
	pageShows
	pageLiked
	pageSavedAlbums
	pagePurchasedAlbums
	pageBrowse
	pageSection
)

// route 描述当前页面。
type route struct {
	page pageKind
	// src 是页面所属音源 ID；空时使用当前音源。
	src string
	// id 是歌单、歌手、专辑、节目或浏览页的 ID。
	id string
	// query 和 kind 是搜索条件。分区页（pageSection）的 id 是所属浏览页，
	// 空表示首页；query 是分区名称。
	query string
	kind  music.SearchKind
}

// historyEntry 记录一次页面访问及其滚动状态；同一页面可多次进入并各自保留。
type historyEntry struct {
	route      route
	page, list *ui.ScrollState
}

// app 是两个窗口共享的状态，所有字段只在主线程读写；
// 后台协程通过 post 回到主线程。
type app struct {
	win   *mygo.Window
	notch *notch
	tray  *mygo.Tray // 关闭窗口后图标仍显示于菜单栏或通知区域
	art   *artCache
	pl    *player.Player
	pal   palette

	// libs 是启用的音源，第一个为内置音源；各音源的状态在其 library 中。
	// 当前音源的 library 被内嵌，a.mine 即当前音源的内容，
	// 后台协程的结果回到发起请求的 library。
	libs []*library
	*library
	local   *local.Source // 本地音源；测试无本地音源时为 nil
	allLibs []*library    // 所有内置音源，包括已停用的音源

	wasBehind bool // 上次构建时窗口不在前台

	captions captionState // 节目字幕及其模型

	route   route
	history []historyEntry
	forward []historyEntry // 返回历史，最近访问的在前

	closing     closeDialog  // 主窗口关闭前的选择与记住状态
	noticesOpen bool         // 顶栏通知面板是否展开
	signIn      signInDialog // 正在登录某个音源
	// signInPages 按音源记录已打开的登录窗口，仅主线程访问。
	signInPages map[string]*mygo.Window
	// signInOver 是登录框所在窗口，网页登录应在其上方打开；主线程写入，音源线程读取。
	signInOver *atomic.Pointer[mygo.Window]
	naming     nameDialog   // 正在询问的歌单名称
	deleting   deleteDialog // 是否显示删除歌单确认
	toast      string       // 只显示一次的消息
	toastErr   bool         // 当前主窗口提示是否为错误样式
	homeToast  bool         // 下次首页加载完成后提示已刷新
	notices    []appNotice  // 当前会话的任务通知，最新的在前
	noticeRev  uint64       // 通知列表变化版本，用于刷新通知面板行
	noticeSeq  int          // 无固定 ID 通知的递增序号

	barLayout       barLayout // 当前底栏文字缩放几何，供尚未布局时的封面起点使用。
	trackListScroll *ui.ScrollState
	locateCache     locateCache
	// 页面和侧栏的滚动位置在播放页覆盖、底层停止构建期间保留。
	pageScroll        *ui.ScrollState
	navScroll         *ui.ScrollState
	browseRowsCache   browseRowsCache         // 当前浏览页的分行结果，刷新或列数变化后重建
	homeRows          homeRowsCache           // 默认首页的分行结果，数量或列数变化后重建
	homeAnchors       map[*ui.ScrollState]int // 重分列后待恢复的首页歌单锚点，滚动状态在返回时沿用
	collectionAnchors map[*ui.ScrollState]int // 集合卡片页重分列后待恢复的首个可见项

	mineCollapsed, savedCollapsed bool

	query     string
	querySig  *ui.Signal[string]
	searchBox ui.Element

	shortcutEditing string // 当前正在录入快捷键的操作。
	shortcutError   string // 录入或保存失败的提示。

	globalShortcutEditing     string            // 当前正在录入的全局快捷键操作。
	globalShortcutError       string            // 全局快捷键录入、保存或注册失败的提示。
	globalShortcutFailed      map[string]string // 启动或重试时注册失败的全局快捷键及原因。
	registeredGlobalShortcuts []string          // 已经注册到系统的全局快捷键。
	globalShortcutsSuspended  bool              // 录入快捷键期间临时暂停全局热键，避免按键被系统截走。
	desktopUnlockSuspended    bool              // 录入期间临时暂停桌面歌词解锁热键。

	settingsPage         string // 当前显示的设置页
	settingsShortcutTab  int    // 快捷键页选中的分组：0 应用内，1 全局
	settingsShortcutSeen bool   // 本次进入快捷键页时已按失败状态选择过分组
	settingsQuery        string // 设置中的搜索关键词
	settingsQuerySig     *ui.Signal[string]
	settingsSearchBox    ui.Element
	settingsScroll       *ui.ScrollState
	settingsNavScroll    *ui.ScrollState
	shortcutFocus        string  // 快捷键按钮当前焦点，用于就地错误反馈
	settingsToast        string  // 设置窗口视口内的一次性提示
	settingsToastErr     bool    // 当前设置窗口提示是否为错误样式
	settingsToastH       float32 // 设置模态当前 Toast 高度，用于底部留白
	settingsSaveErr      string  // 最近一次普通设置保存失败的原因；成功保存后清空
	fontChoices          []string
	fontChoicesLoaded    bool

	suggestions suggestState // 搜索框查询对应的建议

	nowPlaying  bool
	npOpen      bool            // 播放页上次显示的展开状态
	npT         float32         // 播放页上次显示的展开进度，0 到 1
	npShift     float32         // 下拉时上次显示的下移距离
	npPull      float32         // 指针已下拉的距离
	npHeld      bool            // 指针是否按住播放页以拖动
	npStill     bool            // 是否原位滑入淡出，而非从播放器封面展开
	npFrom      ui.Rect         // 播放器封面，播放页从此展开
	npPane      int             // 歌词、队列、舞台、评论或节目简介面板
	npTabScroll *ui.ScrollState // 播放页标签栏横向滚动
	lyricScroll *ui.ScrollState
	lyricGlide  lyricGlide
	lyricAt     int
	lyricTrack  string
	queueScroll *ui.ScrollState
	queueAt     int // 队列面板上次滚动到的行，隐藏时为 -1
	comments    commentState
	tabCount    rollState // 评论标签上的计数及滚动状态

	radioStarting string // 已请求首曲的电台，或空字符串
	stationAt     int    // 少量电台时切换器所选电台

	volume          float64
	audioAt         time.Duration // 上次诊断采样的播放位置
	audioWall       time.Time     // 上次诊断采样的时间
	volumeOpen      bool          // 播放器音量的弹窗是否展开
	volumeHot       bool          // 上一帧指针、拖动或键盘焦点仍在音量控件内
	volumeDismissed bool          // Esc 关闭后，等待指针和键盘焦点离开按钮再允许展开
	mutedFrom       float64

	rowBars barState
	// underTop 和 underBottom 表示页面内容是否延伸到上下栏后方，用于显示边缘遮罩。
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	wallpaper             wallpaperState // 自定义壁纸及异步加载状态
	glass                 bool           // 没有系统材质时用着色器玻璃代替不透明面板
	backdropCache         backdropCache  // 播放页背景上次绘制的结果
	npArt                 *artwork       // 播放页当前使用的封面色
	npCoverState          coverState     // 播放页封面的倾斜和甩动状态
	wallState             wallState      // 播放页封面墙的拖动状态
	quiet                 quietState     // 当前歌曲的静默区间，用于热评
	sig                   playerSig
	quitting              bool

	settings        settings
	settingsOpen    bool
	lyricsWin       *mygo.Window // 独立桌面歌词窗口，关闭时销毁
	desktop         desktopLyricsState
	material        string        // 已应用的窗口材质
	materialApplied bool          // 是否已向底层窗口写入过材质与背景色
	appliedVibrancy mygo.Vibrancy // 上次写入窗口的 Vibrancy，避免滑杆拖动或无关设置重复触发 DWM 重绘
	appliedWinBg    string        // 上次写入窗口的 BackgroundColor
	cacheUsed       int64         // 歌曲缓存占用字节数，测量前为 -1
	trim            *time.Timer   // 切页后归还空闲堆，连续切页时推迟
	trimmed         time.Time     // 上次归还空闲堆的时间
	trimFree        func()        // 归还空闲堆，测试中替换以免真的回收
	trayTrim        *time.Timer   // 隐藏到托盘后的延迟工作集裁剪
	trayTrimGen     *atomic.Uint64

	stageShapeCache map[stageShapeKey][]wordShape

	restored     bool   // 已恢复上次播放位置
	savedSession string // 上次保存的会话
	sessionDue   bool   // 是否该保存会话

	// 响应式信号：MyGo 1.0 视图只挂载一次，通过修订号与细粒度信号驱动局部更新。
	modelRev   *ui.Signal[uint64]
	opacityRev *ui.Signal[uint64]
	playRev    *ui.Signal[uint64]
	clockRev   *ui.Signal[uint64]
	updateRev  *ui.Signal[uint64]
	dialogRev  *ui.Signal[uint64]
	visible    *ui.Signal[bool]

	themeCacheValid bool
	themeCacheKey   themeCacheKey
	themeCacheOut   *ui.Theme
	themeCachePal   palette

	upd            updateState            // 自动更新状态
	updCtrl        *kitupdater.Controller // lite-kit 自动更新状态机
	updCancel      context.CancelFunc     // 退出时停止后台检查循环
	updProgressSig *ui.Signal[float64]    // 细粒度下载进度信号（0..1）

	// 测试中由 postFn 接收主线程任务，无需真实窗口。
	postFn func(func())
}

func (a *app) ensureModelRev() *ui.Signal[uint64] {
	if a.modelRev == nil {
		a.modelRev = ui.NewSignal(uint64(0))
	}
	return a.modelRev
}

func (a *app) watchModel() uint64 {
	return a.ensureModelRev().Get()
}

func (a *app) modelChanged() {
	rev := a.ensureModelRev()
	rev.Set(rev.Peek() + 1)
}

func (a *app) ensureOpacityRev() *ui.Signal[uint64] {
	if a.opacityRev == nil {
		a.opacityRev = ui.NewSignal(uint64(0))
	}
	return a.opacityRev
}

// watchOpacity 仅追踪材质与壁纸不透明度滑杆变化，不触发主内容区或设置页重建。
func (a *app) watchOpacity() uint64 {
	return a.ensureOpacityRev().Get()
}

func (a *app) opacityChanged() {
	rev := a.ensureOpacityRev()
	rev.Set(rev.Peek() + 1)
}

func (a *app) ensureDialogRev() *ui.Signal[uint64] {
	if a.dialogRev == nil {
		a.dialogRev = ui.NewSignal(uint64(0))
	}
	return a.dialogRev
}

// watchDialogs follows modal state without rebuilding the page behind it.
func (a *app) watchDialogs() {
	a.watchModel()
	a.ensureDialogRev().Get()
}

func (a *app) dialogsChanged() {
	rev := a.ensureDialogRev()
	rev.Set(rev.Peek() + 1)
}

func (a *app) ensurePlayRev() *ui.Signal[uint64] {
	if a.playRev == nil {
		a.playRev = ui.NewSignal(uint64(0))
	}
	return a.playRev
}

func (a *app) watchPlay() uint64 {
	return a.ensurePlayRev().Get()
}

func (a *app) playChanged() {
	rev := a.ensurePlayRev()
	rev.Set(rev.Peek() + 1)
	a.tryAutoRestart()
}

func (a *app) ensureClockRev() *ui.Signal[uint64] {
	if a.clockRev == nil {
		a.clockRev = ui.NewSignal(uint64(0))
	}
	return a.clockRev
}

// watchClock 跟随每秒时钟刷新，不唤醒所有 playRev 订阅者。
func (a *app) watchClock() uint64 {
	return a.ensureClockRev().Get()
}

func (a *app) clockChanged() {
	rev := a.ensureClockRev()
	rev.Set(rev.Peek() + 1)
}

func (a *app) ensureVisible() *ui.Signal[bool] {
	if a.visible == nil {
		a.visible = ui.NewSignal(true)
	}
	return a.visible
}

func (a *app) watchVisible() bool {
	if a.visible == nil {
		return true
	}
	return a.visible.Get()
}

// setWindowVisible 在显隐切换时更新界面采样信号，并在隐藏后延迟裁剪工作集。
func (a *app) setWindowVisible(visible bool) {
	if a.visible != nil {
		a.visible.Set(visible)
	}
	if visible {
		a.cancelTrayTrim()
		return
	}
	a.scheduleTrayTrim()
}

// trayTrimDelay 晚于 MyGo 2 秒的空闲纹理/字体图集回收，避免裁剪后又立刻分配。
const trayTrimDelay = 2500 * time.Millisecond

// trimProcessMemory 在测试中可替换，默认归还堆并裁剪工作集。
var trimProcessMemory = platform.TrimProcessMemory

// trayTrimAfter 在测试中替换为可手动触发的计时器，避免真实等待。
var trayTrimAfter = time.AfterFunc

func (a *app) trayTrimGeneration() *atomic.Uint64 {
	if a.trayTrimGen == nil {
		a.trayTrimGen = &atomic.Uint64{}
	}
	return a.trayTrimGen
}

func (a *app) scheduleTrayTrim() {
	a.cancelTrayTrim()
	gen := a.trayTrimGeneration().Add(1)
	a.trayTrim = trayTrimAfter(trayTrimDelay, func() {
		if a.trayTrimGeneration().Load() != gen {
			return
		}
		go trimProcessMemory()
	})
}

func (a *app) cancelTrayTrim() {
	a.trayTrimGeneration().Add(1)
	if a.trayTrim != nil {
		a.trayTrim.Stop()
		a.trayTrim = nil
	}
}

func ensureScroll(slot **ui.ScrollState) *ui.ScrollState {
	if *slot == nil {
		*slot = ui.NewScrollState()
	}
	return *slot
}

func (a *app) querySignal() *ui.Signal[string] {
	if a.querySig == nil {
		a.querySig = ui.NewSignal(a.query)
	}
	return a.querySig
}

func (a *app) setQuery(q string) {
	a.query = q
	if a.querySig != nil && a.querySig.Peek() != q {
		a.querySig.Set(q)
	}
	a.modelChanged()
}

func (a *app) settingsQuerySignal() *ui.Signal[string] {
	if a.settingsQuerySig == nil {
		a.settingsQuerySig = ui.NewSignal(a.settingsQuery)
	}
	return a.settingsQuerySig
}

func (a *app) setSettingsQuery(q string) {
	a.settingsQuery = q
	if a.settingsQuerySig != nil && a.settingsQuerySig.Peek() != q {
		a.settingsQuerySig.Set(q)
	}
	a.modelChanged()
}

func (a *app) ensureUpdateRev() *ui.Signal[uint64] {
	if a.updateRev == nil {
		a.updateRev = ui.NewSignal(uint64(0))
	}
	return a.updateRev
}

func (a *app) watchUpdate() uint64 {
	return a.ensureUpdateRev().Get()
}

func (a *app) ensureUpdateProgressSig() *ui.Signal[float64] {
	if a.updProgressSig == nil {
		a.updProgressSig = ui.NewSignal(a.upd.progress)
	}
	return a.updProgressSig
}

// syncUpdateProgress 只在主线程事件回调中同步下载进度信号，
// 不在视图构建期间写信号，避免触发 MyGo 的视图写入违规。
func (a *app) syncUpdateProgress() {
	if a.updProgressSig == nil {
		return
	}
	want := a.upd.progress
	if !a.upd.downloading && !a.upd.ready {
		want = 0
	}
	if a.updProgressSig.Peek() != want {
		a.updProgressSig.Set(want)
	}
}

// bumpUpdate 唤醒更新卡片与菜单入口，不触发整页重建。
func (a *app) bumpUpdate() {
	a.syncUpdateProgress()
	rev := a.ensureUpdateRev()
	rev.Set(rev.Peek() + 1)
}

// post 在主线程执行 fn 并触发响应式更新；测试中没有窗口时直接丢弃。
func (a *app) post(fn func()) {
	if a.postFn != nil {
		a.postFn(func() {
			fn()
			a.redraw()
		})
		return
	}
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.redraw()
	})
}

func (a *app) redraw() {
	a.modelChanged()
	a.playChanged()
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.Invalidate()
	}
	if a.lyricsWin != nil {
		a.lyricsWin.Invalidate()
	}
}

// shotHook 驱动应用生成设计检查截图。
var shotHook func(a *app)

func (a *app) showMain() {
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// 仅菜单栏模式下应用可能未激活。
		mygo.App.Focus()
	}
}

func userDataDir(sub string) string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		dir = filepath.Join(os.TempDir(), "lite-music")
	}
	return filepath.Join(dir, sub)
}

// makeSources 创建三个内置音源，并激活上次使用的音源。
func (a *app) makeSources() {
	a.local = local.New(userDataDir("local"))
	builtIn := newLibrary(a.local)
	a.allLibs = []*library{
		builtIn,
		newLibrary(netease.New(userDataDir("netease"))),
		newLibrary(qqmusic.New(userDataDir("qqmusic"), a.showSourceSignInPage)),
	}
	a.enabledChanged()
	a.library = a.libs[0]
	if lib := a.libOf(a.settings.Source); lib != nil {
		a.library = lib
	}
	a.route = route{page: pageHome, src: a.library.id}
	a.local.OnChange(func() {
		a.post(func() { a.libraryChanged(builtIn) })
	})
}

// enabledChanged 更新启用列表，全部关闭时保留本地音源。
func (a *app) enabledChanged() {
	a.libs = nil
	for _, lib := range a.allLibs {
		if !slices.Contains(a.settings.DisabledSources, lib.id) {
			a.libs = append(a.libs, lib)
		}
	}
	if len(a.libs) == 0 && len(a.allLibs) > 0 {
		a.libs = a.allLibs[:1]
	}
}

// 停用音源时关闭资源并移除页面；当前音源停用后切到首个启用项，队列中的歌曲标记为不可用。最后一个音源不能停用。
func (a *app) setSourceEnabled(lib *library, on bool) {
	disabled := slices.DeleteFunc(slices.Clone(a.settings.DisabledSources), func(id string) bool { return id == lib.id })
	if !on {
		if len(a.libs) == 1 && a.libs[0] == lib {
			return
		}
		disabled = append(disabled, lib.id)
	}
	a.settings.DisabledSources = disabled
	a.enabledChanged()
	if !on {
		if a.library == lib {
			a.leaveSource()
		}
		if closer, ok := lib.src.(interface{ Close() error }); ok {
			go closer.Close()
		}
	}
	a.changed()
}

// sourceByID 按歌曲所属音源查找播放器需要的音源。
func (a *app) sourceByID(id string) music.Source {
	if lib := a.libOf(id); lib != nil {
		return lib.src
	}
	return nil
}

// closeSources 取消未完成的登录并关闭所有内置音源。
func (a *app) closeSources() {
	for _, lib := range a.allLibs {
		if closer, ok := lib.src.(interface{ Close() error }); ok {
			closer.Close()
		}
	}
}

// RunOptions 控制主应用的启动方式（例如开机静默启动仅驻留托盘）。
type RunOptions struct {
	Minimized bool
}

func Run() error {
	return RunWithOptions(RunOptions{})
}

func RunWithOptions(opts RunOptions) error {
	// 桌面播放器堆较小；限制 GC 目标与软上限，降低常驻 RSS 和碎片。
	debug.SetGCPercent(40)
	debug.SetMemoryLimit(48 << 20)
	// 先检查单实例，再访问数据；Linux 和 Windows 重复启动时唤起已有窗口，避免出现第二个托盘图标。
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	// 语音转写等后台任务会短暂拉高 CPU；播放器优先于普通进程，避免音频缓冲欠载。
	raisePriority()
	a := &app{
		signInOver: new(atomic.Pointer[mygo.Window]),
		lyricAt:    -1,
		queueAt:    -1,
		cacheUsed:  -1,
	}
	mygo.App.WhenReady(func() {
		registerFonts()
		a.settings = loadSettings()
		a.settings.applyAppearance()
		i18n.SetLanguage(i18n.Resolve(a.settings.Language, systemLanguages()))
		// 封面按显示器缩放取图：普通屏不下载两倍图，移到大屏后重新计算。
		scaleOf := func() {
			if ds := mygo.Screen.Displays(); len(ds) > 0 {
				setImageScale(ds[0].ScaleFactor)
			}
		}
		scaleOf()
		mygo.Screen.OnDisplaysChanged(scaleOf)
		a.npPane = a.lyricsPaneChosen()
		if a.settings.PlayerStyle != "" {
			go retroBitmaps() // 首次显示播放页前已渲染
		}
		a.makeSources()
		// 先创建播放器再建窗口；Windows 创建窗口时就布局，视图会查询播放状态。
		a.art = newArtCache(a.post)
		a.art.store = newCoverDiskCache()
		a.pl = player.New(a.post)
		a.pl.Source = a.sourceByID
		a.pl.Failed = a.sourceFailed
		a.pl.Quality = func() string { return a.settings.Quality }
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.Cache = newSongCache(a.settings.CacheMB)
		a.pl.Changed = func() {
			a.keepSession()
			a.syncCaptions()
			a.playChanged()
			a.modelChanged()
			// 暂停、跳转和切歌可能不经过 post，仍需刷新独立歌词窗口。
			if a.lyricsWin != nil {
				a.lyricsWin.Invalidate()
			}
		}
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			Hidden:        opts.Minimized,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// 与页面边缘遮罩等高（Linux、Windows）。
			TitleBarHeight: buttonsHeight,
			// 参照 macOS 26 侧栏应用，将按钮放在侧栏内并与角落留距。
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             initialVibrancy(),
			Transparent:          true,
			BackgroundColor:      materialBackground,
			Content:              ui.View(a.view),
		})
		removeWindowBorderWhenReady(a.win)
		if opts.Minimized {
			a.setWindowVisible(false)
		}
		// 先以玻璃表面创建，切换材质时无需重建窗口。
		a.applyWindowMaterial()
		a.setMenu()
		if msg := a.applyGlobalShortcuts(); msg != "" {
			log.Print(msg)
			a.showToast(T("Some global shortcuts could not be registered. Open Settings to check."), true)
		}
		a.boot()
		a.recordPerformance()
		a.startUpdates()
		a.loadWallpaper(a.settings.Wallpaper, false)
		a.applyDesktopLyrics()
		// 灵动岛仅在 macOS 菜单栏上方显示，其他平台会变成屏幕顶部的黑框。
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		}
		hideTrimmer := kitplatform.NewIdleTrimmer(kitplatform.DefaultIdleTrimDelay, func() bool {
			return !a.quitting && a.win != nil && (!a.win.IsVisible() || a.win.IsMinimized())
		})
		// 仅菜单栏模式下，窗口显示时才显示 Dock 图标。
		a.syncDock()
		a.win.OnShow(func() {
			hideTrimmer.Cancel()
			a.syncDock()
			a.setWindowVisible(true)
		})
		a.win.OnHide(func() {
			a.syncDock()
			a.setWindowVisible(false)
			hideTrimmer.Schedule()
		})
		// 启动时读取目录、歌单并解码封面留下较大的临时堆，安静后归还系统。
		time.AfterFunc(12*time.Second, func() { trimProcessMemory() })
		// 窗口显示或重新激活且缓存过期时刷新内容。
		a.win.OnFocus(func() {
			hideTrimmer.Cancel()
			a.freshenHome()
		})
		a.applyTray()
		if opts.Minimized {
			if a.tray == nil {
				// 托盘不可用时回退显示主窗口，避免静默启动后失去入口。
				a.showMain()
			} else {
				hideTrimmer.Schedule()
			}
		}
		if shotHook != nil {
			shotHook(a)
		}
		// 仅主窗口的关闭按钮遵循关闭选项；菜单和系统退出仍直接退出。
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			a.requestMainClose()
		})
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
			hideTrimmer.Close()
		})
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		a.settings.Volume = a.volume
		a.settings.save()
		a.saveSession()
	})
	// Windows 退出后托盘图标可能残留，直到指针经过；主动移除。
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.stopUpdates()
		a.stopGlobalShortcuts()
		a.releaseDesktopLyricsUnlock()
		if a.tray != nil {
			a.tray.Destroy()
		}
		// 先让窗口保存位置，再关闭音源。
		if a.lyricsWin != nil {
			a.lyricsWin.Destroy()
			a.lyricsWin = nil
		}
		a.closeSources()
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	mygo.App.OnSecondInstance(func([]string, string) { a.showMain() })
	return mygo.App.Run()
}
