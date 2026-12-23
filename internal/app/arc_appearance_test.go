package app

import (
	"math"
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
		for _, name := range []string{"Accent Color", "Interface Font"} {
			if _, ok := tt.Find(T(name)); !ok {
				t.Fatalf("appearance control %q missing", name)
			}
		}
		for _, name := range []string{"Classic Themes", "Arc Neutral", "Nord", "Dracula", "Catppuccin Mocha", "Solarized Light", "Rosé Pine"} {
			if _, ok := tt.Find(T(name)); ok {
				t.Fatalf("removed theme preset %q still shown", name)
			}
		}
		if err := tt.Click("#5e8bff"); err != nil {
			t.Fatal(err)
		}
		if a.settings.AccentColor != "#5e8bff" {
			t.Fatalf("accent choice not saved: %q", a.settings.AccentColor)
		}
		// 主题色控件在标准设置宽度下必须同排展示，而不是色块一排、输入与按钮另一排。
		swatch, ok := tt.Find("#5e8bff")
		if !ok {
			t.Fatal("accent swatch missing")
		}
		field, ok := tt.AccessByRole(ui.RoleTextField, T("Accent Color"))
		if !ok {
			t.Fatal("accent hex field missing")
		}
		apply, ok := tt.AccessByRole(ui.RoleButton, T("Apply")+" "+T("Accent Color"))
		if !ok {
			t.Fatal("accent apply button missing")
		}
		reset, ok := tt.AccessByRole(ui.RoleButton, T("Restore Defaults")+" "+T("Accent Color"))
		if !ok {
			t.Fatal("accent reset button missing")
		}
		parts := []ui.Rect{swatch, field.Bounds, apply.Bounds, reset.Bounds}
		for i := 1; i < len(parts); i++ {
			if math.Abs(float64(parts[i].Y+parts[i].H/2-(parts[0].Y+parts[0].H/2))) > 3 {
				t.Fatalf("accent controls wrapped into two rows: %+v", parts)
			}
			if parts[i].X < parts[i-1].X+parts[i-1].W-0.5 {
				t.Fatalf("accent controls overlap or reorder: %+v", parts)
			}
		}
		font, ok := tt.AccessByRole(ui.RoleComboBox, "Interface Font")
		if !ok {
			t.Fatal("interface font field missing")
		}
		tt.ClickAt(font.Bounds.Center())
		tt.Type("Segoe UI")
		settled(tt)
		fontApply, ok := tt.AccessByRole(ui.RoleButton, T("Apply")+" "+T("Interface Font"))
		if !ok {
			t.Fatal("interface font apply button missing")
		}
		tt.ClickAt(fontApply.Bounds.Center())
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
	a.settings.AccentColor = "#5e8bff"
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
	if a.settings.AccentColor != "#5e8bff" {
		t.Fatalf("invalid accent changed saved value: %q", a.settings.AccentColor)
	}
	if !tt.HasText(T("Enter #rrggbb")) {
		t.Fatal("accent validation error missing")
	}
}

func TestArcAccentPaletteOverrides(t *testing.T) {
	base := paletteFor(&ui.Theme{Dark: false})
	custom := accentPalette(base, "#FDFDFD")
	if custom.accent != style.Hex("#fdfdfd") {
		t.Fatalf("custom accent not normalized: %v", custom.accent)
	}
	if custom.onAccent != style.Hex("#1b1e1e") {
		t.Fatalf("light accent should use dark foreground: %v", custom.onAccent)
	}
	if custom.danger != base.danger || custom.success != base.success || custom.warning != base.warning {
		t.Fatalf("custom accent overwrote semantic status colors: %+v", custom)
	}
	if got := accentPalette(base, "bad"); got.accent != base.accent {
		t.Fatalf("invalid accent should preserve base accent: %v", got.accent)
	}
}
