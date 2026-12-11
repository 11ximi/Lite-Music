package app

import (
	"runtime"

	"github.com/egoist/mygo"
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
func (a *app) closeMainDialog(c *ui.Context, p palette) {
	d := &a.closing
	ui.DialogBase(c.Key("close-main"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(420).Padding(24).Radius(18).Gap(14).
			Background(p.bg).Border(1, p.hairline).
			Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		ui.Text(c, T("Close the Main Window?")).FontSize(17).FontWeight(700)
		ui.Text(c, T("Quit the app, or keep playing in the tray.")).FontSize(13).TextColor(p.muted)
		ui.Checkbox(c.Key("remember-close"), &d.remember, T("Remember My Choice"))
		ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
			if pillButton(c.Key("cancel"), nil, T("Cancel"), p.hover.Over(p.bg), p.text).Clicked() {
				a.closing = closeDialog{}
			}
			if pillButton(c.Key("tray"), nil, T("Minimize to Tray"), p.hover.Over(p.bg), p.text).Clicked() {
				a.performMainClose("tray")
			}
			if pillButton(c.Key("quit"), nil, T("Quit"), p.accent, p.onAccent).Clicked() {
				a.performMainClose("quit")
			}
		})
	})
}
