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
	open := ui.NewSignal(a.closing.open)
	ui.Watch(func() bool {
		a.watchModel()
		return a.closing.open
	}, func(next, _ bool) {
		if open.Peek() != next {
			open.Set(next)
		}
	})
	ui.Watch(open.Get, func(next, prev bool) {
		if next != prev && a.closing.open != next {
			a.closing.open = next
			if !next {
				a.closing.remember = false
			}
			a.modelChanged()
		}
	})
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.35)))
		panel.Key("close-main").Style(
			s.Width(420), s.Padding(24), s.Radius(18), s.Gap(14),
			s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline),
			s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, 0.4)}),
		)
		ui.Text(T("Close the Main Window?")).Style(s.FontSize(17), s.FontWeight(700))
		ui.Text(T("Quit the app, or keep playing in the tray.")).Style(s.FontSize(13), s.TextColor(p.muted))
		remember := ui.NewSignal(a.closing.remember)
		ui.Watch(func() bool {
			a.watchModel()
			return a.closing.remember
		}, func(next, _ bool) {
			if remember.Peek() != next {
				remember.Set(next)
			}
		})
		ui.Checkbox(remember, T("Remember My Choice")).Key("remember-close").OnChange(func() {
			a.closing.remember = remember.Peek()
		})
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			pillButton(nil, T("Cancel"), p.hover.Over(p.bg), p.text).OnClick(func() {
				a.closing = closeDialog{}
				open.Set(false)
				a.modelChanged()
			})
			pillButton(nil, T("Minimize to Tray"), p.hover.Over(p.bg), p.text).OnClick(func() {
				a.performMainClose("tray")
			})
			pillButton(nil, T("Quit"), p.accent, p.onAccent).OnClick(func() {
				a.performMainClose("quit")
			})
		})
	})
}
