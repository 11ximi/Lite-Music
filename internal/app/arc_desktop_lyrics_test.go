package app

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestArcDesktopLyricsToolbarAndColorsStayPut(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		for _, single := range []bool{true, false} {
			for _, size := range []float64{14, 26, 48} {
				a := arcDesktopApp(appearance, size, single)
				tt := newTester(t, a.desktopLyricsView, 900, 220)
				settled(tt)
				before, ok := tt.Find("等你")
				if !ok {
					t.Fatal("fixture did not reach short line")
				}
				arcDesktopHover(tt)
				hover, _ := tt.Find("等你")
				if hover != before {
					t.Fatalf("hover moved lyrics: %v -> %v", before, hover)
				}
				tool := arcAccessNamed(t, tt, T("Lyrics Scroll Mode")).Bounds
				if tool.H < 32 || tool.X < 76 || tool.X+tool.W > 824 {
					t.Fatalf("toolbar mode bounds %v", tool)
				}
				if err := tt.Click("Text Color"); err != nil {
					t.Fatal(err)
				}
				settled(tt)
				color, _ := tt.Find("等你")
				if color != before {
					t.Fatalf("colors moved lyrics: %v -> %v", before, color)
				}
				for _, n := range tt.AccessAll() {
					if n.Name == T("Custom Color") && (n.Bounds.W != 28 || n.Bounds.H != 28 || n.Bounds.X < 76 || n.Bounds.X+n.Bounds.W > 824) {
						t.Errorf("swatch bounds %v", n.Bounds)
					}
				}
				if err := tt.Click("Custom Color"); err != nil {
					t.Fatal(err)
				}
				settled(tt)
				if _, ok := tt.Find("Custom Lyrics Color"); !ok {
					t.Fatal("custom editor missing")
				}
				well, wellOK := tt.AccessByRole(ui.RoleColorWell, T("Choose Lyrics Color"))
				pick, pickOK := tt.AccessByRole(ui.RoleButton, T("Pick Color from Screen"))
				if !wellOK || !pickOK || well.Bounds.W < 44 || well.Bounds.H < 30 ||
					well.Bounds.X+well.Bounds.W > pick.Bounds.X-3 || pick.Bounds.X+pick.Bounds.W > 824 {
					t.Fatalf("custom color well overflows or overlaps picker: well=%+v pick=%+v", well.Bounds, pick.Bounds)
				}
				if err := tt.Click("Back"); err != nil {
					t.Fatal(err)
				}
				settled(tt)
				if !tt.Focused("Text Color") {
					t.Error("Back did not restore color trigger focus")
				}
				if tt.HasExactText("Custom Lyrics Color") {
					t.Error("hidden editor remains in accessibility tree")
				}
				if size == 14 && !arcAccessNamed(t, tt, T("Smaller Lyrics")).Disabled {
					t.Error("minimum size not disabled")
				}
				if size == 48 && !arcAccessNamed(t, tt, T("Larger Lyrics")).Disabled {
					t.Error("maximum size not disabled")
				}
			}
		}
	}
}

func TestArcDesktopLyricsKeyboardAndValidation(t *testing.T) {
	a := arcDesktopApp("dark", 26, false)
	a.settings.DesktopLyricsCustomColor = "#123456"
	tt := newTester(t, a.desktopLyricsView, 900, 220)
	settled(tt)
	tt.Key(0, ui.KeyTab)
	settled(tt)
	if _, ok := tt.Find("Text Color"); !ok {
		t.Fatal("Tab cannot reveal toolbar")
	}
	tt.Focus("Text Color")
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if !tt.Focused("Back") {
		t.Error("color panel did not take focus")
	}
	tt.Click("Custom Color")
	settled(tt)
	tt.Focus("Custom Lyrics Color")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#xyzxyz")
	settled(tt)
	if a.settings.DesktopLyricsCustomColor != "#123456" {
		t.Fatal("invalid draft overwrote color")
	}
	if !tt.HasExactText(T("Enter #rrggbb")) {
		t.Error("invalid color missing inline error")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12")
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if !tt.HasExactText(T("Enter #rrggbb")) {
		t.Error("incomplete submitted color missing error")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12AbEf")
	settled(tt)
	if a.settings.DesktopLyricsCustomColor != "#12abef" {
		t.Errorf("valid input not saved: %s", a.settings.DesktopLyricsCustomColor)
	}
	if tt.HasExactText(T("Enter #rrggbb")) {
		t.Error("valid input kept error")
	}
	tt.MoveTo(ui.Point{X: -10, Y: -10})
	settled(tt)
	if !tt.Focused("Custom Lyrics Color") {
		t.Error("pointer leaving lost editor focus")
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if !tt.Focused("Text Color") || a.desktop.colors {
		t.Error("Esc did not close colors and restore trigger")
	}
	tt.Focus("Lyrics Scroll Mode")
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if !tt.Focused("Lyrics Scroll Mode") {
		t.Error("menu Esc did not restore mode focus")
	}
}

func TestArcDesktopLyricsThemeIsolationAndIdle(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		a := arcDesktopApp(appearance, 48, false)
		a.settings.DesktopLyricsColor = "custom"
		a.settings.DesktopLyricsCustomColor = "#86afca"
		before := a.settings
		tt := newTester(t, a.desktopLyricsView, 900, 220)
		settled(tt)
		for _, dark := range []bool{true, false, true} {
			tt.SetDark(dark)
			settled(tt)
		}
		if !reflect.DeepEqual(before, a.settings) {
			t.Error("main theme overwrote desktop preferences")
		}
		look := a.desktopLyricsLook()
		p := paletteFor(&ui.Theme{Dark: appearance == "dark"})
		if look.panel != p.raised || look.text != p.text || look.border != p.controlBorder {
			t.Error("desktop chrome bypassed palette")
		}
		arcDesktopHover(tt)
		if tt.FrameRequested() {
			t.Error("hovered paused desktop lyrics requests frames")
		}
		tt.Advance(2 * time.Second)
		tt.Frame()
		if tt.FrameRequested() {
			t.Error("paused desktop lyrics requests frames")
		}
		a.pl.SetLyrics(nil)
		a.playChanged()
		settled(tt)
		if tt.FrameRequested() {
			t.Error("no lyrics requests frames")
		}
	}
}

func TestArcDesktopLyricsPlateKeepsTextReadable(t *testing.T) {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	luminance := func(c style.Color) float64 {
		return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
	}
	ratio := func(a, b style.Color) float64 {
		x, y := luminance(a), luminance(b)
		if x < y {
			x, y = y, x
		}
		return (x + 0.05) / (y + 0.05)
	}
	for _, appearance := range []string{"light", "dark"} {
		look := arcDesktopApp(appearance, 26, false).desktopLyricsLook()
		plate := desktopLyricsPlate(look)
		if float64(plate.A)/255 < 0.75 {
			t.Fatalf("%s plate alpha %d is too translucent for patterned wallpaper", appearance, plate.A)
		}
		// Both light text mode and dark mode may sit on any wallpaper this side
		// of the composited plate, so test the extremes and a saturated stripe.
		for _, bg := range []style.Color{style.RGB(0, 0, 0), style.RGB(255, 255, 255), style.RGB(20, 50, 80), style.RGB(245, 198, 52)} {
			surface := plate.Over(bg)
			if got := ratio(look.current, surface); got < 4.5 {
				t.Errorf("%s current contrast %.2f < 4.5 over %+v", appearance, got, bg)
			}
			if got := ratio(look.next, surface); got < 3 {
				t.Errorf("%s next contrast %.2f < 3 over %+v", appearance, got, bg)
			}
		}
	}
}

func TestArcDesktopLyricsShadowAndContentColors(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		for _, hex := range []string{"#ffffff", "#000000", "#123456"} {
			a := arcDesktopApp(appearance, 26, false)
			a.settings.DesktopLyricsColor = "custom"
			a.settings.DesktopLyricsCustomColor = hex
			look := a.desktopLyricsLook()
			raw := style.Hex(hex)
			want := raw
			if appearance == "light" {
				want = raw.MixOklab(look.pal.text, 0.55)
			}
			if look.current != want {
				t.Error("content color semantics changed")
			}
			shadow := desktopLyricsTextShadow(look.current, look.pal)
			if shadow != look.pal.text.Alpha(0.9) && shadow != look.pal.raised.Alpha(0.9) {
				t.Error("shadow bypasses theme")
			}
		}
	}
}
