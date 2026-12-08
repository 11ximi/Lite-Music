//go:build darwin

package app

import "github.com/ebitengine/purego/objc"

type nsPoint struct{ X, Y float64 }
type nsSize struct{ W, H float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}
type nsEdgeInsets struct{ Top, Left, Bottom, Right float64 }

// notchSize 返回菜单栏所在屏幕的刘海尺寸（点），无刘海时返回 false。
func notchSize() (w, h float64, ok bool) {
	s := menuBarScreen()
	if s == 0 || !objc.Send[bool](s, objc.RegisterName("respondsToSelector:"), objc.RegisterName("safeAreaInsets")) {
		return 0, 0, false
	}
	insets := objc.Send[nsEdgeInsets](s, objc.RegisterName("safeAreaInsets"))
	if insets.Top <= 0 {
		return 0, 0, false
	}
	frame := objc.Send[nsRect](s, objc.RegisterName("frame"))
	left := objc.Send[nsRect](s, objc.RegisterName("auxiliaryTopLeftArea"))
	right := objc.Send[nsRect](s, objc.RegisterName("auxiliaryTopRightArea"))
	return frame.Size.W - left.Size.W - right.Size.W, insets.Top, true
}

// menuBarHeight 返回菜单栏所在屏幕的菜单栏高度。
func menuBarHeight() float64 {
	s := menuBarScreen()
	if s == 0 {
		return 0
	}
	f := objc.Send[nsRect](s, objc.RegisterName("frame"))
	v := objc.Send[nsRect](s, objc.RegisterName("visibleFrame"))
	return f.Origin.Y + f.Size.H - (v.Origin.Y + v.Size.H)
}

// raiseAboveMenuBar 让窗口在所有空间及全屏应用上方覆盖菜单栏。
func raiseAboveMenuBar(handle uintptr) {
	win := objc.ID(handle)
	// 框架创建的隐藏标题栏窗口仍有标题样式，AppKit 会将其限制在菜单栏下方；改为无边框并保留不激活应用的面板样式。
	const nonactivatingPanel, fullSizeContentView = 1 << 7, 1 << 15
	win.Send(objc.RegisterName("setStyleMask:"), uint(nonactivatingPanel|fullSizeContentView))
	const mainMenuLevel = 24 // NSMainMenuWindowLevel
	win.Send(objc.RegisterName("setLevel:"), mainMenuLevel+3)
	// 加入所有空间，切换时常驻，可覆盖全屏应用，且不参与窗口轮换。
	win.Send(objc.RegisterName("setCollectionBehavior:"), uint(1|1<<4|1<<8|1<<6))
	// 框架只跟踪活动应用的指针，灵动岛覆盖其他应用时需单独跟踪。
	if view := surfaceView(win.Send(objc.RegisterName("contentView"))); view != 0 {
		const options = 0x01 | 0x02 | 0x04 | 0x80 | 0x200 // 进入/退出、移动、光标、始终可见、可见区域
		area := objc.ID(objc.GetClass("NSTrackingArea")).Send(objc.RegisterName("alloc"))
		area = area.Send(objc.RegisterName("initWithRect:options:owner:userInfo:"), nsRect{}, uint(options), view, objc.ID(0))
		view.Send(objc.RegisterName("addTrackingArea:"), area)
	}
}

// surfaceView 查找框架绘制原生界面的视图。
func surfaceView(v objc.ID) objc.ID {
	if v == 0 {
		return 0
	}
	if objc.Send[bool](v, objc.RegisterName("isKindOfClass:"), objc.GetClass("MyGoSurfaceView")) {
		return v
	}
	subs := v.Send(objc.RegisterName("subviews"))
	for i := range objc.Send[uint](subs, objc.RegisterName("count")) {
		if found := surfaceView(subs.Send(objc.RegisterName("objectAtIndex:"), i)); found != 0 {
			return found
		}
	}
	return 0
}

// pinToTop 将窗口放到菜单栏所在屏幕的顶部中央，绕过 AppKit 的菜单栏避让。
func pinToTop(handle uintptr, w, h float64) {
	screen := menuBarScreen()
	if screen == 0 {
		return
	}
	f := objc.Send[nsRect](screen, objc.RegisterName("frame"))
	r := nsRect{nsPoint{f.Origin.X + (f.Size.W-w)/2, f.Origin.Y + f.Size.H - h}, nsSize{w, h}}
	objc.ID(handle).Send(objc.RegisterName("setFrame:display:"), r, true)
}

// menuBarScreen 返回首个屏幕，即菜单栏所在屏幕。
func menuBarScreen() objc.ID {
	screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
	if objc.Send[uint](screens, objc.RegisterName("count")) == 0 {
		return 0
	}
	return screens.Send(objc.RegisterName("objectAtIndex:"), uint(0))
}

// watchPointer 在主线程监听全局指针移动，调用 stop 后停止。
func watchPointer(fn func()) (stop func(), ok bool) {
	// 监听移动及左、右、其他鼠标键拖动。
	const mask = uint64(1<<5 | 1<<6 | 1<<7 | 1<<27)
	events := objc.ID(objc.GetClass("NSEvent"))
	global := objc.NewBlock(func(_ objc.Block, _ objc.ID) { fn() })
	local := objc.NewBlock(func(_ objc.Block, ev objc.ID) objc.ID { fn(); return ev })
	g := events.Send(objc.RegisterName("addGlobalMonitorForEventsMatchingMask:handler:"), mask, global)
	l := events.Send(objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:"), mask, local)
	g.Send(objc.RegisterName("retain"))
	l.Send(objc.RegisterName("retain"))
	return func() {
		for _, m := range []objc.ID{g, l} {
			if m != 0 {
				events.Send(objc.RegisterName("removeMonitor:"), m)
				m.Send(objc.RegisterName("release"))
			}
		}
		global.Release()
		local.Release()
	}, g != 0 && l != 0
}
