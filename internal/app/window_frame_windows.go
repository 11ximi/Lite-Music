//go:build windows

package app

import (
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

// 开启“在标题栏和窗口边框上显示主题色”时，Windows 11 会沿窗口外缘绘制
// 1 DIP 系统强调色边框。MyGo 只清除了标题栏染色（DWMWA_CAPTION_COLOR），
// 没有设置边框色，因此这层边框会露在应用自己的圆角表面之上。
const (
	windowDwmwaBorderColor = 34
	windowDwmColorNone     = 0xFFFFFFFE
)

var (
	windowFrameDwmapi    = windows.NewLazySystemDLL("dwmapi.dll")
	procWindowSetDwmAttr = windowFrameDwmapi.NewProc("DwmSetWindowAttribute")
)

// removeWindowBorder 让 DWM 不绘制窗口外缘的边框；阴影、圆角与可调整边缘
// 仍由系统保留。Windows 11 之前不支持该属性，调用失败时保持系统默认边框。
// 原生调用统一放进主线程，登录网页窗口可能由后台流程创建。
func removeWindowBorder(win *mygo.Window) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		none := uint32(windowDwmColorNone)
		_, _, _ = procWindowSetDwmAttr.Call(hwnd, windowDwmwaBorderColor, uintptr(unsafe.Pointer(&none)), 4)
	})
}

// removeWindowBorderWhenReady 等首帧就绪后再移除边框：NativeHandle 会顺带
// 结束 NewWindow 延迟的显示，在构造阶段调用会让原生界面窗口提前露出空白。
func removeWindowBorderWhenReady(win *mygo.Window) {
	if win == nil {
		return
	}
	win.OnReadyToShow(func() { removeWindowBorder(win) })
}
