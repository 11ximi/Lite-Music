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

// 注册入口可由测试替换，避免占用真实系统按键。
var (
	registerGlobalShortcut   = mygo.GlobalShortcut.Register
	unregisterGlobalShortcut = mygo.GlobalShortcut.Unregister
)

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

func (a *app) shortcutRun(id string, c *ui.Context) {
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
		a.searchBox.Focus(c)
	case "back":
		a.back()
	case "forward":
		a.goForward()
	case "settings":
		a.openSettings()
	}
}

// validateBinding 避开文本编辑、窗口控制和固定的导航按键。全局快捷键还要避免
// 没有修饰键的普通按键，因为它们会抢走整个桌面的输入。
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
	if b.Mods == ui.Alt && (key == ui.KeyF4 || key == ui.KeySpace) ||
		b.Mods == ui.Ctrl|ui.Alt && key >= ui.KeyF1 && key <= ui.KeyF12 ||
		runtime.GOOS != "darwin" && b.Mods&ui.Super != 0 {
		return T("This shortcut is reserved")
	}
	if key == ui.KeyF12 && b.Mods == 0 || key == ui.KeyF10 && b.Mods == ui.Shift ||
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

// validateShortcut 同时避免与全局快捷键冲突：全局注册后系统会先截获按键，
// 应用内再绑定同一个键就不会再触发。
func (a *app) validateShortcut(id string, b keyBinding) string {
	if b.Key == "" {
		return ""
	}
	if msg := a.validateBinding(b, false); msg != "" {
		return msg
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

func (a *app) validateGlobalShortcut(id string, b keyBinding) string {
	if b.Key == "" {
		return ""
	}
	if msg := a.validateBinding(b, true); msg != "" {
		return msg
	}
	for _, action := range globalShortcutActions {
		if action.id != id && a.settings.globalShortcut(action.id) == b {
			return Tf("Already used by the global shortcut for %s", T(action.label))
		}
	}
	for _, action := range shortcutActions {
		if a.settings.shortcut(action.id) == b {
			return Tf("Already used by %s", T(action.label))
		}
	}
	return ""
}

// saveShortcut 写盘失败时恢复内存中的设置，让界面与实际保存的值一致。
func (a *app) saveShortcut(id string, b keyBinding) bool {
	if msg := a.validateShortcut(id, b); msg != "" {
		a.shortcutError = msg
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
		a.shortcutError = Tf("Could not save shortcuts: %s", err.Error())
		return false
	}
	a.shortcutEditing, a.shortcutError = "", ""
	a.refreshShortcutMenu()
	return true
}

// applyGlobalShortcuts 重新注册当前设置中的全局快捷键，返回注册失败的说明。
// 注册失败通常意味着这个组合键已被其他应用占用。
func (a *app) applyGlobalShortcuts() string {
	a.stopGlobalShortcuts()
	var failed []string
	for _, action := range globalShortcutActions {
		b := a.settings.globalShortcut(action.id)
		if b.Key == "" {
			continue
		}
		acc := b.accelerator()
		id := action.id
		if err := registerGlobalShortcut(acc, func() { a.globalShortcutRun(id) }); err != nil {
			failed = append(failed, Tf("Could not register %s: %s", acc, err.Error()))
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
		a.globalShortcutError = Tf("Could not save global shortcuts: %s", err.Error())
		return false
	}
	if msg := a.applyGlobalShortcuts(); msg != "" {
		a.settings.GlobalShortcuts = before
		a.settings.save()
		a.applyGlobalShortcuts()
		a.globalShortcutError = msg
		return false
	}
	a.globalShortcutEditing, a.globalShortcutError = "", ""
	a.redraw()
	return true
}

func (a *app) refreshShortcutMenu() {
	if a.win != nil {
		a.setMenu()
	}
	a.redraw()
}
