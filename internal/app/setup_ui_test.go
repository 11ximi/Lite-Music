package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/11ximi/lite-ui/setupui"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/setup"
)

type fakeSetupEngine struct {
	dir             string
	installedDirs   map[string]bool
	autoStart       bool
	autoStartSilent bool
	installs        []setup.Options
	handoffs        []setup.Options
	launches        []string
	progressAt      int
	installErr      error
	uninstallErr    error
	launchErr       error
}

func (f *fakeSetupEngine) DefaultDir() string { return f.dir }
func (f *fakeSetupEngine) IsInstalled(dir string) bool {
	if f.installedDirs == nil {
		return false
	}
	return f.installedDirs[filepath.Clean(dir)]
}
func (f *fakeSetupEngine) ReadAutoStart() (bool, bool) { return f.autoStart, f.autoStartSilent }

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

func setupTestUI(t *testing.T, opts setup.Options, eng setupEngine, mutate ...func(*setupui.Config)) (*setupui.UI, *bool) {
	t.Helper()
	wasLang := i18n.Language()
	t.Cleanup(func() { i18n.SetLanguage(wasLang) })
	i18n.SetLanguage(i18n.English)
	closed := false
	cfg := buildSetupUIConfig(opts, eng, defaultSettings())
	cfg.Sync = true
	cfg.OnClose = func() { closed = true }
	for _, fn := range mutate {
		fn(&cfg)
	}
	return setupui.New(cfg), &closed
}

func setupTester(t *testing.T, u *setupui.UI, dark bool) *ui.Tester {
	t.Helper()
	w, h := u.PreferredWindowSize()
	tt := newTesterWith(t, u.View, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	tt.SetTitleBar(ui.TitleBar{Height: 36, Right: 138, Bottom: 36})
	return tt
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
	tt := setupTester(t, u, false)
	settled(tt)

	if !tt.HasText("Install Lite Music") || !tt.HasText("Install location") {
		t.Fatalf("install page did not render: %v", tt.Texts())
	}
	if !setupSwitch(t, tt, "Create desktop shortcut").Checked || !setupSwitch(t, tt, "Create Start Menu shortcuts").Checked {
		t.Fatal("interactive install should check both shortcut options by default")
	}
	if setupSwitch(t, tt, "Launch at startup").Checked {
		t.Fatal("auto-start should be off by default")
	}
	tt.ClickAt(setupSwitch(t, tt, "Create desktop shortcut").Bounds.Center())
	settled(tt)
	if !setupSwitch(t, tt, "Create Start Menu shortcuts").Checked || setupSwitch(t, tt, "Create desktop shortcut").Checked {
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
	if got.Dir != eng.dir || got.Desktop || !got.StartMenu || !got.AutoStartSet || got.AutoStart {
		t.Fatalf("unexpected install options: %+v", got)
	}
	if eng.progressAt != 2 {
		t.Fatalf("progress callbacks: %d", eng.progressAt)
	}
	if !tt.HasText("Installation complete") || !setupSwitch(t, tt, "Launch Lite Music now").Checked {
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
	eng := &fakeSetupEngine{
		dir:           existing,
		installedDirs: map[string]bool{filepath.Clean(existing): true},
	}
	var picks []func(string, error)
	u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng, func(c *setupui.Config) {
		c.ChooseDir = func(_ string, done func(string, error)) { picks = append(picks, done) }
	})
	tt := setupTester(t, u, false)
	settled(tt)

	if !tt.HasText("Upgrade Lite Music") || !tt.HasText("Upgrade") {
		t.Fatalf("existing install should show the upgrade page: %v", tt.Texts())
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
	if !tt.HasText("Choose a valid install folder.") || u.TargetDir() != existing {
		t.Fatalf("invalid folder was not rejected: dir=%q texts=%v", u.TargetDir(), tt.Texts())
	}
	if err := tt.Click("Change…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	picks[1](fresh, nil)
	tt.Frame()
	wantFresh := filepath.Join(fresh, setup.InstallDirName)
	if u.TargetDir() != wantFresh || u.IsUpgrade() || u.ErrorText() != "" {
		t.Fatalf("new folder did not append app subdir or reset state: dir=%q want=%q upgrade=%v err=%q", u.TargetDir(), wantFresh, u.IsUpgrade(), u.ErrorText())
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
	if u.TargetDir() != filepath.Join(root, setup.InstallDirName) || u.ErrorText() != "" {
		t.Fatalf("root folder was not resolved: dir=%q err=%q", u.TargetDir(), u.ErrorText())
	}
}

func TestSetupAutoStartFollowsInstallState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "LiteMusic")
	freshEng := &fakeSetupEngine{dir: dir, autoStart: true}
	fresh, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, freshEng)
	ttFresh := setupTester(t, fresh, false)
	settled(ttFresh)
	if setupSwitch(t, ttFresh, "Launch at startup").Checked {
		t.Fatal("fresh install should not inherit an old auto-start entry")
	}

	eng := &fakeSetupEngine{
		dir:             dir,
		installedDirs:   map[string]bool{filepath.Clean(dir): true},
		autoStart:       true,
		autoStartSilent: true,
	}
	u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	tt := setupTester(t, u, false)
	settled(tt)
	if !setupSwitch(t, tt, "Launch at startup").Checked || !setupSwitch(t, tt, "Start minimized").Checked {
		t.Fatal("upgrade should reflect existing auto-start and silent-start state")
	}
	tt.ClickAt(setupSwitch(t, tt, "Launch at startup").Bounds.Center())
	settled(tt)
	if setupSwitch(t, tt, "Start minimized").Checked || !setupSwitch(t, tt, "Start minimized").Disabled {
		t.Fatal("disabling auto-start should also turn off and disable silent start")
	}
	if err := tt.Click("Upgrade"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(eng.installs) != 1 {
		t.Fatalf("install was called %d times", len(eng.installs))
	}
	got := eng.installs[0]
	if !got.AutoStartSet || got.AutoStart || !got.AutoStartSilentSet || got.AutoStartSilent {
		t.Fatalf("auto-start/silent toggles were not passed through: %+v", got)
	}
}

func TestSetupProcessConflictAndRetry(t *testing.T) {
	eng := &fakeSetupEngine{
		dir:        filepath.Join(t.TempDir(), "LiteMusic"),
		installErr: &setup.ErrProcessesRunning{Processes: []setup.RunningProcess{{PID: 42, Path: `C:\Apps\LiteMusic\LiteMusic.exe`}}},
	}
	u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng)
	tt := setupTester(t, u, true)
	settled(tt)

	if err := tt.Click("Install"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Lite Music is running. Close it, then try again.") {
		t.Fatalf("missing conflict message: %v", tt.Texts())
	}
	if u.Stage() != setupui.StageReady {
		t.Fatalf("installer left ready stage on error: stage=%q", u.Stage())
	}
	eng.installErr = nil
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Installation complete") {
		t.Fatalf("retry did not succeed: %v", tt.Texts())
	}
}

func TestSetupUninstallOptions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "LiteMusic")
	eng := &fakeSetupEngine{
		dir:           dir,
		installedDirs: map[string]bool{filepath.Clean(dir): true},
	}
	u, closed := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, eng)
	tt := setupTester(t, u, false)
	settled(tt)

	if !tt.HasText("Uninstall Lite Music") || !tt.HasText("This removes Lite Music and its shortcuts. Your music files are never deleted.") {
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
	if !*closed || u.PreventClose() {
		t.Fatalf("successful uninstall handoff should close and unblock window close: closed=%v preventClose=%v", *closed, u.PreventClose())
	}
}

// 卸载进行中展示进度且禁止关闭；完成后主动关闭，不再被 PreventClose 拦截。
func TestSetupUninstallBusyStateAndCloseGuard(t *testing.T) {
	release := make(chan struct{})
	base := &fakeSetupEngine{dir: filepath.Join(t.TempDir(), "LiteMusic")}
	posted := make(chan func(), 8)
	u, closed := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, &blockingUninstallEngine{
		fakeSetupEngine: base,
		release:         release,
	}, func(c *setupui.Config) {
		c.Sync = false
		c.Dispatch = func(fn func()) { posted <- fn }
	})
	tt := setupTester(t, u, false)
	settled(tt)

	if err := tt.Click("Uninstall"); err != nil {
		t.Fatal(err)
	}
	// Drain initial bump posted synchronously from runWork.
	select {
	case fn := <-posted:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("missing initial busy bump")
	}
	tt.Frame()
	if !tt.HasText("Uninstalling Lite Music…") || !u.PreventClose() || *closed {
		t.Fatalf("running uninstall should show busy view and block close: preventClose=%v closed=%v texts=%v", u.PreventClose(), *closed, tt.Texts())
	}
	close(release)
	select {
	case fn := <-posted:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("uninstall did not finish")
	}
	if !*closed || u.PreventClose() {
		t.Fatalf("finished uninstall should close and allow window close: closed=%v preventClose=%v", *closed, u.PreventClose())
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
	eng := &fakeSetupEngine{
		dir:          filepath.Join(t.TempDir(), "LiteMusic"),
		uninstallErr: &setup.ErrProcessesRunning{Processes: []setup.RunningProcess{{PID: 7, Path: `C:\Apps\LiteMusic\LiteMusic.exe`}}},
	}
	u, closed := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, eng)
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
	tt2 := setupTester(t, u2, false)
	settled(tt2)
	if err := tt2.Click("Install"); err != nil {
		t.Fatal(err)
	}
	tt2.Frame()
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
	tt := setupTester(t, u, false)
	settled(tt)
	if err := tt.Click("中文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if i18n.Language() != i18n.Chinese || !tt.HasText("安装 Lite Music") {
		t.Fatalf("language toggle failed: lang=%s texts=%v", i18n.Language(), tt.Texts())
	}
	if err := tt.Click("EN"); err != nil {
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
		eng := &fakeSetupEngine{dir: `D:\LiteMusic`}
		u, _ := setupTestUI(t, setup.Options{Mode: setup.ModeInstall, Source: "payload"}, eng, func(c *setupui.Config) {
			c.Lang = i18n.Chinese
			c.ChooseDir = func(string, func(string, error)) {}
		})
		tt := setupTester(t, u, dark)
		settled(tt)
		saveFrame(t, dir, "setup-install-zh-"+theme+".png", tt.Image())
		tt.Close()

		u2, _ := setupTestUI(t, setup.Options{Mode: setup.ModeUninstall}, &fakeSetupEngine{dir: `D:\LiteMusic`}, func(c *setupui.Config) {
			c.Lang = i18n.Chinese
		})
		tt2 := setupTester(t, u2, dark)
		settled(tt2)
		saveFrame(t, dir, "setup-uninstall-zh-"+theme+".png", tt2.Image())
		tt2.Close()
	}
}
