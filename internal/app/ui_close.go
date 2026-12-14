package app

import (
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// closeDialog 保存本次关闭选择；每次重新询问都取消勾选记住选项。
type closeDialog struct {
	open     bool
	remember bool
}

var closeActions = []struct{ id, label string }{
	{"ask", N("Ask Every Time")},
	{"quit", N("Quit")},
	{"tray", N("Minimize to Tray")},
}

// 系统操作可在测试中替换，避免测试退出进程或创建原生托盘。
var quitApplication = func() { mygo.App.Quit() }
var hideMainToTray = func(a *app) bool {
	if a.win == nil {
		return false
	}
	// macOS 没有菜单栏图标时仍可从 Dock 恢复窗口。
	if runtime.GOOS != "darwin" && a.tray == nil {
		a.applyTray()
		if a.tray == nil {
			return false
		}
	}
	a.win.Hide()
	return true
}

// requestMainClose 按设置执行关闭，未知值按每次询问处理。
func (a *app) requestMainClose() {
	switch a.settings.CloseAction {
	case "quit", "tray":
		a.performMainClose(a.settings.CloseAction)
	default:
		if !a.closing.open {
			a.closing = closeDialog{open: true}
		}
		a.redraw()
	}
}

// performMainClose 只在操作可完成时记住选择，托盘不可用时保留窗口。
func (a *app) performMainClose(action string) {
	if action != "quit" && action != "tray" {
		return
	}
	if action == "tray" && !hideMainToTray(a) {
		a.showToast(T("The tray is unavailable. The window will stay open."), true)
		a.redraw()
		return
	}
	if a.closing.open && a.closing.remember {
		a.settings.CloseAction = action
		a.settings.save()
	}
	a.closing = closeDialog{}
	if action == "quit" {
		quitApplication()
	}
	a.redraw()
}

// closeMainDialog 让用户选择退出或保留后台播放，取消时不改变设置。
func (a *app) closeMainDialog(p palette) {
	a.ensureSignals()
	d := &a.closing
	openSig := ui.NewSignal(d.open)
	remSig := ui.NewSignal(d.remember)
	ui.Watch(func() uint64 {
		return a.sigUI.dialogRev.Get() + a.sigUI.rev.Get()
	}, func(_, _ uint64) {
		if openSig.Peek() != d.open {
			openSig.Set(d.open)
		}
		if remSig.Peek() != d.remember {
			remSig.Set(d.remember)
		}
	})
	ui.Watch(openSig.Get, func(open, prev bool) {
		if !open && prev {
			a.closing = closeDialog{}
			if remSig.Peek() {
				remSig.Set(false)
			}
		}
	})
	ui.Watch(remSig.Get, func(rem, _ bool) {
		d.remember = rem
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		cur := a.pal
		if cur.bg == s.Transparent {
			cur = p
		}
		dl := dialogColors(cur)
		backdrop.Style(
			s.Background(dl.scrim),
			s.Enter(s.Opacity(0)),
			s.Exit(s.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true}),
		)
		panel.Key("close-main").Style(
			s.Width(420), s.Padding(24), s.Radius(18), s.Gap(14),
			s.Background(dl.bg), s.BorderWidth(1), s.BorderColor(dl.border),
			s.Shadow(dl.shadow),
			s.Enter(s.Opacity(0), s.Scale(0.95)),
			s.Exit(s.Opacity(0), s.Scale(0.97)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Opacity: true, Pose: true}),
		)
		ui.Text(T("Close the Main Window?")).Style(s.FontSize(17), s.FontWeight(700))
		ui.Text(T("Quit the app, or keep playing in the tray.")).Style(s.FontSize(13), s.TextColor(cur.muted))
		ui.Checkbox(remSig, T("Remember My Choice")).Key("remember-close")
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			pillButton(nil, T("Cancel"), dl.cancelBg, cur.text).Key("cancel-close").OnClick(func() {
				a.closing = closeDialog{}
				openSig.Set(false)
				remSig.Set(false)
				a.bumpDialog()
			})
			pillButton(nil, T("Minimize to Tray"), dl.cancelBg, cur.text).Key("tray-close").OnClick(func() {
				d.remember = remSig.Peek()
				a.performMainClose("tray")
			})
			pillButton(nil, T("Quit"), cur.accent, cur.onAccent).Key("quit-close").OnClick(func() {
				d.remember = remSig.Peek()
				a.performMainClose("quit")
			})
		})
	})
}
