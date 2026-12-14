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
	return glassPanesWith(ui.Current(), wallpaper)
}

func glassPanesWith(c *ui.Context, wallpaper bool) bool {
	return glassFallback && (c == nil || !c.Vibrancy().Get() || wallpaper)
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
			// 上限取 0.4（模糊约 6 DIP 以上），调到最透时壁纸仍保持足够磨砂，不干扰侧栏文字。
			clarity := (1 - t/defaultT) * 0.4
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
