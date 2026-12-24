package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type fakeSystem struct {
	root         string
	running      []RunningProcess
	info         RegistryInfo
	registryOn   bool
	shortcuts    []string
	launched     []string
	workerExe    string
	workerArgs   []string
	deleted      []string
	waitedPID    int
	existingDir  string
	autoStart    bool
	autoStartExe string
}

func newFakeSystem(t *testing.T) *fakeSystem {
	t.Helper()
	return &fakeSystem{root: t.TempDir()}
}

func (f *fakeSystem) DefaultInstallDir() string {
	return filepath.Join(f.root, "Programs", "LiteMusic")
}
func (f *fakeSystem) ExistingInstallDir() string                          { return f.existingDir }
func (f *fakeSystem) RunningProcesses([]string) ([]RunningProcess, error) { return f.running, nil }
func (f *fakeSystem) InstallRegistry(info RegistryInfo) error {
	f.info, f.registryOn = info, true
	return nil
}
func (f *fakeSystem) RemoveRegistry() error {
	f.registryOn, f.info = false, RegistryInfo{}
	return nil
}
func (f *fakeSystem) ShortcutPath(kind ShortcutKind) (string, error) {
	name := "Lite Music.lnk"
	if kind == ShortcutStartMenu {
		name = filepath.Join("Start Menu", "Lite Music.lnk")
	}
	return filepath.Join(f.root, "shortcuts", name), nil
}
func (f *fakeSystem) LegacyShortcutPaths() []string {
	return []string{filepath.Join(f.root, "shortcuts", "Lite.lnk")}
}
func (f *fakeSystem) CreateShortcut(lnk, target, workDir, desc string) error {
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return err
	}
	f.shortcuts = append(f.shortcuts, lnk)
	return os.WriteFile(lnk, []byte(target+"\n"+workDir+"\n"+desc), 0o644)
}
func (f *fakeSystem) Launch(exe, dir string, args ...string) error {
	f.launched = append(f.launched, exe)
	return nil
}
func (f *fakeSystem) CopySelfToTemp(tag string) (string, error) {
	p := filepath.Join(f.root, "LiteMusic-"+tag+".exe")
	return p, os.WriteFile(p, []byte("worker"), 0o755)
}
func (f *fakeSystem) StartWorker(exe string, args []string) error {
	f.workerExe, f.workerArgs = exe, args
	return nil
}
func (f *fakeSystem) WaitProcessExit(pid int, timeout time.Duration) { f.waitedPID = pid }
func (f *fakeSystem) ScheduleDelete(path string) error {
	f.deleted = append(f.deleted, path)
	return nil
}
func (f *fakeSystem) UserDataDirs() []string {
	return []string{filepath.Join(f.root, "appdata", "Lite Music"), filepath.Join(f.root, "cache", "Lite Music")}
}
func (f *fakeSystem) AutoStartEnabled() bool { return f.autoStart }
func (f *fakeSystem) SetAutoStart(exe string, enabled bool) error {
	f.autoStart, f.autoStartExe = enabled, exe
	return nil
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makePayload(t *testing.T, version, exe string) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "payload")
	writeTestFile(t, filepath.Join(src, AppExeName), exe)
	writeTestFile(t, filepath.Join(src, ".mygo-files"), AppExeName+"\nlicenses\n")
	writeTestFile(t, filepath.Join(src, "licenses", "LICENSE.txt"), "license-"+version)
	writeTestFile(t, filepath.Join(src, "licenses", "nested", "NOTICE.txt"), "notice-"+version)
	return src
}

func TestParseArgs(t *testing.T) {
	opts, ok, err := Parse([]string{"--setup", "--source", `C:\payload`, "--dir=C:\\Apps\\Lite Music", "--silent"})
	if err != nil || !ok {
		t.Fatalf("Parse: ok=%v err=%v", ok, err)
	}
	if opts.Mode != ModeInstall || opts.Source != `C:\payload` || opts.Dir != `C:\Apps\Lite Music` || !opts.Silent {
		t.Fatalf("unexpected options: %+v", opts)
	}
	if opts.StartMenu != true || opts.Desktop != false {
		t.Fatalf("silent defaults should create start menu only: %+v", opts)
	}
	if _, ok, _ := Parse([]string{"--setup", "--autostart"}); !ok {
		t.Fatal("setup --autostart should parse")
	}
	if opts, _, _ := Parse([]string{"--setup", "--autostart"}); !opts.AutoStart || !opts.AutoStartSet {
		t.Fatalf("autostart flag ignored: %+v", opts)
	}
	if opts, _, _ := Parse([]string{"--setup", "--no-autostart"}); opts.AutoStart || !opts.AutoStartSet {
		t.Fatalf("no-autostart flag ignored: %+v", opts)
	}
	if opts, _, _ := Parse([]string{"--setup"}); opts.AutoStart || opts.AutoStartSet {
		t.Fatalf("autostart should stay untouched without a flag: %+v", opts)
	}
	if !IsUninstallerName(`C:\Apps\LiteMusic\Uninstall.exe`) || IsUninstallerName(`C:\Apps\LiteMusic\LiteMusic.exe`) {
		t.Fatal("uninstaller name detection failed")
	}
	if _, ok, err := Parse([]string{"--some-app-flag"}); ok || err != nil {
		t.Fatalf("normal launch must not enter setup: ok=%v err=%v", ok, err)
	}
	opts, ok, err = Parse([]string{"--uninstall", "--remove-user-data", "--dir", "/tmp/x"})
	if err != nil || !ok || opts.Mode != ModeUninstall || !opts.RemoveUserData {
		t.Fatalf("uninstall parse: %+v ok=%v err=%v", opts, ok, err)
	}
	if _, ok, err := Parse([]string{"--uninstall-worker", "--wait-pid", "bad"}); !ok || err == nil {
		t.Fatal("expected invalid wait pid error")
	}
}

func TestValidateInstallDir(t *testing.T) {
	for _, bad := range []string{"", "relative/path", "/", "   "} {
		if _, err := ValidateInstallDir(bad); !errors.Is(err, ErrInvalidDir) {
			t.Fatalf("ValidateInstallDir(%q) err=%v, want ErrInvalidDir", bad, err)
		}
	}
	dir := filepath.Join(t.TempDir(), "Lite Music")
	got, err := ValidateInstallDir(dir + string(filepath.Separator))
	if err != nil || got != filepath.Clean(dir) {
		t.Fatalf("valid dir: got %q err=%v", got, err)
	}
}

func TestResolveInstallDir(t *testing.T) {
	root := string(filepath.Separator)
	if runtime.GOOS == "windows" {
		root = `D:\`
	}
	got, err := ResolveInstallDir(root)
	want := filepath.Join(root, InstallDirName)
	if err != nil || got != want {
		t.Fatalf("ResolveInstallDir(%q) = %q, %v; want %q", root, got, err, want)
	}
	dir := filepath.Join(t.TempDir(), "Lite Music")
	got, err = ResolveInstallDir(dir)
	if err != nil || got != filepath.Clean(dir) {
		t.Fatalf("ResolveInstallDir(%q) = %q, %v; want %q", dir, got, err, filepath.Clean(dir))
	}
	for _, bad := range []string{"", "relative/path", "   "} {
		if _, err := ResolveInstallDir(bad); !errors.Is(err, ErrInvalidDir) {
			t.Fatalf("ResolveInstallDir(%q) err=%v, want ErrInvalidDir", bad, err)
		}
	}
}

func TestManifestRejectsTraversal(t *testing.T) {
	for _, body := range []string{"../evil\n", "/etc/passwd\n", "a/../../b\n", "C:/Windows/x\n"} {
		if _, err := ParseManifest([]byte(body)); err == nil {
			t.Fatalf("ParseManifest(%q) should fail", body)
		}
	}
	entries, err := ParseManifest([]byte("LiteMusic.exe\nlicenses\n"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("ParseManifest: %v %v", entries, err)
	}
}

func TestInstallFreshAndUninstallClean(t *testing.T) {
	fake := newFakeSystem(t)
	eng := New(fake)
	SetVersion("1.2.3")
	src := makePayload(t, "v1", "exe-v1")
	dir := filepath.Join(fake.root, "Apps", "Lite Music")
	var labels []string
	err := eng.Install(Options{Mode: ModeInstall, Source: src, Dir: dir, StartMenu: true, AutoStart: true, AutoStartSet: true}, func(p Progress) {
		labels = append(labels, p.Label)
	})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if got := readFile(t, filepath.Join(dir, AppExeName)); got != "exe-v1" {
		t.Fatalf("exe = %q", got)
	}
	if got := readFile(t, filepath.Join(dir, UninstallExeName)); got != "exe-v1" {
		t.Fatalf("uninstaller = %q", got)
	}
	if !fake.autoStart || fake.autoStartExe != filepath.Join(dir, AppExeName) {
		t.Fatalf("autostart not enabled: on=%v exe=%q", fake.autoStart, fake.autoStartExe)
	}
	if got := readFile(t, filepath.Join(dir, "licenses", "nested", "NOTICE.txt")); got != "notice-v1" {
		t.Fatalf("nested file = %q", got)
	}
	if got := readFile(t, filepath.Join(dir, ManifestName)); !strings.Contains(got, ".mygo-files") || !strings.Contains(got, "licenses") || !strings.Contains(got, UninstallExeName) {
		t.Fatalf("manifest = %q", got)
	}
	if !fake.registryOn || fake.info.Dir != dir || fake.info.Version != "1.2.3" || !strings.Contains(fake.info.Exe, AppExeName) {
		t.Fatalf("registry info: %+v on=%v", fake.info, fake.registryOn)
	}
	if len(fake.shortcuts) != 1 || !strings.Contains(fake.shortcuts[0], "Start Menu") {
		t.Fatalf("shortcuts = %v", fake.shortcuts)
	}
	if len(labels) == 0 || labels[len(labels)-1] != "done" {
		t.Fatalf("labels = %v", labels)
	}
	// 主 exe 必须在其它文件之后复制。
	exeAt, otherAt := -1, -1
	for i, l := range labels {
		if l == AppExeName {
			exeAt = i
		}
		if l == "LICENSE.txt" {
			otherAt = i
		}
	}
	if otherAt < 0 || exeAt < 0 || exeAt <= otherAt {
		t.Fatalf("exe not copied last: %v", labels)
	}

	// 用户数据与音乐库文件在卸载时应按选项保留。
	dataDir := filepath.Join(fake.root, "appdata", "Lite Music")
	writeTestFile(t, filepath.Join(dataDir, "settings.json"), "{}")
	music := filepath.Join(fake.root, "Music", "song.flac")
	writeTestFile(t, music, "audio")
	if err := eng.Uninstall(Options{Mode: ModeUninstall, Dir: dir}, nil); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("install dir left behind: %v", err)
	}
	if _, err := os.Stat(dataDir); err != nil {
		t.Fatalf("user data should be kept by default: %v", err)
	}
	if readFile(t, music) != "audio" {
		t.Fatal("music library was modified")
	}
	if fake.registryOn {
		t.Fatal("registry entry not removed")
	}
	if fake.autoStart {
		t.Fatal("auto-start entry not removed on uninstall")
	}
	for _, lnk := range fake.shortcuts {
		if _, err := os.Stat(lnk); !os.IsNotExist(err) {
			t.Fatalf("shortcut left behind: %s", lnk)
		}
	}
}

func TestInstallWithoutAutoStartFlagKeepsExistingState(t *testing.T) {
	fake := newFakeSystem(t)
	fake.autoStart = true
	eng := New(fake)
	dir := filepath.Join(fake.root, "Apps", "Lite Music")
	src := makePayload(t, "v1", "exe-v1")
	if err := eng.Install(Options{Mode: ModeInstall, Source: src, Dir: dir}, nil); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !fake.autoStart {
		t.Fatal("install without an auto-start choice should preserve the existing entry")
	}
}

func TestInstallUpgradeRemovesLegacyAndBlockedByRunning(t *testing.T) {
	fake := newFakeSystem(t)
	eng := New(fake)
	dir := filepath.Join(fake.root, "Apps", "Lite Music")
	writeTestFile(t, filepath.Join(dir, AppExeName), "exe-old")
	writeTestFile(t, filepath.Join(dir, "obsolete.txt"), "old")
	writeTestFile(t, filepath.Join(dir, "Lite.exe"), "legacy")
	writeTestFile(t, filepath.Join(dir, "Uninstall.exe"), "old-uninstaller")
	writeTestFile(t, filepath.Join(dir, ManifestName), AppExeName+"\nobsolete.txt\n")
	writeTestFile(t, filepath.Join(dir, "user-notes.txt"), "keep")

	fake.running = []RunningProcess{{PID: 42, Path: filepath.Join(dir, AppExeName)}}
	src := makePayload(t, "v2", "exe-v2")
	err := eng.Install(Options{Mode: ModeInstall, Source: src, Dir: dir, StartMenu: true}, nil)
	var running *ErrProcessesRunning
	if !errors.As(err, &running) || len(running.Processes) != 1 {
		t.Fatalf("Install running err = %v", err)
	}
	if readFile(t, filepath.Join(dir, AppExeName)) != "exe-old" {
		t.Fatal("running process install modified exe")
	}

	fake.running = nil
	if err := eng.Install(Options{Mode: ModeInstall, Source: src, Dir: dir, StartMenu: true}, nil); err != nil {
		t.Fatalf("upgrade Install: %v", err)
	}
	if got := readFile(t, filepath.Join(dir, AppExeName)); got != "exe-v2" {
		t.Fatalf("exe = %q", got)
	}
	for _, gone := range []string{"obsolete.txt", "Lite.exe"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s should be removed on upgrade", gone)
		}
	}
	if got := readFile(t, filepath.Join(dir, UninstallExeName)); got != "exe-v2" {
		t.Fatalf("uninstaller should be refreshed on upgrade: %q", got)
	}
	if got := readFile(t, filepath.Join(dir, "user-notes.txt")); got != "keep" {
		t.Fatalf("unmanaged user file should survive upgrade: %q", got)
	}
	// 卸载只删受管文件，保留 user-notes.txt 与空目录不会被强行清空。
	if err := eng.Uninstall(Options{Mode: ModeUninstall, Dir: dir}, nil); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if got := readFile(t, filepath.Join(dir, "user-notes.txt")); got != "keep" {
		t.Fatalf("unmanaged file removed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ManifestName)); !os.IsNotExist(err) {
		t.Fatal("manifest should be removed")
	}
}

func TestUninstallRemoveUserDataAndLegacyFallback(t *testing.T) {
	fake := newFakeSystem(t)
	eng := New(fake)
	dir := filepath.Join(fake.root, "Apps", "Lite")
	writeTestFile(t, filepath.Join(dir, AppExeName), "exe")
	writeTestFile(t, filepath.Join(dir, LegacyExeName), "old-exe")
	writeTestFile(t, filepath.Join(dir, "Uninstall.exe"), "old-uninstaller")
	writeTestFile(t, filepath.Join(dir, "README.md"), "readme")
	writeTestFile(t, filepath.Join(dir, "licenses", "LICENSE.txt"), "lic")
	dataDir := filepath.Join(fake.root, "appdata", "Lite Music")
	writeTestFile(t, filepath.Join(dataDir, "settings.json"), "{}")
	writeTestFile(t, filepath.Join(fake.root, "shortcuts", "Lite.lnk"), "legacy")
	music := filepath.Join(fake.root, "Music", "keep.mp3")
	writeTestFile(t, music, "audio")

	if err := eng.Uninstall(Options{Mode: ModeUninstall, Dir: dir, RemoveUserData: true}, nil); err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("legacy install dir left: %v", err)
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("user data not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(fake.root, "shortcuts", "Lite.lnk")); !os.IsNotExist(err) {
		t.Fatal("legacy shortcut not removed")
	}
	if readFile(t, music) != "audio" {
		t.Fatal("music library was modified")
	}
	if err := eng.Uninstall(Options{Mode: ModeUninstall, Dir: filepath.Join(fake.root, "not-installed")}, nil); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("uninstall missing dir err = %v, want ErrNotInstalled", err)
	}
}

func TestHandOffUninstallExcludesSelf(t *testing.T) {
	fake := newFakeSystem(t)
	eng := New(fake)
	dir := filepath.Join(fake.root, "Apps", "Lite Music")
	writeTestFile(t, filepath.Join(dir, AppExeName), "exe")
	self := uint32(os.Getpid())
	fake.running = []RunningProcess{{PID: self, Path: filepath.Join(dir, AppExeName)}}
	if err := eng.HandOffUninstall(Options{Mode: ModeUninstall, Dir: dir, Silent: true, RemoveUserData: true}); err != nil {
		t.Fatalf("HandOffUninstall with only self: %v", err)
	}
	if fake.workerExe == "" {
		t.Fatal("worker was not started")
	}
	if !strings.Contains(strings.Join(fake.workerArgs, " "), "--uninstall-worker") ||
		!strings.Contains(strings.Join(fake.workerArgs, " "), "--remove-user-data") ||
		!strings.Contains(strings.Join(fake.workerArgs, " "), fmt.Sprintf("--wait-pid %d", self)) {
		t.Fatalf("worker args = %v", fake.workerArgs)
	}

	fake.running = []RunningProcess{{PID: self, Path: filepath.Join(dir, AppExeName)}, {PID: self + 1, Path: filepath.Join(dir, AppExeName)}}
	fake.workerExe, fake.workerArgs = "", nil
	err := eng.HandOffUninstall(Options{Mode: ModeUninstall, Dir: dir})
	var running *ErrProcessesRunning
	if !errors.As(err, &running) || len(running.Processes) != 1 || running.Processes[0].PID != self+1 {
		t.Fatalf("HandOffUninstall err = %v", err)
	}
	if fake.workerExe != "" {
		t.Fatal("worker should not start while another process runs")
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func TestHandOffUninstallRelocatesSelfWithoutCopy(t *testing.T) {
	sys := newFakeSystem(t)
	e := New(sys)
	src := makePayload(t, "1.0.0", "new-exe")
	dir := filepath.Join(sys.root, "install")
	if err := e.Install(Options{Mode: ModeInstall, Source: src, Dir: dir, StartMenu: true}, nil); err != nil {
		t.Fatal(err)
	}
	installedExe := filepath.Join(dir, AppExeName)
	oldExec := executablePath
	executablePath = func() (string, error) { return installedExe, nil }
	t.Cleanup(func() { executablePath = oldExec })
	var movedTmp string
	if err := e.HandOffUninstall(Options{Mode: ModeUninstall, Dir: dir, Silent: true}); err != nil {
		t.Fatalf("HandOffUninstall: %v", err)
	}
	if sys.workerExe != "" {
		t.Fatalf("fast path should not start a worker: %q", sys.workerExe)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("install dir still exists: %v", err)
	}
	if sys.registryOn {
		t.Fatal("registry entry left behind")
	}
	for _, lnk := range sys.shortcuts {
		if _, err := os.Stat(lnk); !os.IsNotExist(err) {
			t.Fatalf("shortcut left behind: %s", lnk)
		}
	}
	if len(sys.deleted) != 1 {
		t.Fatalf("scheduled deletes: %v", sys.deleted)
	}
	movedTmp = sys.deleted[0]
	t.Cleanup(func() { _ = os.Remove(movedTmp) })
	if info, err := os.Stat(movedTmp); err != nil || info.Size() == 0 {
		t.Fatalf("relocated temp exe missing: %v", err)
	}
}

func TestWithinDir(t *testing.T) {
	sep := string(filepath.Separator)
	dir := filepath.Join(t.TempDir(), "App")
	if !withinDir(dir, filepath.Join(dir, "LiteMusic.exe")) {
		t.Fatal("expected exe inside dir")
	}
	if withinDir(dir, dir) || withinDir(dir, filepath.Join(dir, "..", "Other", "LiteMusic.exe")) {
		t.Fatal("dir itself or sibling path must not count as inside")
	}
	if withinDir(dir, filepath.Join(dir, "..")) || withinDir(dir, filepath.Join(filepath.Dir(dir), "Other", "LiteMusic.exe")) {
		t.Fatal("unexpected traversal classification")
	}
	if !withinDir(dir, dir+sep+".hidden"+sep+".."+sep+"LiteMusic.exe") {
		t.Fatal("cleaned path inside dir should count")
	}
}
