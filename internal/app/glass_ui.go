package app

import (
	"runtime"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// glassFallback 报告平台是否用着色器玻璃代替系统材质。Windows 11 22H2 之前
// 的窗口没有系统材质，铺不透明面板会让侧栏和窗口背景连成一片。
var glassFallback = runtime.GOOS == "windows"

// glassPanes 报告是否给侧栏铺自绘玻璃。窗口没有系统材质时只能自绘；有系统材质
// 时系统模糊的是窗口后面的桌面，而壁纸是画在窗口里的内容，交给系统只会得到
// 一层染色，所以有壁纸时仍自绘，两个平台上的壁纸都一样磨砂着透出来。
func glassPanes(wallpaper bool) bool {
	return glassPanesOf(ui.Current(), wallpaper)
}

func glassPanesOf(c *ui.Context, wallpaper bool) bool {
	return glassFallback && (!c.Vibrancy().Get() || wallpaper)
}

// sidebarGlass 是侧栏的玻璃面板：壁纸在它后面时被模糊着透出来；没有壁纸时
// 用侧栏底色轻染，避免浅色主题里玻璃把侧栏染成和内容一样的白。
// 在透明玻璃材质下，将材质不透明度映射为着色器玻璃的清晰度与底色着色，让
// Windows 10 和壁纸模式同样响应同一滑杆，同时保留足够的模糊和对比度。
func sidebarGlass(p palette, wallpaper bool, s settings) ui.Material {
	if s.WindowMaterial != "glass" {
		if wallpaper {
			return glass.Glass{}
		}
		return glass.Glass{Tint: p.sidebar.Alpha(0.85)}
	}
	t := s.materialStrength()
	if wallpaper {
		const defaultT = float32((materialDefaultOpacity - materialMinOpacity) / (materialMaxOpacity - materialMinOpacity))
		if t < defaultT {
			// 共享外壳比独立侧栏面积更大，上限取 0.2，低不透明度下也保持足够的壁纸压暗与模糊。
			clarity := (1 - t/defaultT) * 0.2
			return glass.Glass{Clarity: clarity}
		}
		extra := (t - defaultT) / (1 - defaultT)
		if extra <= 0 {
			return glass.Glass{}
		}
		return glass.Glass{Tint: p.sidebar.Alpha(0.75 * extra)}
	}
	return glass.Glass{
		Tint:    p.sidebar.Alpha(0.55 + 0.40*t),
		Clarity: 0.45 * (1 - t),
	}
}

// panelTintAlpha 返回模态与浮层承托色的不透明度：浅色稍实、深色稍透，
// 让背景只留下环境色而不会和面板文字混在一起。
func panelTintAlpha(dark bool) float32 {
	if dark {
		return glassPanelTintDark
	}
	return glassPanelTintLight
}

// glassPanelMaterial 返回模态与浮层选项面板的玻璃材质。玻璃关闭、透明
// 降低或高对比时返回 nil，由面板自己的不透明主题面兜底。
func (a *app) glassPanelMaterial(c *ui.Context, p palette) ui.Material {
	if !windowMaterialAvailable || a.settings.WindowMaterial == "opaque" {
		return nil
	}
	prefs := c.Preferences()
	if prefs.ReduceTransparency || prefs.HighContrast {
		return nil
	}
	return glass.Glass{Tint: p.raised.Alpha(panelTintAlpha(p.dark))}
}

// floatingGlassMaterial 让已打开的浮层选项面板跟随主题与偏好更新材质。
func (a *app) floatingGlassMaterial(c *ui.Context, pal func() palette) func() ui.Material {
	return func() ui.Material {
		a.watchModel()
		return a.glassPanelMaterial(c, pal())
	}
}

// settingsModalGlass 报告设置模态是否启用玻璃：只有玻璃/透明材质且未开启
// 透明降低或高对比时生效。
func (a *app) settingsModalGlass(c *ui.Context) bool {
	if !windowMaterialAvailable || a.settings.WindowMaterial == "opaque" {
		return false
	}
	prefs := c.Preferences()
	return !prefs.ReduceTransparency && !prefs.HighContrast
}
