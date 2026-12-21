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
	err      string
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
		a.dialogsChanged()
	}
}

// performMainClose 只在操作可完成时记住选择，托盘不可用时保留窗口。
func (a *app) performMainClose(action string) {
	if action != "quit" && action != "tray" {
		return
	}
	if action == "tray" && !hideMainToTray(a) {
		msg := T("The tray is unavailable. The window will stay open.")
		if a.closing.open {
			a.closing.err = msg
			a.dialogsChanged()
		} else {
			a.showToast(msg, true)
			a.redraw()
		}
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
	c := ui.Current()
	open := ui.NewSignal(a.closing.open)
	ui.Watch(func() bool {
		a.watchDialogs()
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
			a.dialogsChanged()
		}
	})
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(dialogScrim(p)))
		panel.Key("close-main").Label(T("Close the Main Window?"))
		remember := ui.NewSignal(a.closing.remember)
		ui.Watch(func() bool {
			a.watchDialogs()
			return a.closing.remember
		}, func(next, _ bool) {
			if remember.Peek() != next {
				remember.Set(next)
			}
		})
		a.dialogShell(c, p, panel, 420, "close-main-body", func() {
			dialogTitleText(T("Close the Main Window?"))
			dialogBodyText(T("Quit the app, or keep playing in the tray."), p.muted)
			ui.Checkbox(remember, T("Remember My Choice")).Key("remember-close").OnChange(func() {
				a.closing.remember = remember.Peek()
			})
		}, func() {
			ui.Show(func() bool {
				a.watchDialogs()
				return a.closing.err != ""
			}, func() {
				ui.Text(func() string {
					a.watchDialogs()
					return a.closing.err
				}).Style(
					s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true),
					s.FontSize(libraryTextSize(12.5)), s.LineHeight(1.45), s.TextColor(p.accent),
				)
			})
		}, func() {
			cancel := dialogButton(p, "close-cancel", dialogLabel(T("Cancel")), false, nil, func() {
				a.closing = closeDialog{}
				open.Set(false)
				a.dialogsChanged()
			})
			cancel.AutoFocus(ui.FocusOptions{FocusVisible: true})
			dialogButton(p, "close-tray", dialogLabel(T("Minimize to Tray")), false, nil, func() {
				a.performMainClose("tray")
			})
			dialogButton(p, "close-quit", dialogLabel(T("Quit")), true, nil, func() {
				a.performMainClose("quit")
			})
		})
	})
}
