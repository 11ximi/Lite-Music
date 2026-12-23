//go:build !windows

package setup

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

var errUnsupportedPlatform = errors.New("installer operations are only supported on Windows")

type stubSystem struct{}

func defaultSystem() System { return stubSystem{} }

func (stubSystem) DefaultInstallDir() string  { return filepath.Join(os.TempDir(), "LiteMusic") }
func (stubSystem) ExistingInstallDir() string { return "" }
func (stubSystem) RunningProcesses([]string) ([]RunningProcess, error) {
	return nil, errUnsupportedPlatform
}
func (stubSystem) InstallRegistry(RegistryInfo) error { return errUnsupportedPlatform }
func (stubSystem) RemoveRegistry() error              { return errUnsupportedPlatform }
func (stubSystem) ShortcutPath(kind ShortcutKind) (string, error) {
	name := "Lite Music.lnk"
	if kind == ShortcutStartMenu {
		name = filepath.Join("Programs", name)
	}
	return filepath.Join(os.TempDir(), name), nil
}
func (stubSystem) LegacyShortcutPaths() []string                       { return nil }
func (stubSystem) CreateShortcut(string, string, string, string) error { return errUnsupportedPlatform }
func (stubSystem) Launch(string, string, ...string) error              { return errUnsupportedPlatform }
func (stubSystem) CopySelfToTemp(string) (string, error)               { return "", errUnsupportedPlatform }
func (stubSystem) StartWorker(string, []string) error                  { return errUnsupportedPlatform }
func (stubSystem) WaitProcessExit(int, time.Duration)                  {}
func (stubSystem) ScheduleDelete(string) error                         { return errUnsupportedPlatform }
func (stubSystem) UserDataDirs() []string                              { return nil }
