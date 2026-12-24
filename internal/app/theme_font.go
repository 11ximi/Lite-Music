package app

import (
	kittheme "github.com/11ximi/lite-kit/theme"
	"github.com/11ximi/lite-ui/appearanceui"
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
	a.fontChoices = appearanceui.InstalledFonts(a.settings.InterfaceFont, nil)
	a.fontChoicesLoaded = true
	return a.fontChoices
}
