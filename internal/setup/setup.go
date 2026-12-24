// Package setup adapts github.com/11ximi/lite-kit/setup for Lite Music.
package setup

import (
	"context"
	"strings"
	"sync"
	"time"

	kitplatform "github.com/11ximi/lite-kit/platform"
	kitsetup "github.com/11ximi/lite-kit/setup"
)

const (
	AppExeName       = "LiteMusic.exe"
	UninstallExeName = kitsetup.DefaultUninstallExeName
	DisplayName      = "Lite Music"
	InstallDirName   = "LiteMusic"
	Identifier       = "io.lite-music.desktop"
	UninstallKey     = `Software\Microsoft\Windows\CurrentVersion\Uninstall\` + Identifier
	LegacyExeName    = "Lite.exe"
	LegacyUninstID   = "app.suyu.lite"
	ManifestName     = kitsetup.ManifestName
)

type (
	Mode                = kitsetup.Mode
	Options             = kitsetup.Options
	ShortcutKind        = kitsetup.ShortcutKind
	RunningProcess      = kitsetup.RunningProcess
	ErrProcessesRunning = kitsetup.ErrProcessesRunning
	RegistryInfo        = kitsetup.RegistryInfo
	Progress            = kitsetup.Progress
)

const (
	ModeNone            = kitsetup.ModeNone
	ModeInstall         = kitsetup.ModeInstall
	ModeUninstall       = kitsetup.ModeUninstall
	ModeUninstallWorker = kitsetup.ModeUninstallWorker

	ShortcutDesktop   = kitsetup.ShortcutDesktop
	ShortcutStartMenu = kitsetup.ShortcutStartMenu
)

var (
	ErrNotInstalled = kitsetup.ErrNotInstalled
	ErrInvalidDir   = kitsetup.ErrInvalidDir
)

// System matches the app-local test double surface and bridges to lite-kit/setup.System.
type System interface {
	DefaultInstallDir() string
	ExistingInstallDir() string
	RunningProcesses(paths []string) ([]RunningProcess, error)
	InstallRegistry(info RegistryInfo) error
	RemoveRegistry() error
	ShortcutPath(kind ShortcutKind) (string, error)
	LegacyShortcutPaths() []string
	CreateShortcut(lnk, target, workDir, description string) error
	Launch(exe, dir string, args ...string) error
	CopySelfToTemp(tag string) (string, error)
	StartWorker(exe string, args []string) error
	WaitProcessExit(pid int, timeout time.Duration)
	ScheduleDelete(path string) error
	UserDataDirs() []string
	AutoStartEnabled() bool
	SetAutoStart(exe string, enabled bool) error
}

type systemBridge struct{ s System }

func (b systemBridge) DefaultInstallDir() string  { return b.s.DefaultInstallDir() }
func (b systemBridge) ExistingInstallDir() string { return b.s.ExistingInstallDir() }
func (b systemBridge) RunningProcesses(paths []string) ([]RunningProcess, error) {
	return b.s.RunningProcesses(paths)
}
func (b systemBridge) InstallRegistry(info RegistryInfo) error { return b.s.InstallRegistry(info) }
func (b systemBridge) RemoveRegistry() error                   { return b.s.RemoveRegistry() }
func (b systemBridge) ShortcutPath(kind ShortcutKind) (string, error) {
	return b.s.ShortcutPath(kind)
}
func (b systemBridge) LegacyShortcutPaths() []string { return b.s.LegacyShortcutPaths() }
func (b systemBridge) CreateShortcut(lnk, target, workDir, _ string, description string) error {
	return b.s.CreateShortcut(lnk, target, workDir, description)
}
func (b systemBridge) Launch(exe, dir string, args ...string) error {
	return b.s.Launch(exe, dir, args...)
}
func (b systemBridge) CopySelfToTemp(tag string) (string, error) { return b.s.CopySelfToTemp(tag) }
func (b systemBridge) StartWorker(exe string, args []string) error {
	return b.s.StartWorker(exe, args)
}
func (b systemBridge) WaitProcessExit(pid int, timeout time.Duration) {
	b.s.WaitProcessExit(pid, timeout)
}
func (b systemBridge) ScheduleDelete(path string) error { return b.s.ScheduleDelete(path) }
func (b systemBridge) UserDataDirs() []string           { return b.s.UserDataDirs() }

type silentAutoStartSystem interface {
	ReadAutoStart() (enabled, silent bool)
	SetAutoStartWithSilent(exe string, enabled, silent bool) error
}

func (b systemBridge) ReadAutoStart() (bool, bool) {
	if s, ok := b.s.(silentAutoStartSystem); ok {
		return s.ReadAutoStart()
	}
	return b.s.AutoStartEnabled(), false
}
func (b systemBridge) SetAutoStart(exe string, enabled, silent bool) error {
	if s, ok := b.s.(silentAutoStartSystem); ok {
		return s.SetAutoStartWithSilent(exe, enabled, silent)
	}
	return b.s.SetAutoStart(exe, enabled)
}

var (
	versionMu  sync.RWMutex
	appVersion = "0.0.0"
)

// SetVersion sets the version recorded in Windows Uninstall registry metadata.
func SetVersion(v string) {
	if trimmed := strings.TrimSpace(v); trimmed != "" {
		versionMu.Lock()
		appVersion = trimmed
		versionMu.Unlock()
	}
}

func currentVersion() string {
	versionMu.RLock()
	defer versionMu.RUnlock()
	return appVersion
}

// Config returns Lite Music's canonical lite-kit/setup configuration.
func Config() kitsetup.Config {
	return kitsetup.Config{
		AppExeName:          AppExeName,
		UninstallExeName:    UninstallExeName,
		DisplayName:         DisplayName,
		InstallDirName:      InstallDirName,
		Identifier:          Identifier,
		Publisher:           DisplayName,
		Version:             currentVersion(),
		LegacyExeNames:      []string{LegacyExeName},
		LegacyUninstallIDs:  []string{LegacyUninstID},
		LegacyShortcutNames: []string{"Lite.lnk"},
		DefaultManifest:     []string{AppExeName, "licenses"},
		AutoStartSilentFlag: kitplatform.DefaultSilentFlag,
	}
}

// Engine wraps lite-kit/setup.Engine with Lite Music defaults.
type Engine struct {
	inner *kitsetup.Engine
	Sys   kitsetup.System
}

var executablePath func() (string, error)

// New creates a Lite Music setup engine; sys == nil uses the current platform implementation.
func New(sys System) *Engine {
	var kitSys kitsetup.System
	if sys != nil {
		kitSys = systemBridge{sys}
	}
	inner := kitsetup.New(Config(), kitSys)
	return &Engine{inner: inner, Sys: inner.Sys}
}

func (e *Engine) syncConfig() {
	e.inner.Cfg.Version = currentVersion()
	e.inner.ExecutablePath = executablePath
}

func (e *Engine) DefaultDir() string { return e.inner.DefaultDir() }

func (e *Engine) Install(opts Options, progress func(Progress)) error {
	e.syncConfig()
	return e.inner.Install(context.Background(), opts, progress)
}

func (e *Engine) Uninstall(opts Options, progress func(Progress)) error {
	e.syncConfig()
	return e.inner.Uninstall(context.Background(), opts, progress)
}

func (e *Engine) HandOffUninstall(opts Options) error {
	e.syncConfig()
	return e.inner.HandOffUninstall(context.Background(), opts)
}

// RunWorker runs the background uninstall worker process.
func RunWorker(opts Options) error {
	e := New(nil)
	e.syncConfig()
	return e.inner.RunWorker(context.Background(), opts)
}

func Parse(args []string) (Options, bool, error)    { return kitsetup.Parse(args) }
func IsUninstallerName(name string) bool            { return kitsetup.IsUninstallerName(name) }
func ValidateInstallDir(dir string) (string, error) { return kitsetup.ValidateInstallDir(dir) }
func ResolveInstallDir(dir string) (string, error) {
	return kitsetup.ResolveInstallDir(dir, InstallDirName)
}
func IsInstalled(dir string) bool                 { return New(nil).inner.IsInstalled(dir) }
func ParseManifest(data []byte) ([]string, error) { return kitsetup.ParseManifest(data) }
func ReadManifest(dir string) ([]string, error)   { return kitsetup.ReadManifest(dir) }
func WriteManifest(dir string, entries []string) error {
	return kitsetup.WriteManifest(dir, entries)
}
func withinDir(dir, exe string) bool { return kitsetup.WithinDir(dir, exe) }

// ReadAutoStart queries the Windows current-user Run entry for Lite Music and
// reports whether autostart is enabled and whether it carries --minimized.
func ReadAutoStart() (enabled, silent bool) {
	return kitplatform.ReadAutoStart(DisplayName, kitplatform.DefaultSilentFlag)
}

// AutoStartEnabled queries the Windows current-user Run entry for Lite Music.
func AutoStartEnabled() bool {
	enabled, _ := ReadAutoStart()
	return enabled
}

// SetAutoStartWithSilent enables (optionally with --minimized) or removes the
// Windows current-user Run entry for Lite Music.
func SetAutoStartWithSilent(exe string, enabled, silent bool) error {
	if enabled && silent {
		return kitplatform.SetAutoStart(DisplayName, exe, true, kitplatform.DefaultSilentFlag)
	}
	return kitplatform.SetAutoStart(DisplayName, exe, enabled)
}

// SetAutoStart enables or removes the Windows current-user Run entry for Lite Music.
func SetAutoStart(exe string, enabled bool) error {
	return SetAutoStartWithSilent(exe, enabled, false)
}
