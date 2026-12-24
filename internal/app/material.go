package app

import (
	"math"
	"runtime"

	kitplatform "github.com/11ximi/lite-kit/platform"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// 限制不透明度下限为 0.50，保证在深浅主题和不同桌面背景下侧栏与文字都清晰可读。
	materialMinOpacity     = 0.50
	materialMaxOpacity     = 0.95
	materialDefaultOpacity = 0.72
	materialOpacityStep    = 0.01

	// 玻璃材质下内容纸面的主题染色不透明度：浅色只轻透一点（0.94），
	// 深色更明显（0.86）；在滑杆上下限内次级文字对比度仍高于 4.5:1。
	glassPaperLight = 0.70
	glassPaperDark  = 0.60

	// 模态与选项弹窗的玻璃承托色不透明度：既不与背后文字混在一起，
	// 也不用一整块纯色盖住玻璃。
	glassPanelTintLight = 0.88
	glassPanelTintDark  = 0.84

	// 自定义壁纸直接铺在整窗背景上：默认可见度与可调范围都让壁纸清楚可辨，
	// 文字可读性由外壳染色和纸面薄主题染色共同保证。
	wallpaperDefaultOpacity = 0.6
	wallpaperMaxOpacity     = 1.0
	wallpaperPaperLight     = 0.22
	wallpaperPaperDark      = 0.18
	// 亮壁纸配浅色玻璃时无需厚白蒙层，压低纸面与整窗遮挡让照片清晰透出。
	wallpaperClearPaper = 0.12
)

// windowMaterialAvailable 报告当前平台是否支持窗口材质（macOS 和 Windows）；测试可替换。
var windowMaterialAvailable = runtime.GOOS != "linux"

// systemMaterial 报告平台是否提供系统窗口材质：macOS，或 Windows 11 22H2 起。
// 更低版本的 Windows 没有 DWM 背景材质，扩展框架只会留下局部透明。
func systemMaterial(platform string, build uint32) bool {
	return kitplatform.SupportsSystemMaterialFor(platform, build)
}

func systemVibrancy() bool {
	return kitplatform.SupportsSystemMaterial()
}

// initialVibrancy 是窗口创建时的材质，之后由设置切换。
func initialVibrancy() mygo.Vibrancy {
	if systemVibrancy() {
		return mygo.VibrancyGlass
	}
	return mygo.VibrancyNone
}

func (s settings) materialMode() string {
	if s.WindowMaterial == "" {
		return "opaque"
	}
	return s.WindowMaterial
}

func (s settings) windowVibrancy() mygo.Vibrancy {
	if s.materialMode() == "glass" && systemVibrancy() {
		return mygo.VibrancyGlass
	}
	return mygo.VibrancyNone
}

func (a *app) applyWindowMaterial() {
	vib := a.settings.windowVibrancy()
	mode := a.settings.materialMode()
	if a.win != nil {
		bg := materialBackground
		// 只有真正启用了原生透明材质时才设透明底色；Linux 与 Win10 等
		// 没有系统材质的平台保持不透明，避免首帧/缩放闪烁。
		if windowMaterialAvailable && (mode == "transparent" || mode == "glass" && systemVibrancy()) {
			bg = "#00000000"
		}
		if !a.materialApplied || vib != a.appliedVibrancy {
			a.win.SetVibrancy(vib)
			a.appliedVibrancy = vib
		}
		if !a.materialApplied || bg != a.appliedWinBg {
			a.win.SetBackgroundColor(bg)
			a.appliedWinBg = bg
		}
		a.materialApplied = true
	}
	a.material = mode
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
	mode := s.materialMode()
	return mode == "glass" || mode == "transparent"
}

// materialOpacity 返回内容纸面与外壳的不透明度。
func (s settings) materialOpacity(wallpaper bool) (paper, sidebar float32) {
	return s.materialOpacityOf(ui.Current(), wallpaper)
}

func (s settings) materialOpacityOf(c *ui.Context, wallpaper bool) (paper, sidebar float32) {
	return s.paperOpacityOf(c, c.Theme().Dark, wallpaper), s.shellOpacityOf(c, wallpaper)
}

// glassBlurAvailable 报告玻璃材质后面是否有可透出的模糊底：系统材质、
// Windows 自绘玻璃兜底，或窗口内壁纸。壁纸是窗口内的背景图，不依赖系统材质，
// 任意材质选择下都透出同一份清晰壁纸。
func (s settings) glassBlurAvailable(c *ui.Context, wallpaper bool) bool {
	if wallpaper {
		return true
	}
	if s.materialMode() != "glass" {
		return false
	}
	return c.Vibrancy().Get() || glassFallback
}

// paperOpacityOf 只让内容纸面透出模糊后的主题环境色；纯透明材质没有模糊
// 底，纸面保持不透明，避免透出锐利桌面或壁纸干扰文字。壁纸模式下纸面
// 只留一层薄主题染色，让整页都能看见壁纸。
func (s settings) paperOpacityOf(c *ui.Context, dark, wallpaper bool) float32 {
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		return 1
	}
	if !s.glassBlurAvailable(c, wallpaper) {
		return 1
	}
	if wallpaper {
		if dark {
			return wallpaperPaperDark
		}
		return wallpaperPaperLight
	}
	if dark {
		return glassPaperDark
	}
	return glassPaperLight
}

// shellOpacityOf 保留材质不透明度滑杆只作用于窗口外壳的语义。
func (s settings) shellOpacityOf(c *ui.Context, wallpaper bool) float32 {
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		return 1
	}
	switch s.materialMode() {
	case "glass":
		if wallpaper && glassFallback {
			return 1
		}
		if c.Vibrancy().Get() {
			// 透明玻璃是主表面；滑杆只在较轻的范围内调节染色，避免主题色盖住玻璃。
			t := s.materialStrength()
			if c.Theme().Dark {
				return 0.16 + 0.22*t
			}
			return 0.54 + 0.24*t
		}
	case "transparent":
		if s.translucentOf(c) {
			// 纯透明没有系统模糊和底色提亮/压暗，下限收紧到 0.68，避免对立明暗窗口下文字看不清。
			t := s.materialStrength()
			bg := 0.68 + (0.96-0.68)*t
			return bg - 0.02
		}
	}
	return 1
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
	switch s.materialMode() {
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

// neutralGlassSurface 把表面色向自身亮度灰混合，去掉大部分主题色相：
// 系统材质透出的是桌面，主题色只作前景点缀，中性玻璃避免把整窗桌面染色。
func neutralGlassSurface(c style.Color, amount float32) style.Color {
	lum := uint8(0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B) + 0.5)
	out := c.Mix(style.RGB(lum, lum, lum), amount)
	out.A = c.A
	return out
}

func (s settings) materialPaletteOf(c *ui.Context, p palette, wallpaper bool) palette {
	prefs := c.Preferences()
	glass := s.materialMode() == "glass" && c.Vibrancy().Get() && !prefs.ReduceTransparency && !prefs.HighContrast
	if !wallpaper && glass {
		// 非自定义壁纸（系统材质透出桌面）也采用中性表面方向；壁纸模式由
		// wallpaperTonePalette 依据图片明暗与均色处理，不在这里重复。
		p.bg = neutralGlassSurface(p.bg, 0.85)
		p.sidebar = neutralGlassSurface(p.sidebar, 0.85)
	}
	p.bg = p.bg.Alpha(s.paperOpacityOf(c, p.dark, wallpaper))
	shell := p.sidebar
	if !p.dark && s.materialMode() == "glass" && c.Vibrancy().Get() && !wallpaper {
		// 浅色玻璃叠在偏暗桌面上容易显灰，先向白提亮再降低不透明度。
		shell = shell.Mix(style.RGB(255, 255, 255), 0.25)
	}
	p.sidebar = shell.Alpha(s.shellOpacityOf(c, wallpaper))
	return p
}

func materialDescription() string {
	if !windowMaterialAvailable {
		return T("Glass requires system support; otherwise an opaque background is used")
	}
	return T("Adjust the window shell opacity; the content tint stays readable")
}
