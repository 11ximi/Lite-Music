package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// shortcutsStateKey 返回影响快捷键设置页显示的状态快照，避免无关的播放状态变更重建录入按钮。
func (a *app) shortcutsStateKey() string {
	var b strings.Builder
	b.WriteString(a.shortcutEditing)
	b.WriteByte(0)
	b.WriteString(a.globalShortcutEditing)
	b.WriteByte(0)
	b.WriteString(a.shortcutError)
	b.WriteByte(0)
	b.WriteString(a.globalShortcutError)
	b.WriteByte(0)
	for _, act := range shortcutActions {
		kb := a.settings.shortcut(act.id)
		b.WriteString(kb.Key)
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(int(kb.Mods)))
		b.WriteByte(';')
	}
	b.WriteByte(0)
	for _, act := range globalShortcutActions {
		kb := a.settings.globalShortcut(act.id)
		b.WriteString(kb.Key)
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(int(kb.Mods)))
		b.WriteByte(':')
		b.WriteString(a.globalShortcutFailed[act.id])
		b.WriteByte(';')
	}
	return b.String()
}

// shortcutSettings 用页内标签在应用内与全局快捷键之间切换，避免全局分组被
// 十几行应用内快捷键推到最小窗口的首屏之外。搜索时仍同时列出两组结果。
func (a *app) shortcutSettings(p palette, block settingsBlock, query string) {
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
			a.shortcutCard(p, items, tab == 1)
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
			ui.Column().Key("app-shortcuts-group").Style(s.Gap(6)).Children(func() {
				ui.Row().Style(s.Padding(0, 4), s.Gap(8), s.Align(s.Center), s.MinHeight(24)).Children(func() {
					ui.Text(appTitle).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.Grow(1), s.MinWidth(0))
					ui.Button(T("Restore Defaults")).Key("restore-shortcuts").
						Label(T("Restore default shortcuts")).Style(s.FontSize(12)).OnClick(func() {
						a.restoreDefaultShortcuts()
						a.modelChanged()
					})
				})
				a.shortcutCard(p, appItems, false)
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
			ui.Column().Key("global-shortcuts-group").Style(s.Margin(8, 0, 0, 0), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Padding(0, 4), s.Gap(8), s.Align(s.Center), s.MinHeight(24)).Children(func() {
					ui.Text(globalTitle).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted), s.Grow(1), s.MinWidth(0))
					a.globalShortcutActions()
				})
				a.shortcutCard(p, globalItems, true)
			})
		})
	}
}

// shortcutTabBar 在一行内放置应用内/全局标签和当前分组的操作。
func (a *app) shortcutTabBar(p palette, tab int) {
	ui.Row().Key("shortcut-tabs-row").Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Row().Key("shortcut-tabs").Style(s.Height(28), s.Padding(2), s.Gap(2), s.Radius(8), s.Background(p.hover), s.BorderWidth(1), s.BorderColor(p.hairline)).Children(func() {
			for i, text := range []string{T("App"), T("Global")} {
				idx := i
				label := T("App Shortcuts")
				if idx == 1 {
					label = T("Global Shortcuts")
				}
				attrs := []s.Attr{s.Height(24), s.Padding(0, 10, 0, 10), s.Radius(6), s.Gap(6), s.Align(s.Center)}
				color := p.muted
				if idx == tab {
					attrs = append(attrs, s.Background(p.press))
					color = p.accent
				}
				b := ui.ButtonBase().Key(idx).Style(attrs...).Label(label)
				b.Children(func() {
					ui.Text(text).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(color), s.SingleLine(true))
					if idx == 1 && a.globalShortcutProblem() {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent))
					}
				})
				b.OnClick(func() {
					if idx != tab {
						a.endShortcutRecording(true)
						a.settingsShortcutTab = idx
						a.modelChanged()
					}
				})
			}
		})
		ui.Box().Style(s.Grow(1))
		if tab == 0 {
			ui.Button(T("Restore Defaults")).Key("restore-shortcuts").
				Label(T("Restore default shortcuts")).Style(s.FontSize(12)).OnClick(func() {
				a.restoreDefaultShortcuts()
				a.modelChanged()
			})
			return
		}
		a.globalShortcutActions()
	})
}

// globalShortcutProblem 报告全局分组是否有需要用户处理的错误。
func (a *app) globalShortcutProblem() bool {
	return len(a.globalShortcutFailed) > 0 || a.globalShortcutError != ""
}

// globalShortcutActions 只在需要时提供重试与清除，健康态保持安静。
func (a *app) globalShortcutActions() {
	if len(a.globalShortcutFailed) > 0 {
		ui.Button(T("Retry")).Key("retry-global-shortcuts").
			Label(T("Retry global shortcuts")).Style(s.FontSize(12)).OnClick(func() {
			a.retryGlobalShortcuts()
			a.modelChanged()
		})
	}
	if len(a.settings.GlobalShortcuts) > 0 {
		ui.Button(T("Clear All")).Key("clear-global-shortcuts").
			Label(T("Remove all global shortcuts")).Style(s.FontSize(12)).OnClick(func() {
			a.clearGlobalShortcuts()
			a.modelChanged()
		})
	}
}

// shortcutCard 绘制一组快捷键行。
func (a *app) shortcutCard(p palette, items []shortcutAction, global bool) {
	key := "app-shortcuts-card"
	if global {
		key = "global-shortcuts-card"
	}
	ui.Column().Key(key).Style(s.Radius(12), s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline)).Dividers(s.Rule{Width: 1, Color: p.hairline}).Children(func() {
		for _, action := range items {
			action := action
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
			shortcutRowView(p, T(action.label), hint, errMsg, func() {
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
				attrs := []s.Attr{s.MinWidth(120), s.MaxWidth(170), s.Shrink(1)}
				if editing {
					attrs = append(attrs, s.BorderWidth(1), s.BorderColor(p.accent), s.TextColor(p.accent))
				}
				button := ui.Button(label).Key(keyName).Label(change).Style(attrs...)
				if editing {
					button.AutoFocus(ui.FocusOptions{PreventScroll: true}).
						OnKey(func(ev ui.KeyEvent) bool {
							return a.handleShortcutKey(ui.InputEvent{
								Kind:     ui.InputKeyDown,
								Key:      ev.Key,
								Physical: ev.Physical,
								Code:     ev.Code,
								Mods:     ev.Mods,
								Repeat:   ev.Repeat,
							}, action.id, global)
						}).
						OnKeyUp(func(ui.KeyEvent) bool {
							return true
						}).
						ObserveInput(func(ev ui.InputEvent) {
							if ev.Kind == ui.InputCompose {
								a.handleShortcutKey(ev, action.id, global)
							}
						})
				}
				button.OnClick(func() {
					if editing {
						a.endShortcutRecording(true)
					} else {
						a.beginShortcutRecording(action.id, global)
					}
					a.modelChanged()
				})
			})
		}
	})
}

// shortcutRowView 在当前行就地展示录入提示或高对比错误，不产生顶部插框跳动。
func shortcutRowView(p palette, label, hint, errMsg string, control func()) {
	ui.Row().Style(s.Padding(12, 16), s.Gap(16), s.Align(s.Center), s.MinHeight(48)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500))
			if hint != "" || errMsg != "" {
				// 开始录入时预留三行反馈槽，校验失败时不再挤动后续控件。
				ui.Box().Style(s.MinHeight(51)).Children(func() {
					if errMsg != "" {
						notice(p, errMsg)
					} else {
						ui.Text(hint).Style(s.FontSize(12), s.TextColor(p.muted), s.LineHeight(1.4))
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
		if global {
			a.globalShortcutError = msg
		} else {
			a.shortcutError = msg
		}
		a.showSettingsToast(msg, true)
	}
	save := func(b keyBinding) {
		if global {
			a.saveGlobalShortcut(id, b)
		} else {
			a.saveShortcut(id, b)
		}
		a.modelChanged()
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
		if ev.Physical != ui.KeyUnknown && ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
			key = ev.Physical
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
			a.modelChanged()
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
