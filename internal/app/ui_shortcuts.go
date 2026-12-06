package app

import "github.com/egoist/mygo/ui"

func (a *app) shortcutSettings(c *ui.Context, p palette, row settingsRow, block settingsBlock) {
	block(T("Shortcuts work while the app is focused"), func() {
		ui.Text(c, T("Shortcuts work while the app is focused")).FontSize(12).TextColor(p.muted).Padding(12, 16)
	})
	for _, action := range shortcutActions {
		row(T(action.label), "", func() {
			b := a.settings.shortcut(action.id)
			label := b.accelerator()
			if label == "" {
				label = T("Not assigned")
			}
			editing := a.shortcutEditing == action.id
			if editing {
				label = T("Press a shortcut…")
			}
			button := ui.Button(c.Key(action.id), label).Label(Tf("Change shortcut for %s", T(action.label))).Width(170)
			if editing {
				button.Focus().HandleInput(func(ev ui.InputEvent) bool {
					if ev.Kind == ui.InputText || ev.Kind == ui.InputKeyUp {
						return true
					}
					if ev.Kind != ui.InputKeyDown {
						return false
					}
					if ev.Key == ui.KeyUnknown || ev.Repeat {
						return true
					}
					if ev.Mods == 0 {
						switch ev.Key {
						case ui.KeyEscape:
							a.shortcutEditing, a.shortcutError = "", ""
							return true
						case ui.KeyBackspace, ui.KeyDelete:
							a.saveShortcut(action.id, keyBinding{})
							return true
						}
					}
					for name, key := range shortcutKeys {
						if key == ev.Key {
							a.saveShortcut(action.id, keyBinding{name, ev.Mods})
							return true
						}
					}
					a.shortcutError = T("This key combination is not supported")
					return true
				})
			}
			if button.Clicked() {
				a.shortcutEditing, a.shortcutError = action.id, ""
			}
		})
	}
	block(T("Global shortcuts work while Lite is in the background"), func() {
		ui.Text(c, T("Global shortcuts work while Lite is in the background")).FontSize(12).TextColor(p.muted).Padding(12, 16)
	})
	for _, action := range globalShortcutActions {
		row(Tf("Global: %s", T(action.label)), "", func() {
			b := a.settings.globalShortcut(action.id)
			label := b.accelerator()
			if label == "" {
				label = T("Not assigned")
			}
			editing := a.globalShortcutEditing == action.id
			if editing {
				label = T("Press a shortcut…")
			}
			button := ui.Button(c.Key("global:"+action.id), label).
				Label(Tf("Change global shortcut for %s", T(action.label))).Width(170)
			if editing {
				button.Focus().HandleInput(func(ev ui.InputEvent) bool {
					if ev.Kind == ui.InputText || ev.Kind == ui.InputKeyUp {
						return true
					}
					if ev.Kind != ui.InputKeyDown {
						return false
					}
					if ev.Key == ui.KeyUnknown || ev.Repeat {
						return true
					}
					if ev.Mods == 0 {
						switch ev.Key {
						case ui.KeyEscape:
							a.globalShortcutEditing, a.globalShortcutError = "", ""
							return true
						case ui.KeyBackspace, ui.KeyDelete:
							a.saveGlobalShortcut(action.id, keyBinding{})
							return true
						}
					}
					for name, key := range shortcutKeys {
						if key == ev.Key {
							a.saveGlobalShortcut(action.id, keyBinding{name, ev.Mods})
							return true
						}
					}
					a.globalShortcutError = T("This key combination is not supported")
					return true
				})
			}
			if button.Clicked() {
				a.globalShortcutEditing, a.globalShortcutError = action.id, ""
			}
		})
	}
	block(T("Escape cancels; Backspace or Delete disables the shortcut"), func() {
		ui.Column(c).Padding(12, 16).Gap(8).Children(func() {
			ui.Text(c, T("Escape cancels; Backspace or Delete disables the shortcut")).FontSize(12).TextColor(p.muted)
			if a.shortcutError != "" {
				ui.Text(c, a.shortcutError).FontSize(12).TextColor(p.accent)
			}
			if ui.Button(c, T("Restore default shortcuts")).Clicked() {
				before := a.settings.Shortcuts
				a.settings.Shortcuts = nil
				if err := a.settings.save(); err != nil {
					a.settings.Shortcuts = before
					a.shortcutError = Tf("Could not save shortcuts: %s", err.Error())
				} else {
					a.shortcutEditing, a.shortcutError = "", ""
					a.refreshShortcutMenu()
				}
			}
			if a.globalShortcutError != "" {
				ui.Text(c, a.globalShortcutError).FontSize(12).TextColor(p.accent)
			}
			if len(a.settings.GlobalShortcuts) > 0 {
				if ui.Button(c, T("Remove all global shortcuts")).Clicked() {
					before := a.settings.GlobalShortcuts
					a.settings.GlobalShortcuts = nil
					if err := a.settings.save(); err != nil {
						a.settings.GlobalShortcuts = before
						a.globalShortcutError = Tf("Could not save global shortcuts: %s", err.Error())
					} else if msg := a.applyGlobalShortcuts(); msg != "" {
						a.globalShortcutError = msg
					} else {
						a.globalShortcutEditing, a.globalShortcutError = "", ""
						a.redraw()
					}
				}
			}
		})
	})
}
