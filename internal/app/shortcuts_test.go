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

// fakeGlobalShortcuts 记录注册请求，不占用系统按键，测试结束后恢复真实实现。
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
	registerGlobalShortcut = func(string, func()) error { return errors.New("Hot key is already registered.") }
	a := newTestApp()
	if a.saveGlobalShortcut("play", keyBinding{"P", ui.Cmd | ui.Shift}) {
		t.Fatal("a refused registration was reported as saved")
	}
	if a.globalShortcutError == "" || a.settings.globalShortcut("play").Key != "" {
		t.Fatalf("binding stayed after a failed registration: %q", a.globalShortcutError)
	}
}

// 录入快捷键期间临时注销已注册的全局热键和桌面歌词解锁热键，取消录入后自动恢复，避免按下已有组合键时被系统截走。
func TestShortcutRecordingSuspendsAndResumesGlobalHotkeys(t *testing.T) {
	registered, _ := fakeGlobalShortcuts(t)
	restoreAvail := desktopLyricsAvailable
	desktopLyricsAvailable = func() bool { return true }
	defer func() { desktopLyricsAvailable = restoreAvail }()

	a := newTestApp()
	a.settings.DesktopLyrics = true
	a.settings.DesktopLyricsLocked = true
	if !a.registerDesktopLyricsUnlock() {
		t.Fatal("failed to register desktop lyrics unlock hotkey")
	}
	if !a.saveGlobalShortcut("play", keyBinding{"P", ui.Cmd | ui.Shift}) {
		t.Fatalf("failed to register play global shortcut: %s", a.globalShortcutError)
	}
	if len(registered) != 2 {
		t.Fatalf("expected 2 registered hotkeys, got %d", len(registered))
	}

	a.settingsPage = "shortcuts"
	tt := ui.NewTester(a.settingsView, 1000, 1200)
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	if len(registered) != 0 {
		t.Fatalf("recording did not suspend global hotkeys: %d left", len(registered))
	}
	// 录入中按下已被全局快捷键占用的组合，应立刻给出冲突提示而不是静默无反应。
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Frame()
	if a.shortcutError == "" || a.shortcutEditing != "shuffle" {
		t.Fatalf("conflict with suspended global shortcut was not reported: err=%q, editing=%q", a.shortcutError, a.shortcutEditing)
	}
	// 按下 Escape 取消录入后恢复全局热键与桌面歌词解锁键。
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(registered) != 2 || registered[desktopLyricsRecoveryKey] == nil {
		t.Fatalf("canceling recording did not restore global hotkeys: %v", registered)
	}
}

// Windows 保留键、输入法切换键与桌面歌词解锁键都会被拒绝，避免触发系统默认行为或冲突。
func TestShortcutRejectsWindowsAndDesktopLyricsReserved(t *testing.T) {
	oldPlatform := shortcutPlatform
	shortcutPlatform = "windows"
	defer func() { shortcutPlatform = oldPlatform }()
	restoreAvail := desktopLyricsAvailable
	desktopLyricsAvailable = func() bool { return true }
	defer func() { desktopLyricsAvailable = restoreAvail }()

	a := newTestApp()
	for _, b := range []keyBinding{
		{"F10", 0},
		{"F10", ui.Alt},
		{"Space", ui.Ctrl},
		{"Y", ui.Ctrl},
		{"F4", ui.Ctrl},
		{"P", ui.Super},
		desktopLyricsUnlockBinding,
	} {
		if msg := a.validateShortcut("shuffle", b); msg == "" {
			t.Errorf("reserved app shortcut %+v was accepted", b)
		}
		if msg := a.validateGlobalShortcut("play", b); msg == "" {
			t.Errorf("reserved global shortcut %+v was accepted", b)
		}
	}
}

// 录入时区分修饰键、非拉丁键盘物理键和输入法拦截，不再对不可识别按键静默无反应。
func TestShortcutRecordingIMEAndPhysicalKey(t *testing.T) {
	a := newTestApp()
	a.beginShortcutRecording("shuffle", false)

	// 单独按下修饰键只等待主键，不报错。
	a.handleShortcutKey(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUnknown, Code: ui.CodeControlLeft, Mods: ui.Ctrl}, "shuffle", false)
	if a.shortcutError != "" || a.shortcutEditing != "shuffle" {
		t.Fatalf("modifier press caused error: %q", a.shortcutError)
	}
	// 输入法组合或拦截会给出明确提示。
	a.handleShortcutKey(ui.InputEvent{Kind: ui.InputCompose, Text: "a"}, "shuffle", false)
	if a.shortcutError == "" {
		t.Fatal("IME composition did not report a hint")
	}
	a.shortcutError = ""
	a.handleShortcutKey(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUnknown, Code: ui.CodeUnknown}, "shuffle", false)
	if a.shortcutError == "" {
		t.Fatal("intercepted unknown key did not report a hint")
	}
	// 非拉丁布局带修饰键时回退到物理键位。
	a.handleShortcutKey(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUnknown, PhysicalKey: ui.KeyS, Mods: ui.Cmd | ui.Shift}, "shuffle", false)
	if a.shortcutError != "" || a.settings.shortcut("shuffle") != (keyBinding{"S", ui.Cmd | ui.Shift}) {
		t.Fatalf("physical key fallback failed: err=%q, got=%+v", a.shortcutError, a.settings.shortcut("shuffle"))
	}
}

// 全局快捷键被占用时仅在全局分组头展示重试入口，占用解除后点击重试可恢复生效并隐藏重试按钮。
func TestShortcutRetryRecoversOccupiedGlobalHotkey(t *testing.T) {
	registered, _ := fakeGlobalShortcuts(t)
	occupied := true
	realReg := registerGlobalShortcut
	registerGlobalShortcut = func(acc string, fn func()) error {
		if occupied {
			return errors.New("mygo: cannot register: Hot key is already registered.")
		}
		return realReg(acc, fn)
	}

	a := newTestApp()
	a.settings.GlobalShortcuts = map[string]keyBinding{"play": {"P", ui.Cmd | ui.Shift}}
	a.applyGlobalShortcuts()
	if a.globalShortcutFailed["play"] == "" || len(registered) != 0 {
		t.Fatalf("occupied global shortcut was not recorded: failed=%v", a.globalShortcutFailed)
	}

	a.settingsPage = "shortcuts"
	tt := ui.NewTester(a.settingsView, 780, 1200)
	settled(tt)
	occupied = false
	if err := tt.Click("Retry global shortcuts"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.globalShortcutFailed) != 0 || len(registered) != 1 {
		t.Fatalf("freed global shortcut did not recover: failed=%v, reg=%d", a.globalShortcutFailed, len(registered))
	}
	// 恢复后不再展示重试按钮。
	if err := tt.Click("Retry global shortcuts"); err == nil {
		t.Fatal("retry button stayed visible after all global shortcuts recovered")
	}
}

// 设置 MM_FRAMES 后保存快捷键设置页的 4 组验收画面，用于人工与产品视觉复核。
func TestShortcutFrames(t *testing.T) {
	dir := framesDir(t)
	fakeGlobalShortcuts(t)

	// 1. 健康态首屏（780x640，深色主题，滚动顶部）
	a := newTestApp()
	a.settingsPage = "shortcuts"
	tt := ui.NewTesterWith(a.settingsView, 780, 640, ui.TesterOptions{Dark: true})
	settled(tt)
	saveFrame(t, dir, "shortcuts-healthy-top.png", tt.Image())

	// 2. 健康态全局区（780x640，滚动到底部）
	tt.Scroll(500, 320, 0, 100000)
	settled(tt)
	saveFrame(t, dir, "shortcuts-healthy-bottom.png", tt.Image())

	// 3. 底部录入报错态（780x640，滚动到底部录制全局下一首并按下非法单键）
	a3 := newTestApp()
	a3.settings.GlobalShortcuts = map[string]keyBinding{"play": {"P", ui.Ctrl | ui.Alt}}
	a3.applyGlobalShortcuts()
	a3.settingsPage = "shortcuts"
	tt3 := ui.NewTesterWith(a3.settingsView, 780, 640, ui.TesterOptions{Dark: true})
	tt3.Scroll(500, 320, 0, 100000)
	settled(tt3)
	if err := tt3.Click("Change global shortcut for Next"); err != nil {
		t.Fatal(err)
	}
	tt3.Key(0, ui.KeyA)
	tt3.Frame()
	settled(tt3)
	saveFrame(t, dir, "shortcuts-bottom-error.png", tt3.Image())

	// 4. 系统热键被占用态（780x640 及 640x420 最小视口，滚到全局分组头完整可见的位置）
	registerGlobalShortcut = func(string, func()) error { return errors.New("Hot key is already registered.") }
	a4 := newTestApp()
	a4.settings.GlobalShortcuts = map[string]keyBinding{"play": {"P", ui.Ctrl | ui.Alt}}
	a4.applyGlobalShortcuts()
	a4.settingsPage = "shortcuts"
	for _, sz := range []struct {
		name string
		w, h int
		dy   float32
	}{
		{"shortcuts-occupied-780x640.png", 780, 640, 860},
		{"shortcuts-occupied-640x420.png", 640, 420, 860},
	} {
		tt4 := ui.NewTesterWith(a4.settingsView, sz.w, sz.h, ui.TesterOptions{Dark: true})
		tt4.Scroll(float32(sz.w-120), float32(sz.h/2), 0, sz.dy)
		settled(tt4)
		saveFrame(t, dir, sz.name, tt4.Image())
	}
}

// 恢复默认快捷键会拦截与已有全局快捷键的冲突，且手工配置中的重复全局快捷键不会向系统重复注册。
func TestShortcutRestoreConflictAndDedupe(t *testing.T) {
	fakeGlobalShortcuts(t)
	calls := 0
	realReg := registerGlobalShortcut
	registerGlobalShortcut = func(acc string, fn func()) error {
		calls++
		return realReg(acc, fn)
	}

	a := newTestApp()
	// 把应用内 Like 改绑到别的键后，再把 Ctrl+D 绑定为全局快捷键，此时恢复默认应报错而不是制造冲突。
	if !a.saveShortcut("like", keyBinding{"K", ui.Cmd | ui.Shift}) {
		t.Fatalf("rebind like failed: %s", a.shortcutError)
	}
	if !a.saveGlobalShortcut("like", keyBinding{"D", ui.Cmd}) {
		t.Fatalf("global like failed: %s", a.globalShortcutError)
	}
	if a.restoreDefaultShortcuts() || a.shortcutError == "" {
		t.Fatal("restore defaults silently conflicted with global shortcut")
	}

	// 手工配置里两个全局动作写成了同一个组合键时，只注册一次并标记冲突项。
	calls = 0
	a.settings.GlobalShortcuts = map[string]keyBinding{
		"play": {"P", ui.Cmd | ui.Shift},
		"next": {"P", ui.Cmd | ui.Shift},
	}
	if msg := a.applyGlobalShortcuts(); msg == "" || calls != 1 || a.globalShortcutFailed["next"] == "" {
		t.Fatalf("duplicate global shortcuts were not deduplicated: calls=%d, msg=%q, failed=%v", calls, msg, a.globalShortcutFailed)
	}
}

// 录入期间焦点切到其他窗口会自动退出录入并恢复全局热键；点到空白处后 Esc/退格与二次点击按钮同样可退出或清除。
// 此前按下其他应用的快捷键切走焦点后再返回设置窗，按钮失焦导致 Esc 和清除键都无反应。
func TestShortcutRecordingBlurAndUnfocusedExit(t *testing.T) {
	registered, _ := fakeGlobalShortcuts(t)
	a := newTestApp()
	if !a.saveGlobalShortcut("play", keyBinding{"P", ui.Cmd | ui.Shift}) {
		t.Fatalf("failed to set global shortcut: %s", a.globalShortcutError)
	}
	a.settingsPage = "shortcuts"
	tt := ui.NewTester(a.settingsView, 780, 640)
	settled(tt)

	// 1. 窗口失焦时自动取消录入、恢复已暂停的全局热键并给出提示。
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	if !a.shortcutRecording() || len(registered) != 0 {
		t.Fatalf("recording did not start/suspend: editing=%q, reg=%d", a.shortcutEditing, len(registered))
	}
	a.cancelShortcutRecordingOnBlur()
	if a.shortcutRecording() || len(registered) != 1 || a.settingsToast == "" {
		t.Fatalf("blur did not cancel recording and restore hotkeys: editing=%q, reg=%d, toast=%q", a.shortcutEditing, len(registered), a.settingsToast)
	}

	// 2. 点到空白处让按钮失焦后，窗口级 Esc 仍可取消录入。
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(320, 40)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.shortcutRecording() {
		t.Fatal("Escape did not cancel recording after clicking empty space")
	}

	// 3. 点到空白处让按钮失焦后，窗口级 Backspace 仍可清除绑定。
	if err := tt.Click("Change shortcut for Play/Pause"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(320, 40)
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if a.shortcutRecording() || a.settings.shortcut("play").Key != "" {
		t.Fatalf("Backspace did not clear recording after clicking empty space: editing=%q, key=%q", a.shortcutEditing, a.settings.shortcut("play").Key)
	}

	// 4. 再次点击正在录入的按钮可直接退出录入。
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	if a.shortcutRecording() {
		t.Fatal("clicking the recording button again did not cancel recording")
	}
}

// 新建或重命名歌单对话框打开时，空格属于歌单名输入，不能触发播放/暂停。
func TestShortcutDoesNotInterruptPlaylistDialog(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	a.naming.open = true
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !a.pl.Playing() {
		t.Fatal("Space paused playback while playlist dialog was open")
	}
}
