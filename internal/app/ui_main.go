package app

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/command"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

const (
	sidebarWidth            = 216
	railWidth               = 52
	railTotalWidth          = 76 // 52px 悬浮玻璃轨 + 两侧留白
	companionWidth          = 312
	companionCompactWidth   = 280
	companionMinWindowWidth = 980
)

func companionWidthFor(winW float32) float32 {
	if winW < 1120 {
		return companionCompactWidth
	}
	return companionWidth
}

// uiFont 留空以使用系统现代人文无衬线字体（中文/英文自然协调），
// monoFont 专用于时间码、序号、快捷键帽等精密元数据。
const (
	uiFont   = ""
	monoFont = "0xProto Nerd Font"
)

var (
	iconSidebarToggle = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="3"/><line x1="9" y1="4" x2="9" y2="20"/>`)
	navBgAnim         = &ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}
	railWidthAnim     = &ui.Transition{Animation: ui.Snappy, Width: true}
)

func (a *app) view() {
	a.ensureSignals()
	c := ui.Current()
	a.sigUI.winSize = c.Size()
	a.initWindowThemes(c)
	a.syncThemeAndPalette(c)

	// 窗口重新激活后刷新可能在站外修改的歌单。
	activeReader := c.WindowActive()
	ui.Effect(func() {
		active := activeReader.Get()
		if active && a.wasBehind {
			a.freshen()
		}
		a.wasBehind = !active
	})

	// 响应系统明暗主题、设置、强调色、系统材质与播放状态同步配色与窗口属性。
	lastAccent := a.settings.Accent
	vibReader := c.Vibrancy()
	ui.Watch(func() [4]uint64 {
		np := uint64(0)
		if a.sigUI.nowPlayingSig.Get() {
			np = 1
		}
		vib := uint64(0)
		if vibReader.Get() {
			vib = 1
		}
		dark := uint64(0)
		if c.Theme().Dark {
			dark = 1
		}
		return [4]uint64{a.sigUI.settingsRev.Get(), np, vib, dark}
	}, func(cur, prev [4]uint64) {
		accentChanged := a.settings.Accent != lastAccent
		if accentChanged {
			lastAccent = a.settings.Accent
			a.initWindowThemes(c)
		}
		a.syncThemeAndPalette(c)
		if cur[3] != prev[3] || cur[2] != prev[2] || accentChanged {
			bumpSig(a.sigUI.themeRev)
		}
	})

	// 响应主窗口 Toast 事件（toastSig 靠递增 seq 去重，无需清空 a.toast 便于测试与状态检查）。
	ui.Effect(func() {
		ev := a.sigUI.toastSig.Get()
		if ev.seq > 0 && ev.title != "" {
			kind := toastTypeInfo
			if ev.isErr {
				kind = toastTypeError
			}
			c.AddToast(ui.Toast{ID: ev.title, Title: ev.title, Type: kind})
		}
	})

	// 窗口级基础快捷键（响应 settingsRev 以便修改或禁用快捷键后实时生效）。
	ui.Dynamic(func() {
		a.sigUI.settingsRev.Get()
		a.shortcuts()
	})

	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
	ui.Dynamic(func() {
		a.sigUI.settingsRev.Get()
		if b := a.settings.shortcut("play"); b.Key != "" {
			if key, ok := shortcutKeys[b.Key]; ok {
				toggleIfFree := func() {
					if !a.searchBox.Focused() && !a.naming.open && !a.sigUI.cmdPal.Open.Peek() {
						a.pl.TogglePlay()
					}
				}
				root.OnShortcut(b.Mods, key, toggleIfFree)
				ui.Shortcut(b.Mods, key, toggleIfFree)
			}
		}
	})

	// 方案 C：⌘K 全局命令面板，⌘\ 切换左侧 56px 悬浮玻璃 Rail ↔ 216px 歌单侧栏。
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		a.sigUI.cmdPal.Open.Set(!a.sigUI.cmdPal.Open.Peek())
	})
	ui.Shortcut(ui.Cmd, ui.KeyBackslash, func() {
		a.setSidebarOpen(!a.sigUI.sidebarOpenSig.Peek())
	})

	root.Children(func() {
		// 壁纸（如有）铺在最底层。
		ui.Show(func() bool {
			a.sigUI.settingsRev.Get()
			return a.wallpaper.bmp != nil && !a.sigUI.nowPlayingSig.Get()
		}, func() {
			a.wallpaperBackground()
		})

		// 方案 C：全域封面低饱和 GPU 流体微光背景（随当前曲目柔和染色，静止零耗帧）。
		a.ambientBackdrop()

		// 主工作台：左侧悬浮玻璃 Rail / 可展开侧栏 + 中央无框内容区 + 右侧实时歌词伴侣栏。
		// 当 Now Playing 完全静止覆盖整个窗口时不构建底层页面，关闭后恢复滚动位置。
		ui.Show(func() bool {
			return !a.sigUI.npCoveredSig.Get()
		}, func() {
			a.mainWorkspace()
		})

		// 全屏 Now Playing 覆盖层（含歌词、舞台歌词律动、封面墙、队列、评论）。
		a.nowPlayingLayer()
	})

	// 弹窗层：各 DialogBase 内部自带响应式 openSig，仅挂载一次。
	ui.Show(func() bool {
		a.sigUI.dialogRev.Get()
		a.sigUI.rev.Get()
		return !a.signIn.inSettings
	}, func() {
		a.signInDialog(a.pal)
	})
	a.playlistNameDialog()
	a.deletePlaylistDialog()
	a.closeMainDialog(a.pal)

	// ⌘K 全局命令面板（MyGo 1.0 原生 ui/command）。
	a.commandPalette()

	// 视口锚定 Toast（自动避开侧栏与底部悬浮播放岛）。
	appToastViewport(
		func() palette {
			return a.pal
		},
		func() float32 {
			if a.sigUI.nowPlayingSig.Get() {
				return 0
			}
			return a.activeSidebarWidth()
		},
		func() float32 {
			if a.sigUI.nowPlayingSig.Get() {
				return 28
			}
			return 92
		},
		420,
	)

	// 同步附属窗口并按需查询喜欢状态。
	ui.Effect(func() {
		a.sigUI.rev.Get()
		a.sigUI.playRev.Get()
		a.sigUI.settingsRev.Get()
		a.askLikes()
		a.syncWindows()
	})
}

func (a *app) initWindowThemes(c *ui.Context) {
	lightTheme := *ui.LightTheme()
	lightPal := paletteForAccent(&lightTheme, a.settings.Accent)
	useAccent(&lightTheme, lightPal)
	lightTheme.Font = uiFont
	lightTheme.Selection = lightPal.accent.Alpha(0.3)

	darkTheme := *ui.DarkTheme()
	darkPal := paletteForAccent(&darkTheme, a.settings.Accent)
	useAccent(&darkTheme, darkPal)
	darkTheme.Font = uiFont
	darkTheme.Selection = darkPal.accent.Alpha(0.3)

	c.SetThemes(&lightTheme, &darkTheme)
}

func (a *app) syncThemeAndPalette(c *ui.Context) {
	t := ui.Untrack(func() ui.Theme { return *c.Theme() })
	wallpaper := a.wallpaper.bmp != nil && !a.sigUI.nowPlayingSig.Peek()
	a.pal = a.settings.materialPaletteWith(c, paletteForAccent(&t, a.settings.Accent), wallpaper)
	p := a.pal
	a.glass = glassPanesWith(c, wallpaper)
	if a.settings.translucentWith(c) && !wallpaper {
		c.Root().Style(s.Background(s.Transparent))
	} else {
		c.Root().Style(s.Background(p.bg))
	}
}

// ambientBackdrop 在方案 C 主画布顶层铺设随当前播放封面主色微染的极低饱和度氛围光晕，
// 静止态不请求动画帧，保持暗色深邃与浅色温润的可读性。
func (a *app) ambientBackdrop() {
	a.ensureSignals()
	var layer ui.Element
	layer = ui.Box().Key("ambient-canvas-glow").PassThrough(true).Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		scale := a.settings.glowScale()
		if a.sigUI.npCoveredSig.Peek() || scale <= 0 || a.wallpaper.bmp != nil {
			return
		}
		pal := a.pal
		tint := pal.accent
		if tr := a.pl.Current(); tr != nil && tr.Album.ImageURL != "" {
			if art := a.art.get(sized(tr.Album.ImageURL, 400), true); art != nil && !art.failed {
				tint = art.tint
			}
		}
		h, sat, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
		primary := hsvColor(h, min(max(sat*1.1, 0.42), 0.72), 0.58)
		secondary := hsvColor(h+38, min(max(sat*0.95, 0.42), 0.72), 0.52)

		topAlpha := float32(0.24) * scale
		sideAlpha := float32(0.14) * scale
		if !pal.dark {
			topAlpha = 0.095 * scale
			sideAlpha = 0.055 * scale
		}
		// 左上柔光
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.22, Y: 0.10},
			Radius: max(r.W, r.H) * 0.58,
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: primary.Alpha(topAlpha), At: 0},
				{Color: primary.Alpha(topAlpha * 0.35), At: 0.52},
				{Color: primary.Alpha(0), At: 1},
			},
		}, 0)
		// 右上辅光
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.82, Y: 0.18},
			Radius: max(r.W, r.H) * 0.48,
			Oklab:  true,
			Stops: []ui.GradientStop{
				{Color: secondary.Alpha(sideAlpha), At: 0},
				{Color: secondary.Alpha(0), At: 1},
			},
		}, 0)
	})
	ui.Effect(func() {
		a.sigUI.trackKeySig.Get()
		a.sigUI.artRev.Get()
		a.sigUI.settingsRev.Get()
		a.sigUI.themeRev.Get()
		a.sigUI.npCoveredSig.Get()
		layer.Repaint()
	})
}

func (a *app) mainWorkspace() {
	c := ui.Current()
	size := c.Size()
	// 仅在明暗主题切换时重建外壳以刷新玻璃/底色，保持日常交互零重建。
	ui.DynamicOn(func() bool {
		a.sigUI.themeRev.Get()
		return a.pal.dark
	}, func(_ bool) {
		ui.Row().Key("workspace").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Stretch),
		).Children(func() {
			// 1. 左侧：默认 56px 悬浮玻璃图标轨，支持一键 / ⌘\ 弹簧展开为 216px 完整歌单侧栏。
			a.navRailOrSidebar()

			// 2. 中央：无框主内容画布 + 顶部返回栏 + 底部悬浮液态玻璃播放胶囊。
			ui.Box().Key("main").Style(
				s.Grow(1), s.MinWidth(0),
				s.Background(func() s.Color {
					a.sigUI.settingsRev.Get()
					a.sigUI.themeRev.Get()
					c.Vibrancy().Get()
					if a.wallpaper.bmp != nil || !a.settings.translucentWith(c) {
						return s.Transparent
					}
					return a.pal.bg
				}),
			).Children(func() {
				ui.Dynamic(func() {
					a.sigUI.routeSig.Get()
					a.sigUI.libRev.Get()
					a.sigUI.rev.Get()
					a.content()
				})
				a.pageTop()
				a.playerBar()
			})

			// 3. 右侧：宽屏（>= 1080px）实时歌词 / 待播队列伴侣分栏，窄屏自动折叠。
			ui.Show(func() bool {
				return size.Get().Width >= companionMinWindowWidth && a.sigUI.companionOpenSig.Get()
			}, func() {
				a.companionPane()
			})
		})
	})
}

// navRailOrSidebar 实现方案 C 的可折叠悬浮玻璃图标轨（默认 52px 胶囊）与展开歌单侧栏（216px）。
func (a *app) navRailOrSidebar() {
	a.ensureSignals()
	ui.Box().Key("nav-container").Style(
		s.Dynamic(func() s.Attr {
			if a.sigUI.sidebarOpenSig.Get() {
				return s.Width(sidebarWidth)
			}
			return s.Width(railTotalWidth)
		}),
		s.Height(s.Fill),
		s.Overflow(s.Clip),
		ui.Animate(railWidthAnim),
	).Children(func() {
		ui.Show(a.sigUI.sidebarOpenSig.Get, func() {
			a.expandedSidebar()
		}, func() {
			a.floatingGlassRail()
		})
	})
}

// floatingGlassRail 方案 C 左侧悬浮磨砂玻璃图标轨（52px 宽，四周悬空留白）。
func (a *app) floatingGlassRail() {
	c := ui.Current()
	p := a.pal
	top := float32(16)
	if c.TitleBar().Peek().Left > 0 {
		top = topBar() + 8
	}
	railBg := s.RGBA(255, 255, 255, 0.06)
	railBorder := s.RGBA(255, 255, 255, 0.11)
	if !p.dark {
		railBg = s.RGBA(255, 255, 255, 0.72)
		railBorder = s.RGBA(28, 27, 25, 0.09)
	}
	ui.Box().Key("rail-wrap").DragWindow().Style(
		s.Width(railTotalWidth), s.Height(s.Fill),
		s.Padding(top, 12, 16, 12), s.Align(s.Center),
	).Children(func() {
		rail := ui.Column().Key("glass-rail").Style(
			s.Width(railWidth), s.Height(s.Fill),
			s.Radius(20), s.Padding(10, 0, 10, 0), s.Gap(6),
			s.Align(s.Center),
			s.Background(railBg),
			s.BorderWidth(1), s.BorderColor(railBorder),
			s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -6, Color: p.cardShade}),
		)
		if a.glass {
			rail.Material(glass.Glass{Tint: railBg, Clarity: 0.35})
		}
		rail.Children(func() {
			// 展开为 216px 完整歌单侧栏（⌘\）
			iconButton(iconSidebarToggle, 16, p.muted, T("Expand Sidebar")).Key("rail-expand").
				Tooltip(T("Expand Sidebar (⌘\\)")).
				OnClick(func() { a.setSidebarOpen(true) })

			// ⌘K 全局命令面板入口
			iconButton(iconSearch, 16, p.muted, T("Command Palette")).Key("rail-cmd").
				Tooltip(T("Search or Command (⌘K)")).
				OnClick(func() { a.sigUI.cmdPal.Open.Set(true) })

			ui.Box().Style(s.Width(22), s.Height(1), s.Background(p.hairline), s.Margin(2, 0, 2, 0))

			// 导航图标列表
			ui.Dynamic(func() {
				a.sigUI.libRev.Get()
				a.sigUI.rev.Get()
				for _, n := range a.sidebarItems() {
					item := n
					selectedFn := func() bool {
						r := a.sigUI.routeSig.Get()
						return r.page == item.route.page && !a.sigUI.nowPlayingSig.Get() && (item.route.page != pageBrowse || r.id == item.route.id)
					}
					btn := ui.ButtonBase().Key("rail-"+item.label).Label(item.label).Tooltip(item.label).FocusRing(false).Style(
						s.Width(36), s.Height(36), s.Radius(12),
						s.Align(s.Center), s.Justify(s.Center),
						s.Dynamic(func() s.Attr {
							if selectedFn() {
								return s.Of(s.Background(p.press), s.TextColor(p.accent))
							}
							return s.Of(s.Background(s.Transparent), s.TextColor(p.muted))
						}),
						s.Hover(s.Background(p.hover), s.TextColor(p.text)),
						ui.Animate(navBgAnim),
					).OnClick(func() {
						a.open(item.route)
					})
					btn.Children(func() {
						ui.Icon(item.icon).Style(s.Width(17), s.Height(17))
					})
				}
			})

			ui.Spacer()

			// 快捷打开设置
			iconButton(iconSettings, 16, p.muted, T("Settings")).Key("rail-settings").
				Tooltip(T("Settings")).
				OnClick(func() { a.openSettings() })

			// 账号快捷按钮（点击展开侧栏进入账号切换）
			iconButton(iconUser, 16, p.muted, T("Account")).Key("rail-account").
				Tooltip(T("Account")).
				OnClick(func() { a.setSidebarOpen(true) })
		})
	})
}

func (a *app) expandedSidebar() {
	c := ui.Current()
	top := float32(14)
	if c.TitleBar().Peek().Left > 0 {
		top = topBar() + 8
	}
	ui.Box().Key("expanded-sidebar-wrap").DragWindow().Style(
		s.Width(sidebarWidth), s.Height(s.Fill),
		s.Padding(top, 6, 14, 8),
	).Children(func() {
		side := ui.Column().Key("expanded-sidebar").Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Radius(18), s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				a.sigUI.settingsRev.Get()
				a.sigUI.themeRev.Get()
				c.Vibrancy().Get()
				p := a.pal
				wallpaper := a.wallpaper.bmp != nil
				railBg := s.RGBA(255, 255, 255, 0.055)
				railBorder := s.RGBA(255, 255, 255, 0.11)
				if !p.dark {
					railBg = s.RGBA(255, 255, 255, 0.78)
					railBorder = s.RGBA(28, 27, 25, 0.09)
				}
				sh := s.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -6, Color: p.cardShade}
				switch {
				case a.glass:
					return s.Of(s.BorderWidth(1), s.BorderColor(railBorder), s.Shadow(sh))
				case wallpaper:
					return s.Of(s.Background(p.sidebar.Alpha(0.28)), s.BorderWidth(1), s.BorderColor(railBorder), s.Shadow(sh))
				case a.settings.translucentWith(c):
					return s.Of(s.Background(p.sidebar), s.BorderWidth(1), s.BorderColor(railBorder), s.Shadow(sh))
				default:
					return s.Of(s.Background(railBg), s.BorderWidth(1), s.BorderColor(railBorder), s.Shadow(sh))
				}
			}),
		)
		if a.glass {
			side.Material(sidebarGlass(a.pal, a.wallpaper.bmp != nil, a.settings))
		}
		side.Children(func() {
			glow := ui.Box().Key("sidebar-glow").PassThrough(true).Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			).Draw(func(pt *ui.Painter, r ui.Rect) {
				scale := a.settings.glowScale()
				if scale <= 0 {
					return
				}
				tint := a.pal.accent
				if tr := a.pl.Current(); tr != nil && tr.Album.ImageURL != "" {
					if art := a.art.get(sized(tr.Album.ImageURL, 400), true); art != nil && !art.failed {
						tint = art.tint
					}
				}
				alpha := float32(0.16) * scale
				if !a.pal.dark {
					alpha = 0.075 * scale
				}
				pt.FillRadialGradient(r, ui.RadialGradient{
					Center: ui.Point{X: 0.24, Y: 0.08}, Radius: 210, Oklab: true,
					Stops: []ui.GradientStop{
						{Color: tint.Alpha(alpha), At: 0},
						{Color: tint.Alpha(0), At: 1},
					},
				}, 18)
			})
			ui.Effect(func() {
				a.sigUI.trackKeySig.Get()
				a.sigUI.artRev.Get()
				a.sigUI.settingsRev.Get()
				a.sigUI.themeRev.Get()
				glow.Repaint()
			})
			a.sidebar()
		})
	})
}

// companionPane 方案 C 右侧伴侣分栏：支持实时羽化歌词与待播队列自由切换，
// 边浏览曲库边看滚动歌词。
func (a *app) companionPane() {
	a.ensureSignals()
	c := ui.Current()
	size := c.Size()
	p := a.pal
	pl := a.pl
	glassBg := s.RGBA(255, 255, 255, 0.038)
	rim := s.RGBA(255, 255, 255, 0.095)
	chipBg := s.RGBA(255, 255, 255, 0.045)
	pillBg := s.RGBA(255, 255, 255, 0.13)
	if !p.dark {
		glassBg = s.RGBA(255, 255, 255, 0.78)
		rim = s.RGBA(28, 27, 25, 0.08)
		chipBg = s.RGBA(255, 255, 255, 0.48)
		pillBg = s.RGBA(255, 255, 255, 0.95)
	}
	ui.Box().Key("companion-pane").Style(
		s.Width(func() s.Length { return s.Px(companionWidthFor(size.Get().Width)) }), s.Height(s.Fill),
		s.Padding(func() s.Edges {
			top := float32(14)
			if c.TitleBar().Get().Right > 0 {
				top = max(top, topBar()+4)
			}
			return s.Pad(top, 12, 14, 4)
		}),
		s.Background(func() s.Color {
			a.sigUI.settingsRev.Get()
			a.sigUI.themeRev.Get()
			c.Vibrancy().Get()
			if a.settings.translucentWith(c) {
				return a.pal.bg
			}
			return s.Transparent
		}),
	).Children(func() {
		ui.Box().Key("companion-island").Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Radius(20), s.Overflow(s.Clip),
			s.Background(glassBg), s.BorderWidth(1), s.BorderColor(rim),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 28, Spread: -8, Color: p.cardShade}),
		).Children(func() {
			glow := ui.Box().Key("companion-glow").PassThrough(true).Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			).Draw(func(pt *ui.Painter, r ui.Rect) {
				scale := a.settings.glowScale()
				if scale <= 0 {
					return
				}
				tint := a.pal.accent
				if tr := pl.Current(); tr != nil && tr.Album.ImageURL != "" {
					if art := a.art.get(sized(tr.Album.ImageURL, 400), true); art != nil && !art.failed {
						tint = art.tint
					}
				}
				alpha := float32(0.18) * scale
				if !a.pal.dark {
					alpha = 0.08 * scale
				}
				pt.FillRadialGradient(r, ui.RadialGradient{
					Center: ui.Point{X: 0.72, Y: 0.08}, Radius: 240, Oklab: true,
					Stops: []ui.GradientStop{
						{Color: tint.Alpha(alpha), At: 0},
						{Color: tint.Alpha(0), At: 1},
					},
				}, 20)
			})
			ui.Effect(func() {
				a.sigUI.trackKeySig.Get()
				a.sigUI.artRev.Get()
				a.sigUI.settingsRev.Get()
				a.sigUI.themeRev.Get()
				glow.Repaint()
			})
			ui.Column().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Padding(16, 18, 16, 18), s.Gap(14),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(
						s.Height(30), s.Padding(3), s.Radius(15), s.Gap(2),
						s.Background(chipBg), s.BorderWidth(1), s.BorderColor(rim),
						s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Spread: -2, Color: p.cardShade}),
					).Children(func() {
						for idx, key := range []string{"Lyrics", "Queue"} {
							tabIdx := idx
							ui.ButtonBase().Key("comp-tab-"+key).Label(T(key)).FocusRing(false).Style(
								s.Height(24), s.Padding(0, 12), s.Radius(12), s.Align(s.Center), s.Justify(s.Center),
								s.Dynamic(func() s.Attr {
									if a.sigUI.companionTabSig.Get() == tabIdx {
										return s.Of(s.Background(pillBg), s.TextColor(p.text),
											s.Shadow(s.BoxShadow{Y: 2, Blur: 4, Spread: -1, Color: p.cardShade}))
									}
									return s.Of(s.Background(s.Transparent), s.TextColor(p.muted))
								}),
							).OnClick(func() {
								a.sigUI.companionTabSig.Set(tabIdx)
							}).Children(func() {
								ui.Text(T(key)).Style(s.FontSize(11.5), s.FontWeight(600))
							})
						}
					})
					ui.ButtonBase().Key("comp-close").Label(T("Hide Companion Pane")).
						Tooltip(T("Hide Companion Pane")).FocusRing(false).Style(
						s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center),
						s.Background(chipBg), s.BorderWidth(1), s.BorderColor(rim), s.TextColor(p.muted),
						s.Hover(s.Background(p.hover), s.TextColor(p.text)),
					).OnClick(func() { a.setCompanionOpen(false) }).Children(func() {
						ui.Icon(iconX).Style(s.Width(13), s.Height(13))
					})
				})

				ui.Dynamic(func() {
					a.sigUI.playRev.Get()
					a.sigUI.trackKeySig.Get()
					tr := pl.Current()
					if tr == nil {
						ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
							ui.Icon(iconLyrics).Style(s.Width(28), s.Height(28), s.TextColor(p.faint))
							ui.Text(T("Play a song to see live lyrics")).Style(s.FontSize(12.5), s.TextColor(p.muted), s.TextAlign(s.Center))
						})
						return
					}
					ui.ButtonBase().Key("companion-track").Label(tr.Name).FocusRing(false).Style(
						s.Gap(10), s.Align(s.Center), s.Padding(8, 10), s.Radius(12),
						s.Background(chipBg), s.Hover(s.Background(p.hover)),
					).OnClick(func() { a.openNowPlaying() }).Children(func() {
						a.cover(tr.Album.ImageURL, 96, 44, 10).Style(
							s.Shadow(s.BoxShadow{Y: 3, Blur: 8, Spread: -2, Color: p.cardShade}),
						).DrawOver(func(pt *ui.Painter, r ui.Rect) {
							pt.Border(r, s.RGBA(255, 255, 255, 0.16), 1, 10)
						})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(tr.Name).Style(s.FontSize(13.5), s.FontWeight(700), s.SingleLine(true))
							meta := tr.ArtistNames()
							if tr.Album.Name != "" {
								meta += " · " + tr.Album.Name
							}
							ui.Text(meta).Style(s.FontSize(11.5), s.TextColor(p.muted), s.SingleLine(true))
						})
					})
					ui.Show(func() bool { return a.sigUI.companionTabSig.Get() == 0 }, func() {
						a.companionLyrics(tr)
					}, func() {
						a.companionQueue()
					})
				})
			})
		})
	})
}

func (a *app) openNowPlaying() {
	a.nowPlaying = true
	a.syncSignals()
}

func (a *app) companionLyrics(tr *music.Track) {
	p := a.pal
	pl := a.pl
	lines, loaded := pl.Lyrics()
	if len(lines) == 0 {
		ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			msg := T("Loading…")
			if loaded {
				msg = T("No lyrics. Enjoy the music.")
			}
			ui.Text(msg).Style(s.FontSize(13), s.TextColor(p.muted))
		})
		return
	}
	curMemo := ui.NewMemo(func() int {
		return lyrics.Index(lines, a.sigUI.posSig.Get())
	})
	scrollState := ui.NewScrollState()
	scroll := ui.ScrollView().Key("comp-lyrics-scroll").TrackScroll(scrollState).Style(
		s.Grow(1), s.MinHeight(0), s.Gap(14),
	)
	scrollSize := scroll.Size()
	// Keep the first lines anchored right under the header while allowing the tail to scroll up to the golden third.
	scroll.Style(s.Padding(func() s.Edges {
		bot := max(120, scrollSize.Get().Height*0.55)
		return s.Pad(20, 0, bot, 0)
	}))
	scroll.Mask(ui.Mask{
		Image: ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: s.Transparent, At: 0},
				{Color: s.RGB(0, 0, 0), At: 0.12},
				{Color: s.RGB(0, 0, 0), At: 0.82},
				{Color: s.Transparent, At: 1},
			},
		},
	})
	lineSizes := make([]ui.Reader[ui.Size], len(lines))
	scroll.Children(func() {
		for i, l := range lines {
			idx := i
			line := l
			row := ui.ButtonBase().Key(idx).Label(line.Text).FocusRing(false).Style(
				s.Direction(s.Vertical), s.Align(s.Start), s.Padding(6, 10), s.Radius(8), s.Gap(3),
				s.BorderWidth(s.Pad(0, 0, 0, 3)),
				s.BorderColor(func() s.Color {
					if curMemo.Get() == idx {
						return p.accent.Alpha(0.72)
					}
					return s.Transparent
				}),
				s.Opacity(func() float32 {
					cur := curMemo.Get()
					if cur == idx {
						return 1
					}
					if cur >= 0 && idx >= cur-2 && idx <= cur+2 {
						return 0.52
					}
					return 0.26
				}),
				s.Hover(s.Background(p.hover)),
			).OnClick(func() { pl.Seek(line.At) })
			lineSizes[idx] = row.Size()
			row.Children(func() {
				ui.Text(line.Text).Style(
					s.LineHeight(1.32),
					s.Dynamic(func() s.Attr {
						cur := curMemo.Get()
						if cur == idx {
							return s.Of(s.FontSize(18), s.FontWeight(700), s.TextColor(p.text))
						}
						if cur >= 0 && idx >= cur-2 && idx <= cur+2 {
							return s.Of(s.FontSize(14.5), s.FontWeight(500), s.TextColor(p.muted))
						}
						return s.Of(s.FontSize(14), s.FontWeight(500), s.TextColor(p.muted))
					}),
				)
				if line.Translation != "" {
					ui.Text(line.Translation).Style(
						s.FontSize(12.5), s.FontWeight(600), s.LineHeight(1.3),
						s.TextColor(func() s.Color {
							if curMemo.Get() == idx {
								return p.accent
							}
							return p.muted
						}),
					)
				}
			})
		}
	})
	lastCur, lastTarget := -2, float32(-1)
	ui.Effect(func() {
		cur := curMemo.Get()
		if cur < 0 || scrollSize.Get().Height <= 0 {
			return
		}
		// Read measured row heights so wrapped text and active typography settle at the upper-third golden ratio.
		y := float32(20) + float32(cur)*14
		for i := 0; i <= cur; i++ {
			h := lineSizes[i].Get().Height
			if h <= 0 {
				return
			}
			if i == cur {
				y += h * 0.5
			} else {
				y += h
			}
		}
		target := max(0, y-scrollSize.Get().Height*0.30)
		if cur == lastCur && target > lastTarget-0.5 && target < lastTarget+0.5 {
			return
		}
		if lastCur >= 0 {
			scrollState.ScrollTo(0, target, ui.Smooth)
		} else {
			scrollState.ScrollTo(0, target)
		}
		lastCur, lastTarget = cur, target
	})
}

func (a *app) companionQueue() {
	p := a.pal
	pl := a.pl
	order, at := pl.PlayOrder()
	queue := pl.Queue()
	items := make([]int, len(order))
	copy(items, order)
	ui.List(items, func(i int) int { return i }, func(i int, r ui.ListRow) {
		tr := &queue[i]
		playing := r.Index() == at
		row := ui.ButtonBase().FocusRing(false).Style(
			s.Height(46), s.Padding(0, 8), s.Gap(10), s.Radius(10), s.Align(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(p.hover)),
		).OnClick(func() {
			if !tr.Unavailable && !playing {
				pl.Jump(i)
			}
		})
		if playing {
			row.Style(s.Background(p.accent.Alpha(0.11)), s.BorderWidth(1), s.BorderColor(p.accent.Alpha(0.30)))
		}
		row.Children(func() {
			a.cover(tr.Album.ImageURL, 80, 32, 6)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				col := p.text
				if playing {
					col = p.accent
				}
				ui.Text(tr.Name).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(col), s.SingleLine(true))
				ui.Text(tr.ArtistNames()).Style(s.FontSize(11), s.TextColor(p.muted), s.SingleLine(true))
			})
			ui.Text(clock(tr.Length())).Style(s.FontSize(11), s.Font(monoFont), s.FontFeatures("tnum"), s.TextColor(p.faint))
		})
	}).Style(s.Grow(1), s.Gap(2))
}

// commandPalette 接入 MyGo 1.0 原生 ui/command 全局命令面板（⌘K / Ctrl+K）。
func (a *app) commandPalette() {
	a.ensureSignals()
	items := ui.NewMemoFunc(func() []command.Item {
		a.sigUI.libRev.Get()
		a.sigUI.playRev.Get()
		a.sigUI.settingsRev.Get()
		a.sigUI.updateRev.Get()
		var list []command.Item
		playTitle := T("Play")
		if a.pl.Playing() {
			playTitle = T("Pause")
		}
		list = append(list,
			command.Item{ID: "cmd:toggle-play", Title: playTitle, Keywords: T("play pause"), Shortcut: command.Shortcut{Key: ui.KeySpace}},
			command.Item{ID: "cmd:next", Title: T("Next Track"), Keywords: T("next")},
			command.Item{ID: "cmd:prev", Title: T("Previous Track"), Keywords: T("prev previous")},
			command.Item{ID: "cmd:toggle-sidebar", Title: T("Toggle Sidebar / Glass Rail"), Keywords: T("sidebar rail"), Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyBackslash}},
			command.Item{ID: "cmd:toggle-companion", Title: T("Toggle Live Lyrics Companion Pane"), Keywords: T("lyrics companion split")},
			command.Item{ID: "cmd:open-stage", Title: T("Open Kinetic Lyrics Stage"), Keywords: T("stage kinetic lyrics"), Disabled: a.pl.Current() == nil},
			command.Item{ID: "cmd:open-wall", Title: T("Open Album Cover Wall"), Keywords: T("album cover wall"), Disabled: a.pl.Current() == nil},
			command.Item{ID: "cmd:settings", Title: T("Settings"), Keywords: T("preferences settings"), Shortcut: command.Shortcut{Mods: ui.Cmd, Key: ui.KeyComma}},
		)
		// 搜索是菜单之外的兼底入口；此构建不能自更新时同样不出现。
		if !a.upd.unsupported {
			switch {
			case a.upd.ready:
				list = append(list, command.Item{ID: "cmd:restart-update", Title: T("Restart"), Keywords: "update upgrade restart"})
			case a.upd.downloading:
				list = append(list, command.Item{ID: "cmd:check-updates", Title: Tf("Downloading update… %s", a.updateProgressLabel()), Keywords: "update upgrade", Disabled: true})
			case !a.upd.checking:
				list = append(list, command.Item{ID: "cmd:check-updates", Title: T("Check for Updates…"), Keywords: "update version upgrade"})
			}
		}
		if desktopLyricsAvailable() {
			list = append(list, command.Item{ID: "cmd:desktop-lyrics", Title: T("Toggle Desktop Lyrics"), Keywords: T("desktop lyrics")})
		}
		for _, lib := range a.libs {
			detail := ""
			if lib == a.library {
				detail = T("Active")
			}
			list = append(list, command.Item{
				ID:       "src:" + lib.id,
				Title:    Tf("Switch Source: %s", lib.name()),
				Detail:   detail,
				Keywords: T("source") + " " + lib.id,
			})
		}
		for _, pl := range a.mine {
			list = append(list, command.Item{
				ID:       "pl:" + pl.ID,
				Title:    pl.Name,
				Detail:   T("My Playlists"),
				Keywords: T("playlist"),
			})
		}
		return list
	}, nil)

	command.Palette(a.sigUI.cmdPal, items, func(id string) {
		switch {
		case id == "cmd:toggle-play":
			a.pl.TogglePlay()
		case id == "cmd:next":
			a.pl.Next()
		case id == "cmd:prev":
			a.pl.Prev()
		case id == "cmd:toggle-sidebar":
			a.setSidebarOpen(!a.sigUI.sidebarOpenSig.Peek())
		case id == "cmd:toggle-companion":
			a.setCompanionOpen(!a.sigUI.companionOpenSig.Peek())
		case id == "cmd:open-stage":
			if a.pl.Current() != nil {
				a.nowPlaying, a.npPane = true, paneStage
				a.syncSignals()
			}
		case id == "cmd:open-wall":
			if a.pl.Current() != nil {
				a.nowPlaying, a.npPane = true, paneWall
				a.syncSignals()
			}
		case id == "cmd:restart-update":
			a.restartForUpdate()
		case id == "cmd:check-updates":
			a.checkUpdates(true)
		case id == "cmd:settings":
			a.openSettings()
		case id == "cmd:desktop-lyrics":
			a.setDesktopLyrics(!a.settings.DesktopLyrics)
		case len(id) > 4 && id[:4] == "src:":
			a.switchSource(id[4:])
		case len(id) > 3 && id[:3] == "pl:":
			a.open(route{page: pagePlaylist, id: id[3:]})
		}
	})
}

func (a *app) shortcuts() {
	// 处理鼠标侧键、键盘前进后退、页面滑动和媒体键。
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	for _, action := range shortcutActions {
		if action.id == "play" {
			continue
		}
		actID := action.id
		if b := a.settings.shortcut(actID); b.Key != "" {
			if key, ok := shortcutKeys[b.Key]; ok {
				ui.Shortcut(b.Mods, key, func() { a.shortcutRun(actID) })
			}
		}
	}
	ui.Show(a.sigUI.nowPlayingSig.Get, func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			a.nowPlaying = false
			a.syncSignals()
		})
		for i := range 6 {
			idx := i
			ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(idx), func() {
				tabs := a.npTabs()
				if idx < len(tabs) {
					a.choosePane(tabs[idx].pane)
				}
			})
		}
	})
}

// open 保存后退历史并打开页面，即使目标已打开也关闭播放页；跨音源页面同时激活该音源。
func (a *app) open(r route) {
	a.nowPlaying = false
	if r.src == "" {
		r.src = a.route.src
	}
	if r == a.route {
		a.syncSignals()
		return
	}
	a.history, a.forward = append(a.history, a.route), nil
	a.show(r)
}

func (a *app) show(r route) {
	if r.src == "" {
		r.src = a.route.src
	}
	lib := a.libOf(r.src)
	if lib == nil {
		// 目标音源已移除，回退到当前音源首页。
		r = route{page: pageHome, src: a.library.id}
		lib = a.library
	}
	a.activate(lib)
	a.route = r
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
	a.trimIdle()
	a.syncSignals()
}

// 浏览后 Go 常保留峰值堆，不归还时专用工作集会停在九十 MB 以上。
// 切页后等待片刻再检查，避开连续点击和首帧解码。
const (
	trimDelay = 6 * time.Second
	trimHeap  = 12 << 20
	trimEvery = 20 * time.Second
)

// trimIdle 在页面切换后空闲时归还浏览留下的空闲堆；连续切页会推迟到真正停下之后。
func (a *app) trimIdle() {
	if a.trim != nil {
		a.trim.Reset(trimDelay)
		return
	}
	a.trim = time.AfterFunc(trimDelay, func() {
		a.post(func() {
			a.trim = nil
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			a.trimNow(m.HeapIdle)
		})
	})
}

// trimNow 在空闲堆足够多且过了冷却时间时归还；测试直接调用以覆盖冷却判断。
func (a *app) trimNow(idle uint64) {
	if idle < trimHeap {
		return
	}
	if now := time.Now(); now.Sub(a.trimmed) < trimEvery {
		return
	}
	a.trimmed = time.Now()
	free := a.trimFree
	if free == nil {
		free = debug.FreeOSMemory
	}
	go free()
}

// load 按需加载页面内容。
func (a *app) load(r route) {
	lib := a.libOf(r.src)
	if lib == nil {
		return
	}
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.loadPlaylist(lib, r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(lib, r.id)
	case pageAlbum:
		a.loadAlbum(lib, r.id)
	case pageShow:
		a.loadShow(lib, r.id)
	case pageShows:
		a.loadSubscribed(lib)
	case pageStations:
		a.loadStations(lib)
	case pageLiked:
		if !lib.likedPaged.loaded {
			a.loadLikedPage(lib)
		} else {
			a.freshenLiked(lib)
		}
	case pageSavedAlbums:
		if !lib.savedAlbumsPaged.loaded {
			a.loadSavedAlbums(lib)
		}
	case pagePurchasedAlbums:
		if !lib.purchasedAlbumsPaged.loaded {
			a.loadPurchasedAlbums(lib)
		}
	case pageBrowse:
		a.loadBrowse(lib, r.id, false)
	case pageSection:
		if r.id != "" {
			a.loadBrowse(lib, r.id, false)
		}
	}
}

// back 优先关闭播放页，否则返回上一页。
func (a *app) back() {
	if a.nowPlaying {
		a.nowPlaying = false
		a.syncSignals()
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

// goForward 恢复后退时离开的页面。
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.show(r)
}

func (a *app) sidebar() {
	a.ensureSignals()
	p := a.pal
	chipBg := s.RGBA(255, 255, 255, 0.045)
	if !p.dark {
		chipBg = s.RGBA(255, 255, 255, 0.48)
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 8, 12, 8), s.Gap(4)).DragWindow().Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Margin(0, 0, 2, 0)).Children(func() {
			ui.Dynamic(func() {
				a.sigUI.libRev.Get()
				a.sigUI.rev.Get()
				a.sourceSwitcher()
			})
			ui.Spacer()
			iconButton(iconSidebarToggle, 15, p.muted, T("Collapse Sidebar")).Key("sidebar-collapse").
				Style(s.Width(28), s.Height(28), s.Radius(14), s.NoShrink(true),
					s.Background(chipBg), s.BorderWidth(1), s.BorderColor(p.hairline),
					s.Hover(s.Background(p.hover), s.TextColor(p.text))).
				Tooltip(T("Collapse to Glass Rail (⌘\\)")).
				OnClick(func() { a.setSidebarOpen(false) })
		})
		ui.Show(func() bool {
			a.sigUI.libRev.Get()
			a.sigUI.rev.Get()
			return a.can("search")
		}, func() {
			a.searchField()
		})

		ui.ScrollView().Key("nav").TrackScroll(a.navScroll).Style(s.Grow(1), s.Margin(0, -6), s.Padding(0, 6), s.Gap(4)).Children(func() {
			ui.DynamicOn(a.sidebarFingerprint, func(_ string) {
				for _, n := range a.sidebarItems() {
					a.navItem(n.icon, n.label, n.route)
				}
				if a.searched.query != "" && a.searched.src == a.id {
					a.navItem(iconSearch, T("Search Results"), a.searched)
				}
				if a.can("playlists") {
					ui.Box().Style(s.Height(1), s.Margin(6, 4), s.Background(p.hairline))
					a.myPlaylists(T("My Playlists"), a.mine, true, &a.mineCollapsed)
					a.myPlaylists(T("Saved Playlists"), a.saved, false, &a.savedCollapsed)
				}
			})
		})

		ui.Box().Style(s.Height(1), s.Margin(4, 2, 4, 2), s.Background(p.hairline))
		ui.Dynamic(func() {
			a.sigUI.libRev.Get()
			a.sigUI.rev.Get()
			a.accountRow()
		})
	})
}

// sidebarFingerprint 返回侧栏导航与歌单列表的结构指纹，仅在真正变化时重建侧栏条目。
func (a *app) sidebarFingerprint() string {
	a.sigUI.libRev.Get()
	a.sigUI.querySig.Get()
	var b []byte
	b = append(b, a.id...)
	b = append(b, '|')
	if a.searched.query != "" && a.searched.src == a.id {
		b = append(b, a.searched.query...)
	}
	b = append(b, '|')
	for _, n := range a.sidebarItems() {
		b = append(b, n.label...)
		b = append(b, ',')
	}
	b = append(b, '|')
	if a.can("playlists") {
		b = append(b, 'P')
		if a.can("createPlaylist") {
			b = append(b, 'C')
		}
		for _, pl := range a.mine {
			b = append(b, pl.ID...)
			b = append(b, ':')
			b = append(b, pl.Name...)
			b = append(b, ':')
			b = append(b, pl.ImageURL...)
			b = append(b, ',')
		}
		b = append(b, ';')
		for _, pl := range a.saved {
			b = append(b, pl.ID...)
			b = append(b, ':')
			b = append(b, pl.Name...)
			b = append(b, ':')
			b = append(b, pl.ImageURL...)
			b = append(b, ',')
		}
	}
	return string(b)
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	a.ensureSignals()
	p := a.pal
	selectedFn := func() bool {
		cur := a.sigUI.routeSig.Get()
		return cur.page == r.page && !a.sigUI.nowPlayingSig.Get() && (r.page != pageBrowse || cur.id == r.id)
	}
	selectedBg := s.RGBA(255, 255, 255, 0.09)
	selectedRim := s.RGBA(255, 255, 255, 0.08)
	if !p.dark {
		selectedBg = s.RGBA(28, 27, 25, 0.07)
		selectedRim = s.RGBA(28, 27, 25, 0.07)
	}
	b := ui.ButtonBase().Key(label).Label(label).Style(
		s.Height(33), s.Padding(0, 10, 0, 11), s.Gap(10), s.Radius(10), s.Align(s.Center), s.Justify(s.Start),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			if selectedFn() {
				return s.Of(s.Background(selectedBg), s.BorderColor(selectedRim), s.TextColor(p.text), s.FontWeight(600),
					s.Hover(s.Background(selectedBg), s.TextColor(p.text)))
			}
			return s.Of(s.Background(s.Transparent), s.BorderColor(s.Transparent), s.TextColor(p.muted), s.FontWeight(500),
				s.Hover(s.Background(p.hover), s.TextColor(p.text)))
		}),
		ui.Animate(navBgAnim),
	).FocusRing(false)
	b.Children(func() {
		ui.Box().PassThrough(true).Style(
			s.Position(s.Absolute), s.Left(0), s.Top(8.5), s.Width(3), s.Height(16), s.Radius(2),
			s.Background(p.accent), s.Opacity(func() float32 {
				if selectedFn() {
					return 1
				}
				return 0
			}),
		)
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(13), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
	})
	b.OnClick(func() {
		a.open(r)
	})
}

// clearSearch 清空输入和侧栏结果入口，仅当前在结果页时返回首页。
func (a *app) clearSearch() {
	a.searched, a.query = route{}, ""
	a.dismissSuggestions()
	a.bumpLib()
	if a.route.page == pageSearch && !a.nowPlaying {
		a.open(route{page: pageHome})
		return
	}
	a.syncSignals()
}

const playerBarHeight = 92

const pageGap = 8

// insets 返回上下浮栏占用高度，页面留出内边距后仍可滚动到栏下方。
func (a *app) insets() (top, bottom float32) {
	top = topBar()
	if runtime.GOOS == "darwin" {
		top += topEdgePad
	}
	return top, playerBarHeight
}

const topEdgePad = 6

const buttonsHeight = topBarHeight + topEdgePad

// topBar 返回含窗口按钮及上下留白的顶栏高度，栏内元素以此居中。
func topBar() float32 {
	c := ui.Current()
	if runtime.GOOS != "darwin" {
		return buttonsHeight
	}
	return max(c.TitleBar().Peek().Height, topBarHeight)
}

const topBarHeight = 36

// startMark 标记滚动内容起点。
func (a *app) startMark() {
	ui.Box().Key("start-mark").Style(s.Height(0))
}

// endMark 标记滚动内容终点。
func (a *app) endMark() {
	ui.Box().Key("end-mark").Style(s.Height(0))
}

// pageTop 提供可拖动窗口的顶部工作区命令栏：含后退/前进、收起态 ⌘K 磨砂命令胶囊及伴侣歌词栏呼出胶囊。
func (a *app) pageTop() {
	a.ensureSignals()
	c := ui.Current()
	size := c.Size()
	tb := c.TitleBar()
	top, _ := a.insets()
	ui.Box().Key("top-edge").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow()
	ui.Row().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(topBar()),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10),
		s.Dynamic(func() s.Attr {
			w := size.Get().Width
			compOpen := w >= companionMinWindowWidth && a.sigUI.companionOpenSig.Get()
			right := float32(28)
			if !compOpen {
				right = max(28, tb.Get().Right+14)
			}
			return s.Padding(0, right, 0, 28)
		}),
	).PassThrough(true).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(1), s.MinWidth(0)).Children(func() {
			ui.Dynamic(func() {
				a.sigUI.routeSig.Get()
				a.sigUI.themeRev.Get()
				a.sigUI.rev.Get()
				canBack := len(a.history) > 0 || a.route.page != pageHome
				canForward := len(a.forward) > 0
				if !canBack && !canForward {
					return
				}
				p := a.pal
				btnBg := s.RGBA(255, 255, 255, 0.055)
				btnHover := s.RGBA(255, 255, 255, 0.11)
				btnBorder := s.RGBA(255, 255, 255, 0.10)
				if !p.dark {
					btnBg = s.RGBA(255, 255, 255, 0.78)
					btnHover = s.RGBA(255, 255, 255, 0.96)
					btnBorder = s.RGBA(28, 27, 25, 0.09)
				}
				navCircle := func(icon *ui.SVG, label, key string, enabled bool, onClick func()) {
					b := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Disabled(!enabled).FocusRing(false).Style(
						s.Width(28), s.Height(28), s.Radius(14),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(btnBg), s.Hover(s.Background(btnHover)),
						s.BorderWidth(1), s.BorderColor(btnBorder),
						s.TextColor(p.text),
					).OnClick(onClick)
					if !enabled {
						b.Style(s.Opacity(0.35))
					}
					b.Children(func() {
						ui.Icon(icon).Style(s.Width(14), s.Height(14))
					})
				}
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
					navCircle(iconBack, T("Back"), "nav-back", canBack, func() {
						if len(a.history) > 0 {
							a.back()
						} else {
							a.open(route{page: pageHome, src: a.route.src})
						}
					})
					if canForward {
						navCircle(iconForward, T("Forward"), "nav-forward", true, func() {
							a.goForward()
						})
					}
				})
			})
			// 收起为悬浮玻璃轨时在顶栏展示 ⌘K 磨砂命令胶囊；展开侧栏时自动隐藏避免与侧栏搜索框重复。
			ui.Show(func() bool {
				return !a.sigUI.sidebarOpenSig.Get()
			}, func() {
				ui.Dynamic(func() {
					a.sigUI.themeRev.Get()
					a.sigUI.settingsRev.Get()
					p := a.pal
					pillBg := s.RGBA(255, 255, 255, 0.05)
					pillHover := s.RGBA(255, 255, 255, 0.085)
					pillBorder := s.RGBA(255, 255, 255, 0.09)
					badgeBg := s.RGBA(255, 255, 255, 0.07)
					badgeBorder := s.RGBA(255, 255, 255, 0.14)
					badgeText := s.RGBA(255, 255, 255, 0.52)
					if !p.dark {
						pillBg = s.RGBA(255, 255, 255, 0.72)
						pillHover = s.RGBA(255, 255, 255, 0.92)
						pillBorder = s.RGBA(28, 27, 25, 0.09)
						badgeBg = s.RGBA(28, 27, 25, 0.06)
						badgeBorder = s.RGBA(28, 27, 25, 0.13)
						badgeText = s.RGBA(28, 27, 25, 0.52)
					}
					cmdBtn := ui.ButtonBase().Key("top-cmd-pill").Label(T("Search or Command (⌘K)")).Style(
						s.Height(28), s.MinWidth(216), s.MaxWidth(280), s.Shrink(1),
						s.Padding(0, 7, 0, 11), s.Gap(14), s.Radius(14),
						s.Align(s.Center), s.Justify(s.SpaceBetween),
						s.Background(pillBg), s.Hover(s.Background(pillHover)),
						s.BorderWidth(1), s.BorderColor(pillBorder),
					).FocusRing(false).OnClick(func() {
						a.sigUI.cmdPal.Open.Set(true)
					})
					cmdBtn.Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Shrink(1), s.MinWidth(0)).Children(func() {
							ui.Icon(iconSearch).Style(s.Width(13), s.Height(13), s.TextColor(p.muted), s.NoShrink(true))
							ui.Text(T("Search or jump…")).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
						})
						ui.Box().Style(
							s.Height(17), s.Padding(0, 5), s.Radius(5), s.NoShrink(true),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(badgeBg), s.BorderWidth(0.5), s.BorderColor(badgeBorder),
						).Children(func() {
							ui.Text(ui.ShortcutText(ui.Cmd, ui.KeyK)).Style(
								s.FontSize(9.5), s.Font(monoFont), s.FontWeight(600), s.TextColor(badgeText),
							)
						})
					})
				})
			})
		})
		// 宽屏下若伴侣栏已收起，右上提供清晰的磨砂呼出胶囊。
		ui.Show(func() bool {
			return size.Get().Width >= companionMinWindowWidth && !a.sigUI.companionOpenSig.Get()
		}, func() {
			ui.Dynamic(func() {
				a.sigUI.themeRev.Get()
				a.sigUI.settingsRev.Get()
				p := a.pal
				pillBg := s.RGBA(255, 255, 255, 0.055)
				pillHover := s.RGBA(255, 255, 255, 0.10)
				pillBorder := s.RGBA(255, 255, 255, 0.10)
				if !p.dark {
					pillBg = s.RGBA(255, 255, 255, 0.78)
					pillHover = s.RGBA(255, 255, 255, 0.96)
					pillBorder = s.RGBA(28, 27, 25, 0.09)
				}
				ui.ButtonBase().Key("comp-open").Label(T("Show Live Lyrics")).Tooltip(T("Show Live Lyrics")).Style(
					s.Height(28), s.Padding(0, 10), s.Gap(6), s.Radius(14), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(pillBg), s.Hover(s.Background(pillHover)),
					s.BorderWidth(1), s.BorderColor(pillBorder),
					s.TextColor(p.text),
				).FocusRing(false).OnClick(func() {
					a.setCompanionOpen(true)
				}).Children(func() {
					ui.Icon(iconLyrics).Style(s.Width(13), s.Height(13), s.TextColor(p.accent))
					ui.Text(T("Lyrics")).Style(s.FontSize(12), s.FontWeight(500), s.SingleLine(true))
				})
			})
		})
	})
}

func (a *app) content() {
	a.ensureSignals()
	if a.scrolled != a.route {
		a.pageScroll = ui.NewScrollState()
		a.scrolled = a.route
	}
	scroll := a.pageScroll
	a.underTop, a.underBottom = false, false
	ui.Effect(func() {
		y := scroll.Y()
		maxY := scroll.MaxY()
		a.underTop = y > 0.5
		a.underBottom = maxY > 0.5 && y < maxY-0.5
	})
	switch a.route.page {
	case pageHome:
		a.homePage()
	case pagePlaylist:
		a.playlistPage()
	case pageSearch:
		a.searchPage()
	case pageStations:
		a.stationsPage()
	case pageArtist:
		a.artistPage()
	case pageAlbum:
		a.albumPage()
	case pageShow:
		a.showPage()
	case pageShows:
		a.showsPage()
	case pageLiked:
		a.likedPage()
	case pageSavedAlbums:
		a.savedAlbumsPage()
	case pagePurchasedAlbums:
		a.purchasedAlbumsPage()
	case pageBrowse:
		a.browsePage()
	case pageSection:
		a.sectionPage()
	}
}

// centered 显示加载错误和重试入口；需要登录或设置时提供对应恢复操作。
func (a *app) centered(err string, retry func()) {
	top, bottom := a.insets()
	ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Text(err).Style(s.TextColor(a.pal.muted), s.FontSize(13), s.TextAlign(s.Center), s.MaxWidth(520))
		ui.Row().Style(s.Gap(10)).Children(func() {
			a.remedy()
			if retry != nil {
				ui.Button(T("Retry")).Key("retry").OnClick(retry)
			}
		})
	})
}

// remedy 按音源错误提供可修复问题的操作入口。
func (a *app) remedy() {
	lib := a.library
	switch {
	case lib.needsSignIn && lib.signedOut():
		ui.PrimaryButton(T("Sign In")).Key("sign-in").OnClick(func() {
			a.promptSignIn(lib)
		})
	case lib.needsSetup:
		ui.PrimaryButton(T("Music Sources")).Key("setup").OnClick(func() {
			a.openSourceSettings()
		})
	}
}

const homeFresh = time.Hour

// loadHome 优先加载音源自定义首页，否则显示最近播放，歌单复用侧栏数据。
func (a *app) loadHome(lib *library) {
	if lib.homeLoading {
		return
	}
	lib.homeLoading, lib.homeErr = true, ""
	lib.homeGeneration++
	generation := lib.homeGeneration
	at := time.Now()
	recordPageLoad("home", lib.id, "", "start", at)
	go func() {
		var home *music.Browse
		var recent []music.Track
		var homeErr, recentErr error
		if lib.can("home") {
			if progressive, ok := lib.src.(music.ProgressiveHome); ok {
				home, homeErr = progressive.HomeProgress(func(ready *music.Browse) {
					a.post(func() {
						if lib.homeGeneration == generation && lib.home == nil && ready != nil {
							lib.home, lib.recent = ready, nil
							recordPageLoad("home", lib.id, "", "ready", at)
						}
					})
				})
			} else {
				home, homeErr = lib.src.Home()
			}
		}
		if home == nil || len(home.Sections) == 0 {
			home = nil
			if lib.can("recent") {
				recent, recentErr = lib.src.Recent()
			}
		}
		a.post(func() {
			if lib.homeGeneration != generation {
				return
			}
			lib.homeLoading = false
			lib.homeAt = at
			recordPageLoad("home", lib.id, "", "complete", at)
			switch {
			case homeErr != nil:
				lib.homeErr = a.problem(lib, homeErr, T("Couldn't load this page"))
			case recentErr != nil:
				lib.homeErr = a.problem(lib, recentErr, T("Couldn't load this page"))
			}
			switch {
			case homeErr == nil && home != nil:
				lib.home, lib.recent = home, nil
			case home == nil && homeErr == nil && recentErr == nil:
				lib.home, lib.recent = nil, recent
			}
			if a.homeToast {
				a.homeToast = false
				if homeErr == nil && recentErr == nil {
					a.showToast(T("Recommendations updated"), false)
				}
			}
		})
	}()
}

// freshenHome 在缓存过期后刷新首页。
func (a *app) freshenHome() {
	lib := a.library
	if !lib.homeLoading && !lib.homeAt.IsZero() && time.Since(lib.homeAt) > homeFresh {
		a.loadHome(lib)
	}
}

const listsFresh = 30 * time.Second

// loadPlaylist 在加载完成后按 thenPlay 播放，旧缓存过期时先显示再刷新。
func (a *app) loadPlaylist(lib *library, id string, thenPlay bool) {
	if pl := lib.playlists[id]; pl != nil {
		recordPageLoad("playlist", lib.id, id, "cache", time.Now())
		if pl.PermissionsPending {
			if thenPlay {
				lib.playAfterLoad[id] = true
			}
			return
		}
		if thenPlay {
			a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
		}
		if !lib.freshPl[id] && time.Since(lib.plAt[id]) > listsFresh {
			a.freshenPlaylist(lib, id)
		}
		return
	}
	if lib.loadingPl[id] {
		if thenPlay {
			lib.playAfterLoad[id] = true
		}
		return
	}
	lib.loadingPl[id] = true
	delete(lib.plErr, id)
	at := time.Now()
	generation := lib.contentGeneration
	queueGeneration, current := a.pl.QueueGeneration(), a.pl.Current()
	recordPageLoad("playlist", lib.id, id, "start", at)
	go func() {
		var preview *music.Playlist
		var pl *music.Playlist
		var err error
		if progressive, ok := lib.src.(music.ProgressivePlaylist); ok && !thenPlay {
			pl, err = answered(progressive.PlaylistProgress(id, func(ready *music.Playlist) {
				a.post(func() {
					if lib.contentGeneration == generation && lib.playlists[id] == nil && ready != nil {
						preview = ready
						lib.playlists[id] = ready
						recordPageLoad("playlist", lib.id, id, "details", at)
					}
				})
			}))
		} else {
			pl, err = answered(lib.src.Playlist(id))
		}
		a.post(func() {
			if lib.contentGeneration != generation {
				return
			}
			delete(lib.loadingPl, id)
			play := thenPlay || lib.playAfterLoad[id]
			delete(lib.playAfterLoad, id)
			if preview != nil && lib.playlists[id] != preview {
				if edited := lib.playlists[id]; edited != nil && edited.PermissionsPending {
					copy := *edited
					copy.PermissionsPending = false
					lib.playlists[id] = &copy
				}
				return
			}
			if err != nil {
				if preview != nil {
					copy := *preview
					copy.PermissionsPending = false
					lib.playlists[id] = &copy
				}
				lib.plErr[id] = a.problem(lib, err, T("Couldn't load this playlist"))
				return
			}
			lib.playlists[id], lib.plAt[id] = pl, time.Now()
			recordPageLoad("playlist", lib.id, id, "ready", at)
			if play && a.pl.QueueGeneration() == queueGeneration && a.pl.Current() == current {
				a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
			}
		})
	}()
}

// freshenPlaylist 保留旧歌单直到刷新成功，失败也不清空。
func (a *app) freshenPlaylist(lib *library, id string) {
	was := lib.playlists[id]
	before := *was
	lib.freshPl[id] = true
	at := time.Now()
	go func() {
		pl, err := answered(lib.src.Playlist(id))
		a.post(func() {
			delete(lib.freshPl, id)
			if err != nil || lib.playlists[id] != was || !sameList(was.Tracks, before.Tracks) ||
				was.Name != before.Name || was.Saved != before.Saved {
				return
			}
			lib.playlists[id], lib.plAt[id] = pl, at
		})
	}()
}

func sameList(x, y []music.Track) bool {
	return len(x) == len(y) && (len(x) == 0 || &x[0] == &y[0])
}

func (a *app) freshen() {
	lib := a.library
	if lib == nil || !lib.started {
		return
	}
	if time.Since(lib.mineAt) > listsFresh {
		a.loadMine(lib)
	}
	if r := a.route; r.src == lib.id && (r.page == pagePlaylist || r.page == pageLiked) {
		a.load(r)
	}
}

func firstPlayable(tracks []music.Track) int {
	for i := range tracks {
		if !tracks[i].Unavailable {
			return i
		}
	}
	return 0
}

type sidebarItem struct {
	icon  *ui.SVG
	label string
	route route
}

var builtinPages = map[string]struct {
	page  pageKind
	needs string
	label string
	icon  func() *ui.SVG
}{
	"home":            {pageHome, "", "Home", func() *ui.SVG { return iconHome }},
	"liked":           {pageLiked, "liked", "Liked Songs", func() *ui.SVG { return iconHeart }},
	"savedAlbums":     {pageSavedAlbums, "savedAlbums", "Saved Albums", func() *ui.SVG { return iconAlbum }},
	"purchasedAlbums": {pagePurchasedAlbums, "purchasedAlbums", "Purchased Albums", func() *ui.SVG { return iconShoppingBag }},
	"stations":        {pageStations, "stations", "Radio", func() *ui.SVG { return iconRadio }},
	"shows":           {pageShows, "shows", "Podcasts", func() *ui.SVG { return iconPodcast }},
}

func (a *app) sidebarItems() []sidebarItem {
	nav := a.src.Info().Navigation
	if len(nav) == 0 {
		nav = []music.NavItem{{Builtin: "home"}, {Builtin: "liked"}, {Builtin: "savedAlbums"}, {Builtin: "purchasedAlbums"}, {Builtin: "stations"}, {Builtin: "shows"}}
	}
	items := make([]sidebarItem, 0, len(nav))
	for _, n := range nav {
		if n.Builtin == "" {
			if a.can("browse") {
				items = append(items, sidebarItem{navIcon(n.Icon), n.Title, route{page: pageBrowse, id: n.Page}})
			}
			continue
		}
		b, ok := builtinPages[n.Builtin]
		if !ok || b.needs != "" && !a.can(b.needs) {
			continue
		}
		item := sidebarItem{b.icon(), n.Title, route{page: b.page}}
		if item.label == "" {
			item.label = T(b.label)
		}
		if n.Icon != "" {
			item.icon = navIcon(n.Icon)
		}
		items = append(items, item)
	}
	return items
}

func (a *app) builtinTitle(name string) string {
	for _, n := range a.src.Info().Navigation {
		if n.Builtin == name && n.Title != "" {
			return n.Title
		}
	}
	return T(builtinPages[name].label)
}

// sourceSwitcher 为单音源显示身份徽章，多音源时提供标记当前音源的切换菜单。
func (a *app) sourceSwitcher() {
	p := a.pal
	chipBg := s.RGBA(255, 255, 255, 0.045)
	if !p.dark {
		chipBg = s.RGBA(255, 255, 255, 0.48)
	}
	identity := func() {
		ui.Box().Style(
			s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), s.Background(p.accent),
			s.Shadow(s.BoxShadow{Blur: 6, Color: p.accent.Alpha(0.3)}),
		)
		ui.Text(func() string {
			a.sigUI.libRev.Get()
			return a.library.name()
		}).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
	}
	if len(a.libs) <= 1 {
		ui.Row().Key("source-identity").Style(
			s.Height(28), s.Padding(0, 8), s.Gap(7), s.Radius(10), s.Align(s.Center),
			s.MaxWidth(sidebarWidth-72), s.MinWidth(0), s.Shrink(1),
			s.Background(chipBg), s.BorderWidth(1), s.BorderColor(p.hairline),
		).Children(identity)
		return
	}
	chosen := ui.NewSignal(a.library.id)
	sel := ui.SelectBase(chosen)
	b := sel.Trigger.Key("source").Style(
		s.Height(28), s.Padding(0, 9), s.Gap(7), s.Radius(10), s.Align(s.Center),
		s.MaxWidth(sidebarWidth-72), s.MinWidth(0), s.Shrink(1),
		s.Background(chipBg), s.BorderWidth(1), s.BorderColor(p.hairline), s.TextColor(p.text),
		s.Hover(s.Background(p.hover), s.TextColor(p.text)),
	).FocusRing(false).Label(T("Music Source"))
	b.Children(func() {
		identity()
		ui.Icon(iconUpDown).Style(s.Width(11), s.Height(11), s.TextColor(p.muted), s.NoShrink(true))
	})
	pop := popoverColors(p.dark)
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Margin(6, 0, 0, 0), s.Padding(5), s.Gap(1),
			s.MinWidth(180), s.MaxWidth(sidebarWidth+60),
			s.Radius(12), s.Background(pop.fill),
			s.BorderWidth(0.5), s.BorderColor(pop.edge),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: s.RGBA(0, 0, 0, 0.2)}),
		)
		for _, lib := range a.libs {
			l := lib
			name := l.name()
			item := sel.Item(l.id).Label(name).Style(
				s.Height(30), s.Padding(0, 8), s.Gap(8), s.Radius(7), s.Align(s.Center),
				s.Hover(s.Background(p.press)),
			)
			item.Children(func() {
				check := ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.text), s.NoShrink(true))
				if l != a.library {
					check.Style(s.Opacity(0))
				}
				ui.Text(name).Style(s.FontSize(13), s.TextColor(p.text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			})
		}
	})
	ui.Watch(chosen.Get, func(id, _ string) {
		if id != a.library.id {
			a.switchSource(id)
			a.bumpLib()
		}
	})
	_ = fmt.Sprint
}
