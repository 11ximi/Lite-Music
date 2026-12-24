package app

import (
	kittheme "github.com/11ximi/lite-kit/theme"
	"github.com/egoist/mygo/ui"
)

const uiFallbackFont = kittheme.DefaultUIFontStack

func validInterfaceFont(name string) bool {
	return kittheme.ValidFontFamily(name)
}

func interfaceFontStack(raw string) string {
	return kittheme.UIFontStack(raw)
}

func interfaceFontStackFor(goos, raw string) string {
	return kittheme.UIFontStackFor(goos, raw)
}

func (a *app) interfaceFontChoices() []string {
	if a.fontChoicesLoaded {
		return a.fontChoices
	}
	families := ui.FontFamilies()
	installed := make([]string, 0, len(families))
	for _, family := range families {
		installed = append(installed, family.Name)
	}
	a.fontChoices = kittheme.NormalizeFontChoices(a.settings.InterfaceFont, installed)
	a.fontChoicesLoaded = true
	return a.fontChoices
}
