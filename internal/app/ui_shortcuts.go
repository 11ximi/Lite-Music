package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// shortcutSettings 用页内标签在应用内与全局快捷键之间切换，避免全局分组被
// 十几行应用内快捷键推到最小窗口的首屏之外。搜索时仍同时列出两组结果。
func (a *app) shortcutSettings(c *ui.Context, p palette, block settingsBlock, query string) {
	if query == "" {
		tab := a.settingsShortcutTab
		title := T("App Shortcuts")
		var items []shortcutAction
		var texts []string
		if tab == 0 {
			items = shortcutActions
			texts = append(texts, title, T("Restore Defaults"))
			for _, action := range items {
				texts = append(texts, T(action.label))
			}
		} else {
			title = T("Global Shortcuts")
			items = globalShortcutActions
			texts = append(texts, title)
			for _, action := range items {
				texts = append(texts, T(action.label), a.globalShortcutFailed[action.id])
			}
		}
		block(strings.Join(texts, " "), func() {
			a.shortcutCard(c, p, items, tab == 1)
		})
		return
	}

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
				a.shortcutCard(c, p, appItems, false)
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
					a.globalShortcutActions(c)
				})
				a.shortcutCard(c, p, globalItems, true)
			})
		})
	}
}

// shortcutTabBar 在一行内放置应用内/全局标签和当前分组的操作。
func (a *app) shortcutTabBar(c *ui.Context, p palette, tab int) {
	ui.Row(c).Key("shortcut-tabs-row").Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Key("shortcut-tabs").Height(28).Padding(2).Gap(2).Radius(8).
			Background(p.hover).Border(1, p.hairline).Children(func() {
			for i, text := range []string{T("App"), T("Global")} {
				label := T("App Shortcuts")
				if i == 1 {
					label = T("Global Shortcuts")
				}
				b := ui.ButtonBase(c.Key(i)).Height(24).PaddingX(10).Radius(6).
					Gap(6).AlignItems(ui.Center).Label(label)
				color := p.muted
				if i == tab {
					b.Background(p.press)
					color = p.accent
				}
				b.Children(func() {
					ui.Text(c, text).FontSize(13).FontWeight(500).TextColor(color).SingleLine()
					if i == 1 && a.globalShortcutProblem() {
						ui.Box(c).Size(6, 6).Radius(3).Background(p.accent)
					}
				})
				if b.Clicked() && i != tab {
					a.endShortcutRecording(true)
					a.settingsShortcutTab = i
				}
			}
		})
		ui.Box(c).Grow(1)
		if tab == 0 {
			if ui.Button(c.Key("restore-shortcuts"), T("Restore Defaults")).
				Label(T("Restore default shortcuts")).FontSize(12).Clicked() {
				a.restoreDefaultShortcuts()
			}
			return
		}
		a.globalShortcutActions(c)
	})
}

// globalShortcutProblem 报告全局分组是否有需要用户处理的错误。
func (a *app) globalShortcutProblem() bool {
	return len(a.globalShortcutFailed) > 0 || a.globalShortcutError != ""
}

// globalShortcutActions 只在需要时提供重试与清除，健康态保持安静。
func (a *app) globalShortcutActions(c *ui.Context) {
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
}

// shortcutCard 绘制一组快捷键行。
func (a *app) shortcutCard(c *ui.Context, p palette, items []shortcutAction, global bool) {
	key := "app-shortcuts-card"
	if global {
		key = "global-shortcuts-card"
	}
	ui.Column(c.Key(key)).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(func() {
		for _, action := range items {
			editing := a.shortcutEditing == action.id
			hint, errMsg := "", ""
			if global {
				editing = a.globalShortcutEditing == action.id
			}
			if editing {
				if global && a.globalShortcutError != "" {
					errMsg = a.globalShortcutError
				} else if !global && a.shortcutError != "" {
					errMsg = a.shortcutError
				} else {
					hint = T("Press Escape to cancel, Backspace to clear")
				}
			} else if global {
				errMsg = a.globalShortcutFailed[action.id]
			}
			shortcutRowView(c, p, T(action.label), hint, errMsg, func() {
				record := a.settings.shortcut
				keyName := action.id
				if global {
					record = a.settings.globalShortcut
					keyName = "global:" + action.id
				}
				b := record(action.id)
				label := b.accelerator()
				if label == "" {
					label = T("Not assigned")
				}
				if editing {
					label = T("Press keys…")
				}
				change := Tf("Change shortcut for %s", T(action.label))
				if global {
					change = Tf("Change global shortcut for %s", T(action.label))
				}
				button := ui.Button(c.Key(keyName), label).Label(change).MinWidth(120).MaxWidth(170).Shrink(1)
				if editing {
					button.Border(1, p.accent).TextColor(p.accent).Focus(ui.FocusOptions{PreventScroll: true}).HandleInput(func(ev ui.InputEvent) bool {
						return a.handleShortcutKey(ev, action.id, global)
					})
				}
				if button.Clicked() {
					if editing {
						a.endShortcutRecording(true)
					} else {
						a.beginShortcutRecording(action.id, global)
					}
				}
			})
		}
	})
}

// shortcutRowView 在当前行就地展示录入提示或高对比错误，不产生顶部插框跳动。
func shortcutRowView(c *ui.Context, p palette, label, hint, errMsg string, control func()) {
	ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, label).FontSize(13.5).FontWeight(500)
			if hint != "" || errMsg != "" {
				// 开始录入时预留三行反馈槽，校验失败时不再挤动后续控件。
				ui.Box(c).MinHeight(51).Children(func() {
					if errMsg != "" {
						notice(c, p, errMsg)
					} else {
						ui.Text(c, hint).FontSize(12).TextColor(p.muted).LineHeight(1.4)
					}
				})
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
