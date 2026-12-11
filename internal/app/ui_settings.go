package app

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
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
		a.syncDock()
	})
	a.syncDock()
}

// openSourceSettings 打开设置中的内置音源页。
func (a *app) openSourceSettings() {
	a.settingsPage = "sources"
	a.settingsQuery = ""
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

// choice 翻译选项标签，选择变化时返回索引。
func choice(c *ui.Context, key, label string, labels []string, at int) (int, bool) {
	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = T(l)
	}
	chosen := names[max(at, 0)]
	if ui.Select(c.Key(key), &chosen, names).Label(label).Width(170).Changed() {
		for i, n := range names {
			if n == chosen {
				return i, true
			}
		}
	}
	return at, false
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

func (a *app) settingsView(c *ui.Context) {
	t := *c.Theme()
	p := a.settings.materialPalette(c, paletteFor(&t), false)
	useAccent(&t, p)
	t.Font = uiFont
	c.SetTheme(&t)
	c.Root().Background(p.bg)
	if a.shortcutRecording() {
		// 即使焦点离开录入按钮（如点到空白处），Esc 与退格/删除仍能立即退出或清除。
		c.OnShortcut(0, ui.KeyEscape, func() { a.endShortcutRecording(true) })
		c.OnShortcut(0, ui.KeyBackspace, a.clearRecordingShortcut)
		c.OnShortcut(0, ui.KeyDelete, a.clearRecordingShortcut)
	} else {
		c.OnShortcut(ui.Cmd, ui.KeyW, func() {
			if a.settingsWin != nil {
				a.settingsWin.Close()
			}
		})
		c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.settingsSearchBox.Focus(c) })
	}

	sections := a.settingsSections(c, p)
	current := sections[0]
	for _, sec := range sections {
		if sec.id == a.settingsPage {
			current = sec
		}
	}
	query := strings.ToLower(strings.TrimSpace(a.settingsQuery))
	shortcutTabs := current.id == "shortcuts" && query == ""
	if shortcutTabs && !a.settingsShortcutSeen {
		a.settingsShortcutSeen = true
		if a.globalShortcutProblem() {
			a.settingsShortcutTab = 1
		}
	}
	headerHeight := topBar(c)
	scrollKey := current.id + "\x00" + query
	if shortcutTabs {
		headerHeight += 44
		scrollKey += fmt.Sprint(a.settingsShortcutTab)
	}

	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		// 为窗口按钮留出顶部区域，侧栏空白处可拖动窗口。
		top := float32(14)
		if c.TitleBar().Left > 0 {
			top = topBar(c) + 4
		}
		ui.Column(c).Width(settingsSidebarWidth).Shrink(0).Padding(top, 12, 14, 12).Gap(2).Background(p.sidebar).DragWindow().Children(func() {
			a.settingsSearch(c, p)
			for _, sec := range sections {
				a.settingsNavItem(c, p, sec, query == "" && sec.id == current.id)
			}
		})
		ui.Box(c).Width(1).Shrink(0).Background(p.hairline)
		// 标题置于窗口按钮预留的顶栏内，滚动内容延伸到其下方时显示边缘。
		pad := max(24, headerHeight+6)
		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			ui.Scroll(c.Key(scrollKey)).Fill().Padding(pad, 28, 32, 28).Gap(8).Children(func() {
				mark := ui.Box(c.Key("start-mark")).Height(0).Bounds()
				if mark.W > 0 {
					a.settingsUnderTop = mark.Y < pad-0.5
				}
				if query == "" {
					a.settingsGroup(c, p, current, "", "")
					return
				}
				found := false
				for _, sec := range sections {
					if a.settingsFinds(sec, query) {
						found = true
						a.settingsGroup(c, p, sec, sec.title, query)
					}
				}
				if !found {
					ui.Text(c, T("No settings found")).FontSize(13.5).TextColor(p.muted).Margin(8, 4, 0, 4)
				}
			})
			edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(headerHeight).DragWindow().
				Material(glass.ScrollEdge{Hard: true, Background: a.settings.edgeBackground(c, p.bg)})
			title := current.title
			if query != "" {
				title = T("Search Results")
			}
			// 右侧有窗口按钮时，关闭按钮避开它们（Linux、Windows）。
			right := max(32, c.TitleBar().Right+12)
			header := ui.Row(c.Key("header")).Absolute().Top(0).Left(0).Right(0).Height(topBar(c)).Padding(0, right, 0, 32).AlignItems(ui.Center).DragWindow()
			header.Children(func() {
				ui.Text(c, title).FontSize(15).FontWeight(700).SingleLine().Shrink(1).MinWidth(0)
			})
			if shortcutTabs {
				ui.Column(c.Key("shortcut-toolbar")).Absolute().Top(topBar(c)).Left(28).Right(28).Height(44).
					Justify(ui.Center).Children(func() { a.shortcutTabBar(c, p, a.settingsShortcutTab) })
			}
			// 悬停时也显示边缘，保持系统行为。
			edge.Opacity(edgeShown(edge, a.settingsUnderTop))
		})
	})
	if a.signIn.inSettings {
		a.signInDialog(c, p)
	}
	if a.settingsToast != "" {
		kind := toastTypeInfo
		if a.settingsToastErr {
			kind = toastTypeError
		}
		c.AddToast(ui.Toast{ID: "settings-toast", Title: a.settingsToast, Type: kind})
		a.settingsToast, a.settingsToastErr = "", false
	}
	appToastViewport(c, p, settingsSidebarWidth+1, 16, 380)
}

const settingsSidebarWidth = 220

// settingsSearch 跨全部设置页面搜索。
func (a *app) settingsSearch(c *ui.Context, p palette) {
	field := ui.Row(c).Height(30).Radius(8).AlignItems(ui.Stretch).Margin(0, 0, 10, 0)
	if c.Focused(a.settingsSearchBox) {
		field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent)
	} else {
		field.Background(p.hover).Border(1, p.hairline)
	}
	field.Children(func() {
		// 输入框铺满整个区域并延伸到图标下方，点击任意位置都能聚焦。
		ui.TextInputBase(c.Key("search"), &a.settingsQuery).Bind(&a.settingsSearchBox).Grow(1).MinWidth(0).PaddingStart(29).PaddingEnd(9).
			Placeholder(T("Search")).FontSize(13).Label(T("Search Settings"))
		ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted).Absolute().Left(9).Top(7.5).IgnoreInput(true)
	})
}

// settingsNavItem 打开设置页并退出搜索。
func (a *app) settingsNavItem(c *ui.Context, p palette, sec settingsSection, selected bool) {
	b := ui.ButtonBase(c.Key(sec.id)).Height(32).PaddingX(9).Gap(9).Radius(8).AlignItems(ui.Center).Justify(ui.Start).
		FocusRing(false).Label(sec.title)
	switch {
	case selected:
		b.Background(p.press)
	case b.Hovered():
		b.Background(p.hover)
	}
	color := p.muted
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(c, sec.icon).Size(15, 15).TextColor(color)
		ui.Text(c, sec.title).FontSize(13).FontWeight(500).SingleLine().Shrink(1).MinWidth(0)
	})
	if b.Clicked() {
		a.settingsPage, a.settingsQuery = sec.id, ""
		a.settingsShortcutSeen = false
		a.endShortcutRecording(true)
		if sec.id == "shortcuts" && len(a.globalShortcutFailed) > 0 {
			a.applyGlobalShortcuts()
		}
	}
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
func (a *app) settingsGroup(c *ui.Context, p palette, sec settingsSection, title, query string) {
	if title != "" {
		ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(p.muted).Margin(14, 4, 4, 4)
	}
	all := query == "" || settingsMatch(query, sec.title)
	draw := func() {
		sec.build(func(label, desc string, control func()) {
			if all || settingsMatch(query, label, desc) {
				settingsRowView(c, p, label, desc, control)
			}
		}, func(text string, draw func()) {
			if all || settingsMatch(query, text) {
				draw()
			}
		})
	}
	// 音源页每项已有自己的卡片，再包一层边框和分隔线会显得很重。
	if sec.plain {
		ui.Column(c.Key(sec.id)).Gap(10).Children(draw)
		return
	}
	ui.Column(c.Key(sec.id)).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(draw)
}

func settingsRowView(c *ui.Context, p palette, label, desc string, control func()) {
	ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, label).FontSize(13.5).FontWeight(500)
			if desc != "" {
				ui.Text(c, desc).FontSize(12).TextColor(p.muted).LineHeight(1.4)
			}
		})
		control()
	})
}

// settingsSections 只包含当前平台适用的页面。
func (a *app) settingsSections(c *ui.Context, p palette) []settingsSection {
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
			if ui.Select(c.Key("language"), &chosen, names).Label(T("Language")).Width(170).Changed() {
				code := i18n.System
				for _, l := range i18n.Languages {
					if l.Name == chosen {
						code = l.Code
					}
				}
				a.setLanguage(code)
			}
		})
		row(T("Appearance"), "", func() {
			modes := []string{"system", "light", "dark"}
			i := 0
			for k, m := range modes {
				if m == s.Appearance {
					i = k
				}
			}
			if segmented(c.Key("appearance"), &i, T("System"), T("Light"), T("Dark")) {
				s.Appearance = modes[i]
				a.changed()
			}
		})
		// 材质依赖系统合成器，Linux 只保留不透明外观。
		if windowMaterialAvailable {
			row(T("Window Material"), materialDescription(), func() {
				materials := []struct{ id, label string }{{"glass", "Glass"}, {"transparent", "Transparent"}, {"opaque", "Opaque"}}
				at := 2
				for i, m := range materials {
					if m.id == s.WindowMaterial {
						at = i
					}
				}
				labels := make([]string, len(materials))
				for i, m := range materials {
					labels[i] = m.label
				}
				if i, ok := choice(c, "material", T("Window Material"), labels, at); ok {
					s.WindowMaterial = materials[i].id
					a.changed()
				}
			})
			row(T("Material Opacity"), T("Higher opacity keeps text easier to read."), func() {
				pct := int(math.Round(s.materialOpacityValue() * 100))
				tone := p.muted
				if !s.materialAdjustable() {
					tone = p.faint
				}
				ui.Row(c).Width(170).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Slider(c.Key("material-opacity"), &s.MaterialOpacity, materialMinOpacity, materialMaxOpacity).
						Step(materialOpacityStep).Grow(1).MinWidth(0).
						Label(T("Adjust Material Opacity")).Disabled(!s.materialAdjustable()).Changed() {
						s.MaterialOpacity = s.materialOpacityValue()
						a.changed()
					}
					ui.Text(c, fmt.Sprintf("%d%%", pct)).Width(34).FontSize(12).TextColor(tone).SingleLine()
				})
			})
		}
		row(T("Wallpaper"), T("Choose a local image for the main window. A copy is kept in the app."), func() {
			ui.Column(c).Width(170).Gap(8).Children(func() {
				if ui.Button(c.Key("choose-wallpaper"), T("Choose Wallpaper")).Width(170).FontSize(12).Disabled(a.wallpaper.busy).Clicked() {
					a.chooseWallpaper()
				}
				if ui.Button(c.Key("clear-wallpaper"), T("Remove Wallpaper")).Width(170).FontSize(12).Disabled(s.Wallpaper == "" && !a.wallpaper.busy).Clicked() {
					a.clearWallpaper()
				}
			})
		})
		if a.wallpaper.err != "" {
			block(T("Wallpaper"), func() {
				ui.Text(c, a.wallpaper.err).FontSize(12).TextColor(p.accent).Padding(12, 16)
			})
		}
		row(T("Wallpaper Visibility"), T("Lower visibility keeps text easier to read."), func() {
			if ui.Slider(c.Key("wallpaper-opacity"), &s.WallpaperOpacity, 0, 0.5).Step(0.05).Width(170).
				Label(T("Adjust Wallpaper Visibility")).Disabled(s.Wallpaper == "").Changed() {
				a.changed()
			}
		})
		row(T("Now Playing Style"), T("Show the song playing as its cover, or as a record or a cassette turning as it plays"), func() {
			labels := make([]string, len(playerStyles))
			at := 0
			for i, ps := range playerStyles {
				labels[i] = ps.label
				if ps.id == s.PlayerStyle {
					at = i
				}
			}
			if i, ok := choice(c, "player-style", T("Now Playing Style"), labels, at); ok {
				s.PlayerStyle = playerStyles[i].id
				a.changed()
				go retroBitmaps() // 播放页显示前已渲染
			}
		})
		row(T("When Closing the Main Window"), "", func() {
			at := 0
			for i, action := range closeActions {
				if action.id == s.CloseAction {
					at = i
				}
			}
			labels := make([]string, len(closeActions))
			for i, action := range closeActions {
				labels[i] = action.label
			}
			if i, ok := choice(c, "close-action", T("When Closing the Main Window"), labels, at); ok {
				s.CloseAction = closeActions[i].id
				a.changed()
			}
		})
		// 仅 macOS 可选图标位置，其他平台固定使用托盘。
		if runtime.GOOS == "darwin" {
			row(T("App Icon"), T("Shown in the menu bar, it opens the window again after you close it"), func() {
				labels := make([]string, len(appIcons))
				at := 0
				for i, ic := range appIcons {
					labels[i] = ic.label
					if ic.id == s.AppIcon {
						at = i
					}
				}
				if i, ok := choice(c, "app-icon", T("App Icon"), labels, at); ok {
					s.AppIcon = appIcons[i].id
					a.changed()
					a.changeAppIcon()
				}
			})
		}
	})

	// 独立桌面歌词只在 Windows 提供，其他平台核实窗口能力后再开放。
	if desktopLyricsAvailable() {
		add("desktop-lyrics", T("Desktop Lyrics"), iconLyrics, func(row settingsRow, block settingsBlock) {
			// 开关在播放栏和托盘，设置页只负责样式；悬停歌词窗口也能直接调整。
			block(T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them."), func() {
				ui.Text(c, T("Turn on Desktop Lyrics from the player bar; hover the lyrics to change them.")).
					FontSize(12).TextColor(p.muted).LineHeight(1.5).Padding(12, 16)
			})
			row(T("Lyrics Scroll Mode"), "", func() {
				labels := make([]string, len(desktopLyricModes))
				for i, mode := range desktopLyricModes {
					labels[i] = mode.label
				}
				if i, ok := choice(c, "lyrics-mode", T("Lyrics Scroll Mode"), labels, desktopLyricsModeIndex(s.desktopLyricsModeID())); ok {
					s.DesktopLyricsMode = desktopLyricModes[i].id
					a.changed()
				}
			})
			row(T("Desktop Lyrics Lines"), T("One line shows the current lyric; two also show the next."), func() {
				at := 0
				if !s.DesktopLyricsSingle {
					at = 1
				}
				if i, ok := choice(c, "lyrics-lines", T("Desktop Lyrics Lines"), []string{"One Line", "Two Lines"}, at); ok {
					s.DesktopLyricsSingle = i == 0
					a.changed()
				}
			})
			row(T("Desktop Lyrics Appearance"), "", func() {
				labels := make([]string, len(desktopLyricAppearances))
				for i, appearance := range desktopLyricAppearances {
					labels[i] = appearance.label
				}
				if i, ok := choice(c, "lyrics-appearance", T("Desktop Lyrics Appearance"), labels, desktopLyricsAppearanceIndex(s.desktopLyricsAppearanceID())); ok {
					s.DesktopLyricsAppearance = desktopLyricAppearances[i].id
					a.changed()
				}
			})
			row(T("Font Size"), "", func() {
				size := s.desktopLyricsSize()
				if ui.Slider(c.Key("desktop-lyrics-size"), &size, desktopLyricsMinSize, desktopLyricsMaxSize).Step(1).Width(170).
					Label(T("Desktop Lyrics Font Size")).Changed() {
					s.DesktopLyricsSize = size
					a.changed()
				}
			})
			row(T("Text Color"), "", func() {
				labels := make([]string, len(desktopLyricColors))
				for i, color := range desktopLyricColors {
					labels[i] = color.label
				}
				if i, ok := choice(c, "desktop-lyrics-color", T("Text Color"), labels, desktopLyricsColorIndex(s.DesktopLyricsColor)); ok {
					s.DesktopLyricsColor = desktopLyricColors[i].id
					a.changed()
				}
			})
			if s.DesktopLyricsColor == "custom" {
				row(T("Custom Lyrics Color"), "", func() {
					box := ui.Box(c.Key("desktop-lyrics-custom"))
					type editState struct{ text, saved string }
					edit := ui.Local(box, "hex", func() editState {
						return editState{s.DesktopLyricsCustomColor, s.DesktopLyricsCustomColor}
					})
					if edit.saved != s.DesktopLyricsCustomColor {
						edit.text, edit.saved = s.DesktopLyricsCustomColor, s.DesktopLyricsCustomColor
					}
					box.Children(func() {
						if ui.TextInput(c.Key("desktop-lyrics-hex"), &edit.text).Width(110).Placeholder("#rrggbb").Label(T("Custom Lyrics Color")).Changed() {
							if hex, ok := desktopLyricsHex(edit.text); ok {
								s.DesktopLyricsCustomColor, edit.saved = hex, hex
								a.changed()
							}
						}
					})
				})
			}
			row(T("Always on Top"), "", func() {
				on := !s.DesktopLyricsBelow
				if ui.Switch(c.Key("desktop-lyrics-top"), &on).Label(T("Always on Top")).Changed() {
					s.DesktopLyricsBelow = !on
					a.changed()
				}
			})
			row(T("Show Only Over Windows"), T("Hide the lyrics when another app is full screen."), func() {
				if ui.Switch(c.Key("desktop-lyrics-windowed"), &s.DesktopLyricsWindowedOnly).Label(T("Show Only Over Windows")).Changed() {
					a.changed()
				}
			})
			notice := Tf("Lock from the lyrics toolbar. Unlock with %s or the tray menu.", desktopLyricsRecoveryKey)
			block(notice, func() {
				ui.Text(c, notice).FontSize(12).TextColor(p.muted).LineHeight(1.5).Padding(12, 16)
			})
		})
	}

	// 灵动岛设置仅在 macOS 显示。
	if a.notch != nil {
		add("notch", T("Notch Player"), iconLaptop, func(row settingsRow, block settingsBlock) {
			row(T("Show the Notch Player"), T("A small player at the notch on top of the screen, which opens as the pointer rests on it"), func() {
				if ui.Switch(c.Key("notch"), &s.Notch).Label(T("Show the Notch Player")).Changed() {
					a.changed()
				}
			})
			row(T("Show Activity While Playing"), T("The cover and levels beside the notch, which can cover menu bar icons there"), func() {
				if ui.Switch(c.Key("activity"), &s.NotchActivity).Label(T("Show Activity While Playing")).Disabled(!s.Notch).Changed() {
					a.changed()
				}
			})
			row(T("Keep It Showing Without a Notch"), T("When off, move the pointer to the top center of the screen to bring it up, without covering the menu bar"), func() {
				if ui.Switch(c.Key("virtual"), &s.NotchVirtual).Label(T("Keep It Showing Without a Notch")).Disabled(!s.Notch).Changed() {
					a.changed()
				}
			})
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
						a.localCard(c.Key(lib.id), lib, p)
					}
				} else {
					a.sourceCard(c.Key(lib.id), lib, p, a.promptSettingsSignIn)
				}
			}
		})
	})

	addPlain("shortcuts", T("Keyboard Shortcuts"), iconSettings, func(row settingsRow, block settingsBlock) {
		a.shortcutSettings(c, p, block, strings.ToLower(strings.TrimSpace(a.settingsQuery)))
	})

	add("playback", T("Playback"), iconVolume, func(row settingsRow, block settingsBlock) {
		row(T("Clicking a Track"), T("Keep the queue to insert a new track next and play it immediately. Play All still replaces the queue."), func() {
			at := 0
			if s.KeepQueue {
				at = 1
			}
			if i, ok := choice(c, "track-click", T("Clicking a Track"), []string{"Replace with Current List", "Keep Existing Queue"}, at); ok {
				s.KeepQueue = i == 1
				a.changed()
			}
		})
		row(T("Quality"), T("What's asked of sources that have a choice, from the next song on"), func() {
			labels := make([]string, len(qualityLevels))
			at := 1
			for i, q := range qualityLevels {
				labels[i] = q.label
				if q.level == s.Quality {
					at = i
				}
			}
			if i, ok := choice(c, "quality", T("Quality"), labels, at); ok {
				s.Quality = qualityLevels[i].level
				a.changed()
			}
		})
		if a.anyCan("comments") {
			row(T("Top Comments in Quiet Parts"), T("In intros, breaks and outros, a song's top comments show in place of the lyrics"), func() {
				if ui.Switch(c.Key("hot-comments"), &s.HotComments).Label(T("Top Comments in Quiet Parts")).Changed() {
					a.changed()
				}
			})
		}
		row(T("Even Out Loudness"), T("Adjust each song's volume by what its source measured of it, for them to sound as loud as each other"), func() {
			if ui.Switch(c.Key("normalize"), &s.Normalize).Label(T("Even Out Loudness")).Changed() {
				a.pl.SetVolume(a.volume)
				a.changed()
			}
		})
	})

	add("cache", T("Cache"), iconDatabase, func(row settingsRow, block settingsBlock) {
		row(T("Song Cache"), Tf("Songs from elsewhere are kept here to play again at once, without the network. %s", a.cacheUsage()), func() {
			labels := make([]string, len(cacheLimits))
			at := 2
			for i, l := range cacheLimits {
				labels[i] = l.label
				if l.mb == s.CacheMB {
					at = i
				}
			}
			if i, ok := choice(c, "cache", T("Song Cache"), labels, at); ok {
				s.CacheMB = cacheLimits[i].mb
				a.changed()
				a.applyCacheLimit()
			}
		})
		row(T("Clear the Cache"), T("Delete all the songs kept here"), func() {
			if ui.Button(c.Key("clear-cache"), T("Clear")).Disabled(a.cacheUsed <= 0).Clicked() {
				a.clearCache()
			}
		})
	})

	if a.captionsShown() && a.anyCan("shows") {
		add("podcasts", T("Podcasts"), iconPodcast, func(row settingsRow, block settingsBlock) { a.captionSettings(row, c) })
	}

	add("experiments", T("Experiments"), iconFlask, func(row settingsRow, block settingsBlock) {
		row(T("Smoke on the Progress Bar"), T("The progress bar turns into a light trailing smoke, moving with the music. Uses a little more power."), func() {
			if ui.Switch(c.Key("smoke"), &s.Smoke).Label(T("Smoke on the Progress Bar")).Changed() {
				a.changed()
			}
		})
		row(T("Fog Backdrop"), T("Now Playing's backdrop turns into fog in the cover's colors, rising with the bass. Still being polished; uses a little more power."), func() {
			if ui.Switch(c.Key("fog"), &s.Fog).Label(T("Fog Backdrop")).Changed() {
				a.changed()
			}
		})
		row(T("Grow From the Cover"), T("Now Playing opens out of the cover in the player bar and shrinks back into it, rather than sliding up from the bottom"), func() {
			if ui.Switch(c.Key("grow-from-cover"), &s.GrowFromCover).Label(T("Grow From the Cover")).Changed() {
				a.changed()
			}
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
func (a *app) sourceSwitch(c *ui.Context, lib *library) {
	on := a.sourceEnabled(lib)
	last := on && len(a.libs) == 1
	if ui.Switch(c.Key("enabled"), &on).Label(Tf("Enable %s", lib.name())).Disabled(last).Changed() {
		a.setSourceEnabled(lib, on)
	}
}
