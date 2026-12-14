package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"
)

type toastEvent struct {
	seq   uint64
	title string
	isErr bool
}

// appSignals 集中维护 MyGo 1.0 保留式引擎的响应式信号，
// 让高频更新（播放进度、歌词高亮、音量、切歌行选中、侧栏/伴侣栏开关）
// 仅唤醒精确订阅它们的节点，不再整树重建。
type appSignals struct {
	ready bool

	rev         *ui.Signal[uint64]
	playRev     *ui.Signal[uint64]
	posSig      *ui.Signal[time.Duration]
	artRev      *ui.Signal[uint64]
	libRev      *ui.Signal[uint64]
	settingsRev *ui.Signal[uint64]
	themeRev    *ui.Signal[uint64]
	desktopRev  *ui.Signal[uint64]
	dialogRev   *ui.Signal[uint64]
	updateRev   *ui.Signal[uint64]

	routeSig         *ui.Signal[route]
	nowPlayingSig    *ui.Signal[bool]
	npCoveredSig     *ui.Signal[bool]
	npPaneSig        *ui.Signal[int]
	playingSig       *ui.Signal[bool]
	trackKeySig      *ui.Signal[string]
	volumeSig        *ui.Signal[float64]
	volumeOpenSig    *ui.Signal[bool]
	querySig         *ui.Signal[string]
	settingsQuerySig *ui.Signal[string]

	// 方案 C 空间布局信号：默认 56px 悬浮玻璃 Rail，支持一键/⌘\ 展开为 216px 侧栏；
	// 右侧伴侣分栏在宽屏默认开启，窄屏（<1080px）自动折叠。
	sidebarOpenSig   *ui.Signal[bool]
	companionOpenSig *ui.Signal[bool]
	companionTabSig  *ui.Signal[int] // 0: 实时歌词, 1: 待播队列

	toastSig         *ui.Signal[toastEvent]
	settingsToastSig *ui.Signal[toastEvent]
	winSize          ui.Reader[ui.Size]

	cmdPal *command.State

	// 当前挂载列表的滚动回调（替代已移除的 ui.ListState.ScrollTo）。
	trackScrollTo func(i int, align s.Alignment)
	queueScrollTo func(i int, align s.Alignment)
}

func (a *app) ensureSignals() {
	if a.pageScroll == nil {
		a.pageScroll = ui.NewScrollState()
	}
	if a.navScroll == nil {
		a.navScroll = ui.NewScrollState()
	}
	if a.lyricScroll == nil {
		a.lyricScroll = ui.NewScrollState()
	}
	if a.sigUI.ready {
		return
	}
	a.sigUI.ready = true
	a.sigUI.rev = ui.NewSignal[uint64](1)
	a.sigUI.playRev = ui.NewSignal[uint64](1)
	a.sigUI.posSig = ui.NewSignal[time.Duration](0)
	a.sigUI.artRev = ui.NewSignal[uint64](1)
	a.sigUI.libRev = ui.NewSignal[uint64](1)
	a.sigUI.settingsRev = ui.NewSignal[uint64](1)
	a.sigUI.themeRev = ui.NewSignal[uint64](1)
	a.sigUI.desktopRev = ui.NewSignal[uint64](1)
	a.sigUI.dialogRev = ui.NewSignal[uint64](1)
	a.sigUI.updateRev = ui.NewSignal[uint64](1)

	a.sigUI.routeSig = ui.NewSignal(a.route)
	a.sigUI.nowPlayingSig = ui.NewSignal(a.nowPlaying)
	a.sigUI.npCoveredSig = ui.NewSignal(a.nowPlaying && a.pl != nil && a.pl.Current() != nil)
	a.sigUI.npPaneSig = ui.NewSignal(a.npPane)
	a.sigUI.playingSig = ui.NewSignal(a.pl != nil && a.pl.Playing())
	a.sigUI.trackKeySig = ui.NewSignal(a.currentTrackKey())
	a.sigUI.volumeSig = ui.NewSignal(a.volume)
	a.sigUI.volumeOpenSig = ui.NewSignal(a.volumeOpen)
	a.sigUI.querySig = ui.NewSignal(a.query)
	a.sigUI.settingsQuerySig = ui.NewSignal(a.settingsQuery)

	sidebarOpen := a.startSidebarOpen || a.settings.SidebarExpanded
	companionOpen := !a.startCompanionClosed && !a.settings.CompanionHidden
	a.sigUI.sidebarOpenSig = ui.NewSignal(sidebarOpen)
	a.sigUI.companionOpenSig = ui.NewSignal(companionOpen)
	a.sigUI.companionTabSig = ui.NewSignal(0)

	toastEv := toastEvent{}
	if a.toast != "" {
		toastEv = toastEvent{seq: 1, title: a.toast, isErr: a.toastErr}
	}
	settingsToastEv := toastEvent{}
	if a.settingsToast != "" {
		settingsToastEv = toastEvent{seq: 1, title: a.settingsToast, isErr: a.settingsToastErr}
	}
	a.sigUI.toastSig = ui.NewSignal(toastEv)
	a.sigUI.settingsToastSig = ui.NewSignal(settingsToastEv)
	a.sigUI.cmdPal = command.NewState()
	a.sigUI.cmdPal.Placeholder = T("Search songs, playlists, or commands…")
	a.sigUI.cmdPal.Height = 288 // 6 × 48px 整行高度，避免末行被弹窗底边腰斩
}

func (a *app) currentTrackKey() string {
	if a.pl == nil {
		return ""
	}
	if tr := a.pl.Current(); tr != nil {
		return tr.Source + ":" + tr.ID
	}
	return ""
}

func bumpSig(sig *ui.Signal[uint64]) {
	if sig != nil {
		sig.Set(sig.Peek() + 1)
	}
}

// syncSignals 将 app 结构体的最新字段同步到细粒度信号，并通知订阅者更新。
func (a *app) syncSignals() {
	if !a.sigUI.ready {
		return
	}
	a.sigUI.routeSig.Set(a.route)
	a.sigUI.nowPlayingSig.Set(a.nowPlaying)
	a.sigUI.npPaneSig.Set(a.npPane)
	a.sigUI.volumeSig.Set(a.volume)
	a.sigUI.volumeOpenSig.Set(a.volumeOpen)
	if a.sigUI.querySig.Peek() != a.query {
		a.sigUI.querySig.Set(a.query)
	}
	if a.sigUI.settingsQuerySig.Peek() != a.settingsQuery {
		a.sigUI.settingsQuerySig.Set(a.settingsQuery)
	}
	if a.pl != nil {
		a.sigUI.playingSig.Set(a.pl.Playing())
		a.sigUI.trackKeySig.Set(a.currentTrackKey())
		a.sigUI.posSig.Set(a.pl.Position())
	}
	bumpSig(a.sigUI.rev)
}

func (a *app) bumpPlayback() {
	if !a.sigUI.ready {
		return
	}
	if a.pl != nil {
		a.sigUI.playingSig.Set(a.pl.Playing())
		a.sigUI.trackKeySig.Set(a.currentTrackKey())
		a.sigUI.posSig.Set(a.pl.Position())
	}
	bumpSig(a.sigUI.playRev)
	bumpSig(a.sigUI.desktopRev)
}

func (a *app) bumpArt() {
	if !a.sigUI.ready {
		return
	}
	bumpSig(a.sigUI.artRev)
}

func (a *app) bumpLib() {
	if !a.sigUI.ready {
		return
	}
	bumpSig(a.sigUI.libRev)
	bumpSig(a.sigUI.rev)
}

func (a *app) bumpSettings() {
	if !a.sigUI.ready {
		return
	}
	bumpSig(a.sigUI.settingsRev)
	bumpSig(a.sigUI.desktopRev)
	bumpSig(a.sigUI.rev)
}

// bumpUpdate 唤醒自动更新卡片，不触发整页重建。
func (a *app) bumpUpdate() {
	if !a.sigUI.ready {
		return
	}
	bumpSig(a.sigUI.updateRev)
}

func (a *app) bumpDialog() {
	if !a.sigUI.ready {
		return
	}
	bumpSig(a.sigUI.dialogRev)
}

// setSidebarOpen 切换并静默持久化主窗左侧玻璃轨/展开侧栏偏好。
func (a *app) setSidebarOpen(open bool) {
	a.settings.SidebarExpanded = open
	a.settings.save()
	if a.sigUI.ready {
		a.sigUI.sidebarOpenSig.Set(open)
	}
}

// setCompanionOpen 切换并静默持久化宽屏右侧伴侣歌词栏偏好（窄窗自动折叠不调用此方法）。
func (a *app) setCompanionOpen(open bool) {
	a.settings.CompanionHidden = !open
	a.settings.save()
	if a.sigUI.ready {
		a.sigUI.companionOpenSig.Set(open)
	}
}
