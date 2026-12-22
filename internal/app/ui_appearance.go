package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var accentChoices = []string{"#9f352f", "#5e81ac", "#0f8b8d", "#d97706", "#d14d72", "#7c5cff"}

// settingsAppearanceGroup 把外观模式、主题色、界面字体和经典主题收进
// “通用”页内的独立分组，和语言、窗口与行为设置共用同一套卡片节奏。
func (a *app) settingsAppearanceGroup(pal *ui.Signal[palette], g settingsGroup) {
	s := &a.settings
	appearanceLabels := []string{T("System"), T("Light"), T("Dark")}
	appearanceModes := []string{"system", "light", "dark"}
	g.row(T("Theme Mode"), T("Follow the system appearance, or keep Lite light or dark."), func() {
		c := ui.Current()
		appearanceAt := func() int {
			for k, m := range appearanceModes {
				if m == s.Appearance {
					return k
				}
			}
			return 0
		}
		appearance := ui.NewSignal(appearanceAt())
		ui.Watch(func() int {
			a.watchModel()
			return appearanceAt()
		}, func(v, _ int) {
			if appearance.Peek() != v {
				appearance.Set(v)
			}
		})
		fill := ui.Untrack(func() bool { _, equal := a.settingsSegmentedLayout(c, appearanceLabels); return equal })
		seg := ui.Segmented(appearance, appearanceLabels[0], appearanceLabels[1], appearanceLabels[2])
		if fill {
			seg.FillEqually()
		}
		seg.Key("appearance").Label(T("Theme Mode")).
			Style(style.Width(func() style.Length {
				w, _ := a.settingsSegmentedLayout(c, appearanceLabels)
				return style.Px(w)
			}), style.FontSize(libraryTextSize(13)),
				ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true})).
			OnChange(func() {
				next := appearance.Peek()
				if next < 0 || next >= len(appearanceModes) {
					return
				}
				s.Appearance = appearanceModes[next]
				// 经典主题预设自带固定明暗，选择 System/Light/Dark 时回到 Arc 中性色。
				if s.ThemePreset != "" && s.ThemePreset != "arc" {
					s.ThemePreset = ""
				}
				a.changed()
			})
	}, settingsRowPreferred(settingsSegmentedWidthFn(appearanceLabels)))

	accentDesc := T("Choose an accent color for buttons, links and focus rings.")
	g.block(T("Accent Color")+" "+accentDesc+" "+strings.Join(accentChoices, " "), func() {
		a.drawAccentSetting(pal, accentDesc)
	})

	fontDesc := T("Choose an installed font or type a family name. Leave empty to use the system interface font.")
	fontWidth := func(c *ui.Context, scale float32) float32 {
		// 两个操作按钮会占去大部分控制区；按含图标与内边距的实际宽度
		// 为字体名保留可读宽度，标准设置面板里无法并排时整行改为上下布局。
		button := func(label string) float32 { return settingsActionWidth(c, label, 12.5, scale) + 12 }
		w := 200*scale + 8 + button(T("Apply"))
		if s.InterfaceFont != "" {
			w += 8 + button(T("Restore Defaults"))
		}
		return max(220*scale, w)
	}
	g.row(T("Interface Font"), fontDesc, func() {
		c := ui.Current()
		value := ui.NewSignal(s.InterfaceFont)
		errText := ui.NewSignal("")
		// 下拉仅作补全；输入值始终保存在 value 中，因此任意合法字体族名都能直接应用。
		fontMatches := func(raw string) []string {
			filter := strings.ToLower(strings.TrimSpace(raw))
			matches := make([]string, 0, len(a.interfaceFontChoices()))
			starts := make([]string, 0, len(a.interfaceFontChoices()))
			for _, name := range a.interfaceFontChoices() {
				lower := strings.ToLower(name)
				if filter == "" {
					matches = append(matches, name)
				} else if strings.HasPrefix(lower, filter) {
					starts = append(starts, name)
				} else if strings.Contains(lower, filter) {
					matches = append(matches, name)
				}
			}
			return append(starts, matches...)
		}
		fontRowH := func() float32 { return max(float32(28), 28*textScaleNow(c)) }
		const fontPopupGap = float32(1)
		const fontPopupChrome = float32(10) // 上下内边距 4+4 与 1 DIP 边框。
		fontRowsHeight := func(rows int) float32 {
			return fontPopupChrome + float32(rows)*fontRowH() + float32(rows-1)*fontPopupGap
		}
		ui.Column().Style(a.settingsControlWidthAttr(c, settingsRowRegular, fontWidth), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				var input *ui.TextInputElement
				var cb *ui.ComboboxParts
				var fontField ui.Element
				fontField = ui.Row().Key("interface-font-field").Ref(&fontField).Style(
					style.Grow(1), style.MinWidth(0),
					style.Height(func() style.Length { return style.Px(fontRowH()) }), style.Radius(uiControlRadius),
					style.Align(style.Center), style.Padding(0, 6, 0, 0), style.Gap(4),
					ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true}),
					style.Dynamic(func() style.Attr {
						p := pal.Get()
						switch {
						case errText.Get() != "":
							return style.Of(
								style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.accent),
							)
						case fontField.Valid() && fontField.FocusWithin():
							return style.Of(
								style.Background(p.raised), style.BorderWidth(1), style.BorderColor(p.focus),
							)
						}
						return style.Of(
							style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.hairline),
							style.Hover(style.BorderColor(p.controlBorder)),
						)
					}),
				)
				fontField.Children(func() {
					cb = ui.ComboboxBase(value)
					input = cb.Input
					input.Placeholder(T("System default"))
					input.Key("interface-font").Label(T("Interface Font")).Invalid(func() bool {
						return errText.Get() != ""
					}).Description(func() string {
						return errText.Get()
					}).Style(
						style.Grow(1), style.MinWidth(0), style.MinHeight(0),
						style.Height(func() style.Length { return style.Px(max(float32(24), fontRowH()-2)) }),
						style.Padding(0, 0, 0, 10), style.Radius(0), style.Background(style.Transparent),
						style.BorderWidth(0), style.FontSize(libraryTextSize(13)),
					)
					ui.Icon(iconDown).Style(
						style.Width(13), style.Height(13), style.NoShrink(true),
						style.TextColor(func() style.Color { return pal.Get().muted }),
					).IgnoreInput(true)
				})
				// 字体列表展开时保证字段下方在设置面板内留有足够空间，
				// 避免浮层越过模态底边覆盖播放栏；滚动受页面内容限制时再由动态高度兜底。
				makeRoom := func() {
					if !fontField.Valid() {
						return
					}
					b := fontField.Bounds()
					if b.H <= 0 {
						return
					}
					size := c.Size().Get()
					bottom := size.Height - 10
					if a.settingsOpen {
						h := a.settingsPanelHeight(c)
						bottom = max(0, (size.Height-h)/2) + h - 10
					}
					target := fontRowsHeight(7)
					if a.settingsOpen {
						target = min(target, max(0, a.settingsPanelHeight(c)-32))
					}
					overflow := b.Y + b.H + 4 + target - bottom
					if overflow > 0 {
						scroll := ensureScroll(&a.settingsScroll)
						scroll.ScrollTo(0, scroll.Y()+overflow)
					}
				}
				input.OnFocus(func(on bool) {
					if on {
						makeRoom()
					}
				})
				ui.Watch(func() bool {
					f := cb.Filter()
					return cb.Open() && strings.TrimSpace(f) != "" && len(fontMatches(f)) == 0
				}, func(noMatch, _ bool) {
					if noMatch {
						// 自由输入没有补全项时直接收起，避免遮住旁边的 Apply。
						cb.SetOpen(false)
					}
				})
				ui.Watch(cb.Open, func(open, prev bool) {
					if open && !prev {
						makeRoom()
					}
				})
				popupScroll := ui.NewScrollState()
				cb.Popup(func(panel ui.Element) {
					panel.TrackScroll(popupScroll).KeepScrollbars(true).ScrollbarAxes(false, true).
						ScrollbarInsets(style.Pad(4, 4, 4, 0)).Style(
						style.MinWidth(func() float32 {
							if b := fontField.Bounds(); b.W > 0 {
								return b.W
							}
							return 0
						}),
						style.MaxHeight(func() float32 {
							size := c.Size().Get()
							bottom := size.Height - 10
							if a.settingsOpen {
								h := a.settingsPanelHeight(c)
								bottom = max(0, (size.Height-h)/2) + h - 10
							}
							b := fontField.Bounds()
							if b.H <= 0 {
								return fontRowsHeight(7)
							}
							room := bottom - (b.Y + b.H) - 4
							rows := int((room - fontPopupChrome + fontPopupGap) / (fontRowH() + fontPopupGap))
							if rows >= 2 {
								rows = min(rows, 7)
								return fontRowsHeight(rows)
							}
							return min(float32(240), max(float32(0), room))
						}),
						style.Overflow(style.Scroll), style.Padding(4, 8, 4, 4), style.Gap(fontPopupGap), style.Radius(10),
						style.Dynamic(func() style.Attr {
							p := pal.Get()
							return style.Of(
								style.Background(p.raised), style.BorderWidth(1), style.BorderColor(p.controlBorder),
								style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: p.cardShade}),
							)
						}),
					)
					panel.MaterialFunc(a.floatingGlassMaterial(c, func() palette { return pal.Get() }))
					ui.Dynamic(func() {
						p := pal.Get()
						matches := fontMatches(cb.Filter())
						for _, name := range matches {
							name := name
							row := cb.Item(name).Key("font-option-"+name).Label(name).FocusRing(false).Style(
								style.MinHeight(func() float32 { return fontRowH() }), style.Padding(0, 8), style.Radius(6),
								style.Dynamic(func() style.Attr {
									p := pal.Get()
									return style.Of(
										style.Background(p.raised),
										style.Hover(style.Background(p.hover)),
										style.Pressed(style.Background(p.press)),
										style.Focused(style.Background(p.selected)),
										style.Checked(style.Background(p.selected)),
										style.FocusVisible(style.Background(p.selected)),
										style.TextColor(p.text),
									)
								}),
							)
							row.Children(func() {
								ui.Text(name).Style(
									style.FontSize(libraryTextSize(13)), style.SingleLine(true),
									style.MinWidth(0), style.Shrink(1),
								)
							})
						}
						if len(matches) == 0 {
							cb.Empty(func() {
								ui.Text(T("No matching fonts")).Style(
									style.Padding(6, 8), style.FontSize(libraryTextSize(12)),
									style.TextColor(p.muted),
								)
							})
						}
					})
				}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 4, EdgeMargin: 8})
				apply := func() {
					font := strings.TrimSpace(value.Peek())
					if !validInterfaceFont(font) {
						errText.Set(T("Invalid font family"))
						a.showSettingsToast(T("Invalid font family"), true)
						return
					}
					errText.Set("")
					s.InterfaceFont = font
					a.changed()
				}
				input.OnSubmit(apply)
				a.settingsActionButton(pal, settingsButtonSecondary, "apply-font", T("Apply"), iconCheck, nil, apply).
					Label(T("Apply") + " " + T("Interface Font"))
				if s.InterfaceFont != "" {
					a.settingsActionButton(pal, settingsButtonGhost, "reset-font", T("Restore Defaults"), iconRefresh, nil, func() {
						value.Set("")
						errText.Set("")
						s.InterfaceFont = ""
						a.changed()
					}).Label(T("Restore Defaults") + " " + T("Interface Font"))
				}
			})
			ui.Box().Key("interface-font-error-slot").Style(
				style.Height(func() style.Length { return style.Px(17 * textScaleNow(c)) }), style.Width(style.Fill),
			).Children(func() {
				ui.Text(errText).Key("interface-font-error").Style(
					style.FontSize(libraryTextSize(uiCaptionSize)), style.LineHeight(1.4), style.MaxLines(2),
					style.TextColor(func() style.Color { return pal.Get().accent }),
				)
			})
		})
	}, settingsRowPreferred(fontWidth))

	themeNames := make([]string, len(themePresets))
	for i, preset := range themePresets {
		themeNames[i] = T(preset.label)
	}
	themeDesc := T("Choose a complete surface and accent preset. Your custom accent color stays active until you restore defaults.")
	g.block(T("Classic Themes")+" "+themeDesc+" "+strings.Join(themeNames, " "), func() {
		a.drawThemePresets(pal, themeDesc)
	})
}

func (a *app) drawAccentSetting(pal *ui.Signal[palette], desc string) {
	c := ui.Current()
	ui.Column().Key("appearance-accent").Style(style.Padding(10, 14), style.Gap(8), style.Align(style.Start)).Children(func() {
		ui.Column().Style(style.Gap(2), style.Width(style.Fill)).Children(func() {
			ui.Text(T("Accent Color")).Style(style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3))
			ui.Text(desc).Style(style.FontSize(libraryTextSize(12)), style.LineHeight(1.4), style.TextColor(func() style.Color { return pal.Get().muted }))
		})
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
			for i, value := range accentChoices {
				accent := style.Hex(value)
				key := "accent-choice-" + string(rune('0'+i))
				b := ui.ButtonBase().Key(key).Label(value).Tooltip(value).AccessSelected(func() bool {
					return strings.EqualFold(a.settings.AccentColor, value)
				}).Style(
					style.Width(28), style.Height(28), style.Radius(999), style.NoShrink(true),
					ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
					style.Pressed(style.Scale(0.94)),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(accent), style.BorderWidth(2),
					style.BorderColor(func() style.Color {
						p := pal.Get()
						if strings.EqualFold(a.settings.AccentColor, value) {
							return p.text
						}
						return p.raised
					}),
					style.Dynamic(func() style.Attr {
						p := pal.Get()
						return style.Of(style.Hover(style.BorderColor(p.focus)), style.FocusVisible(style.BorderColor(p.focus)))
					}),
				)
				b.Children(func() {
					ui.Show(func() bool { return strings.EqualFold(a.settings.AccentColor, value) }, func() {
						ui.Icon(iconCheck).Style(style.Width(14), style.Height(14), style.TextColor(func() style.Color { return pal.Get().onAccent }))
					})
				})
				b.OnClick(func() {
					a.settings.AccentColor = value
					a.changed()
				})
			}
		})
		value := ui.NewSignal(a.settings.AccentColor)
		errText := ui.NewSignal("")
		apply := func() {
			hex, ok := normalizeAccentHex(value.Peek())
			if !ok {
				errText.Set(T("Enter #rrggbb"))
				a.showSettingsToast(T("Enter #rrggbb"), true)
				return
			}
			errText.Set("")
			a.settings.AccentColor = hex
			a.changed()
		}
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
			input := ui.TextInput(value).Placeholder("#rrggbb").OnChange(func() {
				if _, ok := normalizeAccentHex(value.Peek()); ok {
					errText.Set("")
				}
			}).OnSubmit(apply)
			input.Key("accent-hex").Label(T("Accent Color")).Invalid(func() bool {
				return errText.Get() != ""
			}).Description(func() string {
				return errText.Get()
			}).Style(
				style.Width(132), style.MinHeight(28), style.FontSize(libraryTextSize(13)), style.FontFeatures("tnum"),
				ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true}),
			)
			a.settingsActionButton(pal, settingsButtonSecondary, "apply-accent", T("Apply"), iconCheck, nil, apply).
				Label(T("Apply") + " " + T("Accent Color"))
			if a.settings.AccentColor != "" {
				a.settingsActionButton(pal, settingsButtonGhost, "reset-accent", T("Restore Defaults"), iconRefresh, nil, func() {
					value.Set("")
					errText.Set("")
					a.settings.AccentColor = ""
					a.changed()
				}).Label(T("Restore Defaults") + " " + T("Accent Color"))
			}
		})
		ui.Box().Key("accent-color-error-slot").Style(
			style.Height(func() style.Length { return style.Px(17 * textScaleNow(c)) }), style.Width(style.Fill),
		).Children(func() {
			ui.Text(errText).Key("accent-color-error").Style(
				style.FontSize(libraryTextSize(uiCaptionSize)), style.LineHeight(1.4), style.MaxLines(2),
				style.TextColor(func() style.Color { return pal.Get().accent }),
			)
		})
	})
}

func (a *app) drawThemePresets(pal *ui.Signal[palette], desc string) {
	dark := ui.Untrack(func() bool { return pal.Peek().dark })
	ui.Column().Key("appearance-themes").Style(style.Padding(10, 14), style.Gap(8), style.Align(style.Start)).Children(func() {
		ui.Column().Style(style.Gap(2), style.Width(style.Fill)).Children(func() {
			ui.Text(T("Classic Themes")).Style(style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3))
			ui.Text(desc).Style(style.FontSize(libraryTextSize(12)), style.LineHeight(1.4), style.TextColor(func() style.Color { return pal.Get().muted }))
		})
		ui.Box().Style(style.Columns(style.Repeat(3, style.Fr(1))), style.Gap(8), style.Width(style.Fill)).Children(func() {
			for _, preset := range themePresets {
				a.drawThemeCard(pal, preset, dark)
			}
		})
	})
}

func (a *app) drawThemeCard(pal *ui.Signal[palette], preset themePreset, dark bool) {
	thumb := themePalette(paletteFor(&ui.Theme{Dark: dark}), preset.id)
	selectedFn := func() bool {
		return a.settings.ThemePreset == preset.id || a.settings.ThemePreset == "" && preset.id == "arc"
	}
	selected := selectedFn()
	titleWeight := style.Weight(400)
	if selected {
		titleWeight = style.Weight(600)
	}
	b := ui.ButtonBase().Key("theme-"+preset.id).Label(T(preset.label)).Tooltip(T(preset.label)).AccessSelected(selectedFn).Style(
		style.MinHeight(54), style.Height(style.Auto), style.Padding(8, 9), style.Gap(6),
		style.Radius(10), style.Align(style.Start), style.Justify(style.Start),
		style.Background(thumb.bg),
		ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			if selectedFn() {
				return style.Of(
					style.BorderWidth(1.5), style.BorderColor(p.accent),
					style.Hover(style.BorderColor(p.accent)),
				)
			}
			return style.Of(
				style.BorderWidth(1), style.BorderColor(thumb.hairline),
				style.Hover(style.BorderColor(thumb.controlBorder)),
			)
		}),
		style.Pressed(style.BorderColor(thumb.accent), style.Scale(0.97)),
		style.FocusVisible(style.BorderColor(thumb.accent), style.BorderWidth(2)),
	)
	b.Children(func() {
		ui.Column().Style(style.Gap(6), style.MinWidth(0), style.Align(style.Start), style.Width(style.Fill)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Text(T(preset.label)).Style(
					style.FontSize(libraryTextSize(12)), style.FontWeight(titleWeight), style.TextColor(thumb.text),
					style.SingleLine(true), style.Grow(1), style.MinWidth(0),
				)
				ui.Show(selectedFn, func() {
					ui.Icon(iconCheck).Style(style.Width(11), style.Height(11), style.TextColor(thumb.accent))
				})
			})
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				for _, dot := range []style.Color{thumb.accent, thumb.success, thumb.warning, thumb.danger, thumb.text, thumb.surface} {
					ui.Box().Style(
						style.Width(6), style.Height(6), style.Radius(3), style.Background(dot), style.NoShrink(true),
					)
				}
			})
		})
	})
	b.OnClick(func() {
		a.settings.ThemePreset = preset.id
		a.changed()
	})
}
