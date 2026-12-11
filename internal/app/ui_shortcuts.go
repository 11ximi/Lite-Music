package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) shortcutSettings(c *ui.Context, p palette, block settingsBlock, query string) {
	all := query == "" || settingsMatch(query, T("Keyboard Shortcuts"))
	appTitle := T("App Shortcuts")
	globalTitle := T("Global Shortcuts")

	appAll := all || settingsMatch(query, appTitle)
	var appItems []shortcutAction
	var appTexts []string
	appTexts = append(appTexts, appTitle, T("Restore Defaults"))
	for _, action := range shortcutActions {
		name := T(action.label)
		appTexts = append(appTexts, name)
		if appAll || settingsMatch(query, name) {
			appItems = append(appItems, action)
		}
	}
	if len(appItems) > 0 {
		block(strings.Join(appTexts, " "), func() {
			ui.Column(c.Key("app-shortcuts-group")).Gap(6).Children(func() {
				ui.Row(c).Padding(0, 4).Gap(8).AlignItems(ui.Center).MinHeight(24).Children(func() {
					ui.Text(c, appTitle).FontSize(12).FontWeight(600).TextColor(p.muted).Grow(1).MinWidth(0)
					if ui.Button(c.Key("restore-shortcuts"), T("Restore Defaults")).
						Label(T("Restore default shortcuts")).FontSize(12).Clicked() {
						a.restoreDefaultShortcuts()
					}
				})
				ui.Column(c.Key("app-shortcuts-card")).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(func() {
					for _, action := range appItems {
						editing := a.shortcutEditing == action.id
						hint, errMsg := "", ""
						if editing {
							if a.shortcutError != "" {
								errMsg = a.shortcutError
							} else {
								hint = T("Press Escape to cancel, Backspace to clear")
							}
						}
						shortcutRowView(c, p, T(action.label), hint, errMsg, func() {
							b := a.settings.shortcut(action.id)
							label := b.accelerator()
							if label == "" {
								label = T("Not assigned")
							}
							if editing {
								label = T("Press keys…")
							}
							button := ui.Button(c.Key(action.id), label).
								Label(Tf("Change shortcut for %s", T(action.label))).Width(170)
							if editing {
								button.Border(1, p.accent).TextColor(p.accent).Focus(ui.FocusOptions{PreventScroll: true}).HandleInput(func(ev ui.InputEvent) bool {
									return a.handleShortcutKey(ev, action.id, false)
								})
							}
							if button.Clicked() {
								if editing {
									a.endShortcutRecording(true)
								} else {
									a.beginShortcutRecording(action.id, false)
								}
							}
						})
					}
				})
			})
		})
	}

	globalAll := all || settingsMatch(query, globalTitle)
	var globalItems []shortcutAction
	var globalTexts []string
	globalTexts = append(globalTexts, globalTitle)
	for _, action := range globalShortcutActions {
		name := T(action.label)
		globalTexts = append(globalTexts, name, a.globalShortcutFailed[action.id])
		if globalAll || settingsMatch(query, name, a.globalShortcutFailed[action.id]) {
			globalItems = append(globalItems, action)
		}
	}
	if len(globalItems) > 0 {
		block(strings.Join(globalTexts, " "), func() {
			ui.Column(c.Key("global-shortcuts-group")).Margin(8, 0, 0, 0).Gap(6).Children(func() {
				ui.Row(c).Padding(0, 4).Gap(8).AlignItems(ui.Center).MinHeight(24).Children(func() {
					ui.Text(c, globalTitle).FontSize(12).FontWeight(600).TextColor(p.muted).Grow(1).MinWidth(0)
					if len(a.globalShortcutFailed) > 0 {
						if ui.Button(c.Key("retry-global-shortcuts"), T("Retry")).
							Label(T("Retry global shortcuts")).FontSize(12).Clicked() {
							a.retryGlobalShortcuts()
						}
					}
					if len(a.settings.GlobalShortcuts) > 0 {
						if ui.Button(c.Key("clear-global-shortcuts"), T("Clear All")).
							Label(T("Remove all global shortcuts")).FontSize(12).Clicked() {
							a.clearGlobalShortcuts()
						}
					}
				})
				ui.Column(c.Key("global-shortcuts-card")).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(func() {
					for _, action := range globalItems {
						editing := a.globalShortcutEditing == action.id
						hint, errMsg := "", ""
						if editing {
							if a.globalShortcutError != "" {
								errMsg = a.globalShortcutError
							} else {
								hint = T("Press Escape to cancel, Backspace to clear")
							}
						} else if msg := a.globalShortcutFailed[action.id]; msg != "" {
							errMsg = msg
						}
						shortcutRowView(c, p, T(action.label), hint, errMsg, func() {
							b := a.settings.globalShortcut(action.id)
							label := b.accelerator()
							if label == "" {
								label = T("Not assigned")
							}
							if editing {
								label = T("Press keys…")
							}
							button := ui.Button(c.Key("global:"+action.id), label).
								Label(Tf("Change global shortcut for %s", T(action.label))).Width(170)
							if editing {
								button.Border(1, p.accent).TextColor(p.accent).Focus(ui.FocusOptions{PreventScroll: true}).HandleInput(func(ev ui.InputEvent) bool {
									return a.handleShortcutKey(ev, action.id, true)
								})
							}
							if button.Clicked() {
								if editing {
									a.endShortcutRecording(true)
								} else {
									a.beginShortcutRecording(action.id, true)
								}
							}
						})
					}
				})
			})
		})
	}
}

// shortcutRowView 在当前行就地展示录入提示或高对比错误，不产生顶部插框跳动。
func shortcutRowView(c *ui.Context, p palette, label, hint, errMsg string, control func()) {
	ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, label).FontSize(13.5).FontWeight(500)
			switch {
			case errMsg != "":
				notice(c, p, errMsg)
			case hint != "":
				ui.Text(c, hint).FontSize(12).TextColor(p.muted).LineHeight(1.4)
			}
		})
		control()
	})
}

// handleShortcutKey 处理录入快捷键时的按键事件，区分修饰键、非拉丁布局物理键与输入法拦截。
func (a *app) handleShortcutKey(ev ui.InputEvent, id string, global bool) bool {
	setErr := func(msg string) {
		a.showSettingsToast(msg, true)
		if global {
			a.globalShortcutError = msg
		} else {
			a.shortcutError = msg
		}
	}
	save := func(b keyBinding) {
		if global {
			a.saveGlobalShortcut(id, b)
		} else {
			a.saveShortcut(id, b)
		}
	}
	if ev.Kind == ui.InputCompose {
		setErr(T("Switch to English input to record a shortcut"))
		return true
	}
	if ev.Kind == ui.InputText || ev.Kind == ui.InputKeyUp {
		return true
	}
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	if ev.Repeat {
		return true
	}
	key := ev.Key
	if key == ui.KeyUnknown {
		if ev.PhysicalKey != ui.KeyUnknown && ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
			key = ev.PhysicalKey
		} else if isModifierCode(ev.Code) {
			return true
		} else if ev.Code == ui.CodeUnknown {
			setErr(T("Key was intercepted by the input method or system"))
			return true
		} else {
			setErr(T("This key combination is not supported"))
			return true
		}
	}
	if ev.Mods == 0 {
		switch key {
		case ui.KeyEscape:
			a.endShortcutRecording(true)
			return true
		case ui.KeyBackspace, ui.KeyDelete:
			save(keyBinding{})
			return true
		}
	}
	for name, k := range shortcutKeys {
		if k == key {
			save(keyBinding{name, ev.Mods})
			return true
		}
	}
	setErr(T("This key combination is not supported"))
	return true
}
