package app

import (
	"encoding/json"
	"github.com/egoist/mygo/style"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func windowMaterialOn(t *testing.T) {
	t.Helper()
	old := windowMaterialAvailable
	windowMaterialAvailable = true
	t.Cleanup(func() { windowMaterialAvailable = old })
}

// Windows 10 和早期 Windows 11 不启用 DWM 材质，避免扩展框架后出现局部透明。
func TestWindowMaterialCompatibility(t *testing.T) {
	for _, tc := range []struct {
		platform string
		build    uint32
		want     bool
	}{
		{"windows", 19045, false},
		{"windows", 22000, false},
		{"windows", 22621, true},
		{"windows", 26100, true},
		{"darwin", 0, true},
		{"linux", 0, false},
	} {
		if got := systemMaterial(tc.platform, tc.build); got != tc.want {
			t.Errorf("%s/%d：系统材质 %v，期望 %v", tc.platform, tc.build, got, tc.want)
		}
	}
}

// 材质不透明度会回退零值并夹紧越界值，避免手工改配置导致窗口看不清。
func TestMaterialOpacityBoundsAndModes(t *testing.T) {
	for _, tc := range []struct {
		in, want float64
	}{
		{0, materialDefaultOpacity},
		{-0.2, materialDefaultOpacity},
		{math.NaN(), materialDefaultOpacity},
		{0.1, materialMinOpacity},
		{0.624, 0.62},
		{0.78, 0.78},
		{1.5, materialMaxOpacity},
	} {
		s := settings{MaterialOpacity: tc.in}
		if got := s.materialOpacityValue(); got != tc.want {
			t.Errorf("materialOpacityValue(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}

	windowMaterialOn(t)
	glassS := settings{WindowMaterial: "glass", MaterialOpacity: materialMinOpacity}
	transS := settings{WindowMaterial: "transparent", MaterialOpacity: materialMinOpacity}
	checked := false
	tt := newTester(t, func() {
		ui.Effect(func() {
			c := ui.Current()
			bg, side := glassS.materialOpacity(false)
			if c.Vibrancy().Get() {
				checked = true
				if math.Abs(float64(bg-glassPaperLight)) > 1e-6 || math.Abs(float64(side-0.54)) > 1e-6 {
					t.Errorf("glass 最低不透明度 = (%v, %v), want (%v, 0.54)", bg, side, glassPaperLight)
				}
			}
			tBg, tSide := transS.materialOpacity(false)
			if tBg < 0.679 || tSide < 0.659 {
				t.Errorf("transparent 最低不透明度过低：(%v, %v)", tBg, tSide)
			}
		})
	}, 200, 120)
	tt.SetVibrancy(true)
	tt.Frame()
	if !checked {
		t.Fatal("vibrancy check did not run")
	}
}

// 材质不可用时根背景重新铺满，不能沿用前一帧的透明背景。
func TestMainBackgroundFallbackCoverage(t *testing.T) {
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	a.settings.MaterialOpacity = materialMinOpacity
	tt := newTester(t, a.view, 1180, 780)
	tt.SetVibrancy(true)
	settled(tt)
	tt.SetVibrancy(false)
	settled(tt)
	img := tt.Image()
	for _, point := range [][2]int{{8, 400}, {sidebarWidth - 8, 400}, {600, 400}} {
		_, _, _, alpha := img.At(point[0], point[1]).RGBA()
		if alpha != 0xffff {
			t.Errorf("背景在 %v 未完全覆盖：alpha=%d", point, alpha)
		}
	}
}

// 材质不透明度只改变外壳；玻璃纸面保持固定的中性透度（浅色 glassPaperLight），
// 切回不透明材质后内容区恢复完全不透明。
func TestMaterialOpacityAppliesToMainView(t *testing.T) {
	windowMaterialOn(t)
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	a.settings.MaterialOpacity = materialMinOpacity
	tt := newTester(t, a.view, 1180, 780)
	tt.SetVibrancy(true)
	a.modelChanged()
	settled(tt)
	lowContent := tt.Image().RGBAAt(1000, 600)
	_, _, _, lowSide := tt.Image().At(16, 680).RGBA()
	if a.pal.contentPaper().A != uint8(math.Round(glassPaperLight*255)) {
		t.Fatalf("浅色玻璃纸面透度 = %d，want %d", a.pal.contentPaper().A, int(math.Round(glassPaperLight*255)))
	}

	a.settings.MaterialOpacity = materialMaxOpacity
	a.modelChanged()
	tt.Frame()
	settled(tt)
	highContent := tt.Image().RGBAAt(1000, 600)
	_, _, _, highSide := tt.Image().At(16, 680).RGBA()

	if lowContent.A == 255 || lowContent.A < 215 {
		t.Fatalf("玻璃纸面应轻微透底但保持可读：alpha=%d", lowContent.A)
	}
	if highContent.A == 255 || highContent.A < 225 || highContent.A <= lowContent.A {
		t.Fatalf("玻璃纸面在高不透明度下仍应保持轻微透底且随外壳加深：low=%d high=%d", lowContent.A, highContent.A)
	}
	if lowSide >= highSide || lowSide>>8 < 110 {
		t.Fatalf("外壳未在可读范围内响应不透明度：%d -> %d", lowSide>>8, highSide>>8)
	}

	a.settings.WindowMaterial = "opaque"
	a.modelChanged()
	tt.Frame()
	settled(tt)
	_, _, _, opaqueContent := tt.Image().At(1000, 600).RGBA()
	if opaqueContent != 0xffff {
		t.Fatalf("切回不透明后内容区未完全覆盖：alpha=%d", opaqueContent>>8)
	}
}

// 材质不透明度滑杆在不透明模式下禁用；切到透明玻璃后可用键盘调节、受上下限约束并写盘。
func TestMaterialOpacitySliderInput(t *testing.T) {
	windowMaterialOn(t)
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.WindowMaterial = "opaque"
	a.settingsQuery = "Material Opacity"
	tt := newTester(t, a.settingsView, 900, 700)
	settled(tt)

	// 默认是不透明材质，滑杆禁用，按键不会改变数值。
	_ = tt.Click("Adjust Material Opacity")
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if a.settings.MaterialOpacity != materialDefaultOpacity {
		t.Fatalf("不透明模式下滑杆不应改变数值：%v", a.settings.MaterialOpacity)
	}

	// 切换到透明玻璃后滑杆可用，Home/End 分别到达可读下限与上限并保存。
	a.settings.WindowMaterial = "glass"
	a.modelChanged()
	tt.Frame()
	settled(tt)
	if err := tt.Click("Adjust Material Opacity"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if a.settings.MaterialOpacity != materialMinOpacity {
		t.Fatalf("Home 未到达最低不透明度：%v", a.settings.MaterialOpacity)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if a.settings.MaterialOpacity != materialMaxOpacity {
		t.Fatalf("End 未到达最高不透明度：%v", a.settings.MaterialOpacity)
	}

	data, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.MaterialOpacity != materialMaxOpacity || saved.WindowMaterial != "glass" {
		t.Fatalf("材质不透明度未保存：%+v", saved)
	}
}

// Windows 10 着色器玻璃根据材质不透明度调整清晰度与着色，且不透明材质不受滑杆影响。
func TestSidebarGlassFollowsMaterialOpacity(t *testing.T) {
	p := paletteFor(ui.LightTheme())
	low := sidebarGlass(p, true, settings{WindowMaterial: "glass", MaterialOpacity: materialMinOpacity}).(glass.Glass)
	def := sidebarGlass(p, true, settings{WindowMaterial: "glass", MaterialOpacity: materialDefaultOpacity}).(glass.Glass)
	high := sidebarGlass(p, true, settings{WindowMaterial: "glass", MaterialOpacity: materialMaxOpacity}).(glass.Glass)
	if !(low.Clarity > def.Clarity && def.Clarity == 0 && high.Tint.A > def.Tint.A) {
		t.Fatalf("壁纸模式着色器玻璃未随不透明度单调变化：low=%+v, def=%+v, high=%+v", low, def, high)
	}

	lowPlain := sidebarGlass(p, false, settings{WindowMaterial: "glass", MaterialOpacity: materialMinOpacity}).(glass.Glass)
	highPlain := sidebarGlass(p, false, settings{WindowMaterial: "glass", MaterialOpacity: materialMaxOpacity}).(glass.Glass)
	if !(lowPlain.Tint.A < highPlain.Tint.A && lowPlain.Clarity > highPlain.Clarity) {
		t.Fatalf("无壁纸着色器玻璃未随不透明度变化：low=%+v, high=%+v", lowPlain, highPlain)
	}

	opaqueWall := sidebarGlass(p, true, settings{WindowMaterial: "opaque", MaterialOpacity: materialMinOpacity}).(glass.Glass)
	if opaqueWall != (glass.Glass{}) {
		t.Fatalf("不透明材质不应受玻璃滑杆影响：%+v", opaqueWall)
	}
}

// 非自定义壁纸（系统材质透出桌面）使用中性半透明表面：不再让主题色给整窗染色，
// 同时比壁纸模式更实以保持文字可读。
func TestSystemGlassUsesNeutralTranslucentSurfaces(t *testing.T) {
	windowMaterialOn(t)
	s := settings{WindowMaterial: "glass", MaterialOpacity: materialDefaultOpacity}
	span := func(c style.Color) int {
		hi, lo := c.R, c.R
		for _, v := range []uint8{c.G, c.B} {
			if v > hi {
				hi = v
			}
			if v < lo {
				lo = v
			}
		}
		return int(hi) - int(lo)
	}
	for _, dark := range []bool{false, true} {
		base := paletteFor(&ui.Theme{Dark: dark})
		checked := false
		tt := newTester(t, func() {
			ui.Effect(func() {
				c := ui.Current()
				if !c.Vibrancy().Get() {
					return
				}
				checked = true
				p := s.materialPalette(base, false)
				if span(p.bg) > 8 || span(p.sidebar) > 8 {
					t.Fatalf("dark=%t 玻璃表面仍带明显主题色偏: bg=%+v sidebar=%+v", dark, p.bg, p.sidebar)
				}
				if a := float32(p.bg.A) / 255; a < 0.60 || a > 0.75 {
					t.Fatalf("dark=%t 玻璃纸面透度异常: alpha=%v", dark, a)
				}
				if a := float32(p.sidebar.A) / 255; a < 0.50 || a > 0.80 {
					t.Fatalf("dark=%t 玻璃外壳透度异常: alpha=%v", dark, a)
				}
			})
		}, 200, 120)
		tt.SetVibrancy(true)
		tt.Frame()
		if !checked {
			t.Fatalf("dark=%t vibrancy check did not run", dark)
		}
	}
}

// 拖动设置模态中的「材质不透明度」滑杆不得递增全局 modelRev（避免重建背后主内容区或
// 在搜索命中 sources/podcasts 时中途销毁滑杆），且主窗外壳像素透明度应实时跟随变化。
func TestMaterialOpacitySliderDragKeepsModalAndMainContentMounted(t *testing.T) {
	windowMaterialOn(t)
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.WindowMaterial = "glass"
	a.settings.MaterialOpacity = materialDefaultOpacity
	a.settingsPage = "general"
	a.openSettings()

	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: true})
	tt.SetVibrancy(true)
	settled(tt)

	slider, ok := tt.AccessByRole(ui.RoleSlider, T("Adjust Material Opacity"))
	if !ok {
		t.Fatalf("material opacity slider missing: %v", tt.Texts())
	}
	beforeRev := a.ensureModelRev().Peek()
	beforeSideA := tt.Image().RGBAAt(16, 680).A

	tt.Drag(
		ui.Point{X: slider.Bounds.X + slider.Bounds.W*0.5, Y: slider.Bounds.Center().Y},
		ui.Point{X: slider.Bounds.X + slider.Bounds.W*0.94, Y: slider.Bounds.Center().Y},
	)
	tt.Frame()

	if !a.settingsOpen {
		t.Fatal("dragging opacity slider closed settings modal")
	}
	if a.settings.MaterialOpacity <= 0.80 {
		t.Fatalf("dragging opacity slider right did not increase opacity: %.2f", a.settings.MaterialOpacity)
	}
	if gotRev := a.ensureModelRev().Peek(); gotRev != beforeRev {
		t.Fatalf("dragging opacity slider bumped modelRev (%d -> %d), rebuilding main content behind modal", beforeRev, gotRev)
	}
	if afterSideA := tt.Image().RGBAAt(16, 680).A; afterSideA <= beforeSideA {
		t.Fatalf("shell alpha did not increase with opacity drag: before=%d after=%d", beforeSideA, afterSideA)
	}

	// 搜索词同时命中 Material Opacity 与 sources/podcasts 时，拖动滑杆仍不得重建。
	a.setSettingsQuery("a")
	settled(tt)
	slider, ok = tt.AccessByRole(ui.RoleSlider, T("Adjust Material Opacity"))
	if !ok {
		t.Fatalf("material opacity slider missing under search 'a': %v", tt.Texts())
	}
	searchRev := a.ensureModelRev().Peek()
	tt.Drag(
		ui.Point{X: slider.Bounds.X + slider.Bounds.W*0.90, Y: slider.Bounds.Center().Y},
		ui.Point{X: slider.Bounds.X + slider.Bounds.W*0.08, Y: slider.Bounds.Center().Y},
	)
	tt.Frame()
	if !a.settingsOpen {
		t.Fatal("search-mode drag closed settings modal")
	}
	if a.settings.MaterialOpacity >= 0.65 {
		t.Fatalf("search-mode drag left did not decrease opacity: %.2f", a.settings.MaterialOpacity)
	}
	if gotRev := a.ensureModelRev().Peek(); gotRev != searchRev {
		t.Fatalf("search-mode drag bumped modelRev (%d -> %d)", searchRev, gotRev)
	}

	// 搜索材质选项名（如 Glass / Opaque）也能命中窗口材质设置。
	a.setSettingsQuery(T("Glass"))
	settled(tt)
	if _, ok := tt.AccessByRole(ui.RoleSlider, T("Adjust Material Opacity")); !ok {
		t.Fatalf("searching %q did not match Window Material block: %v", T("Glass"), tt.Texts())
	}
}

// 切换设置弹窗内的窗口材质、主题模式与语言时，DialogBase 始终保持挂载不闪回主页。
func TestSettingsModalControlsStayMountedAcrossThemeMaterialLanguage(t *testing.T) {
	windowMaterialOn(t)
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.WindowMaterial = "glass"
	a.settingsPage = "general"
	a.openSettings()

	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: true})
	tt.SetVibrancy(true)
	settled(tt)

	assertAlive := func(step string) {
		t.Helper()
		if !a.settingsOpen {
			t.Fatalf("%s: settingsOpen became false", step)
		}
		if _, ok := tt.AccessByRole(ui.RoleDialog, T("Settings")); !ok {
			t.Fatalf("%s: settings dialog unmounted; texts=%v", step, tt.Texts())
		}
		if got := tt.Image().RGBAAt(590, 390).A; got < 180 {
			t.Fatalf("%s: settings dialog flashed/remounted (center alpha=%d)", step, got)
		}
	}

	for _, tc := range []struct {
		label string
		want  string
	}{
		{T("Transparent"), "transparent"},
		{T("Opaque"), "opaque"},
		{T("Glass"), "glass"},
	} {
		btn, ok := tt.AccessNamed(tc.label)
		if !ok {
			t.Fatalf("material button %q missing: %v", tc.label, tt.Texts())
		}
		tt.ClickAt(btn.Bounds.Center())
		tt.Frame()
		if a.settings.WindowMaterial != tc.want {
			t.Fatalf("WindowMaterial = %q, want %q", a.settings.WindowMaterial, tc.want)
		}
		assertAlive("material " + tc.want)
	}

	appBtn, ok := tt.AccessNamed(T("Appearance"))
	if !ok {
		t.Fatalf("Appearance nav item missing: %v", tt.Texts())
	}
	tt.ClickAt(appBtn.Bounds.Center())
	settled(tt)
	for _, tc := range []struct {
		label string
		want  string
	}{
		{T("Light"), "light"},
		{T("Dark"), "dark"},
	} {
		btn, ok := tt.AccessNamed(tc.label)
		if !ok {
			t.Fatalf("theme button %q missing: %v", tc.label, tt.Texts())
		}
		tt.ClickAt(btn.Bounds.Center())
		tt.Frame()
		if a.settings.Appearance != tc.want {
			t.Fatalf("Appearance = %q, want %q", a.settings.Appearance, tc.want)
		}
		assertAlive("appearance " + tc.want)
	}
}
