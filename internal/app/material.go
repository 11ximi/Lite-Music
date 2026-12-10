package app

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 窗口先创建为支持材质的透明表面，再按用户选择切换，保证 Windows 可在运行中启用玻璃。
const materialBackground = "light-dark(#ffffff, #141416)"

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

// materialOpacity 只降低背景的不透明度，文字、封面和控件保持清晰。
// 侧栏比内容略透，保持层次，同时统一两者的色调。Windows 上有壁纸时侧栏用
// 自绘玻璃模糊它，玻璃画出来是不透明的，采到半透明的画面会让侧栏比内容暗一截，
// 所以壁纸铺满窗口时保持不透明。
func (s settings) materialOpacity(c *ui.Context, wallpaper bool) (bg, sidebar float32) {
	switch s.WindowMaterial {
	case "glass":
		if wallpaper && glassFallback {
			return 1, 1
		}
		if c.Vibrancy() {
			return 0.78, 0.72
		}
	case "transparent":
		if s.translucent(c) {
			return 0.9, 0.88
		}
	}
	return 1, 1
}

// edgeBackground 是滚动边缘叠在页面上的底色。材质模式下页面底色已经半透明，
// 再叠一整层会在顶栏和播放栏形成一条暗带，因此只加很轻的一层。
func (s settings) edgeBackground(c *ui.Context, bg ui.Color) ui.Color {
	if s.translucent(c) {
		return bg.Alpha(0.12)
	}
	return bg
}

// translucent 表示窗口表面能让桌面透出；Linux 没有合成材质，保持不透明。
func (s settings) translucent(c *ui.Context) bool {
	switch s.WindowMaterial {
	case "glass":
		return c.Vibrancy()
	case "transparent":
		return runtime.GOOS != "linux"
	}
	return false
}

func (s settings) materialPalette(c *ui.Context, p palette, wallpaper bool) palette {
	bg, sidebar := s.materialOpacity(c, wallpaper)
	p.bg = p.bg.Alpha(bg)
	p.sidebar = p.sidebar.Alpha(sidebar)
	return p
}

func materialDescription() string {
	if runtime.GOOS == "linux" {
		return T("Glass requires system support; otherwise an opaque background is used")
	}
	return T("Changes apply immediately; text and controls stay opaque")
}
