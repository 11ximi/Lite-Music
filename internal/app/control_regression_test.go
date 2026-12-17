package app

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 已加载的低音量首次滚到零后应恢复原值；此前在 setVolume 前覆盖旧值会回退到 50%。
func TestVolumeWheelToZeroRestoresLoadedValue(t *testing.T) {
	a := newTestApp()
	a.volume = 0.01
	tt := newTester(t, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() { a.volumeButton(white) })
	}, 300, 500)
	r, _ := tt.Find("Mute")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Wheel(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 99, false, 0)
	if a.volume != 0 {
		t.Fatalf("wheel to zero: %v", a.volume)
	}
	if err := tt.Click("Unmute"); err != nil {
		t.Fatal(err)
	}
	if math.Abs(a.volume-0.01) > 1e-9 {
		t.Fatalf("restored %v", a.volume)
	}
}

// 拖动滑杆时指针可离开弹层再返回；此前离开会销毁滑杆并丢失拖动捕获。
func TestVolumeDragOutsideKeepsPopover(t *testing.T) {
	a := newTestApp()
	a.setVolume(0.5)
	tt := newTester(t, func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() { a.volumeButton(white) })
	}, 300, 500)
	r, _ := tt.Find("Mute")
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	panel, ok := tt.Find("Volume")
	if !ok {
		t.Fatal("missing panel")
	}
	x, y := panel.X+panel.W/2, panel.Y+panel.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	tt.Frame()
	tt.Frame()
	if !a.volumeOpen {
		t.Fatal("popover closed during drag")
	}
	tt.MoveTo(ui.Point{X: x, Y: y + 30})
	tt.Release(ui.Point{X: x, Y: y + 30})
	tt.Frame()
	if a.volume >= 0.5 {
		t.Fatalf("drag did not lower volume: %v", a.volume)
	}
}

// 列表滚动后仍能切换全局分组，切换须取消录入并在新分组从顶部显示。
func TestShortcutTabsRemainReachableAfterScroll(t *testing.T) {
	fakeGlobalShortcuts(t)
	a := newTestApp()
	a.settingsPage = "shortcuts"
	tt := newTester(t, a.settingsView, 780, 640)
	tt.Scroll(ui.Point{X: 600, Y: 320}, 0, 10000)
	settled(tt)
	if err := tt.Click("Global Shortcuts"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if err := tt.Click("Change global shortcut for Play/Pause"); err != nil {
		t.Fatal(err)
	}
	if !a.globalShortcutsSuspended {
		t.Fatal("recording did not suspend hotkeys")
	}
	if err := tt.Click("App Shortcuts"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.shortcutRecording() || a.globalShortcutsSuspended {
		t.Fatal("tab switch kept recording/hotkeys suspended")
	}
	if err := tt.Click("Change shortcut for Play/Pause"); err != nil {
		t.Fatal(err)
	}
}
