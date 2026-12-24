package app

import (
	"strings"

	kittheme "github.com/11ximi/lite-kit/theme"
	"github.com/11ximi/lite-ui/appearanceui"
	litetokens "github.com/11ximi/lite-ui/tokens"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
)

var accentChoices = kittheme.AccentPresets

// settingsAppearanceGroup 复用 lite-ui/appearanceui 渲染外观模式、强调色与界面字体三件套，
// 点击或应用后立即生效并保存。
func (a *app) settingsAppearanceGroup(pal *ui.Signal[palette], g settingsGroup) {
	s := &a.settings
	tokensFor := func() litetokens.Tokens {
		p := ui.Untrack(func() palette { return pal.Get() })
		return litetokens.ForMode(s.Appearance, p.dark, s.AccentColor)
	}

	modeDesc := T("Follow the system appearance, or keep Lite Music light or dark.")
	g.block(T("Theme Mode")+" "+modeDesc+" "+T("System")+" "+T("Light")+" "+T("Dark"), func() {
		appearanceui.ThemeModeRow(appearanceui.ThemeModeConfig{
			Tokens:  tokensFor(),
			Lang:    i18n.Language(),
			Title:   T("Theme Mode"),
			Desc:    modeDesc,
			Current: func() string { return s.Appearance },
			OnChange: func(mode string) {
				s.Appearance = mode
				a.changed()
			},
		})
	})

	accentDesc := T("Choose an accent color for buttons, links and focus rings.")
	g.block(T("Accent Color")+" "+accentDesc+" "+strings.Join(accentChoices, " "), func() {
		appearanceui.AccentPicker(appearanceui.AccentConfig{
			Tokens:           tokensFor(),
			Lang:             i18n.Language(),
			Title:            T("Accent Color"),
			Desc:             accentDesc,
			InputLabel:       T("Accent Color"),
			ApplyLabel:       T("Apply"),
			ApplyAccessLabel: T("Apply") + " " + T("Accent Color"),
			Presets:          accentChoices,
			Current:          func() string { return a.settings.AccentColor },
			Watch:            func() uint64 { return a.watchModel() },
			OnApply: func(hex string) {
				a.settings.AccentColor = hex
				a.changed()
			},
			OnInvalid: func(string) {
				a.showSettingsToast(T("Enter #rrggbb"), true)
			},
		})
	})

	fontDesc := T("Choose an installed font or type a family name. Leave empty to use the system interface font.")
	g.block(T("Interface Font")+" "+fontDesc, func() {
		appearanceui.FontPicker(appearanceui.FontConfig{
			Tokens:           tokensFor(),
			Lang:             i18n.Language(),
			Title:            T("Interface Font"),
			Desc:             fontDesc,
			Placeholder:      T("System default"),
			ApplyLabel:       T("Apply"),
			ApplyAccessLabel: T("Apply") + " " + T("Interface Font"),
			ResetLabel:       T("Restore Defaults"),
			ResetAccessLabel: T("Restore Defaults") + " " + T("Interface Font"),
			Current:          func() string { return s.InterfaceFont },
			Choices:          a.interfaceFontChoices(),
			Watch:            func() uint64 { return a.watchModel() },
			OnApply: func(font string) {
				s.InterfaceFont = font
				a.changed()
			},
			OnInvalid: func(string) {
				a.showSettingsToast(T("Invalid font family"), true)
			},
		})
	})
}
