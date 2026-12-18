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
	"github.com/egoist/mygo/plugins/glass"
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

// choice 翻译选项标签，选择变化时回调 onChange。
func (a *app) choice(key, label string, labels []string, atFn func() int, onChange func(int)) {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = T(l)
	}
	chosen := ui.NewSignal(names[max(atFn(), 0)])
	ui.Watch(func() int {
		a.watchModel()
		return atFn()
	}, func(idx, _ int) {
		if idx >= 0 && idx < len(names) && chosen.Peek() != names[idx] {
			chosen.Set(names[idx])
		}
	})
	ui.Select(chosen, names).Key(key).Label(label).Style(style.Width(170)).OnChange(func() {
		v := chosen.Peek()
		for i, n := range names {
			if n == v {
				onChange(i)
				return
			}
		}
	})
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
type settingsRow func(label, desc string, control func())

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
	qSig := a.settingsQuerySignal()
	c.Root().Style(style.Background(initPair.p.bg))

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
		c.Root().Style(style.Background(p.bg))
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
				c.AddToast(ui.Toast{ID: "settings-toast", Title: msg, Type: kind})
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
	headerHeightFn := func() float32 {
		h := topBarOf(c)
		if shortcutTabsFn() {
			h += 44
		}
		return h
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

		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			// 为窗口按钮留出顶部区域，侧栏空白处可拖动窗口。
			ui.Column().Style(
				style.Width(settingsSidebarWidth), style.NoShrink(true), style.Gap(2),
				style.Background(func() style.Color { return palSig.Get().sidebar }),
				style.Dynamic(func() style.Attr {
					top := float32(14)
					if c.TitleBar().Get().Left > 0 {
						top = topBarOf(c) + 4
					}
					return style.Padding(top, 12, 14, 12)
				}),
			).DragWindow().Children(func() {
				a.settingsSearch(palSig)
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
			ui.Box().Style(style.Width(1), style.NoShrink(true), style.Background(func() style.Color { return palSig.Get().hairline }))
			// 标题置于窗口按钮预留的顶栏内，滚动内容延伸到其下方时显示边缘。
			ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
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
				ui.Watch(func() bool { return scroll.Y() > 0.5 }, func(under, _ bool) {
					a.settingsUnderTop = under
				})

				ui.ScrollView().Key("settings-scroll").TrackScroll(scroll).Style(
					style.Width(style.Fill), style.Height(style.Fill), style.Gap(8),
					style.Dynamic(func() style.Attr {
						pad := max(24, headerHeightFn()+6)
						side := float32(28)
						if c.Size().Get().Width < 720 {
							side = 16
						}
						return style.Padding(pad, side, settingsBottomPad, side)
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
								style.FontSize(13.5),
								style.TextColor(func() style.Color { return palSig.Get().muted }),
								style.Margin(8, 4, 0, 4),
							)
						}
					})
				})

				edgeHovered := ui.NewSignal(false)
				edgeOp := ui.AnimateTo(func() float32 {
					if scroll.Y() > 0.5 || edgeHovered.Get() {
						return 1
					}
					return 0
				}, ui.Animation{Duration: 180 * time.Millisecond})
				// 悬停时也显示边缘，保持系统行为。
				edge := ui.Box().Key("top-edge").Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
					style.Height(func() style.Length { return style.Px(headerHeightFn()) }),
					ui.LiveOpacity(edgeOp),
				).DragWindow().OnHover(func(in bool) {
					edgeHovered.Set(in)
				})
				ui.Effect(func() {
					a.watchModel()
					p := palSig.Get()
					edge.Material(glass.ScrollEdge{Hard: true, Background: a.settings.edgeBackgroundOf(c, p.bg)})
				})

				// 右侧有窗口按钮时，关闭按钮避开它们（Linux、Windows）。
				header := ui.Row().Key("header").Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
					style.Height(func() style.Length { return style.Px(topBarOf(c)) }),
					style.Align(style.Center),
					style.Dynamic(func() style.Attr {
						right := max(32, c.TitleBar().Get().Right+12)
						return style.Padding(0, right, 0, 32)
					}),
				).DragWindow()
				header.Children(func() {
					ui.Text(func() string {
						a.watchModel()
						if strings.TrimSpace(a.settingsQuery) != "" {
							return T("Search Results")
						}
						sections := a.settingsSections(palSig)
						return currentSection(sections).title
					}).Style(style.FontSize(15), style.FontWeight(700), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
				ui.Show(shortcutTabsFn, func() {
					ui.Column().Key("shortcut-toolbar").Style(
						style.Position(style.Absolute),
						style.Top(func() style.Length { return style.Px(topBarOf(c)) }),
						style.Left(28), style.Right(28), style.Height(44), style.Justify(style.Center),
					).Children(func() {
						type tabKey struct {
							tab       int
							hasGlobal bool
							hasFailed bool
							hasErr    bool
							lang      string
							dark      bool
						}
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
							a.shortcutTabBar(palSig.Peek(), k.tab)
						})
					})
				})
			})
		})

		type signInKey struct {
			rev  uint64
			dark bool
		}
		ui.DynamicOn(func() signInKey {
			return signInKey{rev: a.watchModel(), dark: palSig.Get().dark}
		}, func(signInKey) {
			if a.signIn.inSettings {
				a.signInDialog(palSig.Peek())
			}
		})

		appToastViewport(
			func() palette { return palSig.Peek() },
			func() float32 { return settingsSidebarWidth + 1 },
			func() float32 { return 0 },
			func() float32 { return 16 },
			380,
		)
	})
}

const settingsSidebarWidth = 220

// settingsBottomPad 给视口内的提示留出位置，滚到底时最后一张卡片不会被它盖住。
const settingsBottomPad = 60

// settingsSearch 跨全部设置页面搜索。
func (a *app) settingsSearch(pal *ui.Signal[palette]) {
	qSig := a.settingsQuerySignal()
	var field ui.Element
	field = ui.Row().Ref(&field).Style(
		style.Height(30), style.Radius(8), style.Align(style.Stretch), style.Margin(0, 0, 10, 0),
		style.Dynamic(func() style.Attr {
			p := pal.Get()
			if field.Valid() && field.FocusWithin() {
				return style.Of(
					style.Background(p.bg),
					style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}),
					style.BorderWidth(1),
					style.BorderColor(p.accent),
				)
			}
			return style.Of(
				style.Background(p.hover),
				style.BorderWidth(1),
				style.BorderColor(p.hairline),
			)
		}),
	)
	field.Children(func() {
		// 输入框铺满整个区域并延伸到图标下方，点击任意位置都能聚焦。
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
			Style(style.Grow(1), style.MinWidth(0), style.PaddingStart(29), style.PaddingEnd(9), style.FontSize(13)).
			Label(func() string {
				a.watchModel()
				return T("Search Settings")
			})
		ui.Icon(iconSearch).Style(
			style.Width(13), style.Height(13),
			style.TextColor(func() style.Color { return pal.Get().muted }),
			style.Position(style.Absolute), style.Left(9), style.Top(7.5),
		).IgnoreInput(true)
	})
}

// settingsNavItem 打开设置页并退出搜索。
func (a *app) settingsNavItem(pal *ui.Signal[palette], sec settingsSection, selected bool) {
	b := ui.ButtonBase().Key(sec.id).Style(
		style.Height(32), style.Padding(0, 9), style.Gap(9), style.Radius(uiControlRadius),
		style.Align(style.Center), style.Justify(style.Start),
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
			style.Width(15), style.Height(15),
			style.TextColor(func() style.Color {
				p := pal.Get()
				if selected {
					return p.accent
				}
				return p.muted
			}),
		)
		ui.Text(sec.title).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
	})
	secID := sec.id
	b.OnClick(func() {
		a.settingsPage = secID
		a.setSettingsQuery("")
		a.settingsShortcutSeen = false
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
	sec.build(func(label, desc string, _ func()) {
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
			style.FontSize(12), style.FontWeight(600),
			style.TextColor(func() style.Color { return pal.Get().muted }),
			style.Margin(14, 4, 4, 4),
		)
	}
	all := query == "" || settingsMatch(query, sec.title)
	draw := func() {
		sec.build(func(label, desc string, control func()) {
			if all || settingsMatch(query, label, desc) {
				settingsRowView(pal, label, desc, control)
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

func settingsRowView(pal *ui.Signal[palette], label, desc string, control func()) {
	settingsRowFeedback(pal, label, desc, control, nil)
}

// settingsRowFeedback 让异步错误占用预留槽位，更新时不重建整张设置卡片。
func settingsRowFeedback(pal *ui.Signal[palette], label, desc string, control func(), feedback func() string) {
	ui.Row().Style(style.Padding(12, 16), style.Gap(16), style.Align(style.Center), style.MinHeight(48)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500))
			if desc != "" {
				ui.Text(desc).Style(
					style.FontSize(12),
					style.TextColor(func() style.Color { return pal.Get().muted }),
					style.LineHeight(1.4),
				)
			}
			if feedback != nil {
				ui.Text(feedback).Style(style.FontSize(uiCaptionSize), style.LineHeight(1.3), style.Height(32), style.MaxLines(2),
					style.TextColor(func() style.Color { return pal.Get().accent }))
			}
		})
		control()
	})
}

// updateRow 显示版本状态与唯一的后续动作；进度条恒占位，状态切换时卡片高度不变。
func (a *app) updateRow(pal *ui.Signal[palette]) {
	status := func() (text string, bad, busy bool, progress float64) {
		a.watchUpdate()
		return a.updateStatus()
	}
	ui.Row().Style(style.Padding(9, 16), style.Gap(14), style.Align(style.Center), style.MinHeight(42)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
			ui.Text(func() string {
				text, _, _, _ := status()
				return text
			}).Style(style.FontSize(12.5), style.LineHeight(1.35), style.TextColor(func() style.Color {
				_, bad, _, _ := status()
				if bad {
					return pal.Get().accent
				}
				return pal.Get().muted
			}))
			// 轨道与填充始终存在：非下载时都透明，高度不受状态影响。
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
		// 右侧动作槽固定宽高：重启按钮、重试与百分比换着出现时行高和文字宽度都不变。
		ui.Row().Style(style.Width(92), style.Height(30), style.Gap(8), style.Align(style.Center), style.Justify(style.End), style.NoShrink(true)).Children(func() {
			ui.Show(func() bool {
				a.watchUpdate()
				return a.upd.ready
			}, func() {
				ui.DynamicOn(pal.Get, func(p palette) {
					pillButton(nil, T("Restart"), p.accent, p.onAccent).Key("restart-update").
						Style(style.Height(30), style.Padding(0, 16)).OnClick(a.restartForUpdate)
				})
			})
			ui.Show(func() bool {
				a.watchUpdate()
				return !a.upd.ready && a.upd.err != "" && !a.upd.checking && !a.upd.downloading
			}, func() {
				ui.Button(T("Retry")).Key("retry-update").Style(style.Height(30), style.FontSize(12), style.Padding(0, 12)).
					OnClick(func() { a.checkUpdates(true) })
			})
			ui.Show(func() bool {
				a.watchUpdate()
				return a.upd.downloading
			}, func() {
				ui.Text(func() string {
					a.watchUpdate()
					return a.updateProgressLabel()
				}).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(func() style.Color { return pal.Get().faint }))
			})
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
		row(T("Language"), "", func() {
			follow := T("Follow System")
			names := []string{follow}
			chosen := follow
			for _, l := range i18n.Languages {
				names = append(names, l.Name)
				if l.Code == s.Language {
					chosen = l.Name
				}
			}
			chosenSig := ui.NewSignal(chosen)
			ui.Select(chosenSig, names).Key("language").Label(T("Language")).Style(style.Width(170)).OnChange(func() {
				v := chosenSig.Peek()
				code := i18n.System
				for _, l := range i18n.Languages {
					if l.Name == v {
						code = l.Code
					}
				}
				a.setLanguage(code)
			})
		})
		row(T("Appearance"), "", func() {
			modes := []string{"system", "light", "dark"}
			i := 0
			for k, m := range modes {
				if m == s.Appearance {
					i = k
				}
			}
			segmented(i, func(next int) {
				s.Appearance = modes[next]
				a.changed()
			}, T("System"), T("Light"), T("Dark"))
		})
		// 材质依赖系统合成器，Linux 只保留不透明外观。
		if windowMaterialAvailable {
			row(T("Window Material"), materialDescription(), func() {
				materials := []struct{ id, label string }{{"glass", "Glass"}, {"transparent", "Transparent"}, {"opaque", "Opaque"}}
				labels := make([]string, len(materials))
				for i, m := range materials {
					labels[i] = m.label
				}
				atFn := func() int {
					at := 2
					for i, m := range materials {
						if m.id == s.WindowMaterial {
							at = i
						}
					}
					return at
				}
				a.choice("material", T("Window Material"), labels, atFn, func(i int) {
					s.WindowMaterial = materials[i].id
					a.changed()
				})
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
				ui.Row().Style(style.Width(170), style.Gap(8), style.Align(style.Center)).Children(func() {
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
						style.Width(34), style.FontSize(12), style.SingleLine(true),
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
				ui.Column().Style(style.Width(170), style.Gap(8)).Children(func() {
					ui.Button(T("Choose Wallpaper")).Key("choose-wallpaper").Style(style.Width(170), style.FontSize(12)).
						Disabled(func() bool {
							a.watchModel()
							return a.wallpaper.busy
						}).
						OnClick(func() {
							a.chooseWallpaper()
						})
					ui.Button(T("Remove Wallpaper")).Key("clear-wallpaper").Style(style.Width(170), style.FontSize(12)).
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
			ui.Slider(opSig, 0, 0.5).Key("wallpaper-opacity").Step(0.05).Style(style.Width(170)).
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
		row(T("Now Playing Style"), T("Show the song playing as its cover, or as a record or a cassette turning as it plays"), func() {
			labels := make([]string, len(playerStyles))
			for i, ps := range playerStyles {
				labels[i] = ps.label
			}
			atFn := func() int {
				at := 0
				for i, ps := range playerStyles {
					if ps.id == s.PlayerStyle {
						at = i
					}
				}
				return at
			}
			a.choice("player-style", T("Now Playing Style"), labels, atFn, func(i int) {
				s.PlayerStyle = playerStyles[i].id
				a.changed()
				go retroBitmaps() // 播放页显示前已渲染
			})
		})
		row(T("When Closing the Main Window"), "", func() {
			labels := make([]string, len(closeActions))
			for i, action := range closeActions {
				labels[i] = action.label
			}
			atFn := func() int {
				at := 0
				for i, action := range closeActions {
					if action.id == s.CloseAction {
						at = i
					}
				}
				return at
			}
			a.choice("close-action", T("When Closing the Main Window"), labels, atFn, func(i int) {
				s.CloseAction = closeActions[i].id
				a.changed()
			})
		})
		// 仅 macOS 可选图标位置，其他平台固定使用托盘。
		if runtime.GOOS == "darwin" {
			row(T("App Icon"), T("Shown in the menu bar, it opens the window again after you close it"), func() {
				labels := make([]string, len(appIcons))
				for i, ic := range appIcons {
					labels[i] = ic.label
				}
				atFn := func() int {
					at := 0
					for i, ic := range appIcons {
						if ic.id == s.AppIcon {
							at = i
						}
					}
					return at
				}
				a.choice("app-icon", T("App Icon"), labels, atFn, func(i int) {
					s.AppIcon = appIcons[i].id
					a.changed()
					a.changeAppIcon()
				})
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
			})
			block(T("Updates"), func() { a.updateRow(pal) })
		}
	})

	// 独立桌面歌词只在 Windows 提供，其他平台核实窗口能力后再开放。
	if desktopLyricsAvailable() {
		add("desktop-lyrics", T("Desktop Lyrics"), iconLyrics, func(row settingsRow, block settingsBlock) {
			// 开关在播放栏和托盘，设置页只负责样式；悬停歌词窗口也能直接调整。
			block(T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them."), func() {
				ui.Text(T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them.")).Style(
					style.FontSize(12),
					style.TextColor(func() style.Color { return pal.Get().muted }),
					style.LineHeight(1.5), style.Padding(12, 16),
				)
			})
			row(T("Lyrics Scroll Mode"), "", func() {
				labels := make([]string, len(desktopLyricModes))
				for i, mode := range desktopLyricModes {
					labels[i] = mode.label
				}
				a.choice("lyrics-mode", T("Lyrics Scroll Mode"), labels, func() int {
					return desktopLyricsModeIndex(s.desktopLyricsModeID())
				}, func(i int) {
					s.DesktopLyricsMode = desktopLyricModes[i].id
					a.changed()
				})
			})
			row(T("Desktop Lyrics Lines"), T("One line shows the current lyric; two also show the next."), func() {
				a.choice("lyrics-lines", T("Desktop Lyrics Lines"), []string{"One Line", "Two Lines"}, func() int {
					if s.DesktopLyricsSingle {
						return 0
					}
					return 1
				}, func(i int) {
					s.DesktopLyricsSingle = i == 0
					a.changed()
				})
			})
			row(T("Desktop Lyrics Appearance"), "", func() {
				labels := make([]string, len(desktopLyricAppearances))
				for i, appearance := range desktopLyricAppearances {
					labels[i] = appearance.label
				}
				a.choice("lyrics-appearance", T("Desktop Lyrics Appearance"), labels, func() int {
					return desktopLyricsAppearanceIndex(s.desktopLyricsAppearanceID())
				}, func(i int) {
					s.DesktopLyricsAppearance = desktopLyricAppearances[i].id
					a.changed()
				})
			})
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
				ui.Slider(sizeSig, desktopLyricsMinSize, desktopLyricsMaxSize).Key("desktop-lyrics-size").Step(1).Style(style.Width(170)).
					Label(T("Desktop Lyrics Font Size")).OnChange(func() {
					s.DesktopLyricsSize = sizeSig.Peek()
					a.changed()
				})
			})
			row(T("Text Color"), "", func() {
				labels := make([]string, len(desktopLyricColors))
				for i, color := range desktopLyricColors {
					labels[i] = color.label
				}
				a.choice("desktop-lyrics-color", T("Text Color"), labels, func() int {
					return desktopLyricsColorIndex(s.DesktopLyricsColor)
				}, func(i int) {
					s.DesktopLyricsColor = desktopLyricColors[i].id
					a.changed()
				})
			})
			if s.DesktopLyricsColor == "custom" {
				row(T("Custom Lyrics Color"), "", func() {
					textSig := ui.NewSignal(s.DesktopLyricsCustomColor)
					saved := s.DesktopLyricsCustomColor
					ui.Watch(func() string {
						a.watchModel()
						return s.DesktopLyricsCustomColor
					}, func(v, _ string) {
						if saved != v {
							saved = v
							textSig.Set(v)
						}
					})
					ui.Box().Key("desktop-lyrics-custom").Children(func() {
						ui.TextInput(textSig).Placeholder("#rrggbb").Key("desktop-lyrics-hex").Style(style.Width(110)).Label(T("Custom Lyrics Color")).OnChange(func() {
							if hex, ok := desktopLyricsHex(textSig.Peek()); ok {
								s.DesktopLyricsCustomColor, saved = hex, hex
								a.changed()
							}
						})
					})
				})
			}
			row(T("Always on Top"), "", func() {
				a.settingsSwitch("desktop-lyrics-top", T("Always on Top"), func() bool {
					return !s.DesktopLyricsBelow
				}, nil, func(on bool) {
					s.DesktopLyricsBelow = !on
					a.changed()
				})
			})
			row(T("Show Only Over Windows"), T("Hide the lyrics when another app is full screen."), func() {
				a.settingsSwitch("desktop-lyrics-windowed", T("Show Only Over Windows"), func() bool {
					return s.DesktopLyricsWindowedOnly
				}, nil, func(on bool) {
					s.DesktopLyricsWindowedOnly = on
					a.changed()
				})
			})
			notice := Tf("Lock from the lyrics toolbar. Unlock with %s or the tray menu.", desktopLyricsRecoveryKey)
			block(notice, func() {
				ui.Text(notice).Style(
					style.FontSize(12),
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
			})
			row(T("Show Activity While Playing"), T("The cover and levels beside the notch, which can cover menu bar icons there"), func() {
				a.settingsSwitch("activity", T("Show Activity While Playing"), func() bool {
					return s.NotchActivity
				}, func() bool {
					return !s.Notch
				}, func(on bool) {
					s.NotchActivity = on
					a.changed()
				})
			})
			row(T("Keep It Showing Without a Notch"), T("When off, move the pointer to the top center of the screen to bring it up, without covering the menu bar"), func() {
				a.settingsSwitch("virtual", T("Keep It Showing Without a Notch"), func() bool {
					return s.NotchVirtual
				}, func() bool {
					return !s.Notch
				}, func(on bool) {
					s.NotchVirtual = on
					a.changed()
				})
			})
		})
	}

	addPlain("sources", T("Music Sources"), iconNote, func(row settingsRow, block settingsBlock) {
		var names []string
		for _, lib := range a.allLibs {
			names = append(names, lib.name())
		}
		block(strings.Join(names, " "), func() {
			p := pal.Peek()
			for _, lib := range a.allLibs {
				if lib.id == local.ID {
					if a.local != nil {
						a.localCard(lib, p)
					}
				} else {
					a.sourceCard(lib, p, a.promptSettingsSignIn)
				}
			}
		})
	})

	addPlain("shortcuts", T("Keyboard Shortcuts"), iconSettings, func(row settingsRow, block settingsBlock) {
		a.shortcutSettings(pal.Peek(), block, strings.ToLower(strings.TrimSpace(a.settingsQuery)))
	})

	add("playback", T("Playback"), iconVolume, func(row settingsRow, block settingsBlock) {
		row(T("Clicking a Track"), T("Keep the queue to insert a new track next and play it immediately. Play All still replaces the queue."), func() {
			a.choice("track-click", T("Clicking a Track"), []string{"Replace with Current List", "Keep Existing Queue"}, func() int {
				if s.KeepQueue {
					return 1
				}
				return 0
			}, func(i int) {
				s.KeepQueue = i == 1
				a.changed()
			})
		})
		row(T("Quality"), T("What's asked of sources that have a choice, from the next song on"), func() {
			labels := make([]string, len(qualityLevels))
			for i, q := range qualityLevels {
				labels[i] = q.label
			}
			atFn := func() int {
				at := 1
				for i, q := range qualityLevels {
					if q.level == s.Quality {
						at = i
					}
				}
				return at
			}
			a.choice("quality", T("Quality"), labels, atFn, func(i int) {
				s.Quality = qualityLevels[i].level
				a.changed()
			})
		})
		if a.anyCan("comments") {
			row(T("Top Comments in Quiet Parts"), T("In intros, breaks and outros, a song's top comments show in place of the lyrics"), func() {
				a.settingsSwitch("hot-comments", T("Top Comments in Quiet Parts"), func() bool {
					return s.HotComments
				}, nil, func(on bool) {
					s.HotComments = on
					a.changed()
				})
			})
		}
		row(T("Even Out Loudness"), T("Adjust each song's volume by what its source measured of it, for them to sound as loud as each other"), func() {
			a.settingsSwitch("normalize", T("Even Out Loudness"), func() bool {
				return s.Normalize
			}, nil, func(on bool) {
				s.Normalize = on
				a.pl.SetVolume(a.volume)
				a.changed()
			})
		})
	})

	add("cache", T("Cache"), iconDatabase, func(row settingsRow, block settingsBlock) {
		row(T("Song Cache"), Tf("Songs from elsewhere are kept here to play again at once, without the network. %s", a.cacheUsage()), func() {
			labels := make([]string, len(cacheLimits))
			for i, l := range cacheLimits {
				labels[i] = l.label
			}
			atFn := func() int {
				at := 2
				for i, l := range cacheLimits {
					if l.mb == s.CacheMB {
						at = i
					}
				}
				return at
			}
			a.choice("cache", T("Song Cache"), labels, atFn, func(i int) {
				s.CacheMB = cacheLimits[i].mb
				a.changed()
				a.applyCacheLimit()
			})
		})
		row(T("Clear the Cache"), T("Delete all the songs kept here"), func() {
			ui.Button(T("Clear")).Key("clear-cache").Disabled(func() bool {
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
		})
		row(T("Fog Backdrop"), T("Now Playing's backdrop turns into fog in the cover's colors, rising with the bass. Still being polished; uses a little more power."), func() {
			a.settingsSwitch("fog", T("Fog Backdrop"), func() bool {
				return s.Fog
			}, nil, func(on bool) {
				s.Fog = on
				a.changed()
			})
		})
		row(T("Grow From the Cover"), T("Now Playing opens out of the cover in the player bar and shrinks back into it, rather than sliding up from the bottom"), func() {
			a.settingsSwitch("grow-from-cover", T("Grow From the Cover"), func() bool {
				return s.GrowFromCover
			}, nil, func(on bool) {
				s.GrowFromCover = on
				a.changed()
			})
		})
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
