package app

import (
	"fmt"
	"maps"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// keyBinding 的空键表示禁用；设置只保存用户覆盖的绑定。
type keyBinding struct {
	Key  string       `json:"key"`
	Mods ui.Modifiers `json:"mods,omitempty"`
}

type shortcutAction struct {
	id, label string
	binding   keyBinding
}

var shortcutActions = []shortcutAction{
	{"play", N("Play/Pause"), keyBinding{"Space", 0}},
	{"next", N("Next"), keyBinding{"Right", ui.Cmd}},
	{"previous", N("Previous"), keyBinding{"Left", ui.Cmd}},
	{"like", N("Like/Unlike"), keyBinding{"D", ui.Cmd}},
	{"volumeUp", N("Increase Volume"), keyBinding{}},
	{"volumeDown", N("Decrease Volume"), keyBinding{}},
	{"mute", N("Mute"), keyBinding{}},
	{"shuffle", N("Shuffle"), keyBinding{}},
	{"repeat", N("Change Repeat Mode"), keyBinding{}},
	{"nowPlaying", N("Now Playing"), keyBinding{"L", ui.Cmd}},
	{"search", N("Search"), keyBinding{"F", ui.Cmd}},
	{"back", N("Back"), keyBinding{"[", ui.Cmd}},
	{"forward", N("Forward"), keyBinding{"]", ui.Cmd}},
	{"settings", N("Settings"), keyBinding{",", ui.Cmd}},
}

// globalShortcutActions 在应用后台也生效，默认不绑定，避免占用系统按键。
var globalShortcutActions = []shortcutAction{
	{"play", N("Play/Pause"), keyBinding{}},
	{"next", N("Next"), keyBinding{}},
	{"previous", N("Previous"), keyBinding{}},
	{"like", N("Like/Unlike"), keyBinding{}},
	{"volumeUp", N("Increase Volume"), keyBinding{}},
	{"volumeDown", N("Decrease Volume"), keyBinding{}},
	{"mute", N("Mute"), keyBinding{}},
	{"shuffle", N("Shuffle"), keyBinding{}},
	{"repeat", N("Change Repeat Mode"), keyBinding{}},
}

// 注册入口和平台标识可由测试替换，避免占用真实系统按键。
var (
	registerGlobalShortcut   = mygo.GlobalShortcut.Register
	unregisterGlobalShortcut = mygo.GlobalShortcut.Unregister
	shortcutPlatform         = runtime.GOOS
)

// desktopLyricsUnlockBinding 是锁定桌面歌词时占用的固定全局解锁组合键。
var desktopLyricsUnlockBinding = keyBinding{Key: "L", Mods: ui.Ctrl | ui.Alt | ui.Shift}

var shortcutKeys = func() map[string]ui.Key {
	keys := map[string]ui.Key{
		"Space": ui.KeySpace, "Left": ui.KeyLeft, "Right": ui.KeyRight,
		"Up": ui.KeyUp, "Down": ui.KeyDown, "Home": ui.KeyHome, "End": ui.KeyEnd,
		"PageUp": ui.KeyPageUp, "PageDown": ui.KeyPageDown,
		"[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, ",": ui.KeyComma,
		".": ui.KeyPeriod, "/": ui.KeySlash, "\\": ui.KeyBackslash,
		";": ui.KeySemicolon, "'": ui.KeyQuote, "`": ui.KeyBackquote,
		"-": ui.KeyMinus, "=": ui.KeyEqual,
	}
	for i := range 26 {
		keys[string(rune('A'+i))] = ui.KeyA + ui.Key(i)
	}
	for i := range 10 {
		keys[string(rune('0'+i))] = ui.Key0 + ui.Key(i)
	}
	for i := range 12 {
		keys[fmt.Sprintf("F%d", i+1)] = ui.KeyF1 + ui.Key(i)
	}
	return keys
}()

func (s settings) shortcut(id string) keyBinding {
	if b, ok := s.Shortcuts[id]; ok {
		return b
	}
	for _, action := range shortcutActions {
		if action.id == id {
			return action.binding
		}
	}
	return keyBinding{}
}

func (s settings) globalShortcut(id string) keyBinding {
	return s.GlobalShortcuts[id]
}

// accelerator 同时用于菜单和设置显示，保证修改后显示与行为一致。
func (b keyBinding) accelerator() string {
	if b.Key == "" {
		return ""
	}
	var parts []string
	if b.Mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if b.Mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if b.Mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if b.Mods&ui.Super != 0 {
		name := "Super"
		if runtime.GOOS == "darwin" {
			name = "Cmd"
		}
		parts = append(parts, name)
	}
	return strings.Join(append(parts, b.Key), "+")
}

func (a *app) shortcutRun(id string) {
	if a.shortcutRecording() {
		return
	}
	switch id {
	case "play":
		a.pl.TogglePlay()
	case "next":
		a.pl.Next()
	case "previous":
		a.pl.Prev()
	case "like":
		a.likeCurrent()
	case "volumeUp":
		a.setVolume(a.volume + 0.05)
	case "volumeDown":
		a.setVolume(a.volume - 0.05)
	case "mute":
		a.toggleMute()
	case "shuffle":
		a.pl.ToggleShuffle()
	case "repeat":
		a.pl.CycleRepeat()
	case "nowPlaying":
		a.nowPlaying = !a.nowPlaying && a.pl.Current() != nil
	case "search":
		a.nowPlaying = false
		a.searchBox.Focus()
	case "back":
		a.back()
	case "forward":
		a.goForward()
	case "settings":
		if a.settingsOpen {
			a.closeSettings()
		} else {
			a.openSettings()
		}
	}
}

// validateBinding 避开文本编辑、窗口控制、输入法切换和系统保留按键。
// 全局快捷键还要避免没有修饰键的普通按键，因为它们会抢走整个桌面的输入。
func (a *app) validateBinding(b keyBinding, global bool) string {
	if b.Key == "" {
		return ""
	}
	key, ok := shortcutKeys[b.Key]
	if !ok || b.Mods & ^(ui.Ctrl|ui.Alt|ui.Shift|ui.Super) != 0 {
		return T("This key combination is not supported")
	}
	mod := b.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
	space := !global && b.Mods == 0 && key == ui.KeySpace
	fn := key >= ui.KeyF1 && key <= ui.KeyF12
	if !mod && !space && !fn {
		return T("Use Ctrl, Alt or Command with a key, or use a function key")
	}
	if b.Mods == ui.Ctrl && key == ui.KeySpace {
		return T("Reserved by the system input method")
	}
	if b.Mods == ui.Alt && (key == ui.KeyF4 || key == ui.KeySpace || key == ui.KeyF10) ||
		b.Mods == ui.Ctrl|ui.Alt && key >= ui.KeyF1 && key <= ui.KeyF12 ||
		shortcutPlatform != "darwin" && (b.Mods&ui.Super != 0 || b.Mods == ui.Ctrl && (key == ui.KeyF4 || key == ui.KeyY)) {
		return T("This shortcut is reserved")
	}
	if (key == ui.KeyF12 || key == ui.KeyF10) && b.Mods == 0 || key == ui.KeyF10 && b.Mods == ui.Shift ||
		key == ui.KeyI && (b.Mods == ui.Ctrl|ui.Shift || b.Mods == ui.Super|ui.Alt) {
		return T("This shortcut is reserved")
	}
	if b.Mods == ui.Cmd || b.Mods == ui.Cmd|ui.Shift {
		if strings.Contains("ACVXZQWHMN0123456789", b.Key) && len(b.Key) == 1 {
			return T("This shortcut is reserved")
		}
	}
	return ""
}

// validateShortcut 同时避免与全局快捷键和桌面歌词解锁键冲突：
// 全局注册后系统会先截获按键，应用内再绑定同一个键就不会再触发。
func (a *app) validateShortcut(id string, b keyBinding) string {
	if b.Key == "" {
		return ""
	}
	if msg := a.validateBinding(b, false); msg != "" {
		return msg
	}
	if desktopLyricsAvailable() && b == desktopLyricsUnlockBinding {
		return T("Reserved for unlocking Desktop Lyrics")
	}
	for _, action := range shortcutActions {
		if action.id != id && a.settings.shortcut(action.id) == b {
			return Tf("Already used by %s", T(action.label))
		}
	}
	for _, action := range globalShortcutActions {
		if a.settings.globalShortcut(action.id) == b {
			return Tf("Already used by the global shortcut for %s", T(action.label))
		}
	}
	return ""
}

func (a *app) appShortcutConflict(b keyBinding) string {
	for _, action := range shortcutActions {
		if a.settings.shortcut(action.id) == b {
			return Tf("Already used by %s", T(action.label))
		}
	}
	return ""
}

func (a *app) validateGlobalShortcut(id string, b keyBinding) string {
	if b.Key == "" {
		return ""
	}
	if msg := a.validateBinding(b, true); msg != "" {
		return msg
	}
	if desktopLyricsAvailable() && b == desktopLyricsUnlockBinding {
		return T("Reserved for unlocking Desktop Lyrics")
	}
	for _, action := range globalShortcutActions {
		if action.id != id && a.settings.globalShortcut(action.id) == b {
			return Tf("Already used by the global shortcut for %s", T(action.label))
		}
	}
	return a.appShortcutConflict(b)
}

func (a *app) shortcutRecording() bool {
	return a.shortcutEditing != "" || a.globalShortcutEditing != ""
}

// beginShortcutRecording 开始录入并临时暂停已注册的全局热键和菜单加速键，
// 防止按下已有组合键时被系统或菜单截走而看不到冲突提示。
func (a *app) beginShortcutRecording(id string, global bool) {
	a.shortcutEditing, a.globalShortcutEditing = "", ""
	a.shortcutError, a.globalShortcutError = "", ""
	if global {
		a.globalShortcutEditing = id
	} else {
		a.shortcutEditing = id
	}
	if !a.globalShortcutsSuspended {
		a.stopGlobalShortcuts()
		a.globalShortcutsSuspended = true
	}
	if a.desktop.unlockHotkey && !a.desktopUnlockSuspended {
		a.releaseDesktopLyricsUnlock()
		a.desktopUnlockSuspended = true
	}
	a.refreshShortcutMenu()
}

// clearRecordingShortcut 清除当前正在录入的快捷键绑定，供按钮失焦时的窗口级兜底调用。
func (a *app) clearRecordingShortcut() {
	switch {
	case a.shortcutEditing != "":
		a.saveShortcut(a.shortcutEditing, keyBinding{})
	case a.globalShortcutEditing != "":
		a.saveGlobalShortcut(a.globalShortcutEditing, keyBinding{})
	}
}

// cancelShortcutRecordingOnBlur 在设置窗口失焦时退出录入（如按键触发了其他应用的快捷键并切走焦点），
// 避免返回窗口后陷入无焦点的假录入状态，也避免全局热键长期处于暂停态。
func (a *app) cancelShortcutRecordingOnBlur() {
	if !a.shortcutRecording() {
		return
	}
	a.endShortcutRecording(true)
	a.showSettingsToast(T("Recording stopped because another window took focus"), false)
	a.redraw()
}

// endShortcutRecording 结束录入并恢复被暂停的全局热键与菜单加速键。
func (a *app) endShortcutRecording(clearErrors bool) {
	wasRecording := a.shortcutRecording()
	a.shortcutEditing, a.globalShortcutEditing = "", ""
	if clearErrors {
		a.shortcutError, a.globalShortcutError = "", ""
	}
	if a.desktopUnlockSuspended {
		a.desktopUnlockSuspended = false
		if a.settings.DesktopLyrics && a.settings.DesktopLyricsLocked {
			a.registerDesktopLyricsUnlock()
		}
	}
	if a.globalShortcutsSuspended {
		a.globalShortcutsSuspended = false
		if msg := a.applyGlobalShortcuts(); msg != "" && a.globalShortcutError == "" {
			a.showSettingsToast(msg, true)
		}
	}
	if wasRecording {
		a.refreshShortcutMenu()
	}
}

// formatGlobalShortcutError 将底层注册错误转成可理解的原因，区分被占用、会话不支持和不支持的按键。
func formatGlobalShortcutError(acc string, err error) string {
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "unsupported key"), strings.Contains(low, "cannot be used in a global shortcut"):
		return Tf("%s is not supported as a global shortcut", acc)
	case strings.Contains(low, "hot key is already registered"),
		strings.Contains(low, "already registered"),
		strings.Contains(low, "1409"),
		strings.Contains(low, "taken"),
		strings.Contains(low, "in use"),
		strings.Contains(low, "occupied"),
		strings.Contains(low, "exists"):
		return Tf("%s is already used by the system or another app", acc)
	case strings.Contains(low, "unsupported"),
		strings.Contains(low, "portal"),
		strings.Contains(low, "x11 session"):
		return T("Global shortcuts are not supported in this desktop session")
	default:
		return Tf("Could not register %s: %s", acc, err.Error())
	}
}

// saveShortcut 写盘失败时恢复内存中的设置，让界面与实际保存的值一致。
func (a *app) saveShortcut(id string, b keyBinding) bool {
	if msg := a.validateShortcut(id, b); msg != "" {
		a.shortcutError = msg
		a.showSettingsToast(msg, true)
		return false
	}
	before := a.settings.Shortcuts
	a.settings.Shortcuts = maps.Clone(before)
	if a.settings.Shortcuts == nil {
		a.settings.Shortcuts = map[string]keyBinding{}
	}
	a.settings.Shortcuts[id] = b
	if err := a.settings.save(); err != nil {
		a.settings.Shortcuts = before
		msg := Tf("Could not save shortcuts: %s", err.Error())
		a.shortcutError = msg
		a.showSettingsToast(msg, true)
		return false
	}
	a.endShortcutRecording(true)
	a.refreshShortcutMenu()
	return true
}

// applyGlobalShortcuts 重新注册当前设置中的全局快捷键，去重并记录每项的失败原因。
func (a *app) applyGlobalShortcuts() string {
	a.stopGlobalShortcuts()
	a.globalShortcutFailed = nil
	var failed []string
	recordFail := func(id, msg string) {
		if a.globalShortcutFailed == nil {
			a.globalShortcutFailed = map[string]string{}
		}
		a.globalShortcutFailed[id] = msg
		failed = append(failed, msg)
	}
	seen := map[string]string{}
	for _, action := range globalShortcutActions {
		b := a.settings.globalShortcut(action.id)
		if b.Key == "" {
			continue
		}
		acc := b.accelerator()
		if prev, dup := seen[acc]; dup {
			recordFail(action.id, Tf("Already used by the global shortcut for %s", T(prev)))
			continue
		}
		if msg := a.validateBinding(b, true); msg != "" {
			recordFail(action.id, msg)
			continue
		}
		if desktopLyricsAvailable() && b == desktopLyricsUnlockBinding {
			recordFail(action.id, T("Reserved for unlocking Desktop Lyrics"))
			continue
		}
		if msg := a.appShortcutConflict(b); msg != "" {
			recordFail(action.id, msg)
			continue
		}
		seen[acc] = action.label
		id := action.id
		if err := registerGlobalShortcut(acc, func() { a.globalShortcutRun(id) }); err != nil {
			recordFail(action.id, formatGlobalShortcutError(acc, err))
			continue
		}
		a.registeredGlobalShortcuts = append(a.registeredGlobalShortcuts, acc)
	}
	return strings.Join(failed, " ")
}

// stopGlobalShortcuts 释放已注册的全局快捷键。
func (a *app) stopGlobalShortcuts() {
	for _, acc := range a.registeredGlobalShortcuts {
		unregisterGlobalShortcut(acc)
	}
	a.registeredGlobalShortcuts = nil
}

func (a *app) globalShortcutRun(id string) {
	switch id {
	case "play":
		a.pl.TogglePlay()
	case "next":
		a.pl.Next()
	case "previous":
		a.pl.Prev()
	case "like":
		a.likeCurrent()
	case "volumeUp":
		a.setVolume(a.volume + 0.05)
	case "volumeDown":
		a.setVolume(a.volume - 0.05)
	case "mute":
		a.toggleMute()
	case "shuffle":
		a.pl.ToggleShuffle()
	case "repeat":
		a.pl.CycleRepeat()
	}
	a.redraw()
}

// saveGlobalShortcut 先保存再注册；注册被系统拒绝时恢复原绑定，避免设置显示
// 已生效但按键实际没有反应。
func (a *app) saveGlobalShortcut(id string, b keyBinding) bool {
	if msg := a.validateGlobalShortcut(id, b); msg != "" {
		a.globalShortcutError = msg
		a.showSettingsToast(msg, true)
		return false
	}
	before := a.settings.GlobalShortcuts
	a.settings.GlobalShortcuts = maps.Clone(before)
	if a.settings.GlobalShortcuts == nil {
		a.settings.GlobalShortcuts = map[string]keyBinding{}
	}
	if b.Key == "" {
		delete(a.settings.GlobalShortcuts, id)
	} else {
		a.settings.GlobalShortcuts[id] = b
	}
	if err := a.settings.save(); err != nil {
		a.settings.GlobalShortcuts = before
		msg := Tf("Could not save global shortcuts: %s", err.Error())
		a.globalShortcutError = msg
		a.showSettingsToast(msg, true)
		return false
	}
	suspended := a.globalShortcutsSuspended
	if msg := a.applyGlobalShortcuts(); msg != "" {
		a.settingsShortcutTab = 1
		a.settingsShortcutSeen = true
		a.settings.GlobalShortcuts = before
		a.settings.save()
		if suspended {
			a.stopGlobalShortcuts()
			a.globalShortcutFailed = nil
		} else {
			a.applyGlobalShortcuts()
		}
		a.globalShortcutError = msg
		a.showSettingsToast(msg, true)
		return false
	}
	a.globalShortcutsSuspended = false
	a.endShortcutRecording(true)
	a.redraw()
	return true
}

// restoreDefaultShortcuts 恢复默认应用内快捷键，先检查是否与已有全局快捷键冲突。
func (a *app) restoreDefaultShortcuts() bool {
	for _, action := range shortcutActions {
		if action.binding.Key == "" {
			continue
		}
		for _, g := range globalShortcutActions {
			if a.settings.globalShortcut(g.id) == action.binding {
				msg := Tf("Default shortcut for %s (%s) conflicts with global shortcut for %s",
					T(action.label), action.binding.accelerator(), T(g.label))
				a.shortcutError = msg
				a.showSettingsToast(msg, true)
				return false
			}
		}
	}
	before := a.settings.Shortcuts
	a.settings.Shortcuts = nil
	if err := a.settings.save(); err != nil {
		a.settings.Shortcuts = before
		msg := Tf("Could not save shortcuts: %s", err.Error())
		a.shortcutError = msg
		a.showSettingsToast(msg, true)
		return false
	}
	a.endShortcutRecording(true)
	a.refreshShortcutMenu()
	return true
}

// retryGlobalShortcuts 重新向系统注册全局快捷键，并在设置窗内给出即时反馈。
func (a *app) retryGlobalShortcuts() {
	a.endShortcutRecording(true)
	if msg := a.applyGlobalShortcuts(); msg != "" {
		a.showSettingsToast(msg, true)
	} else {
		a.showSettingsToast(T("Global shortcuts are active again"), false)
	}
	a.redraw()
}

// clearGlobalShortcuts 清除全部全局快捷键并注销系统热键。
func (a *app) clearGlobalShortcuts() {
	before := a.settings.GlobalShortcuts
	a.settings.GlobalShortcuts = nil
	if err := a.settings.save(); err != nil {
		a.settings.GlobalShortcuts = before
		msg := Tf("Could not save global shortcuts: %s", err.Error())
		a.globalShortcutError = msg
		a.showSettingsToast(msg, true)
		return
	}
	a.globalShortcutsSuspended = false
	if msg := a.applyGlobalShortcuts(); msg != "" {
		a.showSettingsToast(msg, true)
	} else {
		a.endShortcutRecording(true)
		a.redraw()
	}
}

func isModifierCode(code ui.KeyCode) bool {
	switch code {
	case ui.CodeControlLeft, ui.CodeControlRight,
		ui.CodeShiftLeft, ui.CodeShiftRight,
		ui.CodeAltLeft, ui.CodeAltRight,
		ui.CodeSuperLeft, ui.CodeSuperRight:
		return true
	}
	return false
}

func (a *app) refreshShortcutMenu() {
	if a.win != nil {
		a.setMenu()
	}
	a.redraw()
}
