package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/setup"
)

type fakeSetupEngine struct {
	dir          string
	installs     []setup.Options
	handoffs     []setup.Options
	launches     []string
	progressAt   int
	installErr   error
	uninstallErr error
	launchErr    error
}

func (f *fakeSetupEngine) DefaultDir() string { return f.dir }

func (f *fakeSetupEngine) Install(opts setup.Options, progress func(setup.Progress)) error {
	f.installs = append(f.installs, opts)
	if progress != nil {
		f.progressAt++
		progress(setup.Progress{Label: "LiteMusic.exe", Done: 1, Total: 2, Fraction: 0.5})
		f.progressAt++
		progress(setup.Progress{Label: "done", Done: 2, Total: 2, Fraction: 1})
	}
	return f.installErr
}

func (f *fakeSetupEngine) Uninstall(opts setup.Options, progress func(setup.Progress)) error {
	return f.uninstallErr
}

func (f *fakeSetupEngine) HandOffUninstall(opts setup.Options) error {
	f.handoffs = append(f.handoffs, opts)
	return f.uninstallErr
}

func (f *fakeSetupEngine) Launch(exe, dir string) error {
	f.launches = append(f.launches, exe+"|"+dir)
	return f.launchErr
}

func setupTestUI(t *testing.T, opts setup.Options, eng *fakeSetupEngine) (*setupUI, *bool) {
	t.Helper()
	wasLang := i18n.Language()
	t.Cleanup(func() { i18n.SetLanguage(wasLang) })
	i18n.SetLanguage(i18n.English)
	u := newSetupUI(opts, eng)
	u.runAsync = func(fn func()) { fn() }
	u.post = func(fn func()) { fn() }
	closed := false
	u.closeFn = func() { closed = true }
	return u, &closed
}

func setupTester(t *testing.T, u *setupUI, dark bool) *ui.Tester {
	t.Helper()
	return newTesterWith(t, func() { u.view(ui.Current()) }, setupWindowWidth, setupWindowHeight, ui.TesterOptions{Dark: dark})
}

func setupSwitch(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleSwitch, label)
	if !ok {
		t.Fatalf("switch %q missing: %v", label, tt.Texts())
	}
	return info
}

func TestSetupInstallFlow(t *testing.T) {
	eng := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
	u, closed := setupTestUI(t, setup.Options{
		Mode:   setup.ModeInstall,
		Source: filepath.Join(t.TempDir(), "payload"),
	}, eng)
	u.dir = eng.dir
	u.refreshInstallState()
	tt := setupTester(t, u, false)
	settled(tt)

	if !tt.HasText("Install Lite Music") || !tt.HasText("Install location") {
		t.Fatalf("install page did not render: %v", tt.Texts())
	}
	if !setupSwitch(t, tt, "Desktop shortcut").Checked || !setupSwitch(t, tt, "Start menu shortcut").Checked {
		t.Fatal("interactive install should check both shortcut options by default")
	}
	if setupSwitch(t, tt, "Start with Windows").Checked {
		t.Fatal("auto-start should be off by default")
	}
	tt.ClickAt(setupSwitch(t, tt, "Desktop shortcut").Bounds.Center())
	settled(tt)
	if !setupSwitch(t, tt, "Start menu shortcut").Checked || u.desktop.Peek() {
		t.Fatal("desktop shortcut switch did not toggle independently")
	}
	if err := tt.Click("Install"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(eng.installs) != 1 {
		t.Fatalf("install was called %d times", len(eng.installs))
	}
	got := eng.installs[0]
	if got.Dir != eng.dir || got.Source != u.opts.Source || got.Desktop || !got.StartMenu || !got.AutoStartSet || got.AutoStart {
		t.Fatalf("unexpected install options: %+v", got)
	}
	if eng.progressAt != 2 {
		t.Fatalf("progress callbacks: %d", eng.progressAt)
	}
	if !tt.HasText("Lite Music is ready") || !setupSwitch(t, tt, "Launch Lite Music").Checked {
		t.Fatalf("done page did not render: %v", tt.Texts())
	}
	if err := tt.Click("Finish"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(eng.launches) != 1 || eng.launches[0] != filepath.Join(eng.dir, setup.AppExeName)+"|"+eng.dir {
		t.Fatalf("launch calls: %v", eng.launches)
	}
	if !*closed {
		t.Fatal("finish did not close the installer")
	}
}

func TestSetupUpgradeAndDirectoryChange(t *testing.T) {
	existing := filepath.Join(t.TempDir(), "Existing")
	fresh := filepath.Join(t.TempDir(), "Fresh")
	eng := &fakeSetupEngine{dir: existing}
	u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	u.dir = existing
	u.isInstalled = func(dir string) bool { return dir == existing }
	u.refreshInstallState()
	var picks []func(string, error)
	u.pickDir = func(done func(string, error)) { picks = append(picks, done) }
	tt := setupTester(t, u, false)
	settled(tt)

	if !tt.HasText("Update Lite Music") || !tt.HasText("Update") {
		t.Fatalf("existing install should show the update page: %v", tt.Texts())
	}
	if err := tt.Click("Change…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(picks) != 1 {
		t.Fatalf("folder picker calls: %d", len(picks))
	}
	picks[0]("relative/path", nil)
	tt.Frame()
	if !tt.HasText("Choose a valid install folder.") || u.dir != existing {
		t.Fatalf("invalid folder was not rejected: dir=%q texts=%v", u.dir, tt.Texts())
	}
	if err := tt.Click("Change…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	picks[1](fresh, nil)
	tt.Frame()
	if u.dir != fresh || u.upgrade || u.errMsg != "" {
		t.Fatalf("new folder did not reset state: dir=%q upgrade=%v err=%q", u.dir, u.upgrade, u.errMsg)
	}
	if !tt.HasText("Install Lite Music") {
		t.Fatalf("page did not switch to a fresh install: %v", tt.Texts())
	}
	// 选磁盘根目录时应自动落到根下的 LiteMusic 子目录，而不是报路径无效。
	if err := tt.Click("Change…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	root := string(filepath.Separator)
	if runtime.GOOS == "windows" {
		root = `D:\`
	}
	picks[2](root, nil)
	tt.Frame()
	if u.dir != filepath.Join(root, setup.InstallDirName) || u.errMsg != "" {
		t.Fatalf("root folder was not resolved: dir=%q err=%q", u.dir, u.errMsg)
	}
}

func TestSetupAutoStartFollowsInstallState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "LiteMusic")
	eng := &fakeSetupEngine{dir: dir}
	fresh, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	fresh.dir = dir
	fresh.autoStartEnabled = func() bool { return true }
	fresh.refreshInstallState()
	fresh.initAutoStart()
	if fresh.autoStart.Peek() {
		t.Fatal("fresh install should not inherit an old auto-start entry")
	}

	u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	u.dir = dir
	u.isInstalled = func(string) bool { return true }
	u.refreshInstallState()
	u.autoStartEnabled = func() bool { return true }
	u.initAutoStart()
	tt := setupTester(t, u, false)
	settled(tt)
	if !setupSwitch(t, tt, "Start with Windows").Checked {
		t.Fatal("update should reflect the existing auto-start entry")
	}
	tt.ClickAt(setupSwitch(t, tt, "Start with Windows").Bounds.Center())
	settled(tt)
	if err := tt.Click("Update"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(eng.installs) != 1 {
		t.Fatalf("install was called %d times", len(eng.installs))
	}
	got := eng.installs[0]
	if !got.AutoStartSet || got.AutoStart {
		t.Fatalf("auto-start toggle was not passed through: %+v", got)
	}
}

func TestSetupProcessConflictAndRetry(t *testing.T) {
	eng := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
	eng.installErr = &setup.ErrProcessesRunning{Processes: []setup.RunningProcess{{PID: 42, Path: `C:\Apps\LiteMusic\LiteMusic.exe`}}}
	u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	u.dir = eng.dir
	tt := setupTester(t, u, true)
	settled(tt)

	if err := tt.Click("Install"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Lite Music is running. Close it, then try again.") {
		t.Fatalf("missing conflict message: %v", tt.Texts())
	}
	if u.busy || u.stage != setupStageReady {
		t.Fatalf("installer left busy state on error: busy=%v stage=%v", u.busy, u.stage)
	}
	eng.installErr = nil
	if err := tt.Click("Install"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Lite Music is ready") {
		t.Fatalf("retry did not succeed: %v", tt.Texts())
	}
}

func TestSetupUninstallOptions(t *testing.T) {
	eng := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
	u, closed := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, eng)
	u.dir = eng.dir
	u.isInstalled = func(string) bool { return true }
	u.refreshInstallState()
	tt := setupTester(t, u, false)
	settled(tt)

	if !tt.HasText("Uninstall Lite Music") || !tt.HasText("Your music files are never deleted.") {
		t.Fatalf("uninstall page did not render: %v", tt.Texts())
	}
	if setupSwitch(t, tt, "Also delete settings and cache").Checked {
		t.Fatal("deleting user data must be off by default")
	}
	tt.ClickAt(setupSwitch(t, tt, "Also delete settings and cache").Bounds.Center())
	settled(tt)
	if !setupSwitch(t, tt, "Also delete settings and cache").Checked {
		t.Fatal("remove data switch did not toggle")
	}
	if err := tt.Click("Uninstall"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(eng.handoffs) != 1 {
		t.Fatalf("handoff calls: %d", len(eng.handoffs))
	}
	got := eng.handoffs[0]
	if got.Dir != eng.dir || !got.RemoveUserData || got.Mode != setup.ModeUninstall {
		t.Fatalf("unexpected uninstall options: %+v", got)
	}
	if !*closed {
		t.Fatal("successful uninstall handoff should close the uninstaller")
	}
	// 主动关闭必须放行窗口关闭事件，否则真实窗口会卡在卸载页无法退出。
	if u.busy || u.preventClose() {
		t.Fatalf("successful uninstall left close blocked: busy=%v closed=%v", u.busy, u.closed)
	}
}

// 卸载进行中展示进度占位且禁止关闭；完成后主动关闭，不再被 busy 状态拦截。
func TestSetupUninstallBusyStateAndCloseGuard(t *testing.T) {
	release := make(chan struct{})
	base := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
	u, closed := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, base)
	u.dir = base.dir
	u.eng = &blockingUninstallEngine{fakeSetupEngine: base, release: release}
	posted := make(chan func(), 4)
	u.post = func(fn func()) { posted <- fn }
	u.runAsync = func(fn func()) { go fn() }
	tt := setupTester(t, u, false)
	settled(tt)

	if err := tt.Click("Uninstall"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Removing Lite Music…") || !u.busy || !u.preventClose() || *closed {
		t.Fatalf("running uninstall should show busy view and block close: busy=%v texts=%v", u.busy, tt.Texts())
	}
	close(release)
	select {
	case fn := <-posted:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("uninstall did not finish")
	}
	if !*closed || u.busy || u.preventClose() {
		t.Fatalf("finished uninstall should close and allow window close: closed=%v busy=%v", *closed, u.busy)
	}
}

type blockingUninstallEngine struct {
	*fakeSetupEngine
	release chan struct{}
}

func (b *blockingUninstallEngine) HandOffUninstall(opts setup.Options) error {
	<-b.release
	return b.fakeSetupEngine.HandOffUninstall(opts)
}

func TestSetupUninstallConflictAndLaunchError(t *testing.T) {
	eng := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
	eng.uninstallErr = &setup.ErrProcessesRunning{Processes: []setup.RunningProcess{{PID: 7, Path: `C:\Apps\LiteMusic\LiteMusic.exe`}}}
	u, closed := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, eng)
	u.dir = eng.dir
	tt := setupTester(t, u, false)
	settled(tt)
	if err := tt.Click("Uninstall"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Lite Music is running. Close it, then try again.") || *closed {
		t.Fatalf("running app should block uninstall: closed=%v texts=%v", *closed, tt.Texts())
	}

	// 安装完成页的启动失败应留在页内提示，而不是静默退出。
	eng2 := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic"), launchErr: errors.New("denied")}
	u2, closed2 := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng2)
	u2.dir = eng2.dir
	u2.stage = setupStageDone
	tt2 := setupTester(t, u2, false)
	settled(tt2)
	if err := tt2.Click("Finish"); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
	if !tt2.HasText("Couldn't launch Lite Music: denied") || *closed2 {
		t.Fatalf("launch failure handling: closed=%v texts=%v", *closed2, tt2.Texts())
	}
}

func TestSetupLanguageToggle(t *testing.T) {
	eng := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
	u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	u.dir = eng.dir
	tt := setupTester(t, u, false)
	settled(tt)
	if err := tt.Click("简体中文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if i18n.Language() != i18n.Chinese || !tt.HasText("安装 Lite Music") {
		t.Fatalf("language toggle failed: lang=%s texts=%v", i18n.Language(), tt.Texts())
	}
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if i18n.Language() != i18n.English || !tt.HasText("Install Lite Music") {
		t.Fatalf("language toggle back failed: lang=%s", i18n.Language())
	}
}

// 设置 MM_FRAMES 后导出安装器与卸载器的浅深主题预览，供人工目检。
func TestSetupUIFrames(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		eng := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
		u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
		u.dir = eng.dir
		tt := setupTester(t, u, dark)
		settled(tt)
		saveFrame(t, dir, "setup-install-"+theme+".png", tt.Image())
		tt.Close()

		u2, _ := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, &fakeSetupEngine{dir: eng.dir})
		u2.dir = eng.dir
		tt2 := setupTester(t, u2, dark)
		settled(tt2)
		saveFrame(t, dir, "setup-uninstall-"+theme+".png", tt2.Image())
		tt2.Close()

		u2b, _ := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, &fakeSetupEngine{dir: eng.dir})
		u2b.dir = eng.dir
		u2b.busy = true
		u2b.progress.Set(-1)
		u2b.progressText.Set(i18n.T("Removing Lite Music…"))
		tt2b := setupTester(t, u2b, dark)
		settled(tt2b)
		saveFrame(t, dir, "setup-uninstall-busy-"+theme+".png", tt2b.Image())
		tt2b.Close()

		u3, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
		u3.dir = eng.dir
		u3.stage = setupStageBusy
		u3.busy = true
		u3.progress.Set(0.42)
		u3.progressText.Set(i18n.T("Copying files…"))
		tt3 := setupTester(t, u3, dark)
		settled(tt3)
		saveFrame(t, dir, "setup-busy-"+theme+".png", tt3.Image())
		tt3.Close()

		u4, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
		u4.dir = eng.dir
		u4.stage = setupStageDone
		tt4 := setupTester(t, u4, dark)
		settled(tt4)
		saveFrame(t, dir, "setup-done-"+theme+".png", tt4.Image())
		tt4.Close()

		u5, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
		u5.dir = eng.dir
		u5.errMsg = i18n.T("Choose a valid install folder.")
		tt5 := setupTester(t, u5, dark)
		settled(tt5)
		saveFrame(t, dir, "setup-error-"+theme+".png", tt5.Image())
		tt5.Close()

		u6, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
		u6.dir = eng.dir
		u6.isInstalled = func(string) bool { return true }
		u6.refreshInstallState()
		u6.autoStartEnabled = func() bool { return true }
		u6.initAutoStart()
		tt6 := setupTester(t, u6, dark)
		settled(tt6)
		saveFrame(t, dir, "setup-update-"+theme+".png", tt6.Image())
		tt6.Close()
	}

	eng := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
	uc, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	uc.dir = eng.dir
	i18n.SetLanguage(i18n.Chinese)
	ttc := setupTester(t, uc, true)
	settled(ttc)
	saveFrame(t, dir, "setup-install-zh-dark.png", ttc.Image())
	ttc.Close()

	ud, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	ud.dir = eng.dir
	ud.isInstalled = func(string) bool { return true }
	ud.refreshInstallState()
	ud.autoStartEnabled = func() bool { return true }
	ud.initAutoStart()
	i18n.SetLanguage(i18n.Chinese)
	ttd := setupTester(t, ud, false)
	settled(ttd)
	saveFrame(t, dir, "setup-update-zh-light.png", ttd.Image())
	ttd.Close()
	_ = time.Second
}
