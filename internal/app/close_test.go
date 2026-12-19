package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 未记住的关闭操作每次都询问，取消和 Escape 都不会执行关闭。
func TestMainCloseAskEveryTime(t *testing.T) {
	a := newTestApp()
	quit, hide := 0, 0
	oldQuit, oldHide := quitApplication, hideMainToTray
	defer func() { quitApplication, hideMainToTray = oldQuit, oldHide }()
	quitApplication = func() { quit++ }
	hideMainToTray = func(*app) bool { hide++; return true }
	tt := newTester(t, func() { a.closeMainDialog(a.pal) }, 900, 600)
	for _, label := range []string{"Quit", "Minimize to Tray"} {
		a.requestMainClose()
		settled(tt)
		if !a.closing.open {
			t.Fatal("关闭前没有询问")
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if a.closing.open || a.settings.CloseAction != "" {
			t.Fatalf("未勾选却记住选择：%+v，%q", a.closing, a.settings.CloseAction)
		}
	}
	if quit != 1 || hide != 1 {
		t.Fatalf("退出 %d 次，托盘 %d 次", quit, hide)
	}
	for _, cancel := range []bool{true, false} {
		a.requestMainClose()
		settled(tt)
		if cancel {
			if err := tt.Click("Cancel"); err != nil {
				t.Fatal(err)
			}
		} else {
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
		}
		if a.closing.open || quit != 1 || hide != 1 {
			t.Fatal("取消关闭时执行了操作或弹窗仍打开")
		}
	}
}

// 勾选记住后写入所选操作，后续关闭直接执行且不再弹窗。
func TestMainCloseRememberChoice(t *testing.T) {
	oldQuit, oldHide := quitApplication, hideMainToTray
	defer func() { quitApplication, hideMainToTray = oldQuit, oldHide }()
	for _, action := range []struct{ id, label string }{{"quit", "Quit"}, {"tray", "Minimize to Tray"}} {
		t.Run(action.id, func(t *testing.T) {
			a := newTestApp()
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			quit, hide := 0, 0
			quitApplication = func() { quit++ }
			hideMainToTray = func(*app) bool { hide++; return true }
			a.requestMainClose()
			tt := newTester(t, func() { a.closeMainDialog(a.pal) }, 900, 600)
			settled(tt)
			if err := tt.Click("Remember My Choice"); err != nil {
				t.Fatal(err)
			}
			if !a.closing.remember {
				t.Fatal("复选框没有勾选")
			}
			if err := tt.Click(action.label); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(a.settings.path)
			if err != nil {
				t.Fatal(err)
			}
			var saved settings
			if err := json.Unmarshal(data, &saved); err != nil {
				t.Fatal(err)
			}
			if saved.CloseAction != action.id || a.settings.CloseAction != action.id {
				t.Fatalf("关闭选择未持久化：%q，%q", saved.CloseAction, a.settings.CloseAction)
			}
			a.requestMainClose()
			if a.closing.open || (action.id == "quit" && quit != 2) || (action.id == "tray" && hide != 2) {
				t.Fatalf("记住后未直接执行：弹窗 %v，退出 %d，托盘 %d", a.closing.open, quit, hide)
			}
		})
	}
}

// 托盘不可用时保留窗口和选择框，不记住未完成的操作。
func TestMainCloseTrayUnavailable(t *testing.T) {
	a := newTestApp()
	oldQuit, oldHide := quitApplication, hideMainToTray
	defer func() { quitApplication, hideMainToTray = oldQuit, oldHide }()
	quitApplication = func() { t.Error("托盘不可用时不应退出") }
	hideMainToTray = func(*app) bool { return false }
	a.requestMainClose()
	a.closing.remember = true
	a.performMainClose("tray")
	if !a.closing.open || a.settings.CloseAction != "" || a.closing.err == "" {
		t.Fatalf("托盘失败后状态错误：%+v，%q，%q", a.closing, a.settings.CloseAction, a.closing.err)
	}
	// Without an open dialog the tray failure still uses the viewport toast.
	a.closing = closeDialog{}
	a.performMainClose("tray")
	if a.closing.open || a.settings.CloseAction != "" || a.toast == "" {
		t.Fatalf("托盘直接关闭失败未提示：%+v，%q，%q", a.closing, a.settings.CloseAction, a.toast)
	}
}

// 设置中的关闭选项可切换为托盘、退出以及恢复每次询问。
func TestSettingsCloseAction(t *testing.T) {
	a := newTestApp()
	a.settingsQuery = "When Closing the Main Window"
	tt := newTester(t, a.settingsView, 900, 700)
	settled(tt)
	selected := "Ask Every Time"
	for _, action := range []struct{ id, label string }{{"tray", "Minimize to Tray"}, {"quit", "Quit"}, {"ask", "Ask Every Time"}} {
		if err := tt.Click(selected); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if err := tt.Click(action.label); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if a.settings.CloseAction != action.id {
			t.Fatalf("选择 %s 后得到 %q", action.id, a.settings.CloseAction)
		}
		selected = action.label
	}
	a.requestMainClose()
	if !a.closing.open {
		t.Fatal("恢复每次询问后未打开选择框")
	}
}
