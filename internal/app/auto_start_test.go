package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAutoStartSettingTogglesRegistry(t *testing.T) {
	origSupported, origEnabled, origSet, origExe := autoStartSupported, autoStartEnabledFn, autoStartSetFn, autoStartExecutableFn
	t.Cleanup(func() {
		autoStartSupported, autoStartEnabledFn, autoStartSetFn, autoStartExecutableFn = origSupported, origEnabled, origSet, origExe
	})
	autoStartSupported = true
	enabled := false
	var calls []bool
	var gotExe string
	autoStartEnabledFn = func() bool { return enabled }
	autoStartSetFn = func(exe string, on bool) error {
		calls = append(calls, on)
		gotExe = exe
		enabled = on
		return nil
	}
	autoStartExecutableFn = func() (string, error) { return `C:\Apps\LiteMusic\LiteMusic.exe`, nil }

	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage = "general"
	tt := newTesterWith(t, a.settingsView, 780, 1200, ui.TesterOptions{Dark: true})
	settled(tt)
	info, ok := tt.AccessByRole(ui.RoleSwitch, "Start with Windows")
	if !ok {
		t.Fatalf("auto-start switch missing: %v", tt.Texts())
	}
	if info.Checked {
		t.Fatal("auto-start should start off")
	}
	tt.ClickAt(info.Bounds.Center())
	settled(tt)
	if !enabled || len(calls) != 1 || !calls[0] || gotExe != `C:\Apps\LiteMusic\LiteMusic.exe` {
		t.Fatalf("enabling auto-start failed: enabled=%v calls=%v exe=%q", enabled, calls, gotExe)
	}
	info, ok = tt.AccessByRole(ui.RoleSwitch, "Start with Windows")
	if !ok || !info.Checked {
		t.Fatal("auto-start switch did not reflect enabled state")
	}
	tt.ClickAt(info.Bounds.Center())
	settled(tt)
	if enabled || len(calls) != 2 || calls[1] {
		t.Fatalf("disabling auto-start failed: enabled=%v calls=%v", enabled, calls)
	}
}

func TestAutoStartSettingFailureRevertsAndToasts(t *testing.T) {
	origSupported, origEnabled, origSet, origExe := autoStartSupported, autoStartEnabledFn, autoStartSetFn, autoStartExecutableFn
	t.Cleanup(func() {
		autoStartSupported, autoStartEnabledFn, autoStartSetFn, autoStartExecutableFn = origSupported, origEnabled, origSet, origExe
	})
	autoStartSupported = true
	autoStartEnabledFn = func() bool { return false }
	autoStartSetFn = func(string, bool) error { return errors.New("denied") }
	autoStartExecutableFn = func() (string, error) { return `C:\Apps\LiteMusic\LiteMusic.exe`, nil }

	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage = "general"
	tt := newTesterWith(t, a.settingsView, 780, 1200, ui.TesterOptions{Dark: true})
	settled(tt)
	info, ok := tt.AccessByRole(ui.RoleSwitch, "Start with Windows")
	if !ok {
		t.Fatalf("auto-start switch missing: %v", tt.Texts())
	}
	tt.ClickAt(info.Bounds.Center())
	settled(tt)
	if !tt.HasText("Couldn't change startup: denied") {
		t.Fatalf("auto-start failure toast missing: %v", tt.Texts())
	}
	info, _ = tt.AccessByRole(ui.RoleSwitch, "Start with Windows")
	if info.Checked {
		t.Fatal("auto-start switch should revert after a failed write")
	}
}

func TestAutoStartSettingFrames(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	origSupported, origEnabled := autoStartSupported, autoStartEnabledFn
	t.Cleanup(func() { autoStartSupported, autoStartEnabledFn = origSupported, origEnabled })
	autoStartSupported = true
	autoStartEnabledFn = func() bool { return true }
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := newTestApp()
		a.settingsPage = "general"
		a.settings.path = filepath.Join(t.TempDir(), "settings.json")
		tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{Dark: dark})
		settled(tt)
		for range 20 {
			info, ok := tt.AccessByRole(ui.RoleSwitch, "Start with Windows")
			if ok && info.Bounds.Y > 80 && info.Bounds.Y+info.Bounds.H+40 <= 640 {
				break
			}
			tt.Scroll(ui.Point{X: 390, Y: 320}, 0, 80)
			settled(tt)
		}
		saveFrame(t, dir, "arc-settings-auto-start-780x640-"+theme+".png", tt.Image())
		tt.Close()
	}
}
