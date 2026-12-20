package app

import (
	"fmt"
	"math"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/local"
)

// openSettings 首次创建、之后显示设置窗口。
func (a *app) openSettings() {
	if a.win == nil {
		return // 测试中没有应用可显示窗口
	}
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		a.measureCache()
		if a.settingsPage == "shortcuts" && len(a.globalShortcutFailed) > 0 && !a.shortcutRecording() {
			a.applyGlobalShortcuts()
			a.settingsShortcutSeen = false
		}
		return
	}
	a.measureCache()
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:     T("Settings"),
		Width:     780,
		Height:    640,
		MinWidth:  640,
		MinHeight: 420,
		// 侧栏与主窗口一样延伸到窗口按钮下方。
		TitleBarStyle:        mygo.TitleBarHidden,
		TitleBarHeight:       buttonsHeight,
		TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
		// 更换窗口键，避免复用旧窄窗口的尺寸。
		StateKey:        "settings-pages",
		DisableMaximize: true,
		DisableMinimize: true,
		// 设置窗口不使用应用菜单，Linux 和 Windows 下按 Alt 才显示。
		AutoHideMenuBar: true,
		// 与主窗口一样支持材质切换。
		Vibrancy:        mygo.VibrancyGlass,
		Transparent:     true,
		BackgroundColor: materialBackground,
		Content:         ui.View(a.settingsView),
	})
	if runtime.GOOS != "darwin" {
		// 设置窗口不使用应用菜单，显式清空以避免 Windows/Linux 继承主菜单加速键。
		a.settingsWin.SetMenu(mygo.NewMenu(nil))
	}
	a.applyWindowMaterial()
	a.settingsWin.OnBlur(func() {
		a.cancelShortcutRecordingOnBlur()
	})
	a.settingsWin.OnClosed(func() {
		a.settingsWin = nil
		if a.signIn.inSettings {
			a.signIn.open = false
		}
		a.endShortcutRecording(true)
		a.settingsToast, a.settingsToastErr = "", false
		a.modelChanged()
		a.syncDock()
	})
	a.syncDock()
}

// openSourceSettings 打开设置中的内置音源页。
func (a *app) openSourceSettings() {
	a.settingsPage = "sources"
	a.setSettingsQuery("")
	a.openSettings()
	a.redraw()
}

// changed 应用并保存设置。
func (a *app) changed() {
	a.settings.save()
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	if a.settings.WindowMaterial != a.material {
		a.applyWindowMaterial()
	}
	if a.lyricsWin != nil {
		// 置顶和全屏避让在歌词窗口打开时立即生效。
		a.desktopApplyTop()
		a.desktopForegroundChanged()
	}
	a.redraw()
}

// systemLanguages 可由测试替换。
var systemLanguages = func() []string { return mygo.App.PreferredLanguages() }

// setLanguage 更新后续视图，并重建菜单及音源生成的本地化内容。
func (a *app) setLanguage(code string) {
	a.settings.Language = code
	i18n.SetLanguage(i18n.Resolve(code, systemLanguages()))
	a.changed()
	if a.win != nil {
		a.setMenu()
		a.refreshTray()
	}
	if a.settingsWin != nil {
		a.settingsWin.SetTitle(T("Settings"))
	}
	if lib := a.libOf(local.ID); lib != nil {
		a.libraryChanged(lib)
	}
	// 内置在线音源也会生成翻译后的标题，切换语言后重新加载。
	for _, lib := range a.allLibs {
		if lib.id == local.ID {
			continue
		}
		if lib == a.library {
			a.libraryChanged(lib)
		} else {
			lib.started = false
		}
	}
}

// choiceNames binds a select to translated option names, sized to the longest
// option so a longer choice is not cut off and changing it does not move rows.
func (a *app) choiceNames(key, label string, names []string, atFn func() int, onChange func(int)) {
	c := ui.Current()
	chosen := ui.NewSignal(names[max(atFn(), 0)])
	ui.Watch(func() int {
		a.watchModel()
		return atFn()
	}, func(idx, _ int) {
		if idx >= 0 && idx < len(names) && chosen.Peek() != names[idx] {
			chosen.Set(names[idx])
		}
	})
	ui.Select(chosen, names).Key(key).Label(label).
		Style(settingsControlWidthAttr(c, settingsRowRegular, settingsChoiceWidthFn(names)), style.FontSize(libraryTextSize(13))).
		OnChange(func() {
			v := chosen.Peek()
			for i, n := range names {
				if n == v {
					onChange(i)
					return
				}
			}
		})
}

// choice translates option labels and binds the select.
func (a *app) choice(key, label string, labels []string, atFn func() int, onChange func(int)) {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = T(l)
	}
	a.choiceNames(key, label, names, atFn, onChange)
}

func (a *app) choiceRow(row settingsRow, title, desc, key, label string, labels []string, atFn func() int, onChange func(int)) {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = T(l)
	}
	row(title, desc, func() { a.choiceNames(key, label, names, atFn, onChange) }, settingsRowPreferred(settingsChoiceWidthFn(names)))
}

// settingsSwitch 绑定一个独立开关，不重复渲染行左侧已有的文字标签。
func (a *app) settingsSwitch(key, label string, get func() bool, disabled func() bool, onChange func(bool)) {
	on := ui.NewSignal(get())
	ui.Watch(func() bool {
		a.watchModel()
		return get()
	}, func(v, _ bool) {
		if on.Peek() != v {
			on.Set(v)
		}
	})
	sw := ui.Switch(on, "").Key(key).Label(label).OnChange(func() {
		onChange(on.Peek())
	})
	if disabled != nil {
		sw.Disabled(func() bool {
			a.watchModel()
			return disabled()
		})
	}
}

// settingsRow 描述可搜索的设置名称、说明和控件。
// settingsBlock 为其他设置内容提供搜索文本。
type settingsBlock func(text string, draw func())

// settingsSection 通过 row 和 block 描述页面，搜索时可遍历而不绘制。
type settingsSection struct {
	id, title string
	icon      *ui.SVG
	build     func(row settingsRow, block settingsBlock)
	plain     bool // 内容本身是卡片列表，不再套一层分组
}

// settingsMatch 使用已转小写的查询匹配任一文本。
func settingsMatch(query string, texts ...string) bool {
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), query) {
			return true
		}
	}
	return false
}

func (a *app) settingsView() {
	c := ui.Current()
	type themePair struct {
		t *ui.Theme
		p palette
	}
	initPair := ui.Untrack(func() themePair {
		t, p := a.computeTheme(c.Theme(), false)
		return themePair{t: t, p: p}
	})
	chrome := ui.NewSignalFunc(initPair.t, func(x, y *ui.Theme) bool { return reflect.DeepEqual(x, y) })
	palSig := ui.NewSignal(initPair.p)
	toastH := ui.NewSignal[float32](0)
	qSig := a.settingsQuerySignal()
	if ui.Untrack(func() bool { return a.settings.translucentOf(c) }) {
		c.Root().Style(style.Background(style.Transparent))
	} else {
		c.Root().Style(style.Background(initPair.p.sidebar))
	}

	if a.win == nil {
		// 测试可能直接改写 a.settingsQuery 而不经输入框；仅在无窗口的 headless 视图下定期同步。
		var cancel func()
		var syncTestState func()
		syncTestState = func() {
			if qSig.Peek() != a.settingsQuery {
				qSig.Set(a.settingsQuery)
				a.modelChanged()
			}
			cancel = c.After(200*time.Millisecond, syncTestState)
		}
		cancel = c.After(200*time.Millisecond, syncTestState)
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	}

	type settingsChromeKey struct {
		rev                uint64
		dark               bool
		vibrancy           bool
		highContrast       bool
		reduceTransparency bool
		textScale          float32
	}
	ui.Watch(func() settingsChromeKey {
		return settingsChromeKey{
			rev:                a.watchModel(),
			dark:               c.Theme().Dark,
			vibrancy:           c.Vibrancy().Get(),
			highContrast:       c.Preferences().HighContrast,
			reduceTransparency: c.Preferences().ReduceTransparency,
			textScale:          c.Preferences().TextScale,
		}
	}, func(_, _ settingsChromeKey) {
		nextTheme, p := a.computeThemeOf(c, c.Theme(), false)
		palSig.Set(p)
		chrome.Set(nextTheme)
		if ui.Untrack(func() bool { return a.settings.translucentOf(c) }) {
			c.Root().Style(style.Background(style.Transparent))
		} else {
			c.Root().Style(style.Background(p.sidebar))
		}
		if qSig.Peek() != a.settingsQuery {
			qSig.Set(a.settingsQuery)
		}
		if a.settingsToast != "" {
			c.Post(func() {
				if a.settingsToast == "" {
					return
				}
				kind := toastTypeInfo
				if a.settingsToastErr {
					kind = toastTypeError
				}
				msg := a.settingsToast
				a.settingsToast, a.settingsToastErr = "", false
				c.AddToast(ui.Toast{ID: msg, Title: msg, Type: kind})
			})
		}
		q := strings.ToLower(strings.TrimSpace(a.settingsQuery))
		if a.settingsPage == "shortcuts" && q == "" && !a.settingsShortcutSeen {
			a.settingsShortcutSeen = true
			if a.globalShortcutProblem() {
				a.settingsShortcutTab = 1
				a.modelChanged()
			}
		}
	})

	currentSection := func(sections []settingsSection) settingsSection {
		cur := sections[0]
		for _, sec := range sections {
			if sec.id == a.settingsPage {
				cur = sec
			}
		}
		return cur
	}
	shortcutTabsFn := func() bool {
		a.watchModel()
		return a.settingsPage == "shortcuts" && strings.TrimSpace(a.settingsQuery) == ""
	}
	type tabKey struct {
		tab       int
		hasGlobal bool
		hasFailed bool
		hasErr    bool
		lang      string
		dark      bool
	}

	ui.Themed(chrome).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent)).Children(func() {
		ui.DynamicOn(func() bool {
			a.watchModel()
			return a.shortcutRecording()
		}, func(recording bool) {
			if recording {
				// 即使焦点离开录入按钮（如点到空白处），Esc 与退格/删除仍能立即退出或清除。
				ui.Shortcut(0, ui.KeyEscape, func() {
					a.endShortcutRecording(true)
					a.modelChanged()
				})
				ui.Shortcut(0, ui.KeyBackspace, func() {
					a.clearRecordingShortcut()
					a.modelChanged()
				})
				ui.Shortcut(0, ui.KeyDelete, func() {
					a.clearRecordingShortcut()
					a.modelChanged()
				})
			} else {
				ui.Shortcut(ui.Cmd, ui.KeyW, func() {
					if a.settingsWin != nil {
						a.settingsWin.Close()
					}
				})
				ui.Shortcut(ui.Cmd, ui.KeyF, func() {
					if a.settingsSearchBox.Valid() {
						a.settingsSearchBox.Focus()
					}
				})
			}
		})

		ui.Box().Key("settings-shell").Style(
			style.Width(style.Fill), style.Height(style.Fill),
			style.Background(func() style.Color {
				p := palSig.Get()
				prefs := c.Preferences()
				if prefs.ReduceTransparency || prefs.HighContrast {
					return p.solidShell()
				}
				return p.sidebar
			}),
		).Children(func() {
			ui.Row().Style(
				style.Position(style.Absolute),
				style.Top(shellInset), style.Left(shellInset), style.Right(shellInset), style.Bottom(shellInset),
				style.Align(style.Stretch), style.Gap(shellGap),
			).Children(func() {
				ui.Column().Key("settings-sidebar").Style(
					style.Width(func() style.Length { return style.Px(settingsSidebarWidthOf(c)) }), style.NoShrink(true), style.Gap(6),
					style.Dynamic(func() style.Attr {
						return style.Padding(mainSidebarTop(c.TitleBar().Get()), 6, 12, 6)
					}),
				).DragWindow().Children(func() {
					a.settingsSearch(palSig)
					navScroll := ensureScroll(&a.settingsNavScroll)
					ui.ScrollView().Key("settings-nav").Role(ui.RoleNavigation).Label(T("Settings")).TrackScroll(navScroll).Style(
						style.Grow(1), style.Width(style.Fill), style.Padding(2, 4), style.Gap(4),
					).Children(func() {
						type navKey struct {
							page        string
							searching   bool
							lang        string
							hasNotch    bool
							hasDesktop  bool
							hasPodcasts bool
							hasMaterial bool
						}
						ui.DynamicOn(func() navKey {
							a.watchModel()
							return navKey{
								page:        a.settingsPage,
								searching:   strings.TrimSpace(a.settingsQuery) != "",
								lang:        a.settings.Language,
								hasNotch:    a.notch != nil,
								hasDesktop:  desktopLyricsAvailable(),
								hasPodcasts: a.captionsShown() && a.anyCan("shows"),
								hasMaterial: windowMaterialAvailable,
							}
						}, func(nk navKey) {
							sections := a.settingsSections(palSig)
							cur := currentSection(sections)
							for _, sec := range sections {
								a.settingsNavItem(palSig, sec, !nk.searching && sec.id == cur.id)
							}
						})
					})
				})
				ui.Column().Key("settings-panel").Style(
					style.Grow(1), style.MinWidth(0), style.Height(style.Fill),
					style.Radius(uiPanelRadius), style.Overflow(style.Clip),
					style.BorderWidth(shellBorder),
					style.BorderColor(func() style.Color { return palSig.Get().hairline }),
					style.Background(func() style.Color { return palSig.Get().paper() }),
				).Children(func() {
					ui.Row().Key("settings-header").Style(
						style.Width(style.Fill),
						style.MinHeight(func() style.Length { return style.Px(settingsHeaderHeight(c)) }),
						style.Align(style.Center),
						style.Dynamic(func() style.Attr {
							side := settingsPagePad(c)
							right := max(side, c.TitleBar().Get().Right+12)
							return style.Padding(0, right, 0, side)
						}),
					).DragWindow().Children(func() {
						ui.Text(func() string {
							a.watchModel()
							if strings.TrimSpace(a.settingsQuery) != "" {
								return T("Search Results")
							}
							sections := a.settingsSections(palSig)
							return currentSection(sections).title
						}).Role(ui.RoleHeading).Level(1).Style(
							style.FontSize(libraryTextSize(16)), style.FontWeight(700),
							style.LineHeight(1.25), style.MaxLines(2), style.Grow(1), style.MinWidth(0),
						)
					})
					ui.Show(shortcutTabsFn, func() {
						ui.DynamicOn(func() tabKey {
							a.watchModel()
							return tabKey{
								tab:       a.settingsShortcutTab,
								hasGlobal: len(a.settings.GlobalShortcuts) > 0,
								hasFailed: len(a.globalShortcutFailed) > 0,
								hasErr:    a.globalShortcutError != "",
								lang:      a.settings.Language,
								dark:      palSig.Get().dark,
							}
						}, func(k tabKey) {
							ui.Column().Key("shortcut-toolbar").Style(
								style.Width(style.Fill), style.Gap(6), style.Padding(0, 0, 8, 0),
							).Children(func() {
								ui.Box().Style(
									style.Width(style.Fill),
									style.Dynamic(func() style.Attr {
										side := settingsPagePad(c)
										return style.Padding(0, side, 0, side)
									}),
								).Children(func() {
									a.shortcutTabBar(palSig.Peek(), k.tab)
								})
								ui.Box().Style(
									style.Width(style.Fill),
									style.Dynamic(func() style.Attr {
										side := settingsPagePad(c)
										return style.Padding(0, side, 0, side)
									}),
								).Children(func() {
									a.shortcutFeedbackSlot(palSig, k.tab == 1)
								})
							})
						})
					})
					ui.Box().Style(style.Width(style.Fill), style.Height(shellBorder), style.Background(func() style.Color { return palSig.Get().hairline }))
					scroll := ensureScroll(&a.settingsScroll)
					scrollKeyFn := func() string {
						a.watchModel()
						q := strings.ToLower(strings.TrimSpace(a.settingsQuery))
						k := a.settingsPage + "\x00" + q
						if a.settingsPage == "shortcuts" && q == "" {
							k += fmt.Sprint(a.settingsShortcutTab)
						}
						return k
					}
					ui.Watch(scrollKeyFn, func(next, prev string) {
						if prev != "" && next != prev {
							scroll.ScrollTo(0, 0)
						}
					})
					ui.ScrollView().Key("settings-scroll").TrackScroll(scroll).KeepScrollbars(true).ScrollbarAxes(false, true).Style(
						style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(8),
						style.Dynamic(func() style.Attr {
							side := settingsPagePad(c)
							// 滚到底时最后一张卡片要留在提示上方；长错误会折成多行，
							// 因此至少为当前提示的可见高度让出空间。
							bottom := settingsBottomPad(c)
							if h := toastH.Get(); h > 0 {
								// Leave the final card's bottom padding and
								// rounded border clear of the toast too.
								bottom = max(bottom, h+16)
							}
							return style.Padding(16, side, bottom, side)
						}),
					).Children(func() {
						type bodyKey struct {
							page, query, lang string
							tab               int
							customColor       bool
							hasNotch          bool
							hasDesktop        bool
							hasPodcasts       bool
							hasComments       bool
							hasMaterial       bool
							dark              bool
							shortcutState     string
							cacheUsed         int64
							rev               uint64
						}
						ui.DynamicOn(func() bodyKey {
							rev := a.watchModel()
							p := palSig.Get()
							q := strings.ToLower(strings.TrimSpace(a.settingsQuery))
							k := bodyKey{
								page:        a.settingsPage,
								query:       q,
								lang:        a.settings.Language,
								tab:         a.settingsShortcutTab,
								customColor: a.settings.DesktopLyricsColor == "custom",
								hasNotch:    a.notch != nil,
								hasDesktop:  desktopLyricsAvailable(),
								hasPodcasts: a.captionsShown() && a.anyCan("shows"),
								hasComments: a.anyCan("comments"),
								hasMaterial: windowMaterialAvailable,
								dark:        p.dark,
							}
							if q != "" || a.settingsPage == "shortcuts" {
								k.shortcutState = a.shortcutsStateKey()
							}
							if q != "" || a.settingsPage == "cache" {
								k.cacheUsed = a.cacheUsed
							}
							if a.settingsPage == "sources" || a.settingsPage == "podcasts" {
								k.rev = rev
							} else if q != "" {
								for _, sec := range a.settingsSections(palSig) {
									if (sec.id == "sources" || sec.id == "podcasts") && a.settingsFinds(sec, q) {
										k.rev = rev
										break
									}
								}
							}
							return k
						}, func(k bodyKey) {
							sections := a.settingsSections(palSig)
							cur := currentSection(sections)
							if k.query == "" {
								a.settingsGroup(palSig, cur, "", "")
								return
							}
							found := false
							for _, sec := range sections {
								if a.settingsFinds(sec, k.query) {
									found = true
									a.settingsGroup(palSig, sec, sec.title, k.query)
								}
							}
							if !found {
								ui.Text(T("No settings found")).Style(
									style.FontSize(libraryTextSize(13.5)),
									style.TextColor(func() style.Color { return palSig.Get().muted }),
									style.Margin(8, 4, 0, 4),
								)
							}
						})
					})
				})
			})
		})

		type signInKey struct {
			inSettings bool
			p          palette
		}
		ui.DynamicOn(func() signInKey {
			a.watchDialogs()
			return signInKey{inSettings: a.signIn.inSettings, p: palSig.Peek()}
		}, func(k signInKey) {
			if k.inSettings {
				a.signInDialog(k.p)
			}
		})

		appToastViewport(
			func() palette { return palSig.Peek() },
			func() float32 { return shellInset + settingsSidebarWidthOf(c) + shellGap },
			func() float32 { return shellInset },
			func() float32 { return shellInset + 16 },
			380,
			func(h float32) {
				if math.Abs(float64(toastH.Peek()-h)) > 0.5 {
					toastH.Set(h)
				}
			},
		)
	})
}

const settingsSidebarWidth = 220

// settingsBottomPad 按当前文本缩放给视口内的 Toast 留出位置，滚到底时
// 最后一张卡片不会被它盖住。
func settingsBottomPad(c *ui.Context) float32 {
	return max(60, float32(math.Ceil(float64(24+18+12.5*textScaleNow(c)*1.4))))
}

// settingsSearch 跨全部设置页面搜索。
func (a *app) settingsSearch(pal *ui.Signal[palette]) {
	qSig := a.settingsQuerySignal()
	var field ui.Element
	field = ui.Row().Key("settings-search-field").Ref(&field).Style(
		style.Width(style.Fill), style.MinHeight(30), style.Radius(uiControlRadius),
		style.Align(style.Center), style.Gap(6), style.Padding(5, 9),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			if field.Valid() && field.FocusWithin() {
				return style.Of(
					style.Background(p.raised),
					style.BorderWidth(1),
					style.BorderColor(p.focus),
					style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 2, Color: p.focus.Alpha(0.35)}),
				)
			}
			return style.Of(
				style.Background(p.surface),
				style.BorderWidth(1),
				style.BorderColor(p.controlBorder),
				style.Shadow(style.BoxShadow{}),
			)
		}),
	).OnClick(func() {
		if a.settingsSearchBox.Valid() {
			a.settingsSearchBox.Focus()
		}
	})
	field.Children(func() {
		ui.Icon(iconSearch).Style(
			style.Width(14), style.Height(14), style.NoShrink(true),
			style.TextColor(func() style.Color { return pal.Get().muted }),
		).IgnoreInput(true)
		ui.TextInputBase(qSig).
			Placeholder(func() string {
				a.watchModel()
				return T("Search")
			}).
			OnChange(func() {
				a.settingsQuery = qSig.Peek()
				a.modelChanged()
			}).
			Key("search").Ref(&a.settingsSearchBox).
			Style(
				style.Grow(1), style.MinWidth(0), style.Padding(0), style.MinHeight(0),
				style.Background(style.Transparent), style.BorderWidth(0),
				style.FontSize(libraryTextSize(13)),
			).
			Label(func() string {
				a.watchModel()
				return T("Search Settings")
			})
	})
}

// settingsNavItem 打开设置页并退出搜索。
func (a *app) settingsNavItem(pal *ui.Signal[palette], sec settingsSection, selected bool) {
	b := ui.ButtonBase().Key(sec.id).AccessSelected(selected).Style(
		style.MinHeight(32), style.Padding(6, 9), style.Gap(9), style.Radius(uiControlRadius),
		style.Align(style.Start), style.Justify(style.Start),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			if selected {
				return style.Background(p.selected)
			}
			return style.Hover(style.Background(p.hover))
		}),
	).Label(sec.title)
	b.Children(func() {
		ui.Icon(sec.icon).Style(
			style.Width(15), style.Height(15), style.NoShrink(true), style.Margin(2, 0, 0, 0),
			style.TextColor(func() style.Color {
				p := pal.Get()
				if selected {
					return p.accent
				}
				return p.muted
			}),
		)
		ui.Text(sec.title).TooltipTruncated().Style(
			style.FontSize(libraryTextSize(13)), style.FontWeight(500), style.LineHeight(1.3),
			style.MaxLines(1), style.Shrink(1), style.MinWidth(0),
		)
	})
	secID := sec.id
	b.OnClick(func() {
		a.settingsPage = secID
		a.setSettingsQuery("")
		a.settingsShortcutSeen = false
		a.shortcutFocus = ""
		a.endShortcutRecording(true)
		if secID == "shortcuts" && len(a.globalShortcutFailed) > 0 {
			a.applyGlobalShortcuts()
		}
		a.modelChanged()
	})
}

// settingsFinds 在页面名称匹配时选择整页，否则匹配页内项目。
func (a *app) settingsFinds(sec settingsSection, query string) bool {
	if settingsMatch(query, sec.title) {
		return true
	}
	found := false
	sec.build(func(label, desc string, _ func(), _ ...settingsRowOption) {
		found = found || settingsMatch(query, label, desc)
	}, func(text string, _ func()) {
		found = found || settingsMatch(query, text)
	})
	return found
}

// settingsGroup 按查询过滤分区行，并按需显示标题。
func (a *app) settingsGroup(pal *ui.Signal[palette], sec settingsSection, title, query string) {
	if title != "" {
		ui.Text(title).Style(
			style.FontSize(libraryTextSize(12)), style.FontWeight(600), style.LineHeight(1.3),
			style.TextColor(func() style.Color { return pal.Get().muted }),
			style.Margin(14, 4, 4, 4),
		)
	}
	all := query == "" || settingsMatch(query, sec.title)
	draw := func() {
		sec.build(func(label, desc string, control func(), options ...settingsRowOption) {
			if all || settingsMatch(query, label, desc) {
				settingsRowView(pal, label, desc, control, options...)
			}
		}, func(text string, draw func()) {
			if all || settingsMatch(query, text) {
				draw()
			}
		})
	}
	// 音源页每项已有自己的卡片，再包一层边框和分隔线会显得很重。
	if sec.plain {
		ui.Column().Key(sec.id).Style(style.Gap(10)).Children(draw)
		return
	}
	p := pal.Peek()
	ui.Column().Key(sec.id).Style(
		style.Radius(uiPanelRadius),
		style.Background(func() style.Color { return pal.Get().raised }),
		style.BorderWidth(1),
		style.BorderColor(func() style.Color { return pal.Get().hairline }),
	).Dividers(style.Rule{Width: 1, Color: p.hairline}).Children(draw)
}

// updateRow shows the version state and its one follow-up action. The action
// slot is sized from the longest possible label at this text scale, and moves
// below the status when the row is narrow.
func (a *app) updateRow(pal *ui.Signal[palette]) {
	c := ui.Current()
	status := func() (text string, bad, busy bool, progress float64) {
		a.watchUpdate()
		return a.updateStatus()
	}
	preferred := func(_ *ui.Context, scale float32) float32 {
		return max(
			settingsActionWidth(T("Restart"), 13, scale),
			settingsActionWidth(T("Retry"), 13, scale),
			settingsActionWidth("100%", 11.5, scale),
		)
	}
	ui.DynamicOn(func() settingsRowMetrics {
		return settingsRowMetricsFor(c, settingsRowRegular, preferred)
	}, func(m settingsRowMetrics) {
		statusBlock := func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text(func() string {
					text, _, _, _ := status()
					return text
				}).Style(style.FontSize(libraryTextSize(12.5)), style.LineHeight(1.35), style.TextColor(func() style.Color {
					_, bad, _, _ := status()
					if bad {
						return pal.Get().accent
					}
					return pal.Get().muted
				}))
				// The track and fill always exist so the progress line never
				// changes the row's height.
				ui.Box().Style(
					style.Height(3), style.Radius(2), style.Width(style.Fill), style.Overflow(style.Clip),
					style.Background(func() style.Color {
						_, _, busy, _ := status()
						if busy {
							return pal.Get().hairline
						}
						return style.Transparent
					}),
				).Children(func() {
					ui.Box().Style(
						style.Height(3), style.Radius(2),
						style.Background(func() style.Color { return pal.Get().accent }),
						style.Width(func() style.Length {
							_, _, busy, progress := status()
							if !busy || progress <= 0 {
								return style.Px(0)
							}
							return style.Percent(float32(progress * 100))
						}),
					)
				})
			})
		}
		actionSlot := func() {
			ui.Box().Style(
				style.Width(style.Px(preferred(c, m.scale))), style.NoShrink(true),
				style.Align(style.Center), style.Justify(style.End),
			).Children(func() {
				ui.Show(func() bool {
					a.watchUpdate()
					return a.upd.ready
				}, func() {
					ui.PrimaryButton(T("Restart")).Key("restart-update").
						Style(style.Width(style.Fill), style.FontSize(libraryTextSize(13))).OnClick(a.restartForUpdate)
				})
				ui.Show(func() bool {
					a.watchUpdate()
					return !a.upd.ready && a.upd.err != "" && !a.upd.checking && !a.upd.downloading
				}, func() {
					ui.Button(T("Retry")).Key("retry-update").
						Style(style.Width(style.Fill), style.FontSize(libraryTextSize(13))).
						OnClick(func() { a.checkUpdates(true) })
				})
				ui.Show(func() bool {
					a.watchUpdate()
					return a.upd.downloading
				}, func() {
					ui.Text(func() string {
						a.watchUpdate()
						return a.updateProgressLabel()
					}).Style(style.FontSize(libraryTextSize(11.5)), style.FontFeatures("tnum"), style.TextColor(func() style.Color { return pal.Get().faint }))
				})
			})
		}
		if m.stacked {
			ui.Column().Style(style.Padding(9, 16), style.Gap(8), style.Align(style.Start), style.MinHeight(42)).Children(func() {
				statusBlock()
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.Start)).Children(actionSlot)
			})
			return
		}
		ui.Row().Style(style.Padding(9, 16), style.Gap(14), style.Align(style.Start), style.MinHeight(42)).Children(func() {
			statusBlock()
			ui.Row().Style(style.NoShrink(true), style.Align(style.Start)).Children(actionSlot)
		})
	})
}

// settingsSections 只包含当前平台适用的页面。
func (a *app) settingsSections(pal *ui.Signal[palette]) []settingsSection {
	s := &a.settings
	var sections []settingsSection
	add := func(id, title string, icon *ui.SVG, build func(row settingsRow, block settingsBlock)) {
		sections = append(sections, settingsSection{id: id, title: title, icon: icon, build: build})
	}
	addPlain := func(id, title string, icon *ui.SVG, build func(row settingsRow, block settingsBlock)) {
		add(id, title, icon, build)
		sections[len(sections)-1].plain = true
	}

	add("general", T("General"), iconSettings, func(row settingsRow, block settingsBlock) {
		follow := T("Follow System")
		languageNames := []string{follow}
		for _, l := range i18n.Languages {
			languageNames = append(languageNames, l.Name)
		}
		row(T("Language"), "", func() {
			chosen := follow
			for _, l := range i18n.Languages {
				if l.Code == s.Language {
					chosen = l.Name
				}
			}
			chosenSig := ui.NewSignal(chosen)
			ui.Select(chosenSig, languageNames).Key("language").Label(T("Language")).
				Style(settingsControlWidthAttr(ui.Current(), settingsRowRegular, settingsChoiceWidthFn(languageNames)), style.FontSize(libraryTextSize(13))).
				OnChange(func() {
					v := chosenSig.Peek()
					code := i18n.System
					for _, l := range i18n.Languages {
						if l.Name == v {
							code = l.Code
						}
					}
					a.setLanguage(code)
				})
		}, settingsRowPreferred(settingsChoiceWidthFn(languageNames)))
		appearanceLabels := []string{T("System"), T("Light"), T("Dark")}
		appearanceModes := []string{"system", "light", "dark"}
		row(T("Appearance"), "", func() {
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
			fill := ui.Untrack(func() bool { _, equal := settingsSegmentedLayout(c, appearanceLabels); return equal })
			seg := ui.Segmented(appearance, appearanceLabels[0], appearanceLabels[1], appearanceLabels[2])
			if fill {
				seg.FillEqually()
			}
			seg.Key("appearance").Label(T("Appearance")).
				Style(style.Width(func() style.Length {
					w, _ := settingsSegmentedLayout(c, appearanceLabels)
					return style.Px(w)
				}), style.FontSize(libraryTextSize(13))).
				OnChange(func() {
					next := appearance.Peek()
					if next < 0 || next >= len(appearanceModes) {
						return
					}
					s.Appearance = appearanceModes[next]
					a.changed()
				})
		}, settingsRowPreferred(settingsSegmentedWidthFn(appearanceLabels)))
		// 材质依赖系统合成器，Linux 只保留不透明外观。
		if windowMaterialAvailable {
			materials := []struct{ id, label string }{{"glass", "Glass"}, {"transparent", "Transparent"}, {"opaque", "Opaque"}}
			materialLabels := make([]string, len(materials))
			for i, m := range materials {
				materialLabels[i] = m.label
			}
			a.choiceRow(row, T("Window Material"), materialDescription(), "material", T("Window Material"), materialLabels, func() int {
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
			row(T("Material Opacity"), T("Higher opacity keeps text easier to read."), func() {
				opSig := ui.NewSignal(s.materialOpacityValue())
				ui.Watch(func() float64 {
					a.watchModel()
					return s.materialOpacityValue()
				}, func(v, _ float64) {
					if opSig.Peek() != v {
						opSig.Set(v)
					}
				})
				ui.Row().Style(settingsControlWidthAttr(ui.Current(), settingsRowRegular, settingsDefaultControlWidth), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Slider(opSig, materialMinOpacity, materialMaxOpacity).Key("material-opacity").
						Step(materialOpacityStep).Style(style.Grow(1), style.MinWidth(0)).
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
		block(T("Wallpaper")+" "+wallpaperDesc, func() {
			settingsRowFeedback(pal, T("Wallpaper"), wallpaperDesc, func() {
				ui.Column().Style(style.Align(style.Start), style.Gap(8)).Children(func() {
					ui.Button(T("Choose Wallpaper")).Key("choose-wallpaper").Style(style.FontSize(libraryTextSize(13))).
						Disabled(func() bool {
							a.watchModel()
							return a.wallpaper.busy
						}).
						OnClick(func() {
							a.chooseWallpaper()
						})
					ui.Button(T("Remove Wallpaper")).Key("clear-wallpaper").Style(style.FontSize(libraryTextSize(13))).
						Disabled(func() bool {
							a.watchModel()
							return s.Wallpaper == "" && !a.wallpaper.busy
						}).
						OnClick(func() {
							a.clearWallpaper()
						})
				})
			}, func() string {
				a.watchModel()
				return a.wallpaper.err
			})
		})
		row(T("Wallpaper Visibility"), T("Lower visibility keeps text easier to read."), func() {
			opSig := ui.NewSignal(s.WallpaperOpacity)
			ui.Watch(func() float64 {
				a.watchModel()
				return s.WallpaperOpacity
			}, func(v, _ float64) {
				if opSig.Peek() != v {
					opSig.Set(v)
				}
			})
			ui.Slider(opSig, 0, 0.5).Key("wallpaper-opacity").Step(0.05).Style(settingsControlWidthAttr(ui.Current(), settingsRowRegular, settingsDefaultControlWidth)).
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
		playerStyleLabels := make([]string, len(playerStyles))
		for i, ps := range playerStyles {
			playerStyleLabels[i] = ps.label
		}
		a.choiceRow(row, T("Now Playing Style"), T("Show the song playing as its cover, or as a record or a cassette turning as it plays"), "player-style", T("Now Playing Style"), playerStyleLabels, func() int {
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
		closeLabels := make([]string, len(closeActions))
		for i, action := range closeActions {
			closeLabels[i] = action.label
		}
		a.choiceRow(row, T("When Closing the Main Window"), "", "close-action", T("When Closing the Main Window"), closeLabels, func() int {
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
			a.choiceRow(row, T("App Icon"), T("Shown in the menu bar, it opens the window again after you close it"), "app-icon", T("App Icon"), appIconLabels, func() int {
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

		// 更新在后台静默完成；这里只有开关和一行状态，健康时不占额外空间。
		// 开发版与包管理器安装的版本不能自更新，整张卡片都不出现。
		if !a.upd.unsupported {
			row(T("Automatic Updates"), T("Downloads and installs updates in the background. Playback isn't interrupted."), func() {
				a.settingsSwitch("auto-update", T("Automatic Updates"), func() bool { return !s.NoAutoUpdate },
					func() bool { return a.upd.unsupported }, func(on bool) {
						s.NoAutoUpdate = !on
						a.changed()
						if on {
							a.checkUpdates(false)
						}
					})
			}, settingsRowToggleOption())
			block(T("Updates"), func() { a.updateRow(pal) })
		}
	})

	// 独立桌面歌词只在 Windows 提供，其他平台核实窗口能力后再开放。
	if desktopLyricsAvailable() {
		add("desktop-lyrics", T("Desktop Lyrics"), iconLyrics, func(row settingsRow, block settingsBlock) {
			// 开关在播放栏和托盘，设置页只负责样式；悬停歌词窗口也能直接调整。
			block(T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them."), func() {
				ui.Text(T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them.")).Style(
					style.FontSize(libraryTextSize(12)),
					style.TextColor(func() style.Color { return pal.Get().muted }),
					style.LineHeight(1.5), style.Padding(12, 16),
				)
			})
			modeLabels := make([]string, len(desktopLyricModes))
			for i, mode := range desktopLyricModes {
				modeLabels[i] = mode.label
			}
			a.choiceRow(row, T("Lyrics Scroll Mode"), "", "lyrics-mode", T("Lyrics Scroll Mode"), modeLabels, func() int {
				return desktopLyricsModeIndex(s.desktopLyricsModeID())
			}, func(i int) {
				s.DesktopLyricsMode = desktopLyricModes[i].id
				a.changed()
			})
			lineLabels := []string{T("One Line"), T("Two Lines")}
			row(T("Desktop Lyrics Lines"), T("One line shows the current lyric; two also show the next."), func() {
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
				fill := ui.Untrack(func() bool { _, equal := settingsSegmentedLayout(c, lineLabels); return equal })
				seg := ui.Segmented(lines, lineLabels[0], lineLabels[1])
				if fill {
					seg.FillEqually()
				}
				seg.Key("lyrics-lines").Label(T("Desktop Lyrics Lines")).
					Style(style.Width(func() style.Length {
						w, _ := settingsSegmentedLayout(c, lineLabels)
						return style.Px(w)
					}), style.FontSize(libraryTextSize(13))).
					OnChange(func() {
						s.DesktopLyricsSingle = lines.Peek() == 0
						a.changed()
					})
			}, settingsRowPreferred(settingsSegmentedWidthFn(lineLabels)))
			appearanceLabels := []string{T("Light"), T("Dark")}
			row(T("Desktop Lyrics Appearance"), "", func() {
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
				fill := ui.Untrack(func() bool { _, equal := settingsSegmentedLayout(c, appearanceLabels); return equal })
				seg := ui.Segmented(appearance, appearanceLabels[0], appearanceLabels[1])
				if fill {
					seg.FillEqually()
				}
				seg.Key("lyrics-appearance").Label(T("Desktop Lyrics Appearance")).
					Style(style.Width(func() style.Length {
						w, _ := settingsSegmentedLayout(c, appearanceLabels)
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
			row(T("Font Size"), "", func() {
				sizeSig := ui.NewSignal(s.desktopLyricsSize())
				ui.Watch(func() float64 {
					a.watchModel()
					return s.desktopLyricsSize()
				}, func(v, _ float64) {
					if sizeSig.Peek() != v {
						sizeSig.Set(v)
					}
				})
				ui.Slider(sizeSig, desktopLyricsMinSize, desktopLyricsMaxSize).Key("desktop-lyrics-size").Step(1).
					Style(settingsControlWidthAttr(ui.Current(), settingsRowRegular, settingsDefaultControlWidth)).
					Label(T("Desktop Lyrics Font Size")).OnChange(func() {
					s.DesktopLyricsSize = sizeSig.Peek()
					a.changed()
				})
			})
			colorLabels := make([]string, len(desktopLyricColors))
			for i, color := range desktopLyricColors {
				colorLabels[i] = color.label
			}
			a.choiceRow(row, T("Text Color"), "", "desktop-lyrics-color", T("Text Color"), colorLabels, func() int {
				return desktopLyricsColorIndex(s.DesktopLyricsColor)
			}, func(i int) {
				s.DesktopLyricsColor = desktopLyricColors[i].id
				a.changed()
			})
			if s.DesktopLyricsColor == "custom" {
				customWidth := func(_ *ui.Context, scale float32) float32 {
					return max(190, 120*scale+60)
				}
				row(T("Custom Lyrics Color"), "", func() {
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
						settingsControlWidthAttr(c, settingsRowRegular, customWidth), style.Gap(6), style.Align(style.Start),
					).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
							in := ui.TextInput(draft).Placeholder("#rrggbb").OnChange(func() { validate(false) }).OnSubmit(func() { validate(true) })
							in.Key("desktop-lyrics-hex").Label(T("Custom Lyrics Color")).
								Style(style.Grow(1), style.MinWidth(func() style.Length { return style.Px(120 * textScaleNow(c)) }), style.FontSize(libraryTextSize(13)))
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
							style.Height(func() style.Length { return style.Px(settingsFeedbackHeight(c)) }), style.Width(style.Fill),
						).Children(func() {
							ui.Text(errText).Key("desktop-lyrics-color-error").Style(
								style.FontSize(libraryTextSize(uiCaptionSize)), style.LineHeight(1.4), style.MaxLines(2),
								style.TextColor(func() style.Color { return pal.Get().accent }),
							)
						})
					})
				}, settingsRowPreferred(customWidth))
			}
			row(T("Always on Top"), "", func() {
				a.settingsSwitch("desktop-lyrics-top", T("Always on Top"), func() bool {
					return !s.DesktopLyricsBelow
				}, nil, func(on bool) {
					s.DesktopLyricsBelow = !on
					a.changed()
				})
			}, settingsRowToggleOption())
			row(T("Show Only Over Windows"), T("Hide the lyrics when another app is full screen."), func() {
				a.settingsSwitch("desktop-lyrics-windowed", T("Show Only Over Windows"), func() bool {
					return s.DesktopLyricsWindowedOnly
				}, nil, func(on bool) {
					s.DesktopLyricsWindowedOnly = on
					a.changed()
				})
			}, settingsRowToggleOption())
			notice := Tf("Lock from the lyrics toolbar. Unlock with %s or the tray menu.", desktopLyricsRecoveryKey)
			block(notice, func() {
				ui.Text(notice).Style(
					style.FontSize(libraryTextSize(12)),
					style.TextColor(func() style.Color { return pal.Get().muted }),
					style.LineHeight(1.5), style.Padding(12, 16),
				)
			})
		})
	}

	// 灵动岛设置仅在 macOS 显示。
	if a.notch != nil {
		add("notch", T("Notch Player"), iconLaptop, func(row settingsRow, block settingsBlock) {
			row(T("Show the Notch Player"), T("A small player at the notch on top of the screen, which opens as the pointer rests on it"), func() {
				a.settingsSwitch("notch", T("Show the Notch Player"), func() bool {
					return s.Notch
				}, nil, func(on bool) {
					s.Notch = on
					a.changed()
				})
			}, settingsRowToggleOption())
			row(T("Show Activity While Playing"), T("The cover and levels beside the notch, which can cover menu bar icons there"), func() {
				a.settingsSwitch("activity", T("Show Activity While Playing"), func() bool {
					return s.NotchActivity
				}, func() bool {
					return !s.Notch
				}, func(on bool) {
					s.NotchActivity = on
					a.changed()
				})
			}, settingsRowToggleOption())
			row(T("Keep It Showing Without a Notch"), T("When off, move the pointer to the top center of the screen to bring it up, without covering the menu bar"), func() {
				a.settingsSwitch("virtual", T("Keep It Showing Without a Notch"), func() bool {
					return s.NotchVirtual
				}, func() bool {
					return !s.Notch
				}, func(on bool) {
					s.NotchVirtual = on
					a.changed()
				})
			}, settingsRowToggleOption())
		})
	}

	addPlain("sources", T("Music Sources"), iconNote, func(row settingsRow, block settingsBlock) {
		var names []string
		for _, lib := range a.allLibs {
			names = append(names, lib.name())
		}
		block(strings.Join(names, " "), func() {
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

	addPlain("shortcuts", T("Keyboard Shortcuts"), iconSettings, func(row settingsRow, block settingsBlock) {
		a.shortcutSettings(pal, block, strings.ToLower(strings.TrimSpace(a.settingsQuery)))
	})

	add("playback", T("Playback"), iconVolume, func(row settingsRow, block settingsBlock) {
		a.choiceRow(row, T("Clicking a Track"), T("Keep the queue to insert a new track next and play it immediately. Play All still replaces the queue."), "track-click", T("Clicking a Track"), []string{"Replace with Current List", "Keep Existing Queue"}, func() int {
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
		a.choiceRow(row, T("Quality"), T("What's asked of sources that have a choice, from the next song on"), "quality", T("Quality"), qualityLabels, func() int {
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
		if a.anyCan("comments") {
			row(T("Top Comments in Quiet Parts"), T("In intros, breaks and outros, a song's top comments show in place of the lyrics"), func() {
				a.settingsSwitch("hot-comments", T("Top Comments in Quiet Parts"), func() bool {
					return s.HotComments
				}, nil, func(on bool) {
					s.HotComments = on
					a.changed()
				})
			}, settingsRowToggleOption())
		}
		row(T("Even Out Loudness"), T("Adjust each song's volume by what its source measured of it, for them to sound as loud as each other"), func() {
			a.settingsSwitch("normalize", T("Even Out Loudness"), func() bool {
				return s.Normalize
			}, nil, func(on bool) {
				s.Normalize = on
				a.pl.SetVolume(a.volume)
				a.changed()
			})
		}, settingsRowToggleOption())
	})

	add("cache", T("Cache"), iconDatabase, func(row settingsRow, block settingsBlock) {
		cacheLabels := make([]string, len(cacheLimits))
		for i, l := range cacheLimits {
			cacheLabels[i] = l.label
		}
		a.choiceRow(row, T("Song Cache"), Tf("Songs from elsewhere are kept here to play again at once, without the network. %s", a.cacheUsage()), "cache", T("Song Cache"), cacheLabels, func() int {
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
		row(T("Clear the Cache"), T("Delete all the songs kept here"), func() {
			ui.Button(T("Clear")).Key("clear-cache").Style(style.FontSize(libraryTextSize(13))).Disabled(func() bool {
				a.watchModel()
				return a.cacheUsed <= 0
			}).OnClick(func() {
				a.clearCache()
			})
		})
	})

	if a.captionsShown() && a.anyCan("shows") {
		add("podcasts", T("Podcasts"), iconPodcast, func(row settingsRow, block settingsBlock) { a.captionSettings(row) })
	}

	add("experiments", T("Experiments"), iconFlask, func(row settingsRow, block settingsBlock) {
		row(T("Smoke on the Progress Bar"), T("The progress bar turns into a light trailing smoke, moving with the music. Uses a little more power."), func() {
			a.settingsSwitch("smoke", T("Smoke on the Progress Bar"), func() bool {
				return s.Smoke
			}, nil, func(on bool) {
				s.Smoke = on
				a.changed()
			})
		}, settingsRowToggleOption())
		row(T("Fog Backdrop"), T("Now Playing's backdrop turns into fog in the cover's colors, rising with the bass. Still being polished; uses a little more power."), func() {
			a.settingsSwitch("fog", T("Fog Backdrop"), func() bool {
				return s.Fog
			}, nil, func(on bool) {
				s.Fog = on
				a.changed()
			})
		}, settingsRowToggleOption())
		row(T("Grow From the Cover"), T("Now Playing opens out of the cover in the player bar and shrinks back into it, rather than sliding up from the bottom"), func() {
			a.settingsSwitch("grow-from-cover", T("Grow From the Cover"), func() bool {
				return s.GrowFromCover
			}, nil, func(on bool) {
				s.GrowFromCover = on
				a.changed()
			})
		}, settingsRowToggleOption())
	})

	return sections
}

// anyCan 检查是否任一音源支持指定能力。
func (a *app) anyCan(what string) bool {
	for _, lib := range a.libs {
		if lib.can(what) {
			return true
		}
	}
	return false
}

// setupNotice 返回音源需要完成的设置：优先使用音源给出的原因。
func setupNotice(lib *library) string {
	if lib.setupReason != "" {
		return lib.setupReason
	}
	return Tf("%s needs setting up first", lib.name())
}

func (a *app) sourceEnabled(lib *library) bool { return slices.Contains(a.libs, lib) }

// sourceSwitch 启停音源，但不能停用最后一个。
func (a *app) sourceSwitch(lib *library) {
	a.settingsSwitch("enabled", Tf("Enable %s", lib.name()), func() bool {
		return a.sourceEnabled(lib)
	}, func() bool {
		return a.sourceEnabled(lib) && len(a.libs) == 1
	}, func(on bool) {
		a.setSourceEnabled(lib, on)
		a.modelChanged()
	})
}
