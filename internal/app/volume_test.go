package app

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 调节音量后无需退出程序即可从磁盘恢复；此前只有退出钩子写入音量。
func TestVolumeInputPersists(t *testing.T) {
	for _, control := range []string{"wheel", "slider"} {
		t.Run(control, func(t *testing.T) {
			a := newTestApp()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Center().Children(func() {
					if control == "wheel" {
						a.volumeButton(c, white)
					} else {
						a.nativeVolumeSlider(c, popoverColors(false))
					}
				})
			}, 300, 300)
			r, ok := tt.Find("Volume")
			if !ok {
				t.Fatal("找不到音量控件")
			}
			before := a.volume
			if control == "wheel" {
				tt.Wheel(r.X+r.W/2, r.Y+r.H/2, 0, -99)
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
