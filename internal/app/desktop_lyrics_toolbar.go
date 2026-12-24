package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// desktopLyricsButton 是工具栏与颜色面板共用的安静圆形按钮：
// 只保留 32px 命中区和悬停反馈，不放边框与常驻底色。
// 焦点环向内收，避免相邻按钮的环压到旁边色点上。
func desktopLyricsButton(look *ui.Signal[desktopLyricsLook], label string, width float32) ui.Element {
	return ui.ButtonBase().Label(label).Style(
		style.Width(width), style.Height(32), style.NoShrink(true), style.Padding(0),
		style.Radius(width/2), style.Align(style.Center), style.Justify(style.Center),
		style.Background(style.Transparent),
		style.TextColor(func() style.Color { return look.Get().text }),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Pressed(style.Background(style.Palette.SurfacePressed)),
		style.Disabled(style.Opacity(0.35)),
	).FocusRingOffset(-3)
}

// desktopLyricsIconButton 是纯图标控件，名称由 Label 供读屏与测试使用。
func desktopLyricsIconButton[V ui.SVGValue](look *ui.Signal[desktopLyricsLook], label string, icon V, size, iconSize float32) ui.Element {
	b := ui.ButtonBase().Label(label).Style(
		style.Width(size), style.Height(size), style.NoShrink(true), style.Padding(0),
		style.Radius(size/2), style.Align(style.Center), style.Justify(style.Center),
		style.Background(style.Transparent),
		style.TextColor(func() style.Color { return look.Get().text }),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Pressed(style.Background(style.Palette.SurfacePressed)),
		style.Disabled(style.Opacity(0.35)),
	).FocusRingOffset(-3)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize), style.NoShrink(true))
	})
	return b
}

// desktopLyricsDivider 分隔语义相关的控件组，比纯间距更容易读出分组。
func desktopLyricsDivider(look *ui.Signal[desktopLyricsLook]) ui.Element {
	return ui.Box().Style(
		style.Width(1), style.Height(16), style.NoShrink(true),
		style.Background(func() style.Color { return look.Get().pal.hairline }),
	)
}

// desktopLyricsToolbar keeps one compact bottom-centered pill for controls and
// colors. Its width follows its content instead of a fixed slot, and the
// wrapper stays draggable so the empty area beside the pill still moves the
// window. Segmented, TextInput, ColorWell and PopoverMenuButton retain their
// native keyboard semantics; Row/Column only arrange their fixed geometry.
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
			colorTrigger.Focus()
		})
	}
	ui.Row().Key("lyrics-toolbar-slot").Style(
		style.Position(style.Absolute), style.Bottom(desktopLyricsPadding),
		style.Left(0), style.Right(0), style.Height(desktopLyricsToolbarHeight),
		style.Justify(style.Center), style.Align(style.Center),
	).DragWindow().Children(func() {
		ui.Row().Key("lyrics-toolbar").Style(
			style.Height(40), style.Padding(4, 10), style.Gap(2), style.NoShrink(true),
			style.Align(style.Center), style.Justify(style.Center),
			style.Radius(20), style.Background(func() style.Color { return look.Get().panel }),
			style.BorderWidth(1), style.BorderColor(func() style.Color { return look.Get().pal.hairline }),
		).Children(func() {
			ui.Show(colors.Get, func() {
				ui.Shortcut(0, ui.KeyEscape, back)
				a.desktopLyricsStyleControls(look, back)
			}, func() {
				mode := desktopLyricsButton(look, T("Lyrics Scroll Mode"), 44).Key("lyrics-mode")
				mode.Style(style.Padding(0, 8), style.Gap(2))
				mode.Children(func() {
					ui.Icon(iconSliders).Style(style.Width(16), style.Height(16), style.NoShrink(true))
					ui.Icon(iconDown).Style(style.Width(10), style.Height(10), style.NoShrink(true))
				})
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

				// 单行与双行用文字分段，选中项带强调色底，比只有图标更好认。
				ui.Row().Key("lyrics-lines").Style(
					style.Gap(2), style.Align(style.Center), style.NoShrink(true),
				).Children(func() {
					lineButton := func(key, label string, single bool) {
						chosen := func() bool {
							a.watchModel()
							return s.DesktopLyricsSingle == single
						}
						b := ui.ButtonBase().Label(T(label)).Key(key).Style(
							style.Height(28), style.Padding(0, 10), style.NoShrink(true), style.Radius(14),
							style.Align(style.Center), style.Justify(style.Center),
							style.Background(func() style.Color {
								if chosen() {
									return look.Get().accent.Alpha(0.2)
								}
								return style.Transparent
							}),
							style.TextColor(func() style.Color {
								if chosen() {
									return look.Get().accent
								}
								return look.Get().muted
							}),
							style.Hover(style.Background(style.Palette.SurfaceHover)),
							style.Pressed(style.Background(style.Palette.SurfacePressed)),
						).FocusRingOffset(-3).AccessSelected(chosen)
						b.Children(func() {
							ui.Text(T(label)).Style(style.FontSize(12), style.SingleLine(true), style.Font(brandFont))
						})
						b.OnClick(func() {
							if s.DesktopLyricsSingle != single {
								s.DesktopLyricsSingle = single
								a.changed()
							}
						})
					}
					lineButton("lyrics-one-line", "One Line", true)
					lineButton("lyrics-two-lines", "Two Lines", false)
				})

				desktopLyricsDivider(look)

				ui.Row().Style(
					style.Height(32), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
				).Children(func() {
					size := func(key string, icon func() *ui.SVG, label string, delta float64) {
						b := desktopLyricsIconButton(look, label, icon, 26, 12).Key(key).Disabled(func() bool {
							a.watchModel()
							v := s.desktopLyricsSize()
							return delta < 0 && v <= desktopLyricsMinSize || delta > 0 && v >= desktopLyricsMaxSize
						})
						b.OnClick(func() {
							s.DesktopLyricsSize = min(max(s.desktopLyricsSize()+delta, desktopLyricsMinSize), desktopLyricsMaxSize)
							a.changed()
						})
					}
					size("lyrics-smaller", iconMinus, T("Smaller Lyrics"), -1)
					ui.Text(func() string { a.watchModel(); return fmt.Sprintf("%.0f", s.desktopLyricsSize()) }).Style(
						style.Width(26), style.NoShrink(true), style.FontSize(12), style.TextAlign(style.Center),
						style.TextColor(func() style.Color { return look.Get().text }),
					)
					size("lyrics-larger", iconPlus, T("Larger Lyrics"), 1)
				})

				desktopLyricsDivider(look)

				colorTrigger = desktopLyricsButton(look, T("Text Color"), 32).Key("lyrics-colors")
				colorTrigger.Children(func() {
					ui.Box().Style(style.Width(16), style.Height(16), style.Radius(8),
						style.Background(func() style.Color { return look.Get().accent }),
						style.BorderWidth(1), style.BorderColor(func() style.Color { return look.Get().pal.controlBorder }))
				})
				colorTrigger.OnClick(func() {
					modeOpen.Set(false)
					// 只把焦点交给面板，不强行点亮焦点环，鼠标打开时界面更安静。
					host.Focus()
					a.desktop.colors = true
					colors.Set(true)
				})

				appearance := desktopLyricsIconButton(look, T("Desktop Lyrics Appearance"), func() *ui.SVG {
					a.watchModel()
					if s.desktopLyricsAppearanceID() == "light" {
						return iconSun()
					}
					return iconMoon()
				}, 32, 16).Key("lyrics-appearance")
				appearance.OnClick(func() {
					if s.desktopLyricsAppearanceID() == "light" {
						s.DesktopLyricsAppearance = "dark"
					} else {
						s.DesktopLyricsAppearance = "light"
					}
					a.changed()
				})

				desktopLyricsDivider(look)

				lock := desktopLyricsIconButton(look, T("Lock"), iconLock, 32, 16).Key("lyrics-lock")
				lock.OnClick(func() { a.setDesktopLyricsLocked(true) })
			})
		})
	})
}
