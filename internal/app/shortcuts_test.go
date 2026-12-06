package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 在设置中录入组合键后，绑定写入磁盘并能驱动主窗口中的操作。
func TestShortcutRecordAndPersist(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage = "shortcuts"
	tt := ui.NewTester(a.settingsView, 1000, 1200)
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyS)
	tt.Frame()
	if a.shortcutEditing != "" || a.shortcutError != "" {
		t.Fatalf("recording did not complete: %q, %q", a.shortcutEditing, a.shortcutError)
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var restored settings
	if err := json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	a.settings = restored
	main := ui.NewTester(a.view, 1200, 800)
	main.Key(ui.Cmd|ui.Shift, ui.KeyS)
	main.Frame()
	if !a.pl.Shuffle() {
		t.Fatal("restored shortcut did not enable shuffle")
	}
	main.Key(ui.Cmd|ui.Shift, ui.KeyS)
	main.Frame()
	if a.pl.Shuffle() {
		t.Fatal("shortcut did not disable shuffle")
	}
}

// 冲突和保留键不会改写原绑定，Escape 可退出录入且不会执行已有快捷键。
func TestShortcutConflictAndCancel(t *testing.T) {
	a := newTestApp()
	a.settingsPage = "shortcuts"
	tt := ui.NewTester(a.settingsView, 1000, 1200)
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if a.shortcutError == "" || a.shortcutEditing != "shuffle" || a.settings.shortcut("shuffle").Key != "" {
		t.Fatal("duplicate shortcut was accepted or recording ended")
	}
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if a.shortcutError == "" || a.shortcutEditing != "shuffle" {
		t.Fatal("reserved window shortcut was accepted")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.shortcutEditing != "" || a.shortcutError != "" {
		t.Fatal("Escape did not cancel recording")
	}
}

// 改绑播放键后旧键不再暂停；禁用和恢复默认也立即改变主窗口的行为。
func TestShortcutRebindDisableAndReset(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	a.settingsPage = "shortcuts"
	tt := ui.NewTester(a.settingsView, 1000, 1200)
	if err := tt.Click("Change shortcut for Play/Pause"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	main := ui.NewTester(a.view, 1200, 800)
	main.Key(0, ui.KeySpace)
	main.Frame()
	if !a.pl.Playing() {
		t.Fatal("old Space binding still paused playback")
	}
	main.Key(ui.Cmd|ui.Shift, ui.KeyP)
	main.Frame()
	if a.pl.Playing() {
		t.Fatal("new binding did not pause playback")
	}
	if err := tt.Click("Change shortcut for Play/Pause"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	main.Frame()
	main.Key(ui.Cmd|ui.Shift, ui.KeyP)
	main.Frame()
	if a.pl.Playing() || a.settings.shortcut("play").Key != "" {
		t.Fatal("disabled shortcut still resumed playback")
	}
	if err := tt.Click("Restore default shortcuts"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	main.Frame()
	main.Key(0, ui.KeySpace)
	main.Frame()
	if !a.pl.Playing() {
		t.Fatal("restored Space binding did not resume playback")
	}
}

// 保存失败时保留原绑定，避免界面声称修改成功但重新启动后丢失。
func TestShortcutSaveFailureKeepsBinding(t *testing.T) {
	a := newTestApp()
	a.settings.path = t.TempDir()
	before := a.settings.shortcut("play")
	if a.saveShortcut("play", keyBinding{"P", ui.Cmd | ui.Shift}) {
		t.Fatal("save to a directory unexpectedly succeeded")
	}
	if a.shortcutError == "" || a.settings.shortcut("play") != before {
		t.Fatal("failed save replaced the original binding")
	}
}

// 输入搜索词时空格仍属于输入框，不应被播放快捷键抢走。
func TestShortcutDoesNotInterruptSearch(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.TypeKey(0, ui.KeySpace, " ")
	tt.Frame()
	if !a.pl.Playing() {
		t.Fatal("typing Space in search paused playback")
	}
}

// fakeGlobalShortcuts records registrations instead of claiming keys from the
// desktop, and restores the real ones after the test.
func fakeGlobalShortcuts(t *testing.T) (map[string]func(), *[]string) {
	t.Helper()
	register, unregister := registerGlobalShortcut, unregisterGlobalShortcut
	t.Cleanup(func() {
		registerGlobalShortcut, unregisterGlobalShortcut = register, unregister
	})
	registered := map[string]func(){}
	var unregistered []string
	registerGlobalShortcut = func(acc string, fn func()) error {
		registered[acc] = fn
		return nil
	}
	unregisterGlobalShortcut = func(acc string) {
		unregistered = append(unregistered, acc)
		delete(registered, acc)
	}
	return registered, &unregistered
}

// 在设置中录入全局快捷键后，按键即使没有窗口焦点也能暂停播放；禁用后立即注销。
func TestGlobalShortcutRegistersAndFires(t *testing.T) {
	registered, unregistered := fakeGlobalShortcuts(t)
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	a.settingsPage = "shortcuts"
	tt := ui.NewTester(a.settingsView, 1000, 1200)
	if err := tt.Click("Change global shortcut for Play/Pause"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if len(registered) != 1 {
		t.Fatalf("registered %d global shortcuts", len(registered))
	}
	for _, fn := range registered {
		fn()
	}
	if a.pl.Playing() {
		t.Fatal("global shortcut did not pause playback")
	}
	if err := tt.Click("Change global shortcut for Play/Pause"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if len(registered) != 0 || len(*unregistered) == 0 || len(a.settings.GlobalShortcuts) != 0 {
		t.Fatalf("disabling left %d registered, %d unregistered, %d saved", len(registered), len(*unregistered), len(a.settings.GlobalShortcuts))
	}
}

// 全局快捷键不能与没有修饰键的普通按键、应用内快捷键或其他全局快捷键重复。
func TestGlobalShortcutConflicts(t *testing.T) {
	fakeGlobalShortcuts(t)
	a := newTestApp()
	if a.saveGlobalShortcut("play", keyBinding{"P", 0}) {
		t.Fatal("bare key was accepted globally")
	}
	if a.saveGlobalShortcut("play", keyBinding{"D", ui.Cmd}) {
		t.Fatal("global shortcut took an app shortcut's key")
	}
	a.settings.GlobalShortcuts = map[string]keyBinding{"play": {"P", ui.Cmd | ui.Shift}}
	if a.saveGlobalShortcut("next", keyBinding{"P", ui.Cmd | ui.Shift}) {
		t.Fatal("two global shortcuts took the same key")
	}
	if !a.saveGlobalShortcut("next", keyBinding{"J", ui.Cmd | ui.Shift}) {
		t.Fatalf("a free global shortcut was refused: %s", a.globalShortcutError)
	}
}

// 系统拒绝注册时恢复原绑定，避免界面显示已生效但按键没有反应。
func TestGlobalShortcutRegistrationFailureKeepsBinding(t *testing.T) {
	fakeGlobalShortcuts(t)
	registerGlobalShortcut = func(string, func()) error { return errors.New("taken") }
	a := newTestApp()
	if a.saveGlobalShortcut("play", keyBinding{"P", ui.Cmd | ui.Shift}) {
		t.Fatal("a refused registration was reported as saved")
	}
	if a.globalShortcutError == "" || a.settings.globalShortcut("play").Key != "" {
		t.Fatalf("binding stayed after a failed registration: %q", a.globalShortcutError)
	}
}
