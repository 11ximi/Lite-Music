package app

import (
	"errors"
	"os"
	"path/filepath"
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
	if !tt.Checked("Create a desktop shortcut") || !tt.Checked("Create a Start menu shortcut") {
		t.Fatal("interactive install should check both shortcut options by default")
	}
	if err := tt.Click("Create a desktop shortcut"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Checked("Create a Start menu shortcut") || u.desktop.Peek() {
		t.Fatal("desktop shortcut checkbox did not toggle independently")
	}
	if err := tt.Click("Install"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(eng.installs) != 1 {
		t.Fatalf("install was called %d times", len(eng.installs))
	}
	got := eng.installs[0]
	if got.Dir != eng.dir || got.Source != u.opts.Source || got.Desktop || !got.StartMenu {
		t.Fatalf("unexpected install options: %+v", got)
	}
	if eng.progressAt != 2 {
		t.Fatalf("progress callbacks: %d", eng.progressAt)
	}
	if !tt.HasText("Lite Music is ready") || !tt.Checked("Launch Lite Music") {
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
	if tt.Checked("Also delete my settings and cache") {
		t.Fatal("deleting user data must be off by default")
	}
	if err := tt.Click("Also delete my settings and cache"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Checked("Also delete my settings and cache") {
		t.Fatal("remove data checkbox did not toggle")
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
	for _, dark := range []bool{false, true} {
		eng := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
		u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
		u.dir = eng.dir
		tt := setupTester(t, u, dark)
		settled(tt)
		name := "setup-install-light.png"
		if dark {
			name = "setup-install-dark.png"
		}
		saveFrame(t, dir, name, tt.Image())
		tt.Close()

		u2, _ := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, &fakeSetupEngine{dir: eng.dir})
		u2.dir = eng.dir
		tt2 := setupTester(t, u2, dark)
		settled(tt2)
		name = "setup-uninstall-light.png"
		if dark {
			name = "setup-uninstall-dark.png"
		}
		saveFrame(t, dir, name, tt2.Image())
		tt2.Close()
	}
	_ = time.Second
}
