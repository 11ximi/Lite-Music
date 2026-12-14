package app

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 悬停音量按钮即显示当前音量，在按钮或弹层上滚轮实时更新，单击切换静音且再次单击恢复。
func TestVolumeHoverShowsAndClickMutes(t *testing.T) {
	a := newTestApp()
	a.setVolume(0.63)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() { a.volumeButton(white) })
	}, 300, 500)
	settled(tt)
	if a.volumeOpen || tt.HasText("63%") {
		t.Fatal("音量弹层在悬停前就展开了")
	}
	r, ok := tt.Find("Mute")
	if !ok {
		t.Fatal("找不到音量按钮")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if !a.volumeOpen || !tt.HasText("63%") {
		t.Fatalf("悬停未展开：open=%v texts=%q", a.volumeOpen, tt.Texts())
	}

	// 按钮上滚轮一格改变 3%，百分比同帧更新。
	tt.Wheel(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 99, false, 0)
	tt.Frame()
	if !tt.HasText("60%") {
		t.Fatalf("滚轮后没有显示 60%%：%q", tt.Texts())
	}

	// 滚轮落在弹层上方的百分比区域也调节音量，不穿透去滚动后方内容。
	panel, ok := tt.Find("Volume")
	if !ok {
		t.Fatal("找不到音量弹层")
	}
	tt.Wheel(ui.Point{X: panel.X + panel.W/2, Y: panel.Y + 8}, 0, 99, false, 0)
	tt.Frame()
	if !tt.HasText("57%") {
		t.Fatalf("弹层上的滚轮没有调节音量：%q", tt.Texts())
	}

	// 单击静音，弹层保持展开；再次单击恢复静音前的音量。
	if err := tt.Click("Mute"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.volume != 0 || !tt.HasText("0%") || !a.volumeOpen {
		t.Fatalf("单击没有静音或弹层收起：volume=%v open=%v texts=%q", a.volume, a.volumeOpen, tt.Texts())
	}
	if _, ok := tt.Find("Unmute"); !ok {
		t.Fatal("静音后按钮没有变为取消静音")
	}
	if err := tt.Click("Unmute"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if math.Abs(a.volume-0.57) > 1e-9 {
		t.Fatalf("取消静音没有恢复音量：%v", a.volume)
	}

	// 指针移开后收起；暂停时没有 tickTimes 补帧，靠弹层自己请求下一帧。
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	tt.Advance(2 * time.Millisecond)
	tt.Frame()
	if a.volumeOpen {
		t.Fatal("指针移开后音量弹层仍然展开")
	}
}

// 调节音量后无需退出程序即可从磁盘恢复；此前只有退出钩子写入音量。
func TestVolumeInputPersists(t *testing.T) {
	for _, control := range []string{"wheel", "slider"} {
		t.Run(control, func(t *testing.T) {
			a := newTestApp()
			a.setVolume(0.5)
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					if control == "wheel" {
						a.volumeButton(white)
					} else {
						a.nativeVolumeSlider(popoverColors(false), nil, nil)
					}
				})
			}, 300, 300)
			r, ok := tt.Find("Mute")
			if control == "slider" {
				r, ok = tt.Find("Volume")
			}
			if !ok {
				t.Fatal("找不到音量控件")
			}
			before := a.volume
			if control == "wheel" {
				tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
				tt.Frame()
				tt.Wheel(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, -99, false, 0)
			} else {
				if err := tt.Click("Volume"); err != nil {
					t.Fatal(err)
				}
				tt.Key(0, ui.KeyUp)
			}
			if a.volume == before {
				t.Fatal("输入没有改变音量")
			}
			assertSavedVolume(t, a)
		})
	}
}

// 注册的后台音量快捷键更新音量、限制范围并保存，静音恢复原来的低音量。
func TestGlobalVolumeShortcuts(t *testing.T) {
	registered, _ := fakeGlobalShortcuts(t)
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	for id, key := range map[string]string{"volumeUp": "Up", "volumeDown": "Down", "mute": "M"} {
		if !a.saveGlobalShortcut(id, keyBinding{Key: key, Mods: ui.Ctrl | ui.Alt}) {
			t.Fatal(a.globalShortcutError)
		}
	}
	a.setVolume(0.2)
	registered["Ctrl+Alt+Up"]()
	if math.Abs(a.volume-0.25) > 1e-9 {
		t.Fatalf("增加后的音量：%v", a.volume)
	}
	registered["Ctrl+Alt+Down"]()
	registered["Ctrl+Alt+M"]()
	if a.volume != 0 {
		t.Fatal("静音未生效")
	}
	assertSavedVolume(t, a)
	registered["Ctrl+Alt+M"]()
	if math.Abs(a.volume-0.2) > 1e-9 {
		t.Fatalf("取消静音后没有恢复低音量：%v", a.volume)
	}
	for range 30 {
		registered["Ctrl+Alt+Up"]()
	}
	if a.volume != 1 {
		t.Fatal("音量超出上限")
	}
	for range 30 {
		registered["Ctrl+Alt+Down"]()
	}
	if a.volume != 0 {
		t.Fatal("音量超出下限")
	}
	assertSavedVolume(t, a)
}

// assertSavedVolume 用新的设置实例读取磁盘，模拟下次启动。
func assertSavedVolume(t *testing.T, a *app) {
	t.Helper()
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if math.Abs(s.Volume-a.volume) > 1e-9 {
		t.Fatalf("磁盘音量 %v，当前音量 %v", s.Volume, a.volume)
	}
}
