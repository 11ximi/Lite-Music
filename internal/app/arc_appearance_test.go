package app

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestArcAppearanceControlsAndFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settingsPage = "appearance"
		tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{Dark: dark})
		settled(tt)
		for _, name := range []string{"Accent Color", "Interface Font", "Classic Themes", "Arc Neutral", "Nord", "Dracula", "Catppuccin Mocha", "Solarized Light", "Rosé Pine"} {
			if _, ok := tt.Find(T(name)); !ok {
				t.Fatalf("appearance control %q missing", name)
			}
		}
		if err := tt.Click("#5e81ac"); err != nil {
			t.Fatal(err)
		}
		if a.settings.AccentColor != "#5e81ac" {
			t.Fatalf("accent choice not saved: %q", a.settings.AccentColor)
		}
		tt.Scroll(ui.Point{X: 520, Y: 360}, 0, 1000)
		settled(tt)
		if err := tt.Click("Dracula"); err != nil {
			t.Fatal(err)
		}
		if a.settings.ThemePreset != "dracula" {
			t.Fatalf("theme choice not saved: %q", a.settings.ThemePreset)
		}
		tt.Scroll(ui.Point{X: 520, Y: 360}, 0, -1000)
		settled(tt)
		font, ok := tt.AccessByRole(ui.RoleComboBox, "Interface Font")
		if !ok {
			t.Fatal("interface font field missing")
		}
		tt.ClickAt(font.Bounds.Center())
		tt.Type("Segoe UI")
		settled(tt)
		apply, ok := tt.AccessByRole(ui.RoleButton, T("Apply")+" "+T("Interface Font"))
		if !ok {
			t.Fatal("interface font apply button missing")
		}
		tt.ClickAt(apply.Bounds.Center())
		settled(tt)
		if a.settings.InterfaceFont != "Segoe UI" {
			t.Fatalf("font choice not saved: %q", a.settings.InterfaceFont)
		}
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveFrame(t, dir, "arc-appearance-"+theme+".png", tt.Image())
	}
}

func TestArcAppearanceInvalidAccentPreservesSelection(t *testing.T) {
	a := newTestApp()
	a.settingsPage = "appearance"
	a.settings.AccentColor = "#5e81ac"
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{Dark: false})
	settled(tt)
	field, ok := tt.AccessByRole(ui.RoleTextField, T("Accent Color"))
	if !ok {
		t.Fatal("accent hex field missing")
	}
	tt.ClickAt(field.Bounds.Center())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12")
	apply, ok := tt.AccessByRole(ui.RoleButton, T("Apply")+" "+T("Accent Color"))
	if !ok {
		t.Fatal("accent apply button missing")
	}
	tt.ClickAt(apply.Bounds.Center())
	settled(tt)
	if a.settings.AccentColor != "#5e81ac" {
		t.Fatalf("invalid accent changed saved value: %q", a.settings.AccentColor)
	}
	if !tt.HasText(T("Enter #rrggbb")) {
		t.Fatal("accent validation error missing")
	}
}

func TestArcThemePaletteOverrides(t *testing.T) {
	base := paletteFor(&ui.Theme{Dark: false})
	nord := themePalette(base, "nord")
	if nord.bg != style.Hex("#2e3440") || nord.accent != style.Hex("#88c0d0") {
		t.Fatalf("nord preset not applied: bg=%v accent=%v", nord.bg, nord.accent)
	}
	custom := accentPalette(nord, "#FDFDFD")
	if custom.accent != style.Hex("#fdfdfd") {
		t.Fatalf("custom accent not normalized: %v", custom.accent)
	}
	if custom.onAccent != style.Hex("#1b1e1e") {
		t.Fatalf("light accent should use dark foreground: %v", custom.onAccent)
	}
	if got := accentPalette(nord, "bad"); got.accent != nord.accent {
		t.Fatalf("invalid accent should preserve preset accent: %v", got.accent)
	}
}
