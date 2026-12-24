package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// desktopLyricsStyleControls 是调色状态的紧凑面板：预设与自定义编辑器分层出现，
// 宽度随内容变化，不再保留 748px 的空槽位。
func (a *app) desktopLyricsStyleControls(look *ui.Signal[desktopLyricsLook], back func()) {
	c := ui.Current()
	s := &a.settings
	editor := ui.NewSignal(s.DesktopLyricsColor == "custom")
	var customSwatch ui.Element
	var focusCancel func()
	ui.OnCleanup(func() {
		if focusCancel != nil {
			focusCancel()
		}
	})
	b := desktopLyricsButton(look, T("Back"), 32).Key("lyrics-colors-back").AutoFocus()
	b.Children(func() { ui.Icon(iconBack).Style(style.Width(16), style.Height(16), style.NoShrink(true)) })
	b.OnClick(func() {
		if editor.Peek() {
			// 自定义编辑器退回到预设行，返回键只上一级，不直接关闭面板。
			editor.Set(false)
			if focusCancel != nil {
				focusCancel()
			}
			focusCancel = c.After(time.Millisecond, func() {
				focusCancel = nil
				if customSwatch.Valid() {
					customSwatch.Focus(ui.FocusOptions{FocusVisible: true})
				}
			})
			return
		}
		back()
	})
	ui.Show(func() bool { return !editor.Get() }, func() {
		ui.Row().Style(style.Gap(2), style.NoShrink(true), style.Align(style.Center)).Children(func() {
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
				if color.id == "custom" {
					customSwatch = dot
				}
				dot.OnClick(func() {
					s.DesktopLyricsColor = color.id
					a.changed()
					if color.id == "custom" {
						editor.Set(true)
					}
				})
			}
		})
	}, func() {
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
		ui.Row().Key("lyrics-custom").Style(style.Height(32), style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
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
			pick := desktopLyricsIconButton(look, T("Pick Color from Screen"), iconPipette, 32, 16).
				Key("lyrics-eyedropper").Disabled(func() bool { return desktopLyricsPickColor == nil })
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
}
