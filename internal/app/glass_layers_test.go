package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 玻璃模式下内容纸面只带轻微主题染色：浅色更实、深色更明显，合成后总透度
// 接近分别 0.94 / 0.86，并且不透明材质、透明降低、高对比都回到不透明纸面。
func TestGlassPaperTranslucency(t *testing.T) {
	windowMaterialOn(t)
	oldFallback := glassFallback
	glassFallback = false
	t.Cleanup(func() { glassFallback = oldFallback })

	for _, tc := range []struct {
		dark  bool
		layer float32
	}{
		{false, glassPaperLight},
		{true, glassPaperDark},
	} {
		a := newTestApp()
		a.settings.WindowMaterial = "glass"
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: tc.dark})
		tt.SetVibrancy(true)
		a.modelChanged()
		settled(tt)
		// 与 style.Color.Alpha 的 float32 量化保持一致，避免 0.70*255 的浮点边界误差。
		wantLayer := uint8(math.Round(float64(float32(tc.layer) * 255)))
		if got := a.pal.contentPaper().A; got != wantLayer {
			t.Fatalf("dark=%t paper layer alpha=%d, want %d", tc.dark, got, wantLayer)
		}
		_, _, _, alpha := tt.Image().At(600, 500).RGBA()
		gotAlpha := float32(alpha>>8) / 255
		shell := float32(a.pal.sidebar.A) / 255
		wantAlpha := 1 - (1-tc.layer)*(1-shell)
		if math.Abs(float64(gotAlpha-wantAlpha)) > 0.03 {
			t.Fatalf("dark=%t effective paper alpha=%.2f, want %.2f", tc.dark, gotAlpha, wantAlpha)
		}
	}

	// 不透明材质保留完全不透明纸面。
	a := newTestApp()
	a.settings.WindowMaterial = "opaque"
	tt := newTester(t, a.view, 1180, 780)
	tt.SetVibrancy(true)
	settled(tt)
	if a.pal.contentPaper().A != 255 {
		t.Fatalf("opaque material paper alpha=%d", a.pal.contentPaper().A)
	}

	// 降低透明与高对比也回退为不透明纸面。
	for _, prefs := range []ui.Preferences{{ReduceTransparency: true}, {HighContrast: true}} {
		a := newTestApp()
		a.settings.WindowMaterial = "glass"
		tt := newTester(t, a.view, 1180, 780)
		tt.SetVibrancy(true)
		tt.SetPreferences(prefs)
		a.modelChanged()
		settled(tt)
		if a.pal.contentPaper().A != 255 {
			t.Fatalf("prefs=%+v paper alpha=%d, want opaque", prefs, a.pal.contentPaper().A)
		}
	}
}

// 纯透明材质没有模糊底，纸面保持不透明，避免透出锐利桌面。
func TestTransparentMaterialKeepsPaperOpaque(t *testing.T) {
	windowMaterialOn(t)
	a := newTestApp()
	a.settings.WindowMaterial = "transparent"
	tt := newTester(t, a.view, 1180, 780)
	tt.SetVibrancy(true)
	settled(tt)
	if a.pal.contentPaper().A != 255 {
		t.Fatalf("transparent material paper alpha=%d, want 255", a.pal.contentPaper().A)
	}
}

// 已修复 MyGo 原生控件继承半透明主题底的问题：玻璃模式下 Theme.Background
// 仍是不透明纸面，透明度只从外壳与显式玻璃面板进入。
func TestGlassThemeBackgroundStaysOpaque(t *testing.T) {
	windowMaterialOn(t)
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	tt := newTester(t, a.view, 1180, 780)
	tt.SetVibrancy(true)
	a.modelChanged()
	settled(tt)
	if a.pal.contentPaper().A == 255 {
		t.Fatal("glass paper should be translucent")
	}
	theme := ui.LightTheme()
	applyTheme(theme, a.pal)
	if theme.Background.A != 255 {
		t.Fatalf("Theme.Background leaked translucency: alpha=%d", theme.Background.A)
	}
}

// 选项弹窗与模态面板使用主题承托色的玻璃材质；不透明材质、透明降低
// 与高对比下回退到面板的不透明 raised 面。
func TestGlassPanelMaterialGating(t *testing.T) {
	windowMaterialOn(t)
	light := paletteFor(ui.LightTheme())
	dark := paletteFor(ui.DarkTheme())
	cases := []struct {
		name     string
		material string
		prefs    ui.Preferences
		wantTint float32
	}{
		{"glass-light", "glass", ui.Preferences{}, glassPanelTintLight},
		{"glass-dark", "glass", ui.Preferences{}, glassPanelTintDark},
		{"opaque", "opaque", ui.Preferences{}, 0},
		{"reduce", "glass", ui.Preferences{ReduceTransparency: true}, 0},
		{"contrast", "glass", ui.Preferences{HighContrast: true}, 0},
	}
	for _, tc := range cases {
		a := newTestApp()
		a.settings.WindowMaterial = tc.material
		p := light
		if tc.name == "glass-dark" {
			p = dark
		}
		var got ui.Material
		var probes int
		tt := newTester(t, func() {
			ui.Text("probe").Style(style.TextColor(func() style.Color {
				got = a.glassPanelMaterial(ui.Current(), p)
				probes++
				return style.Transparent
			}))
		}, 100, 100)
		tt.SetPreferences(tc.prefs)
		settled(tt)
		if probes == 0 {
			t.Fatalf("%s: probe style did not run", tc.name)
		}
		if tc.wantTint == 0 {
			if got != nil {
				t.Fatalf("%s: glass panel material = %v, want nil", tc.name, got)
			}
			continue
		}
		g, ok := got.(glass.Glass)
		if !ok {
			t.Fatalf("%s: material = %T, want glass.Glass", tc.name, got)
		}
		want := uint8(math.Round(float64(tc.wantTint) * 255))
		if diff := int(g.Tint.A) - int(want); diff < -1 || diff > 1 {
			t.Fatalf("%s: tint alpha=%d, want %d", tc.name, g.Tint.A, want)
		}
	}
}

// Windows 10 等没有系统材质的平台，无壁纸时也由外壳自绘玻璃兜底，
// 让 Glass 材质与 Opaque 明显不同，而不是退化成同一块实色。
func TestGlassWin10FallbackShell(t *testing.T) {
	windowMaterialOn(t)
	glassFallbackOn(t)
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	glassSide := tt.Image().RGBAAt(120, 300)
	glassPaper := tt.Image().RGBAAt(600, 300)

	o := newTestApp()
	o.settings.WindowMaterial = "opaque"
	ot := newTester(t, o.view, 1180, 780)
	settled(ot)
	opaqueSide := ot.Image().RGBAAt(120, 300)
	if glassSide == opaqueSide {
		t.Fatalf("Win10 glass fallback shell matches opaque: %v", glassSide)
	}
	if glassSide.A != 255 || glassPaper.A != 255 {
		t.Fatalf("Win10 fallback shell/paper did not cover window: side=%v paper=%v", glassSide, glassPaper)
	}
	if o.pal.contentPaper().A != 255 {
		t.Fatalf("opaque paper alpha=%d", o.pal.contentPaper().A)
	}
	if want := paletteFor(&ui.Theme{}).sidebar; opaqueSide.R != want.R || opaqueSide.G != want.G || opaqueSide.B != want.B {
		t.Fatalf("opaque material shell changed by fallback glass: %v want %v", opaqueSide, want)
	}
}
