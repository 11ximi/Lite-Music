//go:build windows

package app

import (
	"sync"
	"unsafe"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"golang.org/x/sys/windows"
)

var (
	lyricsUser32   = windows.NewLazySystemDLL("user32.dll")
	lyricsComctl32 = windows.NewLazySystemDLL("comctl32.dll")
	lyricsDwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	lyricsGdi32    = windows.NewLazySystemDLL("gdi32.dll")
	lyricsKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	lyricsSetSubclass     = lyricsComctl32.NewProc("SetWindowSubclass")
	lyricsRemoveSubclass  = lyricsComctl32.NewProc("RemoveWindowSubclass")
	lyricsDefSubclass     = lyricsComctl32.NewProc("DefSubclassProc")
	lyricsSetWinEvent     = lyricsUser32.NewProc("SetWinEventHook")
	lyricsUnhookWinEvent  = lyricsUser32.NewProc("UnhookWinEvent")
	lyricsPostMessage     = lyricsUser32.NewProc("PostMessageW")
	lyricsRegisterMsg     = lyricsUser32.NewProc("RegisterWindowMessageW")
	lyricsGetShellWindow  = lyricsUser32.NewProc("GetShellWindow")
	lyricsGetDesktop      = lyricsUser32.NewProc("GetDesktopWindow")
	lyricsIsWindowVisible = lyricsUser32.NewProc("IsWindowVisible")
	lyricsIsIconic        = lyricsUser32.NewProc("IsIconic")
	lyricsGetWindowRect   = lyricsUser32.NewProc("GetWindowRect")
	lyricsMonitorFromWin  = lyricsUser32.NewProc("MonitorFromWindow")
	lyricsGetMonitorInfo  = lyricsUser32.NewProc("GetMonitorInfoW")
	lyricsDwmGetAttr      = lyricsDwmapi.NewProc("DwmGetWindowAttribute")

	lyricsSetHook      = lyricsUser32.NewProc("SetWindowsHookExW")
	lyricsUnhookHook   = lyricsUser32.NewProc("UnhookWindowsHookEx")
	lyricsNextHook     = lyricsUser32.NewProc("CallNextHookEx")
	lyricsGetCursorPos = lyricsUser32.NewProc("GetCursorPos")
	lyricsGetDC        = lyricsUser32.NewProc("GetDC")
	lyricsReleaseDC    = lyricsUser32.NewProc("ReleaseDC")
	lyricsGetPixel     = lyricsGdi32.NewProc("GetPixel")
	lyricsGetModule    = lyricsKernel32.NewProc("GetModuleHandleW")

	// NewCallback 生成的 trampoline 由 Go 保活且无法释放。全进程只创建这两个，
	// 避免每次开关桌面歌词都占用一个；每次监听的闭包和状态在 stop 时从表中删除。
	lyricsCallbackOnce     sync.Once
	lyricsSubclassCallback uintptr
	lyricsWinEventCallback uintptr

	// 取色钩子也只在第一次使用时创建回调，之后反复取色不再增加 trampoline。
	lyricsPickerOnce           sync.Once
	lyricsMouseHookCallback    uintptr
	lyricsKeyboardHookCallback uintptr
	activeLyricsPicker         *lyricsColorPicker

	// 锁定提示显示期间只观察一次点击，点击仍传给下面的窗口。
	lyricsNoticeOnce          sync.Once
	lyricsNoticeMouseCallback uintptr
	lyricsNoticeHook          uintptr
	lyricsNoticeClick         func()

	// 两张表都由主线程读写：hwnd 对应窗口子类，hook 对应前台事件钩子。
	lyricsWatches       = make(map[uintptr]*lyricsWindowWatch)
	lyricsEventWatches  = make(map[uintptr]*lyricsWindowWatch)
	lyricsNextWatchID   uintptr
	lyricsNotifyMessage uintptr
)

// init 把屏幕取色接到工具栏的 platform hook；非 Windows 保持禁用。
func init() { desktopLyricsPickColor = desktopLyricsPickColorAsync }

const (
	lyricsWMExitSizeMove   = 0x0232
	lyricsWMNCDestroy      = 0x0082
	lyricsEventForeground  = 0x0003 // EVENT_SYSTEM_FOREGROUND
	lyricsNotifyMoved      = 1
	lyricsNotifyForeground = 2

	lyricsMonitorDefaultToNearest  = 2
	lyricsDWMWAExtendedFrameBounds = 9
	lyricsDWMWACloaked             = 14

	lyricsWHKeyboardLL  = 13
	lyricsWHMouseLL     = 14
	lyricsWMKeyDown     = 0x0100
	lyricsWMSysKeyDown  = 0x0104
	lyricsWMLButtonDown = 0x0201
	lyricsWMRButtonDown = 0x0204
	lyricsWMMButtonDown = 0x0207
	lyricsVKEscape      = 0x1B
	lyricsCursorInvalid = 0xFFFFFFFF // CLR_INVALID
)

// lyricsWindowWatch 是一次桌面歌词窗口监听的句柄和回调。
type lyricsWindowWatch struct {
	hwnd, id, hook    uintptr
	moved             func()
	foregroundChanged func()
}

// watchDesktopLyricsWindow 监听桌面歌词窗口拖动结束和前台窗口切换。
// 先在主线程安装窗口子类和事件钩子；回调也都在 MyGo 主线程执行。
// stop 可重复调用，会移除子类、卸载钩子并释放对回调的引用。
func watchDesktopLyricsWindow(win *mygo.Window, moved func(), foregroundChanged func()) (stop func()) {
	if win == nil || (moved == nil && foregroundChanged == nil) {
		return func() {}
	}
	hwnd := win.NativeHandle()
	if hwnd == 0 {
		return func() {}
	}

	var watch *lyricsWindowWatch
	mygo.RunOnMain(func() {
		// 回调地址固定在 Go 包内，只创建一次，之后开关窗口都不再增加。
		lyricsCallbackOnce.Do(func() {
			lyricsSubclassCallback = windows.NewCallback(lyricsSubclassProc)
			lyricsWinEventCallback = windows.NewCallback(lyricsWinEventProc)
		})
		// 同一个窗口只保留一份监听，避免更新的 refData 让旧监听失效。
		if lyricsWatches[hwnd] != nil {
			return
		}
		if lyricsNotifyMessage == 0 {
			name := windows.StringToUTF16Ptr("LiteMusic.DesktopLyrics")
			lyricsNotifyMessage, _, _ = lyricsRegisterMsg.Call(uintptr(unsafe.Pointer(name)))
			if lyricsNotifyMessage == 0 {
				return
			}
		}
		lyricsNextWatchID++
		w := &lyricsWindowWatch{
			hwnd:              hwnd,
			id:                lyricsNextWatchID,
			moved:             moved,
			foregroundChanged: foregroundChanged,
		}
		lyricsWatches[hwnd] = w
		if lyricsCall(lyricsSetSubclass, hwnd, lyricsSubclassCallback, w.id, uintptr(unsafe.Pointer(w))) == 0 {
			delete(lyricsWatches, hwnd)
			return
		}
		if foregroundChanged != nil {
			// WINEVENT_OUTOFCONTEXT 为 0，事件在安装线程的消息循环中回调。
			w.hook = lyricsCall(lyricsSetWinEvent, lyricsEventForeground, lyricsEventForeground, 0,
				lyricsWinEventCallback, 0, 0, 0)
			if w.hook != 0 {
				lyricsEventWatches[w.hook] = w
			}
		}
		watch = w
	})

	return func() {
		// 即使调用方已离开主线程，移除操作也在主线程完成，满足
		// SetWindowSubclass 与 UnhookWinEvent 的线程要求。
		mygo.RunOnMain(func() {
			if watch == nil {
				return
			}
			stopLyricsWatch(watch)
			watch = nil
		})
	}
}

// stopLyricsWatch 在主线程移除监听；窗口已销毁时重复移除也不会出错。
func stopLyricsWatch(w *lyricsWindowWatch) {
	if w.hook != 0 {
		lyricsCall(lyricsUnhookWinEvent, w.hook)
		delete(lyricsEventWatches, w.hook)
		w.hook = 0
	}
	if lyricsWatches[w.hwnd] == w {
		delete(lyricsWatches, w.hwnd)
	}
	if w.hwnd != 0 {
		lyricsCall(lyricsRemoveSubclass, w.hwnd, lyricsSubclassCallback, w.id)
	}
	// 调用方可能仍拿着 stop 闭包，这里也断开对窗口句柄和业务闭包的引用。
	w.hwnd, w.id = 0, 0
	w.moved, w.foregroundChanged = nil, nil
}

// lyricsSubclassProc 只检查消息并转交 MyGo 的 WndProc，不替换它。
// 拖动结束和钩子通知都先投递成窗口消息，避免在原生回调里改应用状态。
func lyricsSubclassProc(hwnd, msg, wParam, lParam, id, ref uintptr) uintptr {
	w := lyricsWatches[hwnd]
	if msg == lyricsWMNCDestroy {
		if w != nil && w.id == id {
			// 窗口销毁时提前卸下钩子；子类交给 DefSubclassProc 移除。
			delete(lyricsWatches, hwnd)
			if w.hook != 0 {
				lyricsCall(lyricsUnhookWinEvent, w.hook)
				delete(lyricsEventWatches, w.hook)
				w.hook = 0
			}
			lyricsCall(lyricsRemoveSubclass, hwnd, lyricsSubclassCallback, id)
			// 清掉句柄，避免之后 stop 时该值已被系统复用给别的窗口。
			w.hwnd, w.id = 0, 0
			w.moved, w.foregroundChanged = nil, nil
		}
		return lyricsCall(lyricsDefSubclass, hwnd, msg, wParam, lParam)
	}
	if w == nil || w.id != id || w.hwnd != hwnd {
		return lyricsCall(lyricsDefSubclass, hwnd, msg, wParam, lParam)
	}
	if lyricsNotifyMessage != 0 && msg == lyricsNotifyMessage {
		switch wParam {
		case lyricsNotifyMoved:
			if w.moved != nil {
				w.moved()
			}
		case lyricsNotifyForeground:
			if w.foregroundChanged != nil {
				w.foregroundChanged()
			}
		}
		return 0
	}
	// WM_EXITSIZEMOVE 只在窗口自己的拖动结束时到达；公告栏和其他辅助窗口
	// 的消息不会经过这里，因此无需再判断是否为本窗口的拖动。
	if msg == lyricsWMExitSizeMove && w.moved != nil {
		lyricsCall(lyricsPostMessage, hwnd, lyricsNotifyMessage, lyricsNotifyMoved, 0)
	}
	return lyricsCall(lyricsDefSubclass, hwnd, msg, wParam, lParam)
}

// lyricsWinEventProc 在安装线程收到前台切换。这里只投递消息，
// 让歌词窗口的 WndProc 在自己的消息处理中读取前台窗口。
func lyricsWinEventProc(hook, event, hwnd, idObject, idChild, thread, eventTime uintptr) uintptr {
	if event != lyricsEventForeground || hwnd == 0 {
		return 0
	}
	w := lyricsEventWatches[hook]
	if w == nil {
		return 0
	}
	lyricsCall(lyricsPostMessage, w.hwnd, lyricsNotifyMessage, lyricsNotifyForeground, 0)
	return 0
}

// lyricsColorPicker 是正在等待点击的取色会话，只在主线程读写。
type lyricsColorPicker struct {
	mouse, keyboard uintptr
	done            func(color s.Color, ok bool)
}

// lyricsScreenPoint 是 POINT；屏幕坐标可以为负。
type lyricsScreenPoint struct{ X, Y int32 }

// desktopLyricsPickColorAsync 开始一次全屏取色：左键取鼠标下的颜色，Esc 取消。
// 返回后不阻塞主线程；done 在主线程调用一次，取消、失败或 Esc 时 ok 为 false。
// 已有会话会被静默取消，工具栏因此只会收到最新一次取色的结果。
func desktopLyricsPickColorAsync(done func(color s.Color, ok bool)) {
	if done == nil {
		return
	}
	mygo.RunOnMain(func() {
		if activeLyricsPicker != nil {
			endLyricsColorPick(activeLyricsPicker, s.Color{}, false, false)
		}
		lyricsPickerOnce.Do(func() {
			lyricsMouseHookCallback = windows.NewCallback(lyricsMouseHookProc)
			lyricsKeyboardHookCallback = windows.NewCallback(lyricsKeyboardHookProc)
		})
		module := lyricsCall(lyricsGetModule, 0)
		mouse := lyricsCall(lyricsSetHook, lyricsWHMouseLL, lyricsMouseHookCallback, module, 0)
		if mouse == 0 {
			done(s.Color{}, false)
			return
		}
		keyboard := lyricsCall(lyricsSetHook, lyricsWHKeyboardLL, lyricsKeyboardHookCallback, module, 0)
		if keyboard == 0 {
			lyricsCall(lyricsUnhookHook, mouse)
			done(s.Color{}, false)
			return
		}
		activeLyricsPicker = &lyricsColorPicker{mouse: mouse, keyboard: keyboard, done: done}
	})
}

// desktopLyricsWatchNoticeClick 在提示显示期间等待任意鼠标按键，按键照常传递。
// 测试可替换实现，避免在没有 MyGo 主循环时等待主线程。
var desktopLyricsWatchNoticeClick = func(dismiss func()) {
	mygo.RunOnMain(func() {
		desktopLyricsClearNoticeClick()
		if dismiss == nil {
			return
		}
		lyricsNoticeOnce.Do(func() {
			lyricsNoticeMouseCallback = windows.NewCallback(lyricsNoticeMouseProc)
		})
		module := lyricsCall(lyricsGetModule, 0)
		hook := lyricsCall(lyricsSetHook, lyricsWHMouseLL, lyricsNoticeMouseCallback, module, 0)
		if hook == 0 {
			return
		}
		lyricsNoticeHook, lyricsNoticeClick = hook, dismiss
	})
}

// desktopLyricsClearNoticeClick 卸载提示的点击钩子，可重复调用。
var desktopLyricsClearNoticeClick = func() {
	mygo.RunOnMain(func() {
		if lyricsNoticeHook != 0 {
			lyricsCall(lyricsUnhookHook, lyricsNoticeHook)
			lyricsNoticeHook = 0
		}
		lyricsNoticeClick = nil
	})
}

// lyricsNoticeMouseProc 在第一次按键时收起提示，并让按键继续到原来的窗口。
func lyricsNoticeMouseProc(code, wParam, lParam uintptr) uintptr {
	if int32(code) >= 0 && lyricsNoticeClick != nil &&
		(wParam == lyricsWMLButtonDown || wParam == lyricsWMRButtonDown || wParam == lyricsWMMButtonDown) {
		dismiss := lyricsNoticeClick
		lyricsNoticeClick = nil
		if lyricsNoticeHook != 0 {
			lyricsCall(lyricsUnhookHook, lyricsNoticeHook)
			lyricsNoticeHook = 0
		}
		dismiss()
	}
	return lyricsCall(lyricsNextHook, 0, code, wParam, lParam)
}

// desktopLyricsCancelPickColor 取消仍在等待的取色，重复调用无副作用；
// 窗口关闭或 stop watcher 时调用，避免全局钩子继续拦截输入。
func desktopLyricsCancelPickColor() {
	mygo.RunOnMain(func() {
		endLyricsColorPick(activeLyricsPicker, s.Color{}, false, true)
	})
}

// endLyricsColorPick 先卸钩、清引用，再回调；notify 为 false 时用于被新会话替换。
func endLyricsColorPick(p *lyricsColorPicker, color s.Color, ok, notify bool) {
	if p == nil || activeLyricsPicker != p {
		return
	}
	activeLyricsPicker = nil
	lyricsCall(lyricsUnhookHook, p.mouse)
	lyricsCall(lyricsUnhookHook, p.keyboard)
	done := p.done
	p.mouse, p.keyboard, p.done = 0, 0, nil
	if notify && done != nil {
		done(color, ok)
	}
}

// lyricsMouseHookProc 在安装线程收到全局鼠标事件；左键时在按下瞬间取色并吞掉点击，
// 避免点击先激活或操作上层窗口。
func lyricsMouseHookProc(code, wParam, lParam uintptr) uintptr {
	if int32(code) < 0 {
		return lyricsCall(lyricsNextHook, 0, code, wParam, lParam)
	}
	p := activeLyricsPicker
	if p == nil || wParam != lyricsWMLButtonDown {
		return lyricsCall(lyricsNextHook, 0, code, wParam, lParam)
	}
	color, ok := lyricsScreenColor()
	endLyricsColorPick(p, color, ok, true)
	return 1
}

// lyricsKeyboardHookInfo 是 KBDLLHOOKSTRUCT 的前几个字段，这里只读键码。
type lyricsKeyboardHookInfo struct {
	vkCode, scanCode, flags, time uint32
	extra                         uintptr
}

// lyricsKeyboardHookProc 读取按键事件的虚拟键码；Esc 时卸载两个钩子并取消取色。
// 第三参数直接声明为 KBDLLHOOKSTRUCT 指针，避免在 Go 里把 uintptr 转回指针。
func lyricsKeyboardHookProc(code, wParam uintptr, key *lyricsKeyboardHookInfo) uintptr {
	lParam := uintptr(unsafe.Pointer(key))
	if int32(code) < 0 {
		return lyricsCall(lyricsNextHook, 0, code, wParam, lParam)
	}
	p := activeLyricsPicker
	if p == nil || key == nil || (wParam != lyricsWMKeyDown && wParam != lyricsWMSysKeyDown) {
		return lyricsCall(lyricsNextHook, 0, code, wParam, lParam)
	}
	if key.vkCode != lyricsVKEscape {
		return lyricsCall(lyricsNextHook, 0, code, wParam, lParam)
	}
	endLyricsColorPick(p, s.Color{}, false, true)
	return 1
}

// lyricsScreenColor 读取光标下像素；GetPixel 返回 0x00BBGGRR。
func lyricsScreenColor() (s.Color, bool) {
	var pt lyricsScreenPoint
	if lyricsCall(lyricsGetCursorPos, uintptr(unsafe.Pointer(&pt))) == 0 {
		return s.Color{}, false
	}
	dc := lyricsCall(lyricsGetDC, 0)
	if dc == 0 {
		return s.Color{}, false
	}
	pixel := lyricsCall(lyricsGetPixel, dc, uintptr(pt.X), uintptr(pt.Y))
	lyricsCall(lyricsReleaseDC, 0, dc)
	if uint32(pixel) == lyricsCursorInvalid {
		return s.Color{}, false
	}
	return s.RGB(uint8(pixel), uint8(pixel>>8), uint8(pixel>>16)), true
}

// desktopLyricsFullscreen 判断前台窗口是否完整覆盖它所在的显示器。
// 用 DWM 可见边界排除不可见边框，并跳过桌面、任务栏和本应用的窗口。
func desktopLyricsFullscreen() bool {
	hwnd := uintptr(windows.GetForegroundWindow())
	if hwnd == 0 || lyricsDesktopShell(hwnd) || lyricsOwnWindow(hwnd) {
		return false
	}
	if lyricsCall(lyricsIsWindowVisible, hwnd) == 0 || lyricsCall(lyricsIsIconic, hwnd) != 0 {
		return false
	}
	if lyricsCloaked(hwnd) {
		return false
	}

	var info lyricsMonitorInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	monitor := lyricsCall(lyricsMonitorFromWin, hwnd, lyricsMonitorDefaultToNearest)
	if monitor == 0 || lyricsCall(lyricsGetMonitorInfo, monitor, uintptr(unsafe.Pointer(&info))) == 0 {
		return false
	}

	var rect windows.Rect
	if lyricsCall(lyricsGetWindowRect, hwnd, uintptr(unsafe.Pointer(&rect))) == 0 {
		return false
	}
	// DWM 可用时改用可见边框；GetWindowRect 可能包含阴影和缩放边框。
	lyricsCall(lyricsDwmGetAttr, hwnd, lyricsDWMWAExtendedFrameBounds,
		uintptr(unsafe.Pointer(&rect)), unsafe.Sizeof(rect))
	m := info.rcMonitor
	return rect.Left <= m.Left && rect.Top <= m.Top && rect.Right >= m.Right && rect.Bottom >= m.Bottom
}

// lyricsMonitorInfo 只是 MONITORINFO；这里不关心显示器名称。
type lyricsMonitorInfo struct {
	cbSize    uint32
	rcMonitor windows.Rect
	rcWork    windows.Rect
	dwFlags   uint32
}

// lyricsCloaked 排除被 DWM 隐藏的窗口，例如虚拟桌面里不可见的前台窗口。
func lyricsCloaked(hwnd uintptr) bool {
	var cloaked uint32
	hr := lyricsCall(lyricsDwmGetAttr, hwnd, lyricsDWMWACloaked,
		uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
	return hr == 0 && cloaked != 0
}

// lyricsOwnWindow 排除本应用进程的窗口，尤其是桌面歌词自身。
func lyricsOwnWindow(hwnd uintptr) bool {
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	return pid == uint32(windows.GetCurrentProcessId())
}

// lyricsDesktopShell 排除桌面窗口、任务栏和 Explorer 的桌面宿主。
func lyricsDesktopShell(hwnd uintptr) bool {
	if shell := lyricsCall(lyricsGetShellWindow); shell != 0 && hwnd == shell {
		return true
	}
	if desktop := lyricsCall(lyricsGetDesktop); desktop != 0 && hwnd == desktop {
		return true
	}
	var name [64]uint16
	if n, _ := windows.GetClassName(windows.HWND(hwnd), &name[0], int32(len(name))); n > 0 {
		switch windows.UTF16ToString(name[:n]) {
		case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "#32769":
			return true
		}
	}
	return false
}

// lyricsCall 调用 Win32 导出函数；失败时返回 0，由调用方决定是否忽略。
func lyricsCall(proc *windows.LazyProc, args ...uintptr) uintptr {
	r, _, _ := proc.Call(args...)
	return r
}
