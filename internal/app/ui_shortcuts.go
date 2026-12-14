package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
						a.bumpSettings()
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
func (a *app) shortcutTabBar(p palette, _ int) {
	pillBg := s.RGBA(28, 27, 25, 0.055)
	activeBg := s.RGBA(255, 255, 255, 0.94)
	activeShadow := s.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: s.RGBA(0, 0, 0, 0.08)}
	if p.dark {
		pillBg = s.RGBA(255, 255, 255, 0.05)
		activeBg = s.RGBA(255, 255, 255, 0.12)
		activeShadow = s.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: s.RGBA(0, 0, 0, 0.25)}
	}
	ui.Row().Key("shortcut-tabs-row").Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Row().Key("shortcut-tabs").Style(
			s.Height(30), s.Padding(3), s.Gap(2), s.Radius(10),
			s.Background(pillBg), s.BorderWidth(1), s.BorderColor(p.hairline),
		).Children(func() {
			for i, text := range []string{T("App"), T("Global")} {
				i, text := i, text
				label := T("App Shortcuts")
				if i == 1 {
					label = T("Global Shortcuts")
				}
				b := ui.ButtonBase().Key(i).Style(
					s.Height(24), s.Padding(0, 12, 0, 12), s.Radius(7), s.Gap(6), s.Align(s.Center),
					s.Dynamic(func() s.Attr {
						a.sigUI.settingsRev.Get()
						a.sigUI.rev.Get()
						if i == a.settingsShortcutTab {
							return s.Of(s.Background(activeBg), s.Shadow(activeShadow))
						}
						return s.Background(s.Transparent)
					}),
				).Label(label)
				b.Children(func() {
					ui.Text(text).Style(
						s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true),
						s.TextColor(func() s.Color {
							a.sigUI.settingsRev.Get()
							a.sigUI.rev.Get()
							if i == a.settingsShortcutTab {
								return p.text
							}
							return p.muted
						}),
					)
					ui.Show(func() bool {
						a.sigUI.settingsRev.Get()
						a.sigUI.rev.Get()
						return i == 1 && a.globalShortcutProblem()
					}, func() {
						ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.accent))
					})
				})
				b.OnClick(func() {
					if i != a.settingsShortcutTab {
						a.endShortcutRecording(true)
						a.settingsShortcutTab = i
						a.bumpSettings()
					}
				})
			}
		})
		ui.Box().Style(s.Grow(1))
		ui.Show(func() bool {
			a.sigUI.settingsRev.Get()
			a.sigUI.rev.Get()
			return a.settingsShortcutTab == 0
		}, func() {
			ui.Button(T("Restore Defaults")).Key("restore-shortcuts").
				Label(T("Restore default shortcuts")).Style(s.FontSize(12)).OnClick(func() {
				a.restoreDefaultShortcuts()
				a.bumpSettings()
			})
		}, func() {
			a.globalShortcutActions()
		})
	})
}

// globalShortcutProblem 报告全局分组是否有需要用户处理的错误。
func (a *app) globalShortcutProblem() bool {
	return len(a.globalShortcutFailed) > 0 || a.globalShortcutError != ""
}

// globalShortcutActions 只在需要时提供重试与清除，健康态保持安静。
func (a *app) globalShortcutActions() {
	ui.Show(func() bool {
		a.sigUI.settingsRev.Get()
		a.sigUI.rev.Get()
		return len(a.globalShortcutFailed) > 0
	}, func() {
		ui.Button(T("Retry")).Key("retry-global-shortcuts").
			Label(T("Retry global shortcuts")).Style(s.FontSize(12)).OnClick(func() {
			a.retryGlobalShortcuts()
			a.bumpSettings()
		})
	})
	ui.Show(func() bool {
		a.sigUI.settingsRev.Get()
		a.sigUI.rev.Get()
		return len(a.settings.GlobalShortcuts) > 0
	}, func() {
		ui.Button(T("Clear All")).Key("clear-global-shortcuts").
			Label(T("Remove all global shortcuts")).Style(s.FontSize(12)).OnClick(func() {
			a.clearGlobalShortcuts()
			a.bumpSettings()
		})
	})
}

// shortcutCard 绘制一组快捷键行，使用方案 C 抬升玻璃卡片与物理键帽样式。
func (a *app) shortcutCard(p palette, items []shortcutAction, global bool) {
	key := "app-shortcuts-card"
	if global {
		key = "global-shortcuts-card"
	}
	surf := settingsCardSurface(p)
	capBg := s.RGBA(255, 255, 255, 0.92)
	capHover := s.RGBA(255, 255, 255, 1)
	capBorder := s.RGBA(28, 27, 25, 0.14)
	capShadow := s.BoxShadow{X: 0, Y: 1.5, Blur: 0, Spread: 0, Color: s.RGBA(28, 27, 25, 0.10)}
	if p.dark {
		capBg = s.RGBA(255, 255, 255, 0.06)
		capHover = s.RGBA(255, 255, 255, 0.10)
		capBorder = s.RGBA(255, 255, 255, 0.13)
		capShadow = s.BoxShadow{X: 0, Y: 1.5, Blur: 0, Spread: 0, Color: s.RGBA(0, 0, 0, 0.36)}
	}
	ui.Column().Key(key).Style(
		s.Radius(14), s.Background(surf.bg),
		s.BorderWidth(1), s.BorderColor(surf.border),
		s.Shadow(surf.shadow),
	).Dividers(s.Rule{Width: 1, Color: surf.divider}).Children(func() {
		for _, action := range items {
			action := action
			isEditing := func() bool {
				a.sigUI.settingsRev.Get()
				a.sigUI.rev.Get()
				if global {
					return a.globalShortcutEditing == action.id
				}
				return a.shortcutEditing == action.id
			}
			shortcutRowView(p, T(action.label), func() (string, string) {
				a.sigUI.settingsRev.Get()
				a.sigUI.rev.Get()
				editing := a.shortcutEditing == action.id
				if global {
					editing = a.globalShortcutEditing == action.id
				}
				if editing {
					if global && a.globalShortcutError != "" {
						return "", a.globalShortcutError
					}
					if !global && a.shortcutError != "" {
						return "", a.shortcutError
					}
					return T("Press Escape to cancel, Backspace to clear"), ""
				}
				if global {
					return "", a.globalShortcutFailed[action.id]
				}
				return "", ""
			}, func() {
				keyName := action.id
				change := Tf("Change shortcut for %s", T(action.label))
				if global {
					keyName = "global:" + action.id
					change = Tf("Change global shortcut for %s", T(action.label))
				}
				bindingAcc := func() string {
					a.sigUI.settingsRev.Get()
					a.sigUI.rev.Get()
					b := a.settings.shortcut(action.id)
					if global {
						b = a.settings.globalShortcut(action.id)
					}
					return b.accelerator()
				}
				button := ui.Button(func() string {
					if isEditing() {
						return T("Press keys…")
					}
					if acc := bindingAcc(); acc != "" {
						return acc
					}
					return T("Not assigned")
				}).Key(keyName).Label(change).Style(
					s.Height(28), s.Padding(0, 10), s.MinWidth(96), s.MaxWidth(164), s.Shrink(1), s.Radius(8),
					s.Font(monoFont), s.FontSize(12), s.FontWeight(600),
					s.Dynamic(func() s.Attr {
						if isEditing() {
							return s.Of(
								s.Background(p.accent.Alpha(0.14)),
								s.BorderWidth(1.5), s.BorderColor(p.accent),
								s.TextColor(p.accent),
								s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.22)}),
							)
						}
						if bindingAcc() == "" {
							return s.Of(
								s.Background(s.Transparent),
								s.Hover(s.Background(p.hover)),
								s.BorderWidth(1), s.BorderColor(p.hairline),
								s.TextColor(p.faint),
							)
						}
						return s.Of(
							s.Background(capBg),
							s.Hover(s.Background(capHover)),
							s.BorderWidth(1), s.BorderColor(capBorder),
							s.TextColor(p.text),
							s.Shadow(capShadow),
						)
					}),
				)
				button.OnKey(func(ev ui.KeyEvent) bool {
					if !isEditing() {
						return false
					}
					return a.handleShortcutKey(ui.InputEvent{
						Kind:     ui.InputKeyDown,
						Key:      ev.Key,
						Code:     ev.Code,
						Physical: ev.Physical,
						Mods:     ev.Mods,
						Repeat:   ev.Repeat,
					}, action.id, global)
				})
				button.OnKeyUp(func(ev ui.KeyEvent) bool {
					if !isEditing() {
						return false
					}
					return a.handleShortcutKey(ui.InputEvent{
						Kind:     ui.InputKeyUp,
						Key:      ev.Key,
						Code:     ev.Code,
						Physical: ev.Physical,
						Mods:     ev.Mods,
					}, action.id, global)
				})
				button.ObserveInput(func(ev ui.InputEvent) {
					if !isEditing() {
						return
					}
					if ev.Kind == ui.InputCompose {
						a.handleShortcutKey(ev, action.id, global)
					}
				})
				button.OnClick(func() {
					if isEditing() {
						a.endShortcutRecording(true)
						a.bumpSettings()
					} else {
						a.beginShortcutRecording(action.id, global)
						button.Focus(ui.FocusOptions{PreventScroll: true})
						a.bumpSettings()
					}
				})
				ui.Effect(func() {
					if isEditing() {
						button.Focus(ui.FocusOptions{PreventScroll: true})
					}
				})
			})
		}
	})
}

// shortcutRowView 在当前行就地展示录入提示或高对比错误，不产生顶部插框跳动。
func shortcutRowView(p palette, label string, status func() (hint, errMsg string), control func()) {
	ui.Row().Style(s.Padding(11, 16), s.Gap(14), s.Align(s.Center), s.MinHeight(46)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500))
			ui.Dynamic(func() {
				hint, errMsg := status()
				if hint == "" && errMsg == "" {
					return
				}
				// 开始录入时预留三行反馈槽，校验失败时不再挤动后续控件。
				ui.Box().Style(s.MinHeight(51)).Children(func() {
					if errMsg != "" {
						notice(p, errMsg)
					} else {
						ui.Text(hint).Style(s.FontSize(12), s.TextColor(p.muted), s.LineHeight(1.4))
					}
				})
			})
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
		a.bumpSettings()
	}
	save := func(b keyBinding) {
		if global {
			a.saveGlobalShortcut(id, b)
		} else {
			a.saveShortcut(id, b)
		}
		a.bumpSettings()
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
			a.bumpSettings()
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
