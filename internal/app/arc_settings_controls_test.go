package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestArcSettingsSaveFailureIsSurfacedAndCleared(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	if err := a.settings.save(); err != nil {
		t.Fatal(err)
	}
	old := renameSettings
	t.Cleanup(func() { renameSettings = old })
	renameSettings = func(string, string) error { return errors.New("disk full") }

	a.settingsPage = "appearance"
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{})
	settled(tt)
	if err := tt.Click("#5e81ac"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settings.AccentColor != "#5e81ac" {
		t.Fatalf("accent change was not applied: %q", a.settings.AccentColor)
	}
	if a.settingsSaveErr != "disk full" {
		t.Fatalf("save error not retained: %q", a.settingsSaveErr)
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, T("Couldn't save settings")); !ok {
		t.Fatalf("footer did not show the save error: %q", tt.Texts())
	}
	if !tt.HasText(Tf("Couldn't save settings: %s", "disk full")) {
		t.Fatalf("save failure toast missing: %q", tt.Texts())
	}

	renameSettings = old
	if err := tt.Click("#9f352f"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settingsSaveErr != "" {
		t.Fatalf("successful save did not clear the error: %q", a.settingsSaveErr)
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, T("All changes saved")); !ok {
		t.Fatalf("footer did not return to saved state: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, T("Couldn't save settings")); ok {
		t.Fatal("save error footer remained after a successful save")
	}
}

func TestArcInterfaceFontValidationAndStack(t *testing.T) {
	for _, bad := range []string{"Bad,Font", "Bad;Font", `Bad"Font`, "Bad\nFont", strings.Repeat("x", 65)} {
		if validInterfaceFont(bad) {
			t.Errorf("invalid font accepted: %q", bad)
		}
		if got := interfaceFontStack(bad); got != "" {
			t.Errorf("invalid font entered the theme stack: %q -> %q", bad, got)
		}
	}
	good := "Test Interface Font"
	if !validInterfaceFont(good) {
		t.Fatalf("valid font rejected: %q", good)
	}
	if got := interfaceFontStack(good); got != good+", "+uiFallbackFont {
		t.Fatalf("font stack = %q", got)
	}
	if got := interfaceFontStackFor("linux", "  "); got != "" {
		t.Fatalf("empty Linux font stack = %q", got)
	}
	if got := interfaceFontStackFor("windows", "  "); got != uiFallbackFont {
		t.Fatalf("empty Windows font stack = %q", got)
	}
	if !strings.HasPrefix(uiFallbackFont, "MiSans,") {
		t.Fatalf("Windows default font stack should start with MiSans: %q", uiFallbackFont)
	}

	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage = "appearance"
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{})
	settled(tt)
	field, ok := tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
	if !ok {
		t.Fatal("interface font field missing")
	}
	tt.ClickAt(field.Bounds.Center())
	tt.Type("Bad,Font")
	settled(tt)
	if err := tt.Click(T("Apply") + " " + T("Interface Font")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settings.InterfaceFont != "" {
		t.Fatalf("invalid font was saved: %q", a.settings.InterfaceFont)
	}
	if !tt.HasText(T("Invalid font family")) {
		t.Fatalf("invalid font error missing: %q", tt.Texts())
	}

	field, _ = tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
	tt.ClickAt(field.Bounds.Center())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(good)
	settled(tt)
	if err := tt.Click(T("Apply") + " " + T("Interface Font")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settings.InterfaceFont != good {
		t.Fatalf("valid font was not saved: %q", a.settings.InterfaceFont)
	}
	// 旧错误 Toast 会让位给下一次提示；指针离开视口后等它过期，再确认错误已清空。
	tt.MoveTo(ui.Point{X: 20, Y: 20})
	tt.Advance(10 * time.Second)
	tt.Frame()
	if tt.HasText(T("Invalid font family")) {
		t.Fatalf("font error stayed after a valid apply: %q", tt.Texts())
	}
}

func TestArcSettingsMotionSettlesWithAndWithoutReduceMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		a := newTestApp()
		a.settings.path = filepath.Join(t.TempDir(), "settings.json")
		a.settingsPage = "general"
		tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{Dark: reduced})
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
		settled(tt)
		if err := tt.Click("Appearance"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if a.settingsPage != "appearance" {
			t.Fatalf("appearance navigation failed: %q", a.settingsPage)
		}
		if _, ok := tt.AccessByRole(ui.RoleHeading, T("Appearance")); !ok {
			t.Fatalf("appearance heading missing: %q", tt.Texts())
		}
		if tt.FrameRequested() {
			t.Fatal("page transition left an idle frame request")
		}

		if err := tt.Click("Playback"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if err := tt.Click(T("Even Out Loudness")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if !a.settings.Normalize {
			t.Fatal("normalize switch did not toggle")
		}
		if tt.FrameRequested() {
			t.Fatal("switch spring left an idle frame request")
		}
	}
}

func TestArcInterfaceFontDropdownFiltersAndChooses(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.fontChoicesLoaded = true
	a.fontChoices = []string{"Arial", "Inter", "Segoe UI", "Source Sans"}
	a.settingsPage = "appearance"
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{})
	settled(tt)
	field, ok := tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
	if !ok {
		t.Fatal("interface font combobox missing")
	}
	tt.ClickAt(field.Bounds.Center())
	settled(tt)
	for _, name := range []string{"Arial", "Inter", "Segoe UI", "Source Sans"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("font suggestion %q missing: %q", name, tt.Texts())
		}
	}
	tt.Type("int")
	settled(tt)
	if !tt.HasText("Inter") || tt.HasText("Arial") || tt.HasText("Segoe UI") {
		t.Fatalf("font filter mismatch: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	apply, ok := tt.AccessByRole(ui.RoleButton, T("Apply")+" "+T("Interface Font"))
	if !ok {
		t.Fatal("interface font apply missing")
	}
	tt.ClickAt(apply.Bounds.Center())
	settled(tt)
	if a.settings.InterfaceFont != "Inter" {
		t.Fatalf("chosen font not saved: %q", a.settings.InterfaceFont)
	}
	reset, ok := tt.AccessByRole(ui.RoleButton, T("Restore Defaults")+" "+T("Interface Font"))
	if !ok || reset.Bounds.W <= 0 {
		t.Fatal("font reset button missing after apply")
	}
}
