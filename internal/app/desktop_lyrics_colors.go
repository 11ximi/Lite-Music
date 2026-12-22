package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) desktopLyricsStyleControls(look *ui.Signal[desktopLyricsLook], back func()) {
	s := &a.settings
	b := desktopLyricsButton(look, T("Back"), 32).Key("lyrics-colors-back").AutoFocus()
	b.Children(func() { ui.Icon(iconBack).Style(style.Width(16), style.Height(16)) })
	b.OnClick(back)
	ui.Row().Style(style.Gap(4), style.NoShrink(true), style.Align(style.Center)).Children(func() {
		for _, color := range desktopLyricColors {
			color := color
			selected := func() bool {
				a.watchModel()
				return s.DesktopLyricsColor == color.id || color.id == "theme" && desktopLyricsColorIndex(s.DesktopLyricsColor) == 0
			}
			dot := desktopLyricsButton(look, T(color.label), 28).Key("lyrics-color-"+color.id).AccessSelected(selected).Style(
				style.Height(28), style.Padding(0),
				style.Background(func() style.Color {
					if selected() {
						return look.Get().pal.selected
					}
					return style.Transparent
				}),
			)
			dot.Children(func() {
				ui.Box().Style(style.Width(14), style.Height(14), style.Radius(7),
					style.Background(func() style.Color {
						a.watchModel()
						current := look.Get()
						if color.id == "custom" {
							if hex, ok := desktopLyricsHex(s.DesktopLyricsCustomColor); ok {
								return style.Hex(hex)
							}
						}
						if color.hex != "" {
							return style.Hex(color.hex)
						}
						return current.pal.accent
					}),
					style.BorderWidth(1), style.BorderColor(func() style.Color { return look.Get().pal.controlBorder }),
				)
			})
			dot.OnClick(func() { s.DesktopLyricsColor = color.id; a.changed() })
		}
	})
	// The editor keeps the same slot when hidden; presets never leave hidden
	// text inputs or color wells in the keyboard order.
	ui.Box().Key("lyrics-custom-slot").Style(style.Width(90+46+32+144+3*8), style.Height(32), style.NoShrink(true)).Children(func() {
		ui.Show(func() bool { a.watchModel(); return s.DesktopLyricsColor == "custom" }, func() {
			draft := ui.NewSignal(s.DesktopLyricsCustomColor)
			errText := ui.NewSignal("")
			color := ui.NewSignal(look.Peek().accent)
			saved := s.DesktopLyricsCustomColor
			ui.Watch(func() string { a.watchModel(); return s.DesktopLyricsCustomColor }, func(v, _ string) {
				if v != saved {
					saved = v
					draft.Set(v)
					color.Set(look.Peek().accent)
					errText.Set("")
				}
			})
			validate := func(force bool) {
				v := draft.Peek()
				if hex, ok := desktopLyricsHex(v); ok {
					errText.Set("")
					s.DesktopLyricsCustomColor = hex
					saved = hex
					color.Set(style.Hex(hex))
					a.changed()
				} else if force || len(strings.TrimSpace(v)) >= 7 {
					errText.Set(T("Enter #rrggbb"))
				} else {
					errText.Set("")
				}
			}
			ui.Row().Key("lyrics-custom").Style(style.Width(style.Fill), style.Height(32), style.Gap(8), style.Align(style.Center)).Children(func() {
				in := ui.TextInput(draft).Placeholder("#rrggbb").OnChange(func() { validate(false) }).OnSubmit(func() { validate(true) })
				in.Key("lyrics-hex").Label(T("Custom Lyrics Color")).Style(style.Width(90), style.Height(32), style.NoShrink(true), style.FontSize(12))
				ui.Watch(in.Focused, func(on, was bool) {
					if !on && was {
						validate(true)
					}
				})
				ui.ColorWell(color).Key("lyrics-color-well").Label(T("Choose Lyrics Color")).Style(style.Width(46), style.Height(32), style.NoShrink(true)).OnChange(func() {
					v := color.Peek()
					hex := fmt.Sprintf("#%02x%02x%02x", v.R, v.G, v.B)
					s.DesktopLyricsCustomColor = hex
					saved = hex
					draft.Set(hex)
					errText.Set("")
					a.changed()
				})
				pick := desktopLyricsButton(look, T("Pick Color from Screen"), 32).Key("lyrics-eyedropper").Disabled(func() bool { return desktopLyricsPickColor == nil })
				desktopLyricsButtonText(pick, func() string { return "◎" })
				pick.OnClick(func() {
					if desktopLyricsPickColor != nil {
						desktopLyricsPickColor(func(v style.Color, ok bool) {
							if !ok {
								return
							}
							a.post(func() {
								s.DesktopLyricsColor = "custom"
								s.DesktopLyricsCustomColor = fmt.Sprintf("#%02x%02x%02x", v.R, v.G, v.B)
								a.changed()
							})
						})
					}
				})
				ui.Text(errText).Key("lyrics-color-error").Style(style.Width(144), style.NoShrink(true), style.FontSize(12), style.MaxLines(2), style.TextColor(func() style.Color { return look.Get().pal.accent }))
			})
		})
	})
}
