package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestArcSettingsOpensAsModalOverlay(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	if a.settingsOpen {
		t.Fatal("settings should start closed")
	}
	a.openSettings()
	settled(tt)
	if !a.settingsOpen {
		t.Fatal("openSettings did not open the modal")
	}
	if _, ok := tt.AccessByRole(ui.RoleHeading, T("General")); !ok {
		t.Fatalf("settings modal heading missing: %q", tt.Texts())
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settingsOpen {
		t.Fatal("close button did not close the settings modal")
	}
	a.shortcutRun("settings")
	settled(tt)
	if !a.settingsOpen {
		t.Fatal("settings shortcut did not reopen the modal")
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if a.settingsOpen {
		t.Fatal("Escape did not close the settings modal")
	}
	a.openSettings()
	settled(tt)
	if !a.settingsOpen {
		t.Fatal("settings did not open again")
	}
	tt.ClickAt(ui.Point{X: 12, Y: 12})
	settled(tt)
	if a.settingsOpen {
		t.Fatal("backdrop click did not close the settings modal")
	}
	a.shortcutRun("settings")
	settled(tt)
	if !a.settingsOpen {
		t.Fatal("settings did not open for Ctrl+W")
	}
	tt.Key(ui.Cmd, ui.KeyW)
	settled(tt)
	if a.settingsOpen {
		t.Fatal("Cmd+W did not close the settings modal")
	}
}

func TestArcSettingsModalFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settingsPage = "general"
		a.openSettings()
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveFrame(t, dir, "arc-settings-modal-"+theme+".png", tt.Image())
	}
}

func TestArcSettingsModalShortcutRecordingAndToggle(t *testing.T) {
	a := newTestApp()
	a.settingsPage = "shortcuts"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	tt.Key(ui.Cmd, ui.KeyComma)
	settled(tt)
	if !a.settingsOpen {
		t.Fatal("Cmd+, did not open the settings modal")
	}
	if err := tt.Click(Tf("Change shortcut for %s", T("Shuffle"))); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if !a.settingsOpen {
		t.Fatal("Escape closed the settings modal while recording")
	}
	if a.shortcutEditing != "" {
		t.Fatalf("Escape did not cancel shortcut recording: %q", a.shortcutEditing)
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	settled(tt)
	if a.settingsOpen {
		t.Fatal("Cmd+, did not close the settings modal")
	}
}

func TestArcSettingsModalToastStaysInsidePanel(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	a.openSettings()
	settled(tt)
	dialog, ok := tt.AccessByRole(ui.RoleDialog, T("Settings"))
	if !ok {
		t.Fatal("settings dialog missing")
	}
	if dialog.Bounds.W > settingsModalWidth+0.5 || dialog.Bounds.H > 601 {
		t.Fatalf("settings dialog exceeded modal cap: %+v", dialog.Bounds)
	}
	center := dialog.Bounds.X + dialog.Bounds.W/2
	if center < 589 || center > 591 {
		t.Fatalf("settings dialog not centered: %+v", dialog.Bounds)
	}
	a.showSettingsToast("Settings saved", false)
	settled(tt)
	toast := arcSettingsText(t, tt, "Settings saved")
	if toast.X < dialog.Bounds.X-0.5 || toast.X+toast.W > dialog.Bounds.X+dialog.Bounds.W+0.5 ||
		toast.Y < dialog.Bounds.Y-0.5 || toast.Y+toast.H > dialog.Bounds.Y+dialog.Bounds.H+0.5 {
		t.Fatalf("settings toast escaped modal: toast=%+v dialog=%+v", toast, dialog.Bounds)
	}
}
