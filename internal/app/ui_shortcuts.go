package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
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

// shortcutLabel 返回动作在两类快捷键列表中的本地化名称。
func shortcutLabel(id string) string {
	for _, action := range shortcutActions {
		if action.id == id {
			return T(action.label)
		}
	}
	for _, action := range globalShortcutActions {
		if action.id == id {
			return T(action.label)
		}
	}
	return id
}

// shortcutReason keeps inline feedback to a concise, readable reason while
// the viewport toast can still show the full diagnostic.
func shortcutReason(msg string) string {
	switch msg {
	case T("Use Ctrl, Alt or Command with a key, or use a function key"):
		return T("Use a modifier combination or a function key")
	case T("Key was intercepted by the input method or system"):
		return T("Key was intercepted by the system")
	case T("This key combination is not supported"):
		return T("Unsupported key combination")
	}
	low := strings.ToLower(msg)
	if strings.Contains(low, "already used") || strings.Contains(low, "already registered") || strings.Contains(low, "hot key") {
		return T("Shortcut is in use")
	}
	if strings.Contains(low, "not supported as a global shortcut") {
		return T("Unsupported key combination")
	}
	return msg
}

// shortcutFeedback 返回当前录入或注册失败的说明和是否为错误。
func (a *app) shortcutFeedback(global bool) (string, bool) {
	if global {
		if a.globalShortcutEditing != "" {
			label := shortcutLabel(a.globalShortcutEditing)
			if a.globalShortcutError != "" {
				return Tf("%s: %s", label, shortcutReason(a.globalShortcutError)), true
			}
			return Tf("%s: %s", label, T("Esc cancels · Backspace clears")), false
		}
		if len(a.globalShortcutFailed) > 0 {
			id := ""
			if strings.HasPrefix(a.shortcutFocus, "global:") {
				focused := strings.TrimPrefix(a.shortcutFocus, "global:")
				if _, ok := a.globalShortcutFailed[focused]; ok {
					id = focused
				}
			}
			if id == "" {
				for _, action := range globalShortcutActions {
					if _, ok := a.globalShortcutFailed[action.id]; ok {
						id = action.id
						break
					}
				}
			}
			if id != "" {
				detail := Tf("%s: %s", shortcutLabel(id), shortcutReason(a.globalShortcutFailed[id]))
				if n := len(a.globalShortcutFailed); n > 1 {
					return Tf("%d shortcuts failed: %s", n, detail), true
				}
				return detail, true
			}
		}
		if a.globalShortcutError != "" {
			return Tf("%s: %s", T("Clear All"), shortcutReason(a.globalShortcutError)), true
		}
		return "", false
	}
	if a.shortcutEditing != "" {
		label := shortcutLabel(a.shortcutEditing)
		if a.shortcutError != "" {
			return Tf("%s: %s", label, shortcutReason(a.shortcutError)), true
		}
		return Tf("%s: %s", label, T("Esc cancels · Backspace clears")), false
	}
	if a.shortcutError != "" {
		return Tf("%s: %s", T("Restore Defaults"), shortcutReason(a.shortcutError)), true
	}
	return "", false
}

// shortcutFeedbackSlot reserves two lines for the active hint or error so
// the toolbar and cards keep the same height in every state.
func (a *app) shortcutFeedbackSlot(pal *ui.Signal[palette], global bool) {
	c := ui.Current()
	ui.Box().Key("shortcut-feedback").Style(
		style.Width(style.Fill),
		style.Height(func() style.Length { return style.Px(settingsFeedbackHeight(c)) }),
	).Children(func() {
		ui.Text(func() string {
			a.watchModel()
			line, _ := a.shortcutFeedback(global)
			return line
		}).Style(
			style.Width(style.Fill), style.FontSize(libraryTextSize(uiCaptionSize)), style.LineHeight(1.4), style.MaxLines(2),
			style.TextColor(func() style.Color {
				a.watchModel()
				_, bad := a.shortcutFeedback(global)
				if bad {
					return pal.Get().accent
				}
				return pal.Get().text
			}),
		)
	})
}

// shortcutSettings 用页内标签在应用内与全局快捷键之间切换，避免全局分组被
// 十几行应用内快捷键推到最小窗口的首屏之外。搜索时仍同时列出两组结果。
func (a *app) shortcutSettings(pal *ui.Signal[palette], block settingsBlock, query string) {
	p := pal.Peek()
	c := ui.Current()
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
			ui.Column().Key("app-shortcuts-group").Style(style.Gap(6)).Children(func() {
				ui.Row().Style(style.Padding(0, 4), style.Wrap(true), style.GapX(8), style.GapY(8), style.Align(style.Center), style.MinHeight(24)).Children(func() {
					ui.Text(appTitle).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(600), style.TextColor(p.muted), style.Grow(1), style.MinWidth(0))
					ui.Button(T("Restore Defaults")).Key("restore-shortcuts").
						Label(T("Restore default shortcuts")).Style(style.FontSize(libraryTextSize(12.5))).OnClick(func() {
						a.restoreDefaultShortcuts()
						a.modelChanged()
					})
				})
				a.shortcutFeedbackSlot(pal, false)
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
			ui.Column().Key("global-shortcuts-group").Style(style.Gap(6)).Children(func() {
				ui.Row().Style(style.Padding(0, 4), style.Wrap(true), style.GapX(8), style.GapY(8), style.Align(style.Center), style.MinHeight(24)).Children(func() {
					ui.Text(globalTitle).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(600), style.TextColor(p.muted), style.Grow(1), style.MinWidth(0))
					a.globalShortcutActions(c)
				})
				a.shortcutFeedbackSlot(pal, true)
				a.shortcutCard(p, globalItems, true)
			})
		})
	}
}

// shortcutTabBar 在一行内放置应用内/全局标签和当前分组的操作，窄窗时换行。
func (a *app) shortcutTabBar(p palette, tab int) {
	c := ui.Current()
	ui.Row().Key("shortcut-tabs-row").Style(
		style.Width(style.Fill), style.Wrap(true), style.GapX(8), style.GapY(8), style.Align(style.Center),
	).Children(func() {
		ui.Row().Key("shortcut-tabs").Style(
			style.MinHeight(28), style.Padding(2), style.Gap(2), style.Radius(uiControlRadius),
			style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.controlBorder), style.NoShrink(true),
		).Children(func() {
			for i, text := range []string{T("App"), T("Global")} {
				idx := i
				label := T("App Shortcuts")
				if idx == 1 {
					label = T("Global Shortcuts")
				}
				bg := style.Transparent
				color := p.muted
				if idx == tab {
					bg = p.selected
					color = p.accent
				}
				b := ui.ButtonBase().Key(idx).AccessSelected(idx == tab).Label(label).Style(
					style.MinHeight(24), style.Padding(4, 10), style.Radius(6), style.Gap(6),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(bg), style.Hover(style.Background(p.hover)), style.Pressed(style.Background(p.press)),
				)
				b.Children(func() {
					ui.Text(text).Style(style.FontSize(libraryTextSize(13)), style.FontWeight(500), style.TextColor(color), style.SingleLine(true))
					if idx == 1 {
						// 故障圆点始终占位，只切换颜色，避免失败态多出的 6 DIP
						// 加 gap 把右侧 Retry/Clear All 整体挤动。
						ui.Box().Style(
							style.Width(6), style.Height(6), style.Radius(3), style.NoShrink(true),
							style.Background(func() style.Color {
								if a.globalShortcutProblem() {
									return p.accent
								}
								return style.Transparent
							}),
						)
					}
				})
				b.OnClick(func() {
					if idx != tab {
						a.endShortcutRecording(true)
						a.settingsShortcutTab = idx
						a.shortcutFocus = ""
						a.modelChanged()
					}
				})
			}
		})
		if tab == 0 {
			ui.Button(T("Restore Defaults")).Key("restore-shortcuts").
				Label(T("Restore default shortcuts")).Style(style.FontSize(libraryTextSize(12.5))).OnClick(func() {
				a.restoreDefaultShortcuts()
				a.modelChanged()
			})
			return
		}
		a.globalShortcutActions(c)
	})
}

// globalShortcutProblem 报告全局分组是否有需要用户处理的问题。
func (a *app) globalShortcutProblem() bool {
	return len(a.globalShortcutFailed) > 0 || a.globalShortcutError != ""
}

// globalShortcutActions 只在需要时提供重试与清除，健康态保持安静；重试槽
// 始终预留同宽位置，出现时不改变动作行高度。
func (a *app) globalShortcutActions(c *ui.Context) {
	retryWidth := func() style.Length {
		return style.Px(max(float32(48), settingsActionWidth(T("Retry"), 12.5, textScaleNow(c))-16))
	}
	// 动作按钮单独成组，使用更紧的 4 DIP 间距与 padding，
	// 确保 640×420@200% 下不依赖宿主行 Wrap 作为宽度兜底。
	ui.Row().Key("global-shortcut-actions").Style(style.Align(style.Center), style.Gap(4), style.NoShrink(true)).Children(func() {
		if len(a.globalShortcutFailed) > 0 {
			ui.Button(T("Retry")).Key("retry-global-shortcuts").
				Label(T("Retry global shortcuts")).Style(
				style.Width(retryWidth), style.MinWidth(retryWidth), style.MaxWidth(retryWidth),
				style.Padding(6, 6), style.FontSize(libraryTextSize(12.5)),
			).OnClick(func() {
				a.retryGlobalShortcuts()
				a.modelChanged()
			})
		} else if len(a.settings.GlobalShortcuts) > 0 {
			// 用真实按钮做隐形占位，确保各平台字体下的宽度与失败态完全一致。
			ui.Button(T("Retry")).Key("retry-global-shortcuts-slot").
				Disabled(true).AccessHidden(true).Style(
				style.Width(retryWidth), style.MinWidth(retryWidth), style.MaxWidth(retryWidth),
				style.Padding(6, 6), style.FontSize(libraryTextSize(12.5)), style.Opacity(0),
			)
		} else {
			ui.Box().Key("retry-global-shortcuts-slot").Style(style.Width(retryWidth), style.Height(1), style.NoShrink(true))
		}
		if len(a.settings.GlobalShortcuts) > 0 {
			ui.Button(T("Clear All")).Key("clear-global-shortcuts").
				Label(T("Remove all global shortcuts")).Style(style.Padding(6, 6), style.FontSize(libraryTextSize(12.5))).OnClick(func() {
				a.clearGlobalShortcuts()
				a.modelChanged()
			})
		}
	})
}

// shortcutCard 绘制一组快捷键行。
func (a *app) shortcutCard(p palette, items []shortcutAction, global bool) {
	key := "app-shortcuts-card"
	if global {
		key = "global-shortcuts-card"
	}
	ui.Column().Key(key).Style(
		style.Radius(uiPanelRadius), style.Background(p.raised),
		style.BorderWidth(1), style.BorderColor(p.hairline),
	).Dividers(style.Rule{Width: 1, Color: p.hairline}).Children(func() {
		for _, action := range items {
			action := action
			editing := a.shortcutEditing == action.id
			errMsg := ""
			if global {
				editing = a.globalShortcutEditing == action.id
			}
			if editing {
				if global {
					errMsg = a.globalShortcutError
				} else {
					errMsg = a.shortcutError
				}
			} else if global {
				errMsg = a.globalShortcutFailed[action.id]
			}
			a.shortcutRow(p, action, global, editing, errMsg)
		}
	})
}

func (a *app) shortcutRow(p palette, action shortcutAction, global bool, editing bool, errMsg string) {
	record := a.settings.shortcut
	keyName := action.id
	focusKey := "app:" + action.id
	if global {
		record = a.settings.globalShortcut
		keyName = "global:" + action.id
		focusKey = "global:" + action.id
	}
	label := record(action.id).accelerator()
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
	preferred := func(_ *ui.Context, scale float32) float32 {
		return max(120*scale, settingsActionWidth(label, 13, scale))
	}
	settingsResponsiveRow(settingsRowRegular, preferred, func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(T(action.label)).Style(style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3))
		})
	}, func() {
		c := ui.Current()
		attrs := []style.Attr{style.FontSize(libraryTextSize(13))}
		if ui.Untrack(func() bool { return settingsRowMetricsFor(c, settingsRowRegular, preferred).stacked }) {
			attrs = append(attrs, style.Width(style.Fill))
		} else {
			attrs = append(attrs, style.Width(style.Px(ui.Untrack(func() float32 { return preferred(c, textScaleNow(c)) }))))
		}
		if editing || errMsg != "" {
			attrs = append(attrs, style.BorderColor(p.accent))
		}
		if errMsg != "" {
			attrs = append(attrs, style.TextColor(p.accent))
		}
		button := ui.Button(label).Key(keyName).Label(change).Style(attrs...)
		if errMsg != "" {
			button.Invalid(true).Description(errMsg)
		}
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
		button.OnFocus(func(in bool) {
			if in {
				if a.shortcutFocus != focusKey {
					a.shortcutFocus = focusKey
					a.modelChanged()
				}
				return
			}
			if a.shortcutFocus == focusKey {
				a.shortcutFocus = ""
				a.modelChanged()
			}
		})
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
