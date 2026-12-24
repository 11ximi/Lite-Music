package app

import (
	"fmt"
	"math"
	"runtime"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/local"
)

// settingsSections 只包含当前平台适用的页面。
func (a *app) settingsSections(pal *ui.Signal[palette]) []settingsSection {
	s := &a.settings
	var sections []settingsSection
	add := func(id, title string, icon func() *ui.SVG, build func(p *settingsPageBuilder)) {
		sections = append(sections, settingsSection{id: id, title: title, icon: icon, build: build})
	}
	addPlain := func(id, title string, icon func() *ui.SVG, build func(p *settingsPageBuilder)) {
		add(id, title, icon, build)
		sections[len(sections)-1].plain = true
	}

	add("general", T("General"), iconSliders, func(p *settingsPageBuilder) {
		follow := T("Follow System")
		languageNames := []string{follow}
		for _, l := range i18n.Languages {
			languageNames = append(languageNames, l.Name)
		}
		p.group("", func(g settingsGroup) {
			g.row(T("Language"), "", func() {
				chosen := follow
				for _, l := range i18n.Languages {
					if l.Code == s.Language {
						chosen = l.Name
					}
				}
				chosenSig := ui.NewSignal(chosen)
				a.settingsSelectBase(ui.Current(), "language", T("Language"), languageNames, chosenSig,
					a.settingsControlWidthAttr(ui.Current(), settingsRowRegular, settingsChoiceWidthFn(languageNames)),
					func(i int) {
						code := i18n.System
						if i > 0 && i-1 < len(i18n.Languages) {
							code = i18n.Languages[i-1].Code
						}
						a.setLanguage(code)
					})
			}, settingsRowPreferred(settingsChoiceWidthFn(languageNames)))
		})

		p.group(T("Window"), func(g settingsGroup) {
			// 材质依赖系统合成器，Linux 只保留不透明外观。
			if windowMaterialAvailable {
				materials := []struct{ id, label string }{{"glass", "Glass"}, {"transparent", "Transparent"}, {"opaque", "Opaque"}}
				materialLabels := make([]string, len(materials))
				for i, m := range materials {
					materialLabels[i] = m.label
				}
				a.choiceRow(g.row, T("Window Material"), materialDescription(), "material", T("Window Material"), materialLabels, func() int {
					at := 2
					for i, m := range materials {
						if m.id == s.WindowMaterial {
							at = i
						}
					}
					return at
				}, func(i int) {
					s.WindowMaterial = materials[i].id
					a.changed()
				})
				g.row(T("Material Opacity"), T("Higher opacity keeps text easier to read."), func() {
					opSig := ui.NewSignal(s.materialOpacityValue())
					ui.Watch(func() float64 {
						a.watchModel()
						return s.materialOpacityValue()
					}, func(v, _ float64) {
						if opSig.Peek() != v {
							opSig.Set(v)
						}
					})
					ui.Row().Style(a.settingsControlWidthAttr(ui.Current(), settingsRowRegular, settingsDefaultControlWidth), style.Gap(8), style.Align(style.Center)).Children(func() {
						ui.StepSlider(opSig, materialMinOpacity, materialMaxOpacity, materialOpacityStep).Key("material-opacity").
							Style(style.Grow(1), style.MinWidth(0)).
							Label(T("Adjust Material Opacity")).
							Disabled(func() bool {
								a.watchModel()
								return !s.materialAdjustable()
							}).
							OnChange(func() {
								s.MaterialOpacity = opSig.Peek()
								s.MaterialOpacity = s.materialOpacityValue()
								a.changed()
							})
						ui.Text(func() string {
							a.watchModel()
							return fmt.Sprintf("%d%%", int(math.Round(s.materialOpacityValue()*100)))
						}).Style(
							style.Width(func() style.Length { return style.Px(34 * textScaleNow(ui.Current())) }), style.FontSize(libraryTextSize(12)), style.SingleLine(true), style.NoShrink(true),
							style.TextColor(func() style.Color {
								a.watchModel()
								p := pal.Get()
								if !s.materialAdjustable() {
									return p.faint
								}
								return p.muted
							}),
						)
					})
				})
			}
			wallpaperDesc := T("Choose a local image for the main window. A copy is kept in the app.")
			g.block(T("Wallpaper")+" "+wallpaperDesc, func() {
				a.settingsRowFeedback(pal, T("Wallpaper"), wallpaperDesc, func() {
					ui.Column().Style(style.Align(style.Start), style.Gap(8)).Children(func() {
						a.settingsActionButton(pal, settingsButtonSecondary, "choose-wallpaper", T("Choose Wallpaper"), iconFolder, func() bool {
							a.watchModel()
							return a.wallpaper.busy
						}, func() {
							a.chooseWallpaper()
						})
						a.settingsActionButton(pal, settingsButtonGhost, "clear-wallpaper", T("Remove Wallpaper"), iconX, func() bool {
							a.watchModel()
							return s.Wallpaper == "" && !a.wallpaper.busy
						}, func() {
							a.clearWallpaper()
						})
					})
				}, func() string {
					a.watchModel()
					return a.wallpaper.err
				})
			})
			g.row(T("Wallpaper Visibility"), T("Lower visibility keeps text easier to read."), func() {
				opSig := ui.NewSignal(s.WallpaperOpacity)
				ui.Watch(func() float64 {
					a.watchModel()
					return s.WallpaperOpacity
				}, func(v, _ float64) {
					if opSig.Peek() != v {
						opSig.Set(v)
					}
				})
				ui.StepSlider(opSig, 0, wallpaperMaxOpacity, 0.05).Key("wallpaper-opacity").
					Style(a.settingsControlWidthAttr(ui.Current(), settingsRowRegular, settingsDefaultControlWidth), style.Disabled(style.Opacity(1))).
					Label(T("Adjust Wallpaper Visibility")).
					Disabled(func() bool {
						a.watchModel()
						return s.Wallpaper == ""
					}).
					OnChange(func() {
						s.WallpaperOpacity = opSig.Peek()
						a.changed()
					})
			})
		})

		p.group(T("Behavior"), func(g settingsGroup) {
			closeLabels := make([]string, len(closeActions))
			for i, action := range closeActions {
				closeLabels[i] = action.label
			}
			a.choiceRow(g.row, T("When Closing the Main Window"), "", "close-action", T("When Closing the Main Window"), closeLabels, func() int {
				at := 0
				for i, action := range closeActions {
					if action.id == s.CloseAction {
						at = i
					}
				}
				return at
			}, func(i int) {
				s.CloseAction = closeActions[i].id
				a.changed()
			})
			// 仅 macOS 可选图标位置，其他平台固定使用托盘。
			if runtime.GOOS == "darwin" {
				appIconLabels := make([]string, len(appIcons))
				for i, ic := range appIcons {
					appIconLabels[i] = ic.label
				}
				a.choiceRow(g.row, T("App Icon"), T("Shown in the menu bar, it opens the window again after you close it"), "app-icon", T("App Icon"), appIconLabels, func() int {
					at := 0
					for i, ic := range appIcons {
						if ic.id == s.AppIcon {
							at = i
						}
					}
					return at
				}, func(i int) {
					s.AppIcon = appIcons[i].id
					a.changed()
					a.changeAppIcon()
				})
			}
			// 升级设置沿用 lite-wsl 的布局：自动检查、自动安装两个开关，
			// 下方版本检查行同排显示当前版本、状态与「检查更新」按钮。
			// 开发版与包管理器安装的版本不能自更新，整块内容都不出现。
			if autoStartSupported {
				g.row(T("Start with Windows"), T("Open Lite Music when you sign in"), func() {
					a.settingsAutoStart(pal)
				}, settingsRowToggleOption())
			}
			if !a.upd.unsupported {
				g.row(T("Automatic Checks"), T("Checks signed stable releases from GitHub."), func() {
					a.settingsSwitch(pal, "auto-check", T("Automatic Checks"), func() bool { return !s.NoAutoUpdate },
						func() bool { return a.upd.unsupported }, func(on bool) {
							s.NoAutoUpdate = !on
							if a.updCtrl != nil {
								a.updCtrl.SetAutoCheck(on)
							}
							a.changed()
							if on {
								a.checkUpdates(false)
							}
						})
				}, settingsRowToggleOption())
				g.row(T("Automatic Install"), T("Installs signed updates and restarts; waits for running tasks."), func() {
					a.settingsSwitch(pal, "auto-install", T("Automatic Install"), func() bool { return !s.NoAutoInstall },
						func() bool { return a.upd.unsupported }, func(on bool) {
							s.NoAutoInstall = !on
							if a.updCtrl != nil {
								a.updCtrl.SetAutoInstall(on)
							}
							a.changed()
							if on {
								a.downloadUpdate()
							}
						})
				}, settingsRowToggleOption())
				g.block(T("Version Checks")+" "+T("Current version"), func() { a.updateRow(pal) })
			}
		})

	})

	add("appearance", T("Appearance"), iconPalette, func(p *settingsPageBuilder) {
		p.group("", func(g settingsGroup) {
			a.settingsAppearanceGroup(pal, g)
		})
	})

	// 独立桌面歌词只在 Windows 提供，其他平台核实窗口能力后再开放。
	if desktopLyricsAvailable() {
		add("desktop-lyrics", T("Desktop Lyrics"), iconDesktopLyrics, func(p *settingsPageBuilder) {
			// 开关在播放栏和托盘，设置页只负责样式；悬停歌词窗口也能直接调整。
			intro := T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them.")
			p.note(intro, func() {
				ui.Text(intro).Style(
					style.FontSize(libraryTextSize(12)),
					style.TextColor(func() style.Color { return pal.Get().muted }),
					style.LineHeight(1.5), style.Padding(2, 14, 2, 14),
				)
			})
			p.group("", func(g settingsGroup) {
				modeLabels := make([]string, len(desktopLyricModes))
				for i, mode := range desktopLyricModes {
					modeLabels[i] = mode.label
				}
				a.choiceRow(g.row, T("Lyrics Scroll Mode"), "", "lyrics-mode", T("Lyrics Scroll Mode"), modeLabels, func() int {
					return desktopLyricsModeIndex(s.desktopLyricsModeID())
				}, func(i int) {
					s.DesktopLyricsMode = desktopLyricModes[i].id
					a.changed()
				})
				lineLabels := []string{T("One Line"), T("Two Lines")}
				g.row(T("Desktop Lyrics Lines"), T("One line shows the current lyric; two also show the next."), func() {
					linesAt := func() int {
						if s.DesktopLyricsSingle {
							return 0
						}
						return 1
					}
					lines := ui.NewSignal(linesAt())
					ui.Watch(func() int {
						a.watchModel()
						return linesAt()
					}, func(v, _ int) {
						if lines.Peek() != v {
							lines.Set(v)
						}
					})
					c := ui.Current()
					fill := ui.Untrack(func() bool { _, equal := a.settingsSegmentedLayout(c, lineLabels); return equal })
					seg := ui.Segmented(lines, lineLabels[0], lineLabels[1])
					if fill {
						seg.FillEqually()
					}
					seg.Key("lyrics-lines").Label(T("Desktop Lyrics Lines")).
						Style(style.Width(func() style.Length {
							w, _ := a.settingsSegmentedLayout(c, lineLabels)
							return style.Px(w)
						}), style.FontSize(libraryTextSize(13))).
						OnChange(func() {
							s.DesktopLyricsSingle = lines.Peek() == 0
							a.changed()
						})
				}, settingsRowPreferred(settingsSegmentedWidthFn(lineLabels)))
				appearanceLabels := []string{T("Light"), T("Dark")}
				g.row(T("Desktop Lyrics Appearance"), "", func() {
					appearanceAt := func() int {
						if s.desktopLyricsAppearanceID() == "light" {
							return 0
						}
						return 1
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
					c := ui.Current()
					fill := ui.Untrack(func() bool { _, equal := a.settingsSegmentedLayout(c, appearanceLabels); return equal })
					seg := ui.Segmented(appearance, appearanceLabels[0], appearanceLabels[1])
					if fill {
						seg.FillEqually()
					}
					seg.Key("lyrics-appearance").Label(T("Desktop Lyrics Appearance")).
						Style(style.Width(func() style.Length {
							w, _ := a.settingsSegmentedLayout(c, appearanceLabels)
							return style.Px(w)
						}), style.FontSize(libraryTextSize(13))).
						OnChange(func() {
							if appearance.Peek() == 0 {
								s.DesktopLyricsAppearance = "light"
							} else {
								s.DesktopLyricsAppearance = "dark"
							}
							a.changed()
						})
				}, settingsRowPreferred(settingsSegmentedWidthFn(appearanceLabels)))
				g.row(T("Font Size"), "", func() {
					sizeSig := ui.NewSignal(s.desktopLyricsSize())
					ui.Watch(func() float64 {
						a.watchModel()
						return s.desktopLyricsSize()
					}, func(v, _ float64) {
						if sizeSig.Peek() != v {
							sizeSig.Set(v)
						}
					})
					ui.StepSlider(sizeSig, desktopLyricsMinSize, desktopLyricsMaxSize, 1).Key("desktop-lyrics-size").
						Style(a.settingsControlWidthAttr(ui.Current(), settingsRowRegular, settingsDefaultControlWidth)).
						Label(T("Desktop Lyrics Font Size")).OnChange(func() {
						s.DesktopLyricsSize = sizeSig.Peek()
						a.changed()
					})
				})
				colorLabels := make([]string, len(desktopLyricColors))
				for i, color := range desktopLyricColors {
					colorLabels[i] = color.label
				}
				a.choiceRow(g.row, T("Text Color"), "", "desktop-lyrics-color", T("Text Color"), colorLabels, func() int {
					return desktopLyricsColorIndex(s.DesktopLyricsColor)
				}, func(i int) {
					s.DesktopLyricsColor = desktopLyricColors[i].id
					a.changed()
				})
				if s.DesktopLyricsColor == "custom" {
					g.block(T("Custom Lyrics Color"), func() {
						c := ui.Current()
						validColor := func(v string) style.Color {
							if hex, ok := desktopLyricsHex(v); ok {
								return style.Hex(hex)
							}
							return pal.Peek().accent
						}
						draft := ui.NewSignal(s.DesktopLyricsCustomColor)
						errText := ui.NewSignal("")
						color := ui.NewSignal(validColor(s.DesktopLyricsCustomColor))
						saved := s.DesktopLyricsCustomColor
						ui.Watch(func() string {
							a.watchModel()
							return s.DesktopLyricsCustomColor
						}, func(v, _ string) {
							if v != saved {
								saved = v
								draft.Set(v)
								color.Set(validColor(v))
								errText.Set("")
							}
						})
						validate := func(force bool) {
							v := draft.Peek()
							if hex, ok := desktopLyricsHex(v); ok {
								errText.Set("")
								if s.DesktopLyricsCustomColor != hex || saved != hex || color.Peek() != style.Hex(hex) {
									s.DesktopLyricsCustomColor, saved = hex, hex
									color.Set(style.Hex(hex))
									a.changed()
								}
							} else if force || len(strings.TrimSpace(v)) >= 7 {
								errText.Set(T("Enter #rrggbb"))
							} else {
								errText.Set("")
							}
						}
						ui.Column().Key("desktop-lyrics-custom").Style(
							style.Padding(10, 14), style.Gap(6), style.Align(style.Start), style.Width(style.Fill),
						).Children(func() {
							ui.Text(T("Custom Lyrics Color")).Style(style.FontSize(libraryTextSize(13.5)), style.FontWeight(500), style.LineHeight(1.3))
							ui.Column().Style(
								style.Width(func() style.Length { return style.Px(max(190, 120*textScaleNow(c)+60)) }),
								style.Gap(6), style.Align(style.Start),
							).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
									in := ui.TextInput(draft).Placeholder("#rrggbb").OnChange(func() { validate(false) }).OnSubmit(func() { validate(true) })
									in.Key("desktop-lyrics-hex").Label(T("Custom Lyrics Color")).
										Style(style.Grow(1), style.MinWidth(0), style.FontSize(libraryTextSize(13)))
									ui.Watch(in.Focused, func(on, was bool) {
										if !on && was {
											validate(true)
										}
									})
									well := ui.ColorWell(color).Key("desktop-lyrics-color-well").
										Label(T("Choose Lyrics Color")).Style(style.AlignSelf(style.Center))
									well.OnChange(func() {
										v := color.Peek()
										hex := fmt.Sprintf("#%02x%02x%02x", v.R, v.G, v.B)
										s.DesktopLyricsCustomColor, saved = hex, hex
										draft.Set(hex)
										errText.Set("")
										a.changed()
									})
								})
								ui.Box().Key("desktop-lyrics-color-error-slot").Style(
									style.Height(func() style.Length { return style.Px(17 * textScaleNow(c)) }), style.Width(style.Fill),
								).Children(func() {
									ui.Text(errText).Key("desktop-lyrics-color-error").Style(
										style.FontSize(libraryTextSize(uiCaptionSize)), style.LineHeight(1.4), style.MaxLines(2),
										style.TextColor(func() style.Color { return pal.Get().accent }),
									)
								})
							})
						})
					})
				}
			})
			p.group(T("Window"), func(g settingsGroup) {
				g.row(T("Always on Top"), "", func() {
					a.settingsSwitch(pal, "desktop-lyrics-top", T("Always on Top"), func() bool {
						return !s.DesktopLyricsBelow
					}, nil, func(on bool) {
						s.DesktopLyricsBelow = !on
						a.changed()
					})
				}, settingsRowToggleOption())
				g.row(T("Show Only Over Windows"), T("Hide the lyrics when another app is full screen."), func() {
					a.settingsSwitch(pal, "desktop-lyrics-windowed", T("Show Only Over Windows"), func() bool {
						return s.DesktopLyricsWindowedOnly
					}, nil, func(on bool) {
						s.DesktopLyricsWindowedOnly = on
						a.changed()
					})
				}, settingsRowToggleOption())
			})
			notice := Tf("Lock from the lyrics toolbar. Unlock with %s or the tray menu.", desktopLyricsRecoveryKey)
			p.note(notice, func() {
				ui.Text(notice).Style(
					style.FontSize(libraryTextSize(12)),
					style.TextColor(func() style.Color { return pal.Get().muted }),
					style.LineHeight(1.5), style.Padding(2, 14, 2, 14),
				)
			})
		})
	}

	// 灵动岛设置仅在 macOS 显示。
	if a.notch != nil {
		add("notch", T("Notch Player"), iconLaptop, func(p *settingsPageBuilder) {
			p.group("", func(g settingsGroup) {
				g.row(T("Show the Notch Player"), T("A small player at the notch on top of the screen, which opens as the pointer rests on it"), func() {
					a.settingsSwitch(pal, "notch", T("Show the Notch Player"), func() bool {
						return s.Notch
					}, nil, func(on bool) {
						s.Notch = on
						a.changed()
					})
				}, settingsRowToggleOption())
				g.row(T("Show Activity While Playing"), T("The cover and levels beside the notch, which can cover menu bar icons there"), func() {
					a.settingsSwitch(pal, "activity", T("Show Activity While Playing"), func() bool {
						return s.NotchActivity
					}, func() bool {
						return !s.Notch
					}, func(on bool) {
						s.NotchActivity = on
						a.changed()
					})
				}, settingsRowToggleOption())
				g.row(T("Keep It Showing Without a Notch"), T("When off, move the pointer to the top center of the screen to bring it up, without covering the menu bar"), func() {
					a.settingsSwitch(pal, "virtual", T("Keep It Showing Without a Notch"), func() bool {
						return s.NotchVirtual
					}, func() bool {
						return !s.Notch
					}, func(on bool) {
						s.NotchVirtual = on
						a.changed()
					})
				}, settingsRowToggleOption())
			})
		})
	}

	addPlain("sources", T("Music Sources"), iconNote, func(p *settingsPageBuilder) {
		var names []string
		for _, lib := range a.allLibs {
			names = append(names, lib.name())
		}
		p.block(strings.Join(names, " "), func() {
			for _, lib := range a.allLibs {
				if lib.id == local.ID {
					if a.local != nil {
						a.localCard(lib, pal)
					}
				} else {
					a.sourceCard(lib, pal, a.promptSettingsSignIn)
				}
			}
		})
	})

	addPlain("shortcuts", T("Keyboard Shortcuts"), iconKeyboard, func(p *settingsPageBuilder) {
		a.shortcutSettings(pal, p.block, strings.ToLower(strings.TrimSpace(a.settingsQuery)))
	})

	add("playback", T("Playback"), iconVolume, func(p *settingsPageBuilder) {
		p.group("", func(g settingsGroup) {
			a.choiceRow(g.row, T("Clicking a Track"), T("Keep the queue to insert a new track next and play it immediately. Play All still replaces the queue."), "track-click", T("Clicking a Track"), []string{"Replace with Current List", "Keep Existing Queue"}, func() int {
				if s.KeepQueue {
					return 1
				}
				return 0
			}, func(i int) {
				s.KeepQueue = i == 1
				a.changed()
			})
			qualityLabels := make([]string, len(qualityLevels))
			for i, q := range qualityLevels {
				qualityLabels[i] = q.label
			}
			a.choiceRow(g.row, T("Quality"), T("What's asked of sources that have a choice, from the next song on"), "quality", T("Quality"), qualityLabels, func() int {
				at := 1
				for i, q := range qualityLevels {
					if q.level == s.Quality {
						at = i
					}
				}
				return at
			}, func(i int) {
				s.Quality = qualityLevels[i].level
				a.changed()
			})
			g.row(T("Even Out Loudness"), T("Adjust each song's volume by what its source measured of it, for them to sound as loud as each other"), func() {
				a.settingsSwitch(pal, "normalize", T("Even Out Loudness"), func() bool {
					return s.Normalize
				}, nil, func(on bool) {
					s.Normalize = on
					a.pl.SetVolume(a.volume)
					a.changed()
				})
			}, settingsRowToggleOption())
		})
		p.group(T("Now Playing"), func(g settingsGroup) {
			playerStyleLabels := make([]string, len(playerStyles))
			for i, ps := range playerStyles {
				playerStyleLabels[i] = ps.label
			}
			a.choiceRow(g.row, T("Now Playing Style"), T("Show the song playing as its cover, or as a record or a cassette turning as it plays"), "player-style", T("Now Playing Style"), playerStyleLabels, func() int {
				at := 0
				for i, ps := range playerStyles {
					if ps.id == s.PlayerStyle {
						at = i
					}
				}
				return at
			}, func(i int) {
				s.PlayerStyle = playerStyles[i].id
				a.changed()
				go retroBitmaps() // 播放页显示前已渲染
			})
			if a.anyCan("comments") {
				g.row(T("Top Comments in Quiet Parts"), T("In intros, breaks and outros, a song's top comments show in place of the lyrics"), func() {
					a.settingsSwitch(pal, "hot-comments", T("Top Comments in Quiet Parts"), func() bool {
						return s.HotComments
					}, nil, func(on bool) {
						s.HotComments = on
						a.changed()
					})
				}, settingsRowToggleOption())
			}
		})
	})

	add("cache", T("Cache"), iconDatabase, func(p *settingsPageBuilder) {
		cacheLabels := make([]string, len(cacheLimits))
		for i, l := range cacheLimits {
			cacheLabels[i] = l.label
		}
		p.group("", func(g settingsGroup) {
			a.choiceRow(g.row, T("Song Cache"), Tf("Songs from elsewhere are kept here to play again at once, without the network. %s", a.cacheUsage()), "cache", T("Song Cache"), cacheLabels, func() int {
				at := 2
				for i, l := range cacheLimits {
					if l.mb == s.CacheMB {
						at = i
					}
				}
				return at
			}, func(i int) {
				s.CacheMB = cacheLimits[i].mb
				a.changed()
				a.applyCacheLimit()
			})
			g.row(T("Clear the Cache"), T("Delete all the songs kept here"), func() {
				a.settingsActionButton(pal, settingsButtonSecondary, "clear-cache", T("Clear"), iconTrash, func() bool {
					a.watchModel()
					return a.cacheUsed <= 0
				}, func() {
					a.clearCache()
				})
			})
		})
	})

	if a.captionsShown() && a.anyCan("shows") {
		add("podcasts", T("Podcasts"), iconPodcast, func(p *settingsPageBuilder) {
			p.group("", func(g settingsGroup) { a.captionSettings(pal, g.row) })
		})
	}

	add("experiments", T("Experiments"), iconFlask, func(p *settingsPageBuilder) {
		p.group("", func(g settingsGroup) {
			g.row(T("Smoke on the Progress Bar"), T("The progress bar turns into a light trailing smoke, moving with the music. Uses a little more power."), func() {
				a.settingsSwitch(pal, "smoke", T("Smoke on the Progress Bar"), func() bool {
					return s.Smoke
				}, nil, func(on bool) {
					s.Smoke = on
					a.changed()
				})
			}, settingsRowToggleOption())
			g.row(T("Grow From the Cover"), T("Now Playing opens out of the cover in the player bar and shrinks back into it, rather than sliding up from the bottom"), func() {
				a.settingsSwitch(pal, "grow-from-cover", T("Grow From the Cover"), func() bool {
					return s.GrowFromCover
				}, nil, func(on bool) {
					s.GrowFromCover = on
					a.changed()
				})
			}, settingsRowToggleOption())
		})
	})

	return sections
}
