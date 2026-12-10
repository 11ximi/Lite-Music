package app

import (
	_ "embed"
	"log"
	"runtime"

	"github.com/egoist/mygo"
)

// macOS 按设置显示菜单栏图标，Windows 和 Linux 固定显示托盘图标；图标存在时关闭窗口仍播放，点击图标可恢复窗口。

// macOS 模板图标使用透明底黑色唱片和唱针，15.6 点高、2 倍像素，供系统着色。
//
//go:embed tray/tray-template.png
var trayTemplate []byte

// 通知区域使用彩色应用图标。
//
//go:embed tray/tray.png
var trayColor []byte

// appIcons 提供 macOS 的 Dock 与菜单栏、仅 Dock、仅菜单栏三种位置。
var appIcons = []struct{ id, label string }{
	{"dock-and-menubar", N("Dock and Menu Bar")},
	{"dock", N("Dock Only")},
	{"menubar", N("Menu Bar Only")},
}

func showsTray(s settings) bool {
	return runtime.GOOS != "darwin" || s.AppIcon != "dock"
}

// 仅菜单栏模式通常隐藏 Dock 图标，窗口打开时恢复，以支持 Command-Tab 和应用菜单。
func activationPolicy(s settings, windowOpen bool) mygo.ActivationPolicy {
	if s.AppIcon == "menubar" && !windowOpen {
		return mygo.ActivationPolicyAccessory
	}
	return mygo.ActivationPolicyRegular
}

// windowOpen 包含显示或最小化的主窗口和设置窗口，不计灵动岛。
func (a *app) windowOpen() bool {
	if a.settingsWin != nil {
		return true
	}
	return a.win != nil && (a.win.IsVisible() || a.win.IsMinimized())
}

// syncDock 按设置和窗口状态同步 Dock 图标。
func (a *app) syncDock() {
	if runtime.GOOS == "darwin" {
		mygo.App.SetActivationPolicy(activationPolicy(a.settings, a.windowOpen()))
	}
}

// changeAppIcon 应用用户选择的图标位置。
func (a *app) changeAppIcon() {
	a.syncDock()
	a.applyTray()
}

// applyTray 按设置添加或移除菜单栏或托盘图标。
func (a *app) applyTray() {
	switch show := showsTray(a.settings); {
	case show && a.tray == nil:
		icon, template := trayColor, false
		if runtime.GOOS == "darwin" {
			icon, template = trayTemplate, true
		}
		t, err := mygo.NewTray(mygo.TrayOptions{ID: "lite-music", Icon: icon, IconIsTemplate: template, ToolTip: mygo.App.Name(), Menu: a.trayMenu()})
		if err != nil {
			log.Println("tray:", err)
			return
		}
		// Windows 左键打开窗口，右键打开菜单。
		t.OnClick(a.showMain)
		a.tray = t
	case !show && a.tray != nil:
		a.tray.Destroy()
		a.tray = nil
	}
}

// refreshTray 重建菜单以应用语言变化。
func (a *app) refreshTray() {
	if a.tray != nil {
		a.tray.SetMenu(a.trayMenu())
	}
}

func (a *app) trayMenu() *mygo.Menu {
	run := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.redraw()
		}
	}
	// 仅菜单栏模式下应用可能未激活，需置于前台。
	front := func(fn func()) func() {
		return func() {
			mygo.App.Focus()
			fn()
		}
	}
	name := mygo.App.Name()
	items := []*mygo.MenuItem{
		{Label: Tf("Open %s", name), Click: run(a.showMain)},
		mygo.Separator(),
		{Label: T("Play/Pause"), Click: run(func() { a.pl.TogglePlay() })},
		{Label: T("Next"), Click: run(func() { a.pl.Next() })},
		{Label: T("Previous"), Click: run(func() { a.pl.Prev() })},
		{Label: T("Like/Unlike"), Click: run(a.likeCurrent)},
	}
	if desktopLyricsAvailable() {
		// 歌词窗口锁定后不接收点击，托盘菜单是恢复交互的可靠入口之一。
		lockLabel := T("Lock Desktop Lyrics")
		if a.settings.DesktopLyricsLocked {
			lockLabel = T("Unlock Desktop Lyrics")
		}
		items = append(items,
			mygo.Separator(),
			&mygo.MenuItem{
				Label:   T("Show Desktop Lyrics"),
				Type:    mygo.MenuItemCheckbox,
				Checked: a.settings.DesktopLyrics,
				Click: func(it *mygo.MenuItem, _ *mygo.Window) {
					a.setDesktopLyrics(it.IsChecked())
				},
			},
			// 普通菜单项而不是勾选框，避免原生菜单先切换状态再回调造成解锁歧义。
			&mygo.MenuItem{
				Label:    lockLabel,
				Disabled: !a.settings.DesktopLyrics,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					a.setDesktopLyricsLocked(!a.settings.DesktopLyricsLocked)
				},
			},
		)
	}
	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{Label: T("Settings…"), Click: run(front(a.openSettings))},
		mygo.Separator(),
		&mygo.MenuItem{Label: Tf("Quit %s", name), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	)
	return mygo.NewMenu(items)
}
