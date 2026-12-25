package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// fakeUpdates 替换自动更新用到的网络与重启入口，测试结束后恢复。
func fakeUpdates(t *testing.T, enabled bool, check func(context.Context) (*mygo.Update, error), install func(context.Context, *mygo.Update, func(int64, int64)) error) {
	t.Helper()
	realEnabled, realCheck, realInstall, realRelaunch, realRolledBack := updateEnabled, updateCheck, updateInstall, updateRelaunch, updateRolledBack
	t.Cleanup(func() {
		updateEnabled, updateCheck, updateInstall, updateRelaunch, updateRolledBack = realEnabled, realCheck, realInstall, realRelaunch, realRolledBack
	})
	updateEnabled = func() bool { return enabled }
	updateRolledBack = func() string { return "" }
	if check != nil {
		updateCheck = check
	}
	if install != nil {
		updateInstall = install
	}
	updateRelaunch = func() {}
}

// settleUpdate 执行主线程任务直到更新进入就绪或失败状态。
func settleUpdate(t *testing.T, a *app, ch chan func()) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for a.upd.checking || a.upd.downloading {
		if time.Now().After(deadline) {
			t.Fatalf("the update did not settle: %+v", a.upd)
		}
		select {
		case fn := <-ch:
			fn()
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// 检查到新版本后在后台下载并安装，状态依次经过下载和就绪，播放不受影响。
func TestUpdatesDownloadInBackground(t *testing.T) {
	up := &mygo.Update{Version: "0.4.0"}
	fakeUpdates(t, true, func(context.Context) (*mygo.Update, error) { return up, nil },
		func(_ context.Context, got *mygo.Update, progress func(int64, int64)) error {
			if got != up {
				t.Errorf("installing %+v, want %+v", got, up)
			}
			progress(50, 100)
			return nil
		})
	a := newTestApp()
	a.pl.Cue(framesTracks(a))
	a.pl.Hold(5 * time.Second)
	ch := posts(a)
	a.checkUpdates(false)
	settleUpdate(t, a, ch)
	if !a.upd.ready || a.upd.version != "0.4.0" || a.upd.downloading {
		t.Fatalf("state %+v", a.upd)
	}
	if a.toast != "" || a.settingsToast != "" {
		t.Fatalf("a background update toasted %q / %q", a.toast, a.settingsToast)
	}
	if !a.pl.Playing() || a.pl.Position() != 5*time.Second {
		t.Fatal("downloading an update changed playback")
	}
	if status, bad, _, _ := a.updateStatus(); bad || status != "Version 0.4.0 is installed. It starts when Lite Music restarts." {
		t.Fatalf("status %q, bad %v", status, bad)
	}
	if len(a.notices) == 0 || a.notices[0].Kind != noticeUpdate || a.notices[0].Title != T("Update Ready") {
		t.Fatalf("background update notice missing: %+v", a.notices)
	}
}

// 手动检查失败留在设置里，并给出可重试的就地提示；后台失败不留下错误也不弹提示。
func TestUpdateErrorsStayQuietInBackground(t *testing.T) {
	failing := func(context.Context) (*mygo.Update, error) { return nil, errors.New("offline") }
	fakeUpdates(t, true, failing, nil)
	a := newTestApp()
	ch := posts(a)
	a.checkUpdates(false)
	settleUpdate(t, a, ch)
	if a.upd.checking || a.upd.err != "" {
		t.Fatalf("background failure state %+v", a.upd)
	}
	if a.toast != "" || a.settingsToast != "" {
		t.Fatalf("a background failure toasted %q", a.toast)
	}

	b := newTestApp()
	chb := posts(b)
	b.checkUpdates(true)
	settleUpdate(t, b, chb)
	if b.upd.err == "" || b.toast == "" {
		t.Fatalf("a manual failure left err %q, toast %q", b.upd.err, b.toast)
	}
	if b.upd.unsupported {
		t.Fatal("a supported build was marked unsupported")
	}
}

// 检查与下载使用独立超时：检查有界，下载给慢速代理留足时间，避免仍在传输时被中途取消。
func TestUpdateCheckAndInstallTimeoutBudgets(t *testing.T) {
	var checkLeft, installLeft time.Duration
	fakeUpdates(t, true,
		func(ctx context.Context) (*mygo.Update, error) {
			if deadline, ok := ctx.Deadline(); ok {
				checkLeft = time.Until(deadline)
			}
			return &mygo.Update{Version: "0.4.0"}, nil
		},
		func(ctx context.Context, _ *mygo.Update, _ func(int64, int64)) error {
			if deadline, ok := ctx.Deadline(); ok {
				installLeft = time.Until(deadline)
			}
			return nil
		},
	)
	a := newTestApp()
	ch := posts(a)
	a.checkUpdates(false)
	settleUpdate(t, a, ch)
	if checkLeft < 60*time.Second || checkLeft > 2*time.Minute {
		t.Fatalf("update check timeout = %s", checkLeft)
	}
	if installLeft < 20*time.Minute {
		t.Fatalf("update install timeout too short: %s", installLeft)
	}
}

// 关闭自动更新后后台检查不再发出请求，重新打开立刻检查一次。
func TestAutomaticUpdatesCanBeTurnedOff(t *testing.T) {
	checked := make(chan struct{}, 1)
	fakeUpdates(t, true, func(context.Context) (*mygo.Update, error) {
		select {
		case checked <- struct{}{}:
		default:
		}
		return nil, nil
	}, nil)
	a := newTestApp()
	a.postFn = func(func()) {}
	a.settings.NoAutoUpdate = true
	a.backgroundCheck()
	select {
	case <-checked:
		t.Fatal("a background check ran with automatic updates off")
	case <-time.After(50 * time.Millisecond):
	}
	a.settings.NoAutoUpdate = false
	a.backgroundCheck()
	select {
	case <-checked:
	case <-time.After(time.Second):
		t.Fatal("turning automatic updates back on did not check")
	}
}

// 开发版或包管理器安装的版本不检查更新，菜单与命令面板也不提供检查入口。
func TestUpdatesUnavailableInThisBuild(t *testing.T) {
	fakeUpdates(t, false, nil, nil)
	a := newTestApp()
	a.startUpdates()
	if !a.upd.unsupported {
		t.Fatal("an unsupported build was not marked unsupported")
	}
	if status, bad, _, _ := a.updateStatus(); bad || status != "Development builds don't check for updates." {
		t.Fatalf("status %q, bad %v", status, bad)
	}
	a.checkUpdates(true)
	if a.upd.checking {
		t.Fatal("an unsupported build started a check")
	}
}

// 更新就绪后，重启按钮保存会话并请求重启。
func TestRestartForUpdate(t *testing.T) {
	fakeUpdates(t, true, nil, nil)
	relaunched := false
	updateRelaunch = func() { relaunched = true }
	a := newTestApp()
	a.upd.ready, a.upd.version = true, "0.4.0"
	a.volume = 0.42
	a.settings.path = t.TempDir() + "/settings.json"
	a.restartForUpdate()
	if !relaunched {
		t.Fatal("restarting for an update did not ask to relaunch")
	}
	if a.settings.Volume != 0.42 {
		t.Fatalf("volume not saved: %v", a.settings.Volume)
	}
}

// 设置页的更新卡片在就绪时给出唯一的重启入口，在失败时就地重试。
func TestUpdateCardActions(t *testing.T) {
	calls := 0
	fakeUpdates(t, true, func(context.Context) (*mygo.Update, error) { return nil, nil }, nil)
	a := newTestApp()
	a.settingsPage = "general"
	a.upd.version = "0.4.0"
	tt := newTesterWith(t, a.settingsView, 780, 1200, ui.TesterOptions{Dark: true})
	settled(tt)
	// 升级设置包含自动检查、自动安装与版本检查行；健康态不显示已是最新提示。
	if !tt.HasText("Automatic checks") || !tt.HasText("Automatic install") || !tt.HasText("Version checks") || !tt.HasText("Check for updates") || tt.HasText("up to date") {
		t.Fatalf("the updates card is missing or noisy: %q", tt.Texts())
	}

	a.upd.ready = true
	a.bumpUpdate()
	settled(tt)
	if err := tt.Click("Restart & update"); err != nil {
		t.Fatal(err)
	}
	if !a.upd.ready {
		t.Fatal("clicking restart cleared the ready version")
	}

	a.upd.ready, a.upd.err = false, "Couldn't check for updates."
	a.bumpUpdate()
	settled(tt)
	if !tt.HasText("Couldn't check for updates.") {
		t.Fatalf("inline error notice missing: %q", tt.Texts())
	}
	updateCheck = func(context.Context) (*mygo.Update, error) { calls++; return nil, nil }
	ch := posts(a)
	if err := tt.Click("Check for updates"); err != nil {
		t.Fatal(err)
	}
	settleUpdate(t, a, ch)
	if calls != 1 || a.upd.err != "" {
		t.Fatalf("retry called the checker %d times, err %q", calls, a.upd.err)
	}
}

// 更新卡片的文字行在各种状态下位置不变，进度条只改变填充宽度。
func TestUpdateRowKeepsItsPlace(t *testing.T) {
	fakeUpdates(t, true, nil, nil)
	a := newTestApp()
	a.settingsPage = "general"
	tt := newTesterWith(t, a.settingsView, 780, 1200, ui.TesterOptions{Dark: true})
	settled(tt)

	a.upd.downloading, a.upd.progress, a.upd.version = true, 0.42, "0.4.0"
	a.bumpUpdate()
	settled(tt)
	busy, ok := tt.Find("Downloading 0.4.0…")
	if !ok {
		t.Fatal("no downloading row")
	}
	a.upd.downloading, a.upd.progress = false, 0
	a.upd.ready = true
	a.bumpUpdate()
	settled(tt)
	ready, ok := tt.Find("Update installed; applies after restart.")
	if !ok {
		t.Fatal("no ready row")
	}
	if d := busy.Y - ready.Y; d < -12 || d > 12 {
		t.Fatalf("the row moved by %v between downloading and ready", d)
	}
}

// 设置 MM_FRAMES 后导出更新卡片的各状态，供产品经理视觉验收。
func TestUpdatesFrames(t *testing.T) {
	dir := framesDir(t)
	// 截图里的版本行与真实安装一致。
	mygo.App.SetVersion("0.3.1")
	t.Cleanup(func() { mygo.App.SetVersion("") })
	a := newTestApp()
	a.settingsPage = "general"
	render := func(name string, dark bool, w, h float32) *ui.Tester {
		tt := newTesterWith(t, a.settingsView, w, h, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Scroll(ui.Point{X: w / 2, Y: h / 2}, 0, 10000)
		settled(tt)
		tt.Scroll(ui.Point{X: w / 2, Y: h / 2}, 0, 10000)
		settled(tt)
		saveFrame(t, dir, name, tt.Image())
		return tt
	}

	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a.upd = updateState{}
		a.bumpUpdate()
		render("updates-"+theme+"-780.png", dark, 780, 640)
	}

	a.upd = updateState{checking: true}
	a.bumpUpdate()
	render("updates-checking-dark-780.png", true, 780, 640)

	a.upd = updateState{upToDate: true}
	a.bumpUpdate()
	render("updates-uptodate-light-780.png", false, 780, 640)
	render("updates-uptodate-dark-780.png", true, 780, 640)

	a.upd = updateState{available: true, version: "0.4.0"}
	a.bumpUpdate()
	render("updates-available-light-780.png", false, 780, 640)

	a.upd = updateState{downloading: true, progress: 0.42, version: "0.4.0"}
	a.bumpUpdate()
	render("updates-downloading-dark-780.png", true, 780, 640)

	a.upd = updateState{ready: true, version: "0.4.0"}
	a.bumpUpdate()
	render("updates-ready-light-780.png", false, 780, 640)
	render("updates-ready-640x420.png", false, 640, 420)

	a.upd = updateState{err: "Couldn't check for updates."}
	a.bumpUpdate()
	tt := render("updates-error-dark-780.png", true, 780, 640)
	if a.settingsToast != "" {
		t.Fatal("a restored error state toasted on its own")
	}
	a.showSettingsToast("Couldn't check for updates.", true)
	settled(tt)
	saveFrame(t, dir, "updates-error-toast-dark-780.png", tt.Image())
	render("updates-error-640x420.png", true, 640, 420)

	a.upd = updateState{rolledBack: "0.4.1"}
	a.bumpUpdate()
	render("updates-rollback-light-780.png", false, 780, 640)

	// 下载完成后的就绪提示只出现一次，不遮播放岛。
	b := newTestApp()
	b.pl.Cue(framesTracks(b))
	bt := newTesterWith(t, b.view, 1180, 780, ui.TesterOptions{Dark: true})
	settled(bt)
	b.showToast(Tf("Lite Music %s is installed. It starts when Lite Music restarts.", "0.4.0"), false)
	settled(bt)
	saveFrame(t, dir, "updates-ready-toast-1180.png", bt.Image())

	// 开发版整块卡片都不出现。
	c := newTestApp()
	c.settingsPage = "general"
	c.upd.unsupported = true
	ct := newTesterWith(t, c.settingsView, 780, 640, ui.TesterOptions{Dark: false})
	settled(ct)
	if ct.HasText("Version checks") || ct.HasText("Automatic checks") || ct.HasText("Automatic install") {
		t.Fatalf("an unsupported build still shows the updates card: %q", ct.Texts())
	}
}

// 手动检查在版本行内显示检查中与已是最新状态，按钮在检查期间禁用。
func TestManualUpdateCheckShowsInlineStatus(t *testing.T) {
	mygo.App.SetVersion("0.4.1")
	t.Cleanup(func() { mygo.App.SetVersion("") })
	fakeUpdates(t, true, func(context.Context) (*mygo.Update, error) { return nil, nil }, nil)
	a := newTestApp()
	a.settingsPage = "general"
	ch := posts(a)
	tt := newTesterWith(t, a.settingsView, 780, 1200, ui.TesterOptions{Dark: true})
	settled(tt)
	if !tt.HasText(fmt.Sprintf("Current version 0.4.1 · %s", runtime.GOARCH)) {
		t.Fatalf("current version line missing: %q", tt.Texts())
	}
	if err := tt.Click("Check for updates"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !a.upd.checking || !tt.HasText("Checking for updates…") {
		t.Fatalf("checking status missing: checking=%v texts=%q", a.upd.checking, tt.Texts())
	}
	btn, ok := tt.AccessByRole(ui.RoleButton, "Check for updates")
	if !ok || !btn.Disabled {
		t.Fatalf("check button should be disabled while checking: %+v ok=%v", btn, ok)
	}
	settleUpdate(t, a, ch)
	settled(tt)
	if !a.upd.upToDate || !tt.HasText("You are up to date (current 0.4.1)") {
		t.Fatalf("up-to-date status missing: %+v texts=%q", a.upd, tt.Texts())
	}
	btn, ok = tt.AccessByRole(ui.RoleButton, "Check for updates")
	if !ok || btn.Disabled {
		t.Fatalf("check button should be enabled when up to date: %+v ok=%v", btn, ok)
	}
	// 版本检查行在标准设置宽度下保持左侧版本、中间状态、右侧检查按钮同行。
	versionLine := fmt.Sprintf("Current version 0.4.1 · %s", runtime.GOARCH)
	versionRect := arcSettingsText(t, tt, versionLine)
	statusRect := arcSettingsText(t, tt, "You are up to date (current 0.4.1)")
	rowButton := arcSettingsButton(t, tt, "Check for updates")
	if statusRect.X < versionRect.X+versionRect.W-1 || statusRect.X+8 >= rowButton.X {
		t.Fatalf("status is not inline between version info and check button: version=%+v status=%+v button=%+v", versionRect, statusRect, rowButton)
	}
	if math.Abs(float64(statusRect.Y+statusRect.H/2-(rowButton.Y+rowButton.H/2))) > 10 {
		t.Fatalf("status not vertically aligned in version row: status=%+v button=%+v", statusRect, rowButton)
	}
}

// 关闭自动安装时只提示新版本，点击下载安装后才进入下载与就绪状态。
func TestAutomaticInstallOffOffersDownload(t *testing.T) {
	installed := false
	fakeUpdates(t, true, func(context.Context) (*mygo.Update, error) {
		return &mygo.Update{Version: "0.4.2"}, nil
	}, func(context.Context, *mygo.Update, func(int64, int64)) error {
		installed = true
		return nil
	})
	a := newTestApp()
	a.settingsPage = "general"
	a.settings.NoAutoInstall = true
	ch := posts(a)
	tt := newTesterWith(t, a.settingsView, 780, 1200, ui.TesterOptions{Dark: true})
	settled(tt)
	a.checkUpdates(true)
	settleUpdate(t, a, ch)
	settled(tt)
	if !a.upd.available || a.upd.downloading || installed {
		t.Fatalf("available state wrong: %+v installed=%v", a.upd, installed)
	}
	if !tt.HasText("New version available 0.4.2") {
		t.Fatalf("available status missing: %q", tt.Texts())
	}
	if err := tt.Click("Download & install"); err != nil {
		t.Fatal(err)
	}
	settleUpdate(t, a, ch)
	settled(tt)
	if !installed || !a.upd.ready || a.upd.available {
		t.Fatalf("download action did not install: %+v installed=%v", a.upd, installed)
	}
	if !tt.HasText("Update installed; applies after restart.") {
		t.Fatalf("ready status missing: %q", tt.Texts())
	}
}

// 自动安装完成后，播放中等待播放停止再重启；暂停后自动重启。
func TestAutoRestartWaitsForPlayback(t *testing.T) {
	fakeUpdates(t, true, func(context.Context) (*mygo.Update, error) {
		return &mygo.Update{Version: "0.4.2"}, nil
	}, func(context.Context, *mygo.Update, func(int64, int64)) error { return nil })
	relaunches := 0
	updateRelaunch = func() { relaunches++ }
	a := newTestApp()
	a.pl.Cue(framesTracks(a))
	a.pl.Hold(5 * time.Second)
	ch := posts(a)
	a.checkUpdates(false)
	settleUpdate(t, a, ch)
	if !a.upd.ready || relaunches != 0 {
		t.Fatalf("playing update restarted early: ready=%v relaunches=%d", a.upd.ready, relaunches)
	}
	a.pl.Fail("paused")
	a.playChanged()
	if relaunches != 1 {
		t.Fatalf("paused ready update did not restart: %d", relaunches)
	}
}

// 自动检查与自动安装开关分别持久化，自动安装关闭后恢复为开启会立即下载待安装版本。
func TestUpdateTogglesPersistAndStartPendingDownload(t *testing.T) {
	installed := false
	fakeUpdates(t, true, func(context.Context) (*mygo.Update, error) {
		return &mygo.Update{Version: "0.4.2"}, nil
	}, func(context.Context, *mygo.Update, func(int64, int64)) error {
		installed = true
		return nil
	})
	a := newTestApp()
	a.settingsPage = "general"
	a.settings.path = t.TempDir() + "/settings.json"
	ch := posts(a)
	tt := newTesterWith(t, a.settingsView, 780, 1200, ui.TesterOptions{Dark: true})
	settled(tt)
	check, ok := tt.AccessByRole(ui.RoleSwitch, "Check for updates automatically")
	if !ok {
		t.Fatalf("automatic checks switch missing: %q", tt.Texts())
	}
	tt.ClickAt(check.Bounds.Center())
	settled(tt)
	if !a.settings.NoAutoUpdate {
		t.Fatal("automatic checks switch did not persist")
	}
	tt.ClickAt(check.Bounds.Center())
	settled(tt)
	if a.settings.NoAutoUpdate {
		t.Fatal("automatic checks switch did not turn back on")
	}
	install, ok := tt.AccessByRole(ui.RoleSwitch, "Download, install and restart automatically")
	if !ok {
		t.Fatalf("automatic install switch missing: %q", tt.Texts())
	}
	tt.ClickAt(install.Bounds.Center())
	settled(tt)
	if !a.settings.NoAutoInstall {
		t.Fatal("automatic install switch did not persist")
	}
	// 自动安装关闭时发现版本停在可下载状态。
	a.checkUpdates(true)
	settleUpdate(t, a, ch)
	settled(tt)
	if !a.upd.available || installed {
		t.Fatalf("pending update state wrong: %+v installed=%v", a.upd, installed)
	}
	tt.ClickAt(install.Bounds.Center())
	settled(tt)
	if a.settings.NoAutoInstall {
		t.Fatal("automatic install switch did not turn back on")
	}
	settleUpdate(t, a, ch)
	settled(tt)
	if !installed || !a.upd.ready {
		t.Fatalf("enabling automatic install did not start pending update: %+v installed=%v", a.upd, installed)
	}
}
