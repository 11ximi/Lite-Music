package app

import (
	"reflect"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

const sidebarWidth = 232

// uiFont 使用系统界面字体及中文回退，避免正文沿用代码式等宽字形。
// brandFont 供歌词舞台等保留字体品牌的独立展示视图使用。
const (
	uiFont    = ""
	brandFont = "0xProto Nerd Font"
)

func (a *app) computeTheme(base *ui.Theme, wallpaper bool) (*ui.Theme, palette) {
	return a.computeThemeOf(ui.Current(), base, wallpaper)
}

func (a *app) computeThemeOf(c *ui.Context, base *ui.Theme, wallpaper bool) (*ui.Theme, palette) {
	t := *base
	p := paletteFor(&t)
	prefs := c.Preferences()
	if prefs.HighContrast {
		p.muted, p.faint, p.hairline = p.text, p.text, p.controlBorder
	}
	p = a.settings.materialPaletteOf(c, p, wallpaper)
	applyTheme(&t, p)
	if prefs.TextScale > 0 {
		t.FontSize *= prefs.TextScale
	}
	t.Font = uiFont
	return &t, p
}

func (a *app) view() {
	c := ui.Current()
	initNP, initSettled := a.npState()
	initWall := a.wallpaper.bmp != nil && (!initNP || !initSettled)
	type themePair struct {
		t *ui.Theme
		p palette
	}
	initPair := ui.Untrack(func() themePair {
		t, p := a.computeTheme(c.Theme(), initWall)
		return themePair{t: t, p: p}
	})
	initTheme, initPal := initPair.t, initPair.p
	a.pal = initPal
	a.glass = ui.Untrack(func() bool { return glassPanes(initWall) })
	chrome := ui.NewSignalFunc(initTheme, func(x, y *ui.Theme) bool { return reflect.DeepEqual(x, y) })

	// 同步主题、材质、背景色、待发提示与窗口状态。
	type mainChromeKey struct {
		rev          uint64
		play         uint64
		dark         bool
		vibrancy     bool
		highContrast bool
		textScale    float32
		size         ui.Size
	}
	ui.Watch(func() mainChromeKey {
		return mainChromeKey{
			rev:          a.watchModel(),
			play:         a.watchPlay(),
			dark:         c.Theme().Dark,
			vibrancy:     c.Vibrancy().Get(),
			highContrast: c.Preferences().HighContrast,
			textScale:    c.Preferences().TextScale,
			size:         c.Size().Get(),
		}
	}, func(_, _ mainChromeKey) {
		npOpen, npSettled := a.npState()
		wallpaper := a.wallpaper.bmp != nil && (!npOpen || !npSettled)
		nextTheme, p := a.computeThemeOf(c, c.Theme(), wallpaper)
		a.pal = p
		a.glass = glassPanesOf(c, wallpaper)
		chrome.Set(nextTheme)
		if a.settings.translucentOf(c) && !wallpaper {
			c.Root().Style(s.Background(s.Transparent))
		} else {
			c.Root().Style(s.Background(p.bg))
		}
		if a.toast != "" {
			c.Post(func() {
				if a.toast == "" {
					return
				}
				kind := toastTypeInfo
				if a.toastErr {
					kind = toastTypeError
				}
				msg := a.toast
				a.toast, a.toastErr = "", false
				c.AddToast(ui.Toast{ID: msg, Title: msg, Type: kind})
			})
		}
		a.askLikes()
		a.syncWindows()
	})

	// 同步滚动边缘状态供 pageTop、playerBar 与测试读取。
	ui.Effect(func() {
		a.watchModel()
		c.Size().Get()
		a.underTop = a.isUnderTop()
		a.underBottom = a.isUnderBottom()
	})

	// 窗口重新激活后刷新可能在站外修改的歌单。
	ui.Watch(func() bool { return c.WindowActive().Get() }, func(active, wasActive bool) {
		if active && !wasActive && a.wasBehind {
			a.freshen()
		}
		a.wasBehind = !active
	})

	// 初始背景色。
	if ui.Untrack(func() bool { return a.settings.translucent() && !initWall }) {
		c.Root().Style(s.Background(s.Transparent))
	} else {
		c.Root().Style(s.Background(initPal.bg))
	}

	ui.Themed(chrome).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent)).Children(func() {
		a.shortcuts()
		root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
		// 播放快捷键：在输入框聚焦或新建/重命名弹窗打开时不抢占。
		ui.DynamicOn(func() keyBinding {
			a.watchModel()
			return a.settings.shortcut("play")
		}, func(b keyBinding) {
			if b.Key == "" {
				return
			}
			key, ok := shortcutKeys[b.Key]
			if !ok {
				return
			}
			toggle := func() {
				if (a.searchBox.Valid() && a.searchBox.Focused()) || a.naming.open {
					return
				}
				a.pl.TogglePlay()
			}
			root.OnShortcut(b.Mods, key, toggle)
			ui.Shortcut(b.Mods, key, toggle)
		})

		root.Children(func() {
			// 壁纸层
			type wallKey struct {
				bmp *ui.Bitmap
				off bool
			}
			ui.DynamicOn(func() wallKey {
				a.watchModel()
				npOpen, npSettled := a.npState()
				return wallKey{bmp: a.wallpaper.bmp, off: npOpen && npSettled}
			}, func(k wallKey) {
				if k.bmp != nil && !k.off {
					a.wallpaperBackground()
				}
			})

			// 页面定位铺满，绘制在壁纸之上。
			page := ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Stretch))
			page.Children(func() {
				ui.DynamicOn(func() bool {
					a.watchModel()
					npOpen, npSettled := a.npState()
					return npOpen && npSettled
				}, func(covered bool) {
					if covered {
						return
					}
					side := ui.Column().Style(
						s.Width(sidebarWidth),
						s.Dynamic(func() s.Attr {
							a.watchModel()
							c.Theme()
							c.Vibrancy().Get()
							npOpen, npSettled := a.npState()
							wall := a.wallpaper.bmp != nil && (!npOpen || !npSettled)
							if a.glass {
								return s.Attr{}
							}
							if wall {
								return s.Background(a.pal.sidebar.Alpha(0.15))
							}
							return s.Background(a.pal.sidebar)
						}),
					)
					ui.Effect(func() {
						a.watchModel()
						c.Theme()
						c.Vibrancy().Get()
						npOpen, npSettled := a.npState()
						wall := a.wallpaper.bmp != nil && (!npOpen || !npSettled)
						if a.glass {
							side.Material(sidebarGlass(a.pal, wall, a.settings))
						} else {
							side.Material(nil)
						}
					})
					side.Children(func() { a.sidebar() })

					// 固定内容容器键，避免侧栏弹窗开关重建页面并重置边缘淡入。
					ui.Box().Key("main").Style(
						s.Grow(1),
						s.Dynamic(func() s.Attr {
							a.watchModel()
							c.Theme()
							c.Vibrancy().Get()
							npOpen, npSettled := a.npState()
							wall := a.wallpaper.bmp != nil && (!npOpen || !npSettled)
							if wall {
								return s.Background(s.Transparent)
							}
							return s.Background(a.pal.bg)
						}),
					).Children(func() {
						ui.DynamicOn(func() uint64 {
							a.watchModel()
							c.Theme()
							return a.ensureModelRev().Peek()
						}, func(uint64) {
							a.content()
						})
						a.pageTop()
						a.playerBar()
					})
				})
			})

			a.nowPlayingLayer(initNP, initSettled)
		})

		type signInDialogKey struct {
			pal        palette
			inSettings bool
		}
		ui.DynamicOn(func() signInDialogKey {
			a.watchModel()
			c.Theme()
			return signInDialogKey{pal: a.pal, inSettings: a.signIn.inSettings}
		}, func(k signInDialogKey) {
			if !k.inSettings {
				a.signInDialog(k.pal)
			}
		})

		ui.DynamicOn(func() uint64 {
			a.watchModel()
			return a.ensureModelRev().Peek()
		}, func(uint64) {
			a.playlistNameDialog()
			a.deletePlaylistDialog()
			a.closeMainDialog(a.pal)
		})

		appToastViewport(
			func() palette { return a.pal },
			func() float32 {
				a.watchModel()
				if a.nowPlaying {
					return 0
				}
				return float32(sidebarWidth)
			},
			func() float32 {
				a.watchModel()
				if a.nowPlaying {
					return 28
				}
				return float32(playerBarHeight + 14)
			},
			420,
		)
	})
}

func (a *app) shortcuts() {
	// 处理鼠标侧键、键盘前进后退、页面滑动和媒体键。
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.DynamicOn(func() uint64 {
		a.watchModel()
		return a.ensureModelRev().Peek()
	}, func(uint64) {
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
		if a.nowPlaying {
			ui.Shortcut(0, ui.KeyEscape, func() {
				a.nowPlaying = false
				a.modelChanged()
			})
			// ⌘加数字按位置选择播放页标签。
			if a.pl.Current() != nil {
				for i, tab := range a.npTabs() {
					pane := tab.pane
					ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(pane) })
				}
			}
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
		a.modelChanged()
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
		a.setQuery(r.query)
		a.searched = r
	}
	a.load(r)
	a.trimIdle()
	a.modelChanged()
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
	// 在页面间来回点击时不要反复让运行时归还内存。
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
		a.modelChanged()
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
	c := ui.Current()
	// 侧栏空白区域可拖动窗口，延续标题栏行为。
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Gap(4),
		s.Dynamic(func() s.Attr {
			top := float32(14)
			if c.TitleBar().Get().Left > 0 {
				top = topBarOf(c) + 4
			}
			return s.Padding(top, 14, 14, 14)
		}),
	).DragWindow().Children(func() {
		ui.DynamicOn(func() uint64 {
			a.watchModel()
			c.Theme()
			return a.ensureModelRev().Peek()
		}, func(uint64) {
			a.sourceSwitcher()
		})
		ui.DynamicOn(func() bool {
			a.watchModel()
			return a.can("search")
		}, func(canSearch bool) {
			if canSearch {
				a.searchField()
			}
		})

		ui.ScrollView().Key("nav").TrackScroll(ensureScroll(&a.navScroll)).Style(s.Grow(1), s.Margin(0, -6), s.Padding(0, 6), s.Gap(4)).Children(func() {
			type navKey struct {
				src       string
				page      pageKind
				routeID   string
				nowPlay   bool
				searched  string
				searchSrc string
				mineN     int
				savedN    int
				mineCol   bool
				savedCol  bool
				dark      bool
				lang      string
				canPl     bool
				canCreate bool
				canEditPl bool
				navSig    uint64
				plSig     uint64
			}
			ui.DynamicOn(func() navKey {
				a.watchModel()
				dark := c.Theme().Dark
				items := a.sidebarItems()
				var navSig uint64 = uint64(len(items))
				for _, item := range items {
					navSig = navSig*31 + uint64(item.route.page) + 1
					for i := 0; i < len(item.label); i++ {
						navSig = navSig*31 + uint64(item.label[i])
					}
					for i := 0; i < len(item.route.id); i++ {
						navSig = navSig*31 + uint64(item.route.id[i])
					}
					for i := 0; i < len(item.route.src); i++ {
						navSig = navSig*31 + uint64(item.route.src[i])
					}
				}
				var sig uint64
				for _, pl := range a.mine {
					for i := 0; i < len(pl.ID); i++ {
						sig = sig*31 + uint64(pl.ID[i])
					}
					for i := 0; i < len(pl.Name); i++ {
						sig = sig*31 + uint64(pl.Name[i])
					}
					if pl.Fixed {
						sig = sig*31 + 1
					}
				}
				for _, pl := range a.saved {
					for i := 0; i < len(pl.ID); i++ {
						sig = sig*31 + uint64(pl.ID[i])
					}
					for i := 0; i < len(pl.Name); i++ {
						sig = sig*31 + uint64(pl.Name[i])
					}
				}
				return navKey{
					src:       a.id,
					page:      a.route.page,
					routeID:   a.route.id,
					nowPlay:   a.nowPlaying,
					searched:  a.searched.query,
					searchSrc: a.searched.src,
					mineN:     len(a.mine),
					savedN:    len(a.saved),
					mineCol:   a.mineCollapsed,
					savedCol:  a.savedCollapsed,
					dark:      dark,
					lang:      a.settings.Language,
					canPl:     a.can("playlists"),
					canCreate: a.can("createPlaylist"),
					canEditPl: a.can("renamePlaylist") || a.can("deletePlaylist"),
					navSig:    navSig,
					plSig:     sig,
				}
			}, func(navKey) {
				for _, n := range a.sidebarItems() {
					a.navItem(n.icon, n.label, n.route)
				}
				if a.searched.query != "" && a.searched.src == a.id {
					a.navItem(iconSearch, T("Search Results"), a.searched)
				}
				if a.can("playlists") {
					a.myPlaylists(T("My Playlists"), a.mine, true, &a.mineCollapsed)
					a.myPlaylists(T("Saved Playlists"), a.saved, false, &a.savedCollapsed)
				}
			})
		})

		ui.DynamicOn(func() uint64 {
			a.watchModel()
			c.Theme()
			return a.ensureModelRev().Peek()
		}, func(uint64) {
			a.accountRow()
		})
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying && (r.page != pageBrowse || a.route.id == r.id)
	bg := s.Transparent
	hoverBg := p.hover
	if selected {
		bg = p.selected
		hoverBg = p.selected
	}
	b := ui.ButtonBase().Key(label).Style(
		s.Height(uiControlHeight), s.Padding(0, 10), s.Gap(10), s.Radius(uiControlRadius),
		s.Align(s.Center), s.Justify(s.Start),
		s.Background(bg),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
		s.Hover(s.Background(hoverBg)),
	)
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(17), s.Height(17), s.TextColor(color))
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(p.text))
	})
	b.OnClick(func() {
		a.open(r)
	})
}

// clearSearch 清空输入和侧栏结果入口，仅当前在结果页时返回首页。
func (a *app) clearSearch() {
	a.searched = route{}
	a.setQuery("")
	a.dismissSuggestions()
	if a.route.page == pageSearch && !a.nowPlaying {
		a.open(route{page: pageHome})
	}
}

const playerBarHeight = 84

// insets 返回上下浮栏占用高度，页面留出内边距后仍可滚动到栏下方。
// 页面布局建树时只读一次标题栏高度，动态样式应使用 insetsOf。
func (a *app) insets() (top, bottom float32) {
	top = topBarOfSnapshot(ui.Current())
	if runtime.GOOS == "darwin" {
		// 边缘略低于交通灯按钮区域。
		top += topEdgePad
	}
	return top, playerBarHeight
}

func (a *app) insetsOf(c *ui.Context) (top, bottom float32) {
	top = topBarOf(c)
	if runtime.GOOS == "darwin" {
		// 边缘略低于交通灯按钮区域。
		top += topEdgePad
	}
	return top, playerBarHeight
}

const topEdgePad = 6

// 非 macOS 平台的窗口按钮占满顶部遮罩高度。
const buttonsHeight = topBarHeight + topEdgePad

// topBar 返回含窗口按钮及上下留白的顶栏高度，栏内元素以此居中。
func topBar() float32 {
	if runtime.GOOS != "darwin" {
		// 按钮占满边缘区域，其他内容按图标中心对齐。
		return buttonsHeight
	}
	return topBarOf(ui.Current())
}

func topBarOf(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		return buttonsHeight
	}
	return titleBarTop(c.TitleBar().Get())
}

func topBarOfSnapshot(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		return buttonsHeight
	}
	return titleBarTop(c.TitleBar().Peek())
}

func titleBarTop(bar ui.TitleBar) float32 {
	return max(bar.Height, topBarHeight)
}

const topBarHeight = 36

// startMark / endMark 在 1.0 中由响应式 ScrollState 接管滚动边界判断，保留空实现兼容页面调用。
func (a *app) startMark() {}
func (a *app) endMark()   {}

func (a *app) isUnderTop() bool {
	ps := ensureScroll(&a.pageScroll)
	ts := ensureScroll(&a.trackListScroll)
	return ps.Y() > 0.5 || ts.Y() > 0.5
}

func (a *app) isUnderBottom() bool {
	ps := ensureScroll(&a.pageScroll)
	ts := ensureScroll(&a.trackListScroll)
	if ps.MaxY() > 0.5 && ps.Y() < ps.MaxY()-0.5 {
		return true
	}
	if ts.MaxY() > 0.5 && ts.Y() < ts.MaxY()-0.5 {
		return true
	}
	return false
}

// pageTop 提供可拖动窗口的顶部磨砂边缘，并按历史显示返回按钮。
func (a *app) pageTop() {
	c := ui.Current()
	edgeOp := ui.AnimateTo(func() float32 {
		a.watchModel()
		if a.isUnderTop() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond})

	edge := ui.Box().Key("top-edge").Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
		s.Height(func() s.Length {
			top, _ := a.insetsOf(c)
			return s.Px(top)
		}),
		s.Opacity(edgeOp.Get),
	).DragWindow()
	ui.Effect(func() {
		a.watchModel()
		c.Theme()
		c.Vibrancy().Get()
		edge.Material(glass.ScrollEdge{Hard: true, Background: a.settings.edgeBackgroundOf(c, a.pal.bg)})
	})

	type histKey struct {
		back    bool
		forward bool
		dark    bool
	}
	ui.DynamicOn(func() histKey {
		a.watchModel()
		return histKey{back: len(a.history) > 0, forward: len(a.forward) > 0, dark: a.pal.dark}
	}, func(k histKey) {
		if !k.back && !k.forward {
			return
		}
		ui.Row().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(20),
			s.Height(func() s.Length { return s.Px(topBarOf(c)) }),
			s.Align(s.Center),
		).Children(func() {
			back := iconButton(iconBack, 18, a.pal.muted, T("Back")).Key("back").Disabled(!k.back)
			if !k.back {
				back.Style(s.Opacity(0.35))
			}
			back.OnClick(func() {
				a.back()
			})
			if k.forward {
				iconButton(iconForward, 18, a.pal.muted, T("Forward")).Key("forward").OnClick(func() {
					a.goForward()
				})
			}
		})
	})
}

func (a *app) content() {
	// 在切换新页面时重置滚动位置（复用同一 *ui.ScrollState 实例，保持外部观察者绑定不断开）。
	if a.scrolled != a.route {
		ensureScroll(&a.trackListScroll).ScrollTo(0, 0)
		ensureScroll(&a.pageScroll).ScrollTo(0, 0)
		a.scrolled = a.route
	}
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
		ui.Text(err).Style(s.TextColor(a.pal.accent), s.FontSize(uiBodySize), s.TextAlign(s.Center), s.MaxWidth(520))
		ui.Row().Style(s.Gap(10)).Children(func() {
			a.remedy()
			if retry != nil {
				ui.Button(T("Retry")).Key("retry").OnClick(func() {
					retry()
				})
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

// homeFresh 限制首页缓存时长，应用可能持续运行过夜，推荐内容仍需更新。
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
						// 后台刷新保留旧内容，最终结果一次替换；首次进入才使用提前发布的内容。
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
			// 各结果分别更新：最近播放读取失败时，刚取回的首页仍应替换旧内容。
			switch {
			case homeErr == nil && home != nil:
				lib.home, lib.recent = home, nil
			case home == nil && homeErr == nil && recentErr == nil:
				lib.home, lib.recent = nil, recent
			}
			if a.homeToast {
				a.homeToast = false
				if homeErr == nil && recentErr == nil {
					a.toast = T("Recommendations updated")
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

// listsFresh 限制歌单和喜欢列表缓存时长，重新打开或窗口激活时刷新站外变化。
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
			a.playChanged()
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
		var preview *music.Playlist // 只在投递回主线程的回调中读写。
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
			// 提前展示后用户可能修改或删除列表，辅助结果不能覆盖这些操作。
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
				a.playChanged()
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
			// 请求期间歌曲、名称已修改或缓存已清除，当前状态比结果新，不能覆盖。
			if err != nil || lib.playlists[id] != was || !sameList(was.Tracks, before.Tracks) ||
				was.Name != before.Name || was.Saved != before.Saved {
				return
			}
			lib.playlists[id], lib.plAt[id] = pl, at
		})
	}()
}

// sameList 判断是否为同一列表对象；本地修改会创建新列表，内容相同也不等价。
func sameList(x, y []music.Track) bool {
	return len(x) == len(y) && (len(x) == 0 || &x[0] == &y[0])
}

// freshen 在窗口激活时刷新当前音源的用户歌单及正在显示的歌单页。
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

// builtinPages 描述内置侧栏页面的能力要求及默认标题和图标。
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

// sidebarItems 优先采用音源 Navigation，否则按能力生成默认入口。
func (a *app) sidebarItems() []sidebarItem {
	nav := a.src.Info().Navigation
	if len(nav) == 0 {
		nav = []music.NavItem{{Builtin: "home"}, {Builtin: "liked"}, {Builtin: "savedAlbums"}, {Builtin: "purchasedAlbums"}, {Builtin: "stations"}, {Builtin: "shows"}}
	}
	// 已知上限，避免每帧逐次扩容导航和结果切片。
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

// builtinTitle 优先采用音源自定义页面名，否则使用默认名。
func (a *app) builtinTitle(name string) string {
	for _, n := range a.src.Info().Navigation {
		if n.Builtin == name && n.Title != "" {
			return n.Title
		}
	}
	return T(builtinPages[name].label)
}

// sourceSwitcher 在有多个音源时显示，占用窗口按钮旁空位或侧栏顶部一行，展开后标记当前音源。
func (a *app) sourceSwitcher() {
	c := ui.Current()
	if len(a.libs) < 2 {
		return
	}
	p := a.pal
	const height = 24
	chosen := ui.NewSignal(a.library.id)
	ui.Watch(chosen.Get, func(next, prev string) {
		if next != prev && next != a.library.id {
			a.switchSource(next)
		}
	})
	sel := ui.SelectBase(chosen)
	left := ui.Untrack(func() float32 { return c.TitleBar().Get().Left })
	triggerAttrs := []s.Attr{
		s.Height(height), s.Padding(0, 7), s.Gap(4), s.Radius(7), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			if sel.Open() {
				return s.Background(p.hover)
			}
			return s.Background(s.Transparent)
		}),
		s.Hover(s.Background(p.hover)),
	}
	if left > 0 {
		triggerAttrs = append(triggerAttrs, s.Position(s.Absolute), s.Top(func() s.Length { return s.Px((topBar() - height) / 2) }), s.Left(left+12), s.MaxWidth(sidebarWidth-left-22))
	} else {
		triggerAttrs = append(triggerAttrs, s.AlignSelf(s.Start), s.Margin(0, 0, 4, -7), s.MaxWidth(sidebarWidth-28))
	}
	sel.Trigger.Key("source").Label(T("Music Source")).Style(triggerAttrs...).Children(func() {
		ui.Text(a.name()).Style(
			s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
			s.TextColor(func() s.Color {
				if sel.Open() {
					return p.text
				}
				return p.muted
			}),
		)
		ui.Icon(iconUpDown).Style(s.Width(11), s.Height(11), s.TextColor(p.faint))
	})
	pop := popoverColors(p.dark)
	sel.Popup(func(panel ui.Element) {
		panel.Style(
			s.Margin(6, 0, 0, 0), s.Padding(5), s.Gap(1), s.MinWidth(180), s.MaxWidth(sidebarWidth+60),
			s.Radius(uiPanelRadius), s.Background(pop.fill), s.BorderWidth(1), s.BorderColor(pop.edge),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: s.RGBA(0, 0, 0, 0.2)}),
		)
		for _, lib := range a.libs {
			name := lib.name()
			isCur := lib == a.library
			item := sel.Item(lib.id).Label(name).Style(
				s.Height(30), s.Padding(0, 8), s.Gap(8), s.Radius(7), s.Align(s.Center),
				s.Focused(s.Background(p.press)),
				s.Hover(s.Background(p.hover)),
			)
			item.Children(func() {
				checkOp := float32(1)
				if !isCur {
					checkOp = 0
				}
				ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.text), s.NoShrink(true), s.Opacity(checkOp))
				ui.Text(name).Style(s.FontSize(13), s.TextColor(p.text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			})
		}
	})
}
