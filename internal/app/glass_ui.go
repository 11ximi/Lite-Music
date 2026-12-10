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
func glassPanes(c *ui.Context, wallpaper bool) bool {
	return glassFallback && (!c.Vibrancy() || wallpaper)
}

// sidebarGlass 是侧栏的玻璃面板：壁纸在它后面时被模糊着透出来；没有壁纸时
// 用侧栏底色轻染，避免浅色主题里玻璃把侧栏染成和内容一样的白。
func sidebarGlass(p palette, wallpaper bool) ui.Material {
	if wallpaper {
		return glass.Glass{}
	}
	return glass.Glass{Tint: p.sidebar.Alpha(0.85)}
}
