package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// desktopLyricsButton uses beta.13 ButtonBase for input and accessibility;
// only its quiet toolbar surface differs from the standard button.
func desktopLyricsButton(look *ui.Signal[desktopLyricsLook], label string, width float32) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		style.Width(width), style.Height(32), style.NoShrink(true), style.Padding(0, 4),
		style.Radius(uiControlRadius), style.Align(style.Center), style.Justify(style.Center),
		style.Background(style.Transparent),
		style.TextColor(func() style.Color { return look.Get().text }),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Pressed(style.Background(style.Palette.SurfacePressed)),
	)
}

func desktopLyricsButtonText(b ui.Element, label func() string) {
	b.Children(func() { ui.Text(label).Style(style.FontSize(12), style.SingleLine(true)) })
}

// desktopLyricsToolbar keeps one stable 748×44 slot for controls and colors.
// Segmented, TextInput, ColorWell and PopoverMenuButton retain their native
// keyboard semantics; Row/Column only arrange their fixed geometry.
func (a *app) desktopLyricsToolbar(look *ui.Signal[desktopLyricsLook], modeOpen, colors *ui.Signal[bool], host ui.Element) {
	c := ui.Current()
	s := &a.settings
	var colorTrigger ui.Element
	var focusCancel func()
	ui.OnCleanup(func() {
		if focusCancel != nil {
			focusCancel()
		}
	})
	back := func() {
		// Keep the toolbar visible while its focused color controls are replaced.
		host.Focus(ui.FocusOptions{FocusVisible: true})
		a.desktop.colors = false
		colors.Set(false)
		if focusCancel != nil {
			focusCancel()
		}
		focusCancel = c.After(time.Millisecond, func() {
			focusCancel = nil
			colorTrigger.Focus(ui.FocusOptions{FocusVisible: true})
		})
	}
	ui.Row().Key("lyrics-toolbar").Style(
		style.Position(style.Absolute), style.Bottom(desktopLyricsPadding),
		style.Left(func() float32 { return (c.Size().Get().Width - desktopLyricsToolbarWidth) / 2 }),
		style.Width(desktopLyricsToolbarWidth), style.Height(desktopLyricsToolbarHeight),
		style.Padding(6, 10), style.Gap(8), style.Align(style.Center), style.Justify(style.Center),
		style.Radius(uiPanelRadius), style.Background(func() style.Color { return look.Get().panel }),
		style.BorderWidth(1), style.BorderColor(func() style.Color { return look.Get().pal.hairline }),
	).Children(func() {
		ui.Show(colors.Get, func() {
			ui.Shortcut(0, ui.KeyEscape, back)
			a.desktopLyricsStyleControls(look, back)
		}, func() {
			mode := desktopLyricsButton(look, T("Lyrics Scroll Mode"), 144).Key("lyrics-mode")
			mode.Children(func() {
				ui.Text(func() string {
					a.watchModel()
					return T(desktopLyricModes[desktopLyricsModeIndex(s.desktopLyricsModeID())].label)
				}).Style(style.FontSize(12), style.SingleLine(true))
				ui.Icon(iconDown).Style(style.Width(12), style.Height(12), style.NoShrink(true))
			})
			mode.Style(style.Gap(4))
			mode.PopoverMenuButton(func(m *ui.Menu) {
				for _, choice := range desktopLyricModes {
					choice := choice
					m.Item(T(choice.label)).Radio(s.desktopLyricsModeID() == choice.id).OnClick(func() {
						s.DesktopLyricsMode = choice.id
						a.changed()
					})
				}
			}, ui.PopoverMenuButtonOptions{
				Placement: ui.Placement{Side: ui.SideTop, Align: style.Start, EdgeMargin: 8}, Open: modeOpen,
			})
			linesAt := func() int {
				if s.DesktopLyricsSingle {
					return 0
				}
				return 1
			}
			lines := ui.NewSignal(linesAt())
			ui.Watch(func() int { a.watchModel(); return linesAt() }, func(v, _ int) {
				if lines.Peek() != v {
					lines.Set(v)
				}
			})
			ui.Segmented(lines, T("One Line"), T("Two Lines")).Key("lyrics-lines").Label(T("Desktop Lyrics Lines")).
				Style(style.Width(184), style.Height(32), style.NoShrink(true), style.FontSize(12)).OnChange(func() {
				s.DesktopLyricsSingle = lines.Peek() == 0
				a.changed()
			})
			appearance := desktopLyricsButton(look, T("Desktop Lyrics Appearance"), 64).Key("lyrics-appearance")
			desktopLyricsButtonText(appearance, func() string {
				a.watchModel()
				if s.desktopLyricsAppearanceID() == "light" {
					return T("Light")
				}
				return T("Dark")
			})
			appearance.OnClick(func() {
				if s.desktopLyricsAppearanceID() == "light" {
					s.DesktopLyricsAppearance = "dark"
				} else {
					s.DesktopLyricsAppearance = "light"
				}
				a.changed()
			})
			colorTrigger = desktopLyricsButton(look, T("Text Color"), 32).Key("lyrics-colors")
			colorTrigger.Children(func() {
				ui.Box().Style(style.Width(16), style.Height(16), style.Radius(8),
					style.Background(func() style.Color { return look.Get().accent }),
					style.BorderWidth(1), style.BorderColor(func() style.Color { return look.Get().pal.controlBorder }))
			})
			colorTrigger.OnClick(func() {
				modeOpen.Set(false)
				host.Focus(ui.FocusOptions{FocusVisible: true})
				a.desktop.colors = true
				colors.Set(true)
			})
			ui.Row().Style(style.Width(100), style.Height(32), style.Gap(8), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				size := func(key, text, label string, delta float64) {
					b := desktopLyricsButton(look, label, 32).Key(key).Disabled(func() bool {
						a.watchModel()
						v := s.desktopLyricsSize()
						return delta < 0 && v <= desktopLyricsMinSize || delta > 0 && v >= desktopLyricsMaxSize
					})
					desktopLyricsButtonText(b, func() string { return text })
					b.OnClick(func() {
						s.DesktopLyricsSize = min(max(s.desktopLyricsSize()+delta, desktopLyricsMinSize), desktopLyricsMaxSize)
						a.changed()
					})
				}
				size("lyrics-smaller", "−", T("Smaller Lyrics"), -1)
				ui.Text(func() string { a.watchModel(); return fmt.Sprintf("%.0f", s.desktopLyricsSize()) }).Style(style.Width(20), style.NoShrink(true), style.FontSize(12), style.TextAlign(style.Center), style.TextColor(func() style.Color { return look.Get().text }))
				size("lyrics-larger", "+", T("Larger Lyrics"), 1)
			})
			lock := desktopLyricsButton(look, T("Lock"), 64).Key("lyrics-lock")
			desktopLyricsButtonText(lock, func() string { return T("Lock") })
			lock.OnClick(func() { a.setDesktopLyricsLocked(true) })
		})
	})
}
