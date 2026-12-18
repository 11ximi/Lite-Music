package app

import (
	"math"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// 限制不透明度下限为 0.50，保证在深浅主题和不同桌面背景下侧栏与文字都清晰可读。
	materialMinOpacity     = 0.50
	materialMaxOpacity     = 0.95
	materialDefaultOpacity = 0.78
	materialOpacityStep    = 0.01
)

// windowMaterialAvailable 报告当前平台是否支持窗口材质（macOS 和 Windows）；测试可替换。
var windowMaterialAvailable = runtime.GOOS != "linux"

// systemMaterial 报告平台是否提供系统窗口材质：macOS，或 Windows 11 22H2 起。
// 更低版本的 Windows 没有 DWM 背景材质，扩展框架只会留下局部透明。
func systemMaterial(platform string, build uint32) bool {
	return platform == "darwin" || platform == "windows" && build >= 22621
}

// initialVibrancy 是窗口创建时的材质，之后由设置切换。
func initialVibrancy() mygo.Vibrancy {
	if systemVibrancy() {
		return mygo.VibrancyGlass
	}
	return mygo.VibrancyNone
}

func (s settings) windowVibrancy() mygo.Vibrancy {
	if s.WindowMaterial == "glass" && systemVibrancy() {
		return mygo.VibrancyGlass
	}
	return mygo.VibrancyNone
}

func (a *app) applyWindowMaterial() {
	for _, w := range []*mygo.Window{a.win, a.settingsWin} {
		if w == nil {
			continue
		}
		w.SetVibrancy(a.settings.windowVibrancy())
		bg := materialBackground
		if a.settings.WindowMaterial == "transparent" || a.settings.WindowMaterial == "glass" {
			bg = "#00000000"
		}
		w.SetBackgroundColor(bg)
	}
	a.material = a.settings.WindowMaterial
}

// materialOpacityValue 返回限制在可读范围内的材质不透明度；
// 旧设置或零值回退到默认值，越界值夹到上下限并保留两位小数。
func (s settings) materialOpacityValue() float64 {
	v := s.MaterialOpacity
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return materialDefaultOpacity
	}
	v = min(max(v, materialMinOpacity), materialMaxOpacity)
	return math.Round(v*100) / 100
}

// materialStrength 将材质不透明度映射到 0..1，用于换算透明模式的保底值和着色器玻璃参数。
func (s settings) materialStrength() float32 {
	v := s.materialOpacityValue()
	return float32((v - materialMinOpacity) / (materialMaxOpacity - materialMinOpacity))
}

// materialAdjustable 报告当前选择的材质是否支持调节不透明度。
func (s settings) materialAdjustable() bool {
	return s.WindowMaterial == "glass" || s.WindowMaterial == "transparent"
}

// materialOpacity 只降低背景的不透明度，文字、封面和控件保持清晰。
// 侧栏比内容略透，保持层次，同时统一两者的色调。Windows 上有壁纸时侧栏用
// 自绘玻璃模糊它，玻璃画出来是不透明的，采到半透明的画面会让侧栏比内容暗一截，
// 所以壁纸铺满窗口时保持不透明。
func (s settings) materialOpacity(wallpaper bool) (bg, sidebar float32) {
	return s.materialOpacityOf(ui.Current(), wallpaper)
}

func (s settings) materialOpacityOf(c *ui.Context, wallpaper bool) (bg, sidebar float32) {
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		return 1, 1
	}
	v := float32(s.materialOpacityValue())
	switch s.WindowMaterial {
	case "glass":
		if wallpaper && glassFallback {
			return 1, 1
		}
		if c.Vibrancy().Get() {
			return v, max(0.45, v-0.06)
		}
	case "transparent":
		if s.translucentOf(c) {
			// 纯透明没有系统模糊和底色提亮/压暗，下限收紧到 0.68，避免对立明暗窗口下文字看不清。
			t := s.materialStrength()
			bg = 0.68 + (0.96-0.68)*t
			return bg, bg - 0.02
		}
	}
	return 1, 1
}

// edgeBackground 是滚动边缘叠在页面上的底色。材质模式下页面底色已经半透明，
// 再叠一整层会在顶栏和播放栏形成一条暗带，因此只加很轻的一层。
func (s settings) edgeBackground(bg style.Color) style.Color {
	return s.edgeBackgroundOf(ui.Current(), bg)
}

func (s settings) edgeBackgroundOf(c *ui.Context, bg style.Color) style.Color {
	if s.translucentOf(c) {
		return bg.Alpha(0.12)
	}
	return bg
}

// translucent 表示窗口表面能让桌面透出；Linux 没有合成材质，保持不透明。
func (s settings) translucent() bool {
	return s.translucentOf(ui.Current())
}

func (s settings) translucentOf(c *ui.Context) bool {
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		return false
	}
	switch s.WindowMaterial {
	case "glass":
		return c.Vibrancy().Get()
	case "transparent":
		return windowMaterialAvailable
	}
	return false
}

func (s settings) materialPalette(p palette, wallpaper bool) palette {
	return s.materialPaletteOf(ui.Current(), p, wallpaper)
}

func (s settings) materialPaletteOf(c *ui.Context, p palette, wallpaper bool) palette {
	bg, sidebar := s.materialOpacityOf(c, wallpaper)
	p.bg = p.bg.Alpha(bg)
	p.sidebar = p.sidebar.Alpha(sidebar)
	return p
}

func materialDescription() string {
	if !windowMaterialAvailable {
		return T("Glass requires system support; otherwise an opaque background is used")
	}
	return T("Adjust the window shell opacity; music content stays opaque")
}
