package app

import (
	"runtime"

	"github.com/egoist/mygo"
)

// updateMenuItem 按更新状态给出唯一的检查入口；此构建不能自更新时不显示。
func (a *app) updateMenuItem(run func(func()) func(*mygo.MenuItem, *mygo.Window)) *mygo.MenuItem {
	if a.upd.unsupported {
		return nil
	}
	switch {
	case a.upd.ready:
		return &mygo.MenuItem{Label: T("Restart"), Click: run(a.restartForUpdate)}
	case a.upd.downloading:
		return &mygo.MenuItem{Label: Tf("Downloading update… %s", a.updateProgressLabel()), Disabled: true}
	case a.upd.available:
		return &mygo.MenuItem{Label: T("Download & Install"), Click: run(a.downloadUpdate)}
	case a.upd.checking:
		return &mygo.MenuItem{Label: T("Checking for updates…"), Disabled: true}
	}
	return &mygo.MenuItem{Label: T("Check for Updates…"), Click: run(func() { a.checkUpdates(true) })}
}

// setMenu 按当前语言创建应用和播放菜单，切换语言或更新状态后重建。
func (a *app) setMenu() {
	run := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) {
			fn()
			a.redraw()
		}
	}
	// Windows/Linux 的应用内快捷键由主窗口 ui.Context 分发，避免菜单先截获
	// 输入框中的 Ctrl+方向键或设置窗口中的录入按键；macOS 录入期间同样暂停菜单加速键。
	accel := func(id string) string {
		if a.shortcutRecording() || runtime.GOOS != "darwin" {
			return ""
		}
		return a.settings.shortcut(id).accelerator()
	}
	name := mygo.App.Name()
	appMenu := []*mygo.MenuItem{
		{Role: mygo.RoleAbout, Label: Tf("About %s", name)},
	}
	if item := a.updateMenuItem(run); item != nil {
		appMenu = append(appMenu, item)
	}
	appMenu = append(appMenu,
		mygo.Separator(),
		&mygo.MenuItem{Label: T("Settings…"), Accelerator: accel("settings"), Click: run(a.openSettings)},
		mygo.Separator(),
	)
	// 服务和隐藏仅适用于 macOS；其他平台连同分隔线一起省略，避免连续分隔线。
	if runtime.GOOS == "darwin" {
		appMenu = append(appMenu,
			&mygo.MenuItem{Role: mygo.RoleServices, Label: T("Services")},
			mygo.Separator(),
			&mygo.MenuItem{Role: mygo.RoleHide, Label: Tf("Hide %s", name)},
			&mygo.MenuItem{Role: mygo.RoleHideOthers, Label: T("Hide Others")},
			&mygo.MenuItem{Role: mygo.RoleUnhide, Label: T("Show All")},
			mygo.Separator(),
		)
	}
	appMenu = append(appMenu, &mygo.MenuItem{Role: mygo.RoleQuit, Label: Tf("Quit %s", name)})
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: name, Submenu: appMenu},
		{Label: T("File"), Submenu: []*mygo.MenuItem{
			{Label: T("New Playlist…"), Accelerator: "CmdOrCtrl+N", Click: run(func() {
				a.showMain()
				a.nowPlaying = false
				a.newPlaylist(nil)
			})},
		}},
		{Label: T("Edit"), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo, Label: T("Undo")},
			{Role: mygo.RoleRedo, Label: T("Redo")},
			mygo.Separator(),
			{Role: mygo.RoleCut, Label: T("Cut")},
			{Role: mygo.RoleCopy, Label: T("Copy")},
			{Role: mygo.RolePaste, Label: T("Paste")},
			{Role: mygo.RoleSelectAll, Label: T("Select All")},
		}},
		{Label: T("Controls"), Submenu: []*mygo.MenuItem{
			{Label: T("Play/Pause"), Click: run(func() { a.pl.TogglePlay() })},
			{Label: T("Next"), Accelerator: accel("next"), Click: run(func() { a.pl.Next() })},
			{Label: T("Previous"), Accelerator: accel("previous"), Click: run(func() { a.pl.Prev() })},
			mygo.Separator(),
			{Label: T("Like/Unlike"), Accelerator: accel("like"), Click: run(a.likeCurrent)},
			mygo.Separator(),
			{Label: T("Shuffle"), Accelerator: accel("shuffle"), Click: run(func() { a.pl.ToggleShuffle() })},
			{Label: T("Change Repeat Mode"), Accelerator: accel("repeat"), Click: run(func() { a.pl.CycleRepeat() })},
			mygo.Separator(),
			{Label: T("Now Playing"), Accelerator: accel("nowPlaying"), Click: run(func() {
				a.showMain()
				a.nowPlaying = !a.nowPlaying && a.pl.Current() != nil
			})},
		}},
		{Label: T("Window"), Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize, Label: T("Minimize")},
			{Role: mygo.RoleZoom, Label: T("Zoom")},
			{Role: mygo.RoleClose, Label: T("Close")},
			mygo.Separator(),
			{Label: name, Accelerator: "CmdOrCtrl+0", Click: run(a.showMain)},
			{Role: mygo.RoleFront, Label: T("Bring All to Front")},
		}},
	}))
}
