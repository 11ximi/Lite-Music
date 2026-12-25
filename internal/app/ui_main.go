package app

import (
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

const sidebarWidth = 232

// uiFont 保留空值给仍使用显式字体的历史组件；界面主题字体由
// interfaceFontStack 决定：Windows 默认跟随 lite-wsl 的 MiSans 字体栈。
// brandFont 供歌词舞台等保留字体品牌的独立展示视图使用。
const (
	uiFont    = ""
	brandFont = "0xProto Nerd Font"
)

func (a *app) computeTheme(base *ui.Theme, wallpaper bool) (*ui.Theme, palette) {
	return a.computeThemeOf(ui.Current(), base, wallpaper)
}

type themeCacheKey struct {
	base               ui.Theme
	wallpaper          bool
	vibrancy           bool
	highContrast       bool
	reduceTransparency bool
	textScale          float32
	accent             string
	font               string
	material           string
	opacity            float64
	wallTint           s.Color
	wallTintSet        bool
}

// wallpaperTonePalette 把壁纸上的中性表面切到与壁纸明暗一致的一套颜色，
// 并去掉主题中性色自身的蓝绿色偏；强调与状态色在对比不足时回退目标色。
func wallpaperTonePalette(p palette, dark bool) palette {
	target := paletteFor(&ui.Theme{Dark: dark})
	neutral := func(c s.Color) s.Color {
		lum := uint8(0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B) + 0.5)
		out := c.Mix(s.RGB(lum, lum, lum), 0.88)
		out.A = c.A
		return out
	}
	target.bg = neutral(target.bg)
	target.sidebar = neutral(target.sidebar)
	target.raised = neutral(target.raised)
	target.surface = neutral(target.surface)
	target.text = neutral(target.text)
	target.muted = neutral(target.muted)
	target.faint = neutral(target.faint)
	target.hairline = neutral(target.hairline)
	target.controlBorder = neutral(target.controlBorder)
	target.hover = neutral(target.hover)
	target.press = neutral(target.press)
	target.selected = neutral(target.selected)
	keep := func(want, have s.Color) s.Color {
		if contrastRatio(have, target.raised) >= 3 {
			return have
		}
		return want
	}
	target.accent = keep(target.accent, p.accent)
	target.danger = keep(target.danger, p.danger)
	target.warning = keep(target.warning, p.warning)
	target.success = keep(target.success, p.success)
	target.focus = target.accent
	if contrastRatio(s.Hex("#ffffff"), target.accent) >= 4.5 {
		target.onAccent = s.Hex("#ffffff")
	} else {
		target.onAccent = s.Hex("#1b1e1e")
	}
	target.selected = target.accent.Alpha(0.12).Over(target.surface)
	return target
}

func (a *app) computeThemeOf(c *ui.Context, base *ui.Theme, wallpaper bool) (*ui.Theme, palette) {
	prefs := c.Preferences()
	key := themeCacheKey{
		base: *base, wallpaper: wallpaper, vibrancy: c.Vibrancy().Get(),
		highContrast: prefs.HighContrast, reduceTransparency: prefs.ReduceTransparency,
		textScale: prefs.TextScale, accent: a.settings.AccentColor,
		font: a.settings.InterfaceFont, material: a.settings.WindowMaterial,
		opacity:  a.settings.MaterialOpacity,
		wallTint: a.wallpaper.tint, wallTintSet: a.wallpaper.hasTint,
	}
	if a.themeCacheValid && a.themeCacheKey == key {
		return a.themeCacheOut, a.themeCachePal
	}
	t := *base
	p := paletteFor(&t)
	p = accentPalette(p, a.settings.AccentColor)
	// 壁纸上的中性表面跟随壁纸自身明暗：浅色模式配暗色壁纸时用深色玻璃与浅色文字，
	// 不再整窗蒙一层白；深色模式配亮色壁纸时反过来用浅色玻璃与深色文字。
	if wallpaper && a.wallpaper.bmp != nil && a.wallpaper.hasTint &&
		!prefs.ReduceTransparency && !prefs.HighContrast {
		toneDark := wallpaperToneDark(a.wallpaper.tint)
		p = wallpaperTonePalette(p, toneDark)
		if p.dark {
			t = *ui.DarkTheme()
		} else {
			t = *ui.LightTheme()
		}
	}
	t.Dark = p.dark
	if prefs.HighContrast {
		p.muted, p.faint, p.hairline = p.text, p.text, p.controlBorder
	}
	p = a.settings.materialPaletteOf(c, p, wallpaper)
	// 壁纸模式下以中性表面为底，只取少量壁纸均色协调画面，避免侧栏主题色给
	// 壁纸染色。
	if wallpaper && a.wallpaper.bmp != nil && a.wallpaper.hasTint &&
		!prefs.ReduceTransparency && !prefs.HighContrast {
		alpha := p.bg.A
		amount := float32(0.18)
		if p.dark {
			amount = 0.12
		}
		p.bg = p.bg.Mix(a.wallpaper.tint, amount)
		p.bg.A = alpha
		soft := float32(0.08)
		if p.dark {
			soft = 0.05
		}
		p.raised = p.raised.Mix(a.wallpaper.tint, soft)
		p.surface = p.surface.Mix(a.wallpaper.tint, soft)
		p.hover = p.hover.Mix(a.wallpaper.tint, soft)
		p.press = p.press.Mix(a.wallpaper.tint, soft)
		// 壁纸表面比纯主题纸面复杂，次级文字略向主文字靠拢保持可读。
		p.muted = p.muted.Mix(p.text, 0.25)
		p.faint = p.muted
		if a.wallpaperLightTone() && !p.dark {
			// 亮壁纸配浅色玻璃时减薄纸面，避免亮色照片被白色玻璃盖得看不见。
			p.bg = p.bg.Alpha(wallpaperClearPaper)
		}
	}
	applyTheme(&t, p)
	if prefs.TextScale > 0 {
		t.FontSize *= prefs.TextScale
	}
	t.Font = interfaceFontStack(a.settings.InterfaceFont)
	a.themeCacheValid, a.themeCacheKey, a.themeCacheOut, a.themeCachePal = true, key, &t, p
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
	chrome := ui.NewSignalFunc(initTheme, func(x, y *ui.Theme) bool {
		if x == nil || y == nil {
			return x == y
		}
		return *x == *y
	})

	// 同步主题、材质、背景色、待发提示与窗口状态。
	type mainChromeKey struct {
		rev                uint64
		opacity            uint64
		play               uint64
		dark               bool
		vibrancy           bool
		highContrast       bool
		reduceTransparency bool
		textScale          float32
		size               ui.Size
	}
	ui.Watch(func() mainChromeKey {
		return mainChromeKey{
			rev:                a.watchModel(),
			opacity:            a.watchOpacity(),
			play:               a.watchPlay(),
			dark:               c.Theme().Dark,
			vibrancy:           c.Vibrancy().Get(),
			highContrast:       c.Preferences().HighContrast,
			reduceTransparency: c.Preferences().ReduceTransparency,
			textScale:          c.Preferences().TextScale,
			size:               c.Size().Get(),
		}
	}, func(next, prev mainChromeKey) {
		if prev.size.Width > 0 && next.size != prev.size {
			a.npFrom = ui.Rect{}
		}
		npOpen, npSettled := a.npState()
		wallpaper := a.wallpaper.bmp != nil && (!npOpen || !npSettled)
		nextTheme, p := a.computeThemeOf(c, c.Theme(), wallpaper)
		a.pal = p
		a.glass = glassPanesOf(c, wallpaper)
		chrome.Set(nextTheme)
		switch {
		case a.settings.translucentOf(c) && !wallpaper:
			c.Root().Style(s.Background(s.Transparent))
		case wallpaper:
			// 壁纸是窗口内内容，底层必须不透明，避免外壳模糊后仍透出桌面。
			c.Root().Style(s.Background(p.solidShell()))
		default:
			c.Root().Style(s.Background(p.sidebar))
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
	switch {
	case ui.Untrack(func() bool { return a.settings.translucent() && !initWall }):
		c.Root().Style(s.Background(s.Transparent))
	case initWall:
		c.Root().Style(s.Background(initPal.solidShell()))
	default:
		c.Root().Style(s.Background(initPal.sidebar))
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
				if (a.searchBox.Valid() && a.searchBox.Focused()) || a.naming.open || a.settingsOpen {
					return
				}
				a.pl.TogglePlay()
			}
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

			a.libraryShell(c)

			a.nowPlayingLayer(initNP, initSettled)
		})

		a.settingsModal()

		type signInDialogKey struct {
			pal        palette
			inSettings bool
		}
		ui.DynamicOn(func() signInDialogKey {
			a.watchDialogs()
			c.Theme()
			return signInDialogKey{pal: a.pal, inSettings: a.signIn.inSettings}
		}, func(k signInDialogKey) {
			if !k.inSettings {
				a.signInDialog(k.pal)
			}
		})

		ui.DynamicOn(func() palette {
			a.watchDialogs()
			c.Theme()
			return a.pal
		}, func(p palette) {
			a.playlistNameDialog()
			a.deletePlaylistDialog()
			a.closeMainDialog(p)
		})

		appToastViewport(
			func() palette {
				a.watchModel()
				c.Theme()
				if a.settingsOpen {
					_, p := a.computeThemeOf(c, c.Theme(), a.wallpaper.bmp != nil)
					return p
				}
				return a.pal
			},
			func() float32 {
				a.watchModel()
				if a.settingsOpen {
					left, _, _ := a.settingsToastAnchors(c)
					return left
				}
				if a.nowPlaying {
					return 0
				}
				return mainContentLeft()
			},
			func() float32 {
				a.watchModel()
				if a.settingsOpen {
					_, right, _ := a.settingsToastAnchors(c)
					return right
				}
				if a.nowPlaying {
					return 0
				}
				return shellInset
			},
			func() float32 {
				a.watchModel()
				if a.settingsOpen {
					_, _, bottom := a.settingsToastAnchors(c)
					return bottom
				}
				if a.nowPlaying {
					return nowPlayingToastBottom(c, a)
				}
				return playerBarHeightOf(c) + playerBarFloatBottom + shellInset + shellBorder + 14
			},
			420,
			func(h float32) {
				if !a.settingsOpen {
					if a.settingsToastH != 0 {
						a.settingsToastH = 0
						a.modelChanged()
					}
					return
				}
				if math.Abs(float64(a.settingsToastH-h)) > 0.5 {
					a.settingsToastH = h
					a.modelChanged()
				}
			},
		)
	})
}

func (a *app) shortcuts() {
	// 处理鼠标侧键、键盘前进后退、页面滑动和媒体键。
	ui.Shortcut(0, ui.KeyBack, func() {
		if !a.settingsOpen {
			a.back()
		}
	})
	ui.Shortcut(0, ui.KeyForward, func() {
		if !a.settingsOpen {
			a.goForward()
		}
	})
	type shortcutKey struct {
		state      string
		nowPlaying bool
		settings   bool
		tabs       string
	}
	ui.DynamicOn(func() shortcutKey {
		a.watchModel()
		var tabs strings.Builder
		for _, tab := range a.npTabs() {
			tabs.WriteString(strconv.Itoa(tab.pane))
			tabs.WriteByte(',')
		}
		return shortcutKey{
			state: a.shortcutsStateKey(), nowPlaying: a.nowPlaying,
			settings: a.settingsOpen, tabs: tabs.String(),
		}
	}, func(shortcutKey) {
		for _, action := range shortcutActions {
			if action.id == "play" {
				continue
			}
			actID := action.id
			if b := a.settings.shortcut(actID); b.Key != "" {
				if key, ok := shortcutKeys[b.Key]; ok {
					ui.Shortcut(b.Mods, key, func() {
						if a.shortcutRecording() || a.settingsOpen && actID != "settings" {
							return
						}
						a.shortcutRun(actID)
					})
				}
			}
		}
		if a.nowPlaying && !a.settingsOpen {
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

// entryOfCurrent 把当前页面与它的滚动状态一并保存到历史条目。
func (a *app) entryOfCurrent() historyEntry {
	return historyEntry{route: a.route, page: a.pageScroll, list: a.trackListScroll}
}

// freshScroll 为一次新访问准备独立的滚动状态；历史条目继续保留旧状态。
func (a *app) freshScroll() {
	a.pageScroll, a.trackListScroll = ui.NewScrollState(), ui.NewScrollState()
}

// restoreEntry 复用历史访问自己的滚动状态，重绑容器时由框架恢复位置与虚拟列表行。
func (a *app) restoreEntry(e historyEntry) {
	if e.page == nil {
		e.page = ui.NewScrollState()
	}
	if e.list == nil {
		e.list = ui.NewScrollState()
	}
	a.pageScroll, a.trackListScroll = e.page, e.list
	a.showRoute(e.route)
}

const maxHistory = 100

// dropAnchors 在历史条目被丢弃时移除它持有的滚动状态锚点，避免长期运行后碎片滞留。
func (a *app) dropAnchors(e historyEntry) {
	delete(a.homeAnchors, e.page)
	delete(a.homeAnchors, e.list)
	delete(a.collectionAnchors, e.page)
	delete(a.collectionAnchors, e.list)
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
	a.history = append(a.history, a.entryOfCurrent())
	if len(a.history) > maxHistory {
		a.dropAnchors(a.history[0])
		a.history = a.history[1:]
	}
	for _, e := range a.forward {
		a.dropAnchors(e)
	}
	a.forward = nil
	a.freshScroll()
	a.showRoute(r)
}

// show 采用新导航语义：打开页面并从顶部开始。
func (a *app) show(r route) {
	a.freshScroll()
	a.showRoute(r)
}

// showRoute 切换路由、激活所属音源并加载内容；滚动状态由调用方准备。
func (a *app) showRoute(r route) {
	if r.src == "" {
		r.src = a.route.src
	}
	lib := a.libOf(r.src)
	if lib == nil {
		// 目标音源已移除，回退到当前音源首页。
		r = route{page: pageHome, src: a.library.id}
		lib = a.library
		a.freshScroll()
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
		free = trimProcessMemory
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
	a.forward = append(a.forward, a.entryOfCurrent())
	e := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.restoreEntry(e)
}

// goForward 恢复后退时离开的页面。
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.entryOfCurrent())
	e := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.restoreEntry(e)
}

func (a *app) sidebar() {
	c := ui.Current()
	// 侧栏空白区域可拖动窗口，延续标题栏行为。
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Gap(6),
		s.Dynamic(func() s.Attr {
			return s.Padding(mainSidebarTop(c.TitleBar().Get()), 12, 10, 12)
		}),
	).DragWindow().Children(func() {
		type sourceKey struct {
			pal  palette
			lang string
			n    int
			sig  uint64
		}
		ui.DynamicOn(func() sourceKey {
			a.watchModel()
			c.Theme()
			k := sourceKey{pal: a.pal, lang: a.settings.Language, n: len(a.libs)}
			for _, lib := range a.libs {
				name := lib.name()
				for i := 0; i < len(lib.id); i++ {
					k.sig = k.sig*31 + uint64(lib.id[i])
				}
				for i := 0; i < len(name); i++ {
					k.sig = k.sig*31 + uint64(name[i])
				}
			}
			return k
		}, func(sourceKey) {
			a.sourceSwitcher()
		})
		type searchKey struct {
			can  bool
			lang string
		}
		ui.DynamicOn(func() searchKey {
			a.watchModel()
			return searchKey{can: a.can("search"), lang: a.settings.Language}
		}, func(k searchKey) {
			if k.can {
				a.searchField()
			}
		})

		ui.ScrollView().Key("nav").Role(ui.RoleNavigation).Label(T("Navigation")).TrackScroll(ensureScroll(&a.navScroll)).Style(s.Grow(1), s.Margin(0, -6), s.Padding(4, 6), s.Gap(4)).Children(func() {
			type navKey struct {
				src       string
				page      pageKind
				routeID   string
				nowPlay   bool
				searched  string
				searchSrc string
				mineN     int
				savedN    int
				dark      bool
				lang      string
				canPl     bool
				canCreate bool
				canEditPl bool
				navSig    uint64
				plSig     uint64
				pal       palette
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
					dark:      dark,
					lang:      a.settings.Language,
					canPl:     a.can("playlists"),
					canCreate: a.can("createPlaylist"),
					canEditPl: a.can("renamePlaylist") || a.can("deletePlaylist"),
					navSig:    navSig,
					plSig:     sig,
					pal:       a.pal,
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

		a.customizeSidebar()

		type accountKey struct {
			id     string
			lang   string
			pal    palette
			name   string
			avatar string
			signed bool
			known  bool
		}
		ui.DynamicOn(func() accountKey {
			a.watchModel()
			c.Theme()
			lib := a.library
			k := accountKey{pal: a.pal, lang: a.settings.Language}
			if lib == nil {
				return k
			}
			k.id = lib.id
			k.known = !lib.accountUnknown()
			if lib.account != nil {
				k.name, k.avatar, k.signed = lib.account.Name, lib.account.ImageURL, true
			}
			return k
		}, func(accountKey) {
			a.accountRow()
		})
	})
}

func (a *app) navItem(icon func() *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying && (r.page != pageBrowse || a.route.id == r.id)
	b := ui.ButtonBase().Key(label).Label(label).AccessSelected(selected).Style(
		s.MinHeight(30), s.Padding(0, 8), s.Gap(7), s.Radius(uiControlRadius),
		s.Align(s.Center), s.Justify(s.Start),
		ui.Animate(hoverTransition),
		s.Dynamic(func() s.Attr {
			if selected {
				return s.Of(
					s.Background(p.shellActive()),
					s.BorderWidth(1), s.BorderColor(p.hairline),
					s.Hover(s.Background(p.shellActive()), s.BorderColor(p.controlBorder)),
					s.Pressed(s.Background(p.shellActive()), s.Scale(0.97)),
					s.FocusVisible(s.BorderColor(p.focus)),
				)
			}
			return s.Of(
				s.Hover(s.Background(p.shellHover())),
				s.Pressed(s.Background(p.shellActive()), s.Scale(0.97)),
				s.FocusVisible(s.BorderColor(p.focus)),
			)
		}),
	)
	color := p.muted
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(color))
		ui.Text(label).TooltipTruncated().Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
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

const playerBarHeight = 72

// insets 返回纸面内页头留白与底部播放栏占位；工具栏已在纸面外，不再为标题栏预留内容高度。
func pagePaddingPeek(c *ui.Context) float32 {
	if c.Size().Peek().Width < 1000 {
		return 16
	}
	return pagePad
}

func (a *app) insets() (top, bottom float32) {
	c := ui.Current()
	return max(0, pagePaddingPeek(c)-pageGap), playerBarReserve
}

func (a *app) insetsOf(c *ui.Context) (top, bottom float32) {
	return max(0, pagePaddingPeek(c)-pageGap), playerBarReserveOf(c)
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
	return titleBarTop(c.TitleBar().Get())
}

func topBarOfSnapshot(c *ui.Context) float32 {
	return titleBarTop(c.TitleBar().Peek())
}

func titleBarTop(bar ui.TitleBar) float32 {
	return max(bar.Height, bar.Bottom+4, topBarHeight)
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

// mainPageTitle 返回顶部上下文栏显示的当前音源与页面标题。
// 详情页优先使用已加载的实体名称，加载中和失败时回退到页面类型，避免标题栏跳动。
func (a *app) mainPageTitle() (source, title string) {
	lib := a.library
	if a.route.src != "" {
		if routed := a.libOf(a.route.src); routed != nil {
			lib = routed
		}
	}
	if lib != nil {
		source = lib.name()
	}
	title = T("Music Library")
	switch a.route.page {
	case pageHome:
		title = a.builtinTitle("home")
	case pageLiked:
		title = a.builtinTitle("liked")
	case pageSavedAlbums:
		title = a.builtinTitle("savedAlbums")
	case pagePurchasedAlbums:
		title = a.builtinTitle("purchasedAlbums")
	case pageStations:
		title = a.builtinTitle("stations")
	case pageShows:
		title = a.builtinTitle("shows")
	case pageSearch:
		title = T("Search")
		query := a.route.query
		if query == "" {
			query = a.query
		}
		if strings.TrimSpace(query) != "" {
			title += " · " + query
		}
	case pagePlaylist:
		title = T("Playlist")
		if lib != nil {
			if playlist := lib.playlists[a.route.id]; playlist != nil && playlist.Name != "" {
				title = playlist.Name
			}
		}
	case pageArtist:
		title = T("Artist")
		if lib != nil {
			if artist := lib.artists[a.route.id]; artist != nil && artist.page != nil && artist.page.Artist.Name != "" {
				title = artist.page.Artist.Name
			}
		}
	case pageAlbum:
		title = T("Album")
		if lib != nil {
			if album := lib.albums[a.route.id]; album != nil && album.album != nil && album.album.Album.Name != "" {
				title = album.album.Album.Name
			}
		}
	case pageShow:
		title = T("Podcast")
		if lib != nil {
			if show := lib.shows[a.route.id]; show != nil && show.show != nil && show.show.Name != "" {
				title = show.show.Name
			}
		}
	case pageBrowse:
		title = T("Browse")
		if lib != nil {
			if browse := lib.browses[a.route.id]; browse != nil && browse.page != nil && browse.page.Title != "" {
				title = browse.page.Title
			}
		}
	case pageSection:
		if strings.TrimSpace(a.route.query) != "" {
			title = a.route.query
		}
	}
	return source, title
}

// titlebarActions 在窗口按钮左侧放置通知与设置入口；两者都保持固定宽度，
// 不为长面包屑腾位而收缩。
func (a *app) titlebarActions(p palette) {
	buttonStyle := []s.Attr{
		s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(uiControlRadius),
		s.Align(s.Center), s.Justify(s.Center), s.TextColor(p.muted),
		s.Background(s.Transparent),
		ui.Animate(hoverTransition),
		s.Hover(s.Background(p.hover)),
		s.Pressed(s.Background(p.press), s.Scale(0.97)),
	}
	ui.Row().Key("titlebar-actions").Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		open := ui.NewSignal(a.noticesOpen)
		ui.Watch(func() bool {
			a.watchDialogs()
			return a.noticesOpen
		}, func(next, _ bool) {
			if open.Peek() != next {
				open.Set(next)
			}
		})
		ui.Watch(open.Get, func(next, prev bool) {
			if next != prev {
				a.noticesOpen = next
				a.dialogsChanged()
			}
		})
		bell := ui.ButtonBase().Key("notifications").Label(T("Notifications")).Tooltip(T("Notifications")).Style(buttonStyle...)
		bell.Children(func() {
			ui.Icon(iconBell).Style(s.Width(15), s.Height(15))
			ui.Show(func() bool {
				a.watchModel()
				return a.unreadNotices() > 0
			}, func() {
				ui.Dynamic(func() {
					a.watchModel()
					label := strconv.Itoa(a.unreadNotices())
					if a.unreadNotices() > 9 {
						label = "9+"
					}
					ui.Box().Style(
						s.Position(s.Absolute), s.Top(2), s.Right(2),
						s.MinWidth(14), s.Height(14), s.Padding(0, 3), s.Radius(7),
						s.Align(s.Center), s.Justify(s.Center), s.Background(p.accent),
					).Children(func() {
						ui.Text(label).Style(
							s.FontSize(9), s.FontWeight(600), s.LineHeight(1),
							s.TextColor(p.onAccent), s.SingleLine(true),
						)
					})
				})
			})
		})
		bell.OnClick(func() {
			next := !open.Peek()
			if next {
				a.markNoticesRead()
			}
			open.Set(next)
		})
		a.noticeCenter(ui.Current(), bell, open)
		gear := ui.ButtonBase().Key("settings").Label(T("Settings")).Tooltip(T("Settings")).Style(buttonStyle...)
		gear.Children(func() { ui.Icon(iconSettings).Style(s.Width(15), s.Height(15)) })
		gear.OnClick(func() { a.openSettings() })
	})
}

// pageTop 是纸面之上的统一工具栏：空白区域拖动窗口，左侧保留历史与页面上下文。
func (a *app) pageTop() {
	c := ui.Current()
	ui.Box().Key("page-top").Style(
		s.Width(s.Fill), s.NoShrink(true),
		s.Height(func() s.Length { return s.Px(mainHeaderHeight(c.TitleBar().Get())) }),
	).Children(func() {
		ui.Box().Key("titlebar-drag").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		).DragWindow()

		type topKey struct {
			back, forward bool
			source, title string
			bar           ui.TitleBar
			pal           palette
			lang          string
			contrast      bool
		}
		ui.DynamicOn(func() topKey {
			a.watchModel()
			c.Theme()
			source, title := a.mainPageTitle()
			return topKey{
				back: len(a.history) > 0, forward: len(a.forward) > 0,
				source: source, title: title, bar: c.TitleBar().Get(),
				pal: a.pal, lang: a.settings.Language, contrast: c.Preferences().HighContrast,
			}
		}, func(k topKey) {
			left := max(float32(16), k.bar.Left+8-mainContentLeft())
			right := max(float32(16), k.bar.Right+8)
			ui.Row().Key("main-titlebar-context").PassThrough(true).Style(
				s.Position(s.Absolute), s.Top(0), s.Bottom(0),
				s.Left(s.Px(left)), s.Right(s.Px(right)),
				s.Align(s.Center), s.Gap(6),
			).Children(func() {
				titlebarButton := func(icon func() *ui.SVG, label string, disabled bool, onClick func()) ui.Element {
					button := ui.ButtonBase().Label(label).Style(
						s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(uiControlRadius),
						s.Align(s.Center), s.Justify(s.Center), s.TextColor(a.pal.muted),
						s.Background(s.Transparent),
						ui.Animate(hoverTransition),
						s.Hover(s.Background(a.pal.hover)),
						s.Pressed(s.Background(a.pal.press), s.Scale(0.97)),
					).Disabled(disabled).OnClick(onClick)
					button.Children(func() { ui.Icon(icon).Style(s.Width(15), s.Height(15)) })
					if disabled {
						button.Style(s.Opacity(0.35))
					}
					return button
				}
				titlebarButton(iconBack, T("Back"), !k.back, a.back).Key("back")
				titlebarButton(iconForward, T("Forward"), !k.forward, a.goForward).Key("forward")
				ui.Box().Style(s.Width(8), s.NoShrink(true))
				ui.Text(k.source).TooltipTruncated().Style(
					s.FontSize(libraryTextSize(12)), s.FontWeight(500), s.SingleLine(true), s.NoShrink(true),
					s.TextColor(k.pal.muted),
				)
				ui.Text("/").Style(
					s.FontSize(libraryTextSize(12)), s.SingleLine(true), s.NoShrink(true), s.TextColor(k.pal.hairline),
				)
				ui.Text(k.title).TooltipTruncated().Label(k.title).Style(
					s.MinWidth(0), s.Shrink(1), s.FontSize(libraryTextSize(13.5)), s.FontWeight(600),
					s.SingleLine(true), s.TextColor(k.pal.text),
				)
				ui.Box().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(8))
				a.titlebarActions(k.pal)
			})
		})
	})
}

func (a *app) content() {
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

// homeFresh 限制首页缓存时长，应用可能持续运行过夜，推荐内容仍需更新。
const homeFresh = time.Hour

// loadHome 优先加载音源自定义首页，否则显示最近播放，歌单复用侧栏数据。
func (a *app) loadHome(lib *library) {
	if lib.homeLoading {
		return
	}
	lib.homeLoading = true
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
			if homeErr == nil && recentErr == nil {
				lib.homeErr = ""
			}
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
			a.prefetchLiked(lib)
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
			delete(lib.plErr, id)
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
	key   string
	icon  func() *ui.SVG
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
	"home":            {pageHome, "", "Home", iconHome},
	"liked":           {pageLiked, "liked", "Liked Songs", iconHeart},
	"savedAlbums":     {pageSavedAlbums, "savedAlbums", "Saved Albums", iconAlbum},
	"purchasedAlbums": {pagePurchasedAlbums, "purchasedAlbums", "Purchased Albums", iconShoppingBag},
	"stations":        {pageStations, "stations", "Radio", iconRadio},
	"shows":           {pageShows, "shows", "Podcasts", iconPodcast},
}

// sidebarNavKey 给侧栏入口一个与标题无关的稳定键：内置页用 Builtin，
// 音源自定义浏览页用 Page，标题随语言或服务端变化时隐藏偏好仍然有效。
func sidebarNavKey(n music.NavItem) string {
	if n.Builtin != "" {
		return "builtin:" + n.Builtin
	}
	return "browse:" + n.Page
}

// sidebarEntries 返回当前音源支持的全部侧栏导航入口，不受隐藏偏好影响。
// 优先采用音源 Navigation，否则按能力生成默认入口。
func (a *app) sidebarEntries() []sidebarItem {
	nav := a.src.Info().Navigation
	if len(nav) == 0 {
		nav = []music.NavItem{{Builtin: "home"}, {Builtin: "liked"}, {Builtin: "savedAlbums"}, {Builtin: "purchasedAlbums"}, {Builtin: "stations"}, {Builtin: "shows"}}
	}
	// 已知上限，避免每帧逐次扩容导航和结果切片。
	items := make([]sidebarItem, 0, len(nav))
	for _, n := range nav {
		if n.Builtin == "" {
			if a.can("browse") {
				items = append(items, sidebarItem{key: sidebarNavKey(n), icon: navIcon(n.Icon), label: n.Title, route: route{page: pageBrowse, id: n.Page}})
			}
			continue
		}
		b, ok := builtinPages[n.Builtin]
		if !ok || b.needs != "" && !a.can(b.needs) {
			continue
		}
		item := sidebarItem{key: sidebarNavKey(n), icon: b.icon, label: n.Title, route: route{page: b.page}}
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

// sidebarItems 返回当前显示在侧栏的导航入口。
func (a *app) sidebarItems() []sidebarItem {
	entries := a.sidebarEntries()
	items := make([]sidebarItem, 0, len(entries))
	for _, item := range entries {
		if !a.sidebarEntryHidden(item.key) {
			items = append(items, item)
		}
	}
	return items
}

// sidebarEntryHidden 报告当前音源的某个入口是否被用户隐藏。
func (a *app) sidebarEntryHidden(key string) bool {
	for _, hidden := range a.settings.SidebarHidden[a.library.id] {
		if hidden == key {
			return true
		}
	}
	return false
}

// setSidebarEntryHidden 按当前音源保存一个导航入口的显隐；隐藏只影响侧栏，
// 不删除页面、历史记录或歌单。
func (a *app) setSidebarEntryHidden(key string, hidden bool) {
	src := a.library.id
	var keys []string
	for _, k := range a.settings.SidebarHidden[src] {
		if k != key {
			keys = append(keys, k)
		}
	}
	if hidden {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		delete(a.settings.SidebarHidden, src)
		if len(a.settings.SidebarHidden) == 0 {
			a.settings.SidebarHidden = nil
		}
	} else {
		if a.settings.SidebarHidden == nil {
			a.settings.SidebarHidden = map[string][]string{}
		}
		a.settings.SidebarHidden[src] = keys
	}
	a.saveSettings()
	a.modelChanged()
}

// resetSidebarEntries 恢复当前音源的全部侧栏入口。
func (a *app) resetSidebarEntries() {
	src := a.library.id
	if _, ok := a.settings.SidebarHidden[src]; !ok {
		return
	}
	delete(a.settings.SidebarHidden, src)
	if len(a.settings.SidebarHidden) == 0 {
		a.settings.SidebarHidden = nil
	}
	a.saveSettings()
	a.modelChanged()
}

// sidebarEntriesSig 汇总入口键、标题和路由；面板只在音源导航本身变化时重建行，
// 切换显隐只更新行内勾选状态，保留键盘焦点。
func sidebarEntriesSig(items []sidebarItem) uint64 {
	sig := uint64(len(items))
	for _, item := range items {
		sig = sig*31 + uint64(item.route.page) + 1
		for i := 0; i < len(item.key); i++ {
			sig = sig*31 + uint64(item.key[i])
		}
		for i := 0; i < len(item.label); i++ {
			sig = sig*31 + uint64(item.label[i])
		}
		for i := 0; i < len(item.route.id); i++ {
			sig = sig*31 + uint64(item.route.id[i])
		}
	}
	return sig
}

// customizeSidebar 在侧栏底部提供入口勾选面板；隐藏偏好按音源保存，
// 面板打开时直接切换并保持原位，便于连续调整多项。
func (a *app) customizeSidebar() {
	c := ui.Current()
	type chromeKey struct {
		pal  palette
		lang string
	}
	ui.DynamicOn(func() chromeKey {
		a.watchModel()
		c.Theme()
		return chromeKey{a.pal, a.settings.Language}
	}, func(k chromeKey) {
		p := k.pal
		open := ui.NewSignal(false)
		b := ui.ButtonBase().Key("customize-sidebar").Label(T("Customize Sidebar")).Style(
			s.Height(30), s.Padding(0, 8), s.Gap(7), s.Radius(uiControlRadius),
			s.Align(s.Center), s.Justify(s.Start), s.NoShrink(true),
			ui.Animate(hoverTransition),
			s.Dynamic(func() s.Attr {
				if open.Get() {
					return s.Background(p.shellActive())
				}
				return s.Background(s.Transparent)
			}),
			s.Hover(s.Background(p.shellHover())),
			s.Pressed(s.Background(p.shellActive()), s.Scale(0.97)),
		)
		b.Children(func() {
			ui.Icon(iconSliders).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(p.muted))
			ui.Text(T("Customize Sidebar")).TooltipTruncated().Style(
				s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.muted),
				s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.Grow(1),
			)
		})
		b.OnClick(func() { open.Set(!open.Peek()) })

		ui.PopoverBase(b, open, func(panel ui.Element) {
			attrs := append(popoverPanelAttrs(a, c), s.MinWidth(sidebarWidth-28), s.MaxWidth(sidebarWidth+60))
			panel.Key("sidebar-menu").Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label(T("Sidebar")).
				Style(attrs...).KeepScrollbars(true).ScrollbarAxes(false, true)
			panel.MaterialFunc(a.floatingGlassMaterial(c, func() palette { return popoverPalette(a, c) }))
			type menuKey struct {
				src  string
				lang string
				sig  uint64
			}
			ui.DynamicOn(func() menuKey {
				a.watchModel()
				return menuKey{a.library.id, a.settings.Language, sidebarEntriesSig(a.sidebarEntries())}
			}, func(menuKey) {
				ui.Text(T("Sidebar")).Style(popoverTitleAttrs(a, c)...)
				for _, e := range a.sidebarEntries() {
					e := e
					visible := func() bool {
						a.watchModel()
						return !a.sidebarEntryHidden(e.key)
					}
					row := ui.ButtonBase().Key("show-" + e.key).Role(ui.RoleMenuItemCheckBox).Label(e.label).
						Checked(visible).Style(append(popoverRowAttrs(a, c), s.Checked(s.Background(s.Transparent)))...).FocusRing(false)
					row.Children(func() {
						ui.Box().Style(
							s.Width(14), s.Height(14), s.Radius(4), s.BorderWidth(1), s.NoShrink(true),
							s.Align(s.Center), s.Justify(s.Center),
							s.Dynamic(func() s.Attr {
								pp := popoverPalette(a, c)
								if visible() {
									return s.Of(s.Background(pp.accent), s.BorderColor(pp.accent))
								}
								return s.Of(s.Background(s.Transparent), s.BorderColor(pp.muted))
							}),
						).Children(func() {
							ui.Icon(iconCheck).Style(
								s.Width(10), s.Height(10),
								s.TextColor(popoverInk(a, c, func(pp palette) s.Color { return pp.onAccent })),
								s.Opacity(func() float32 {
									if visible() {
										return 1
									}
									return 0
								}),
							)
						})
						ui.Text(e.label).Style(
							s.FontSize(popoverFont(c, 13)), s.SingleLine(true),
							s.TextColor(popoverInk(a, c, func(pp palette) s.Color { return pp.text })),
							s.MinWidth(0), s.Shrink(1), s.Grow(1),
						)
					})
					row.OnClick(func() {
						a.setSidebarEntryHidden(e.key, !a.sidebarEntryHidden(e.key))
					})
				}
				ui.Box().Style(popoverDividerAttrs(a, c)...)
				reset := ui.ButtonBase().Key("reset-sidebar").Role(ui.RoleMenuItem).Label(T("Restore Defaults")).
					Disabled(func() bool {
						a.watchModel()
						return len(a.settings.SidebarHidden[a.library.id]) == 0
					}).
					Style(append(popoverRowAttrs(a, c), s.Disabled(s.Opacity(0.45)))...).FocusRing(false)
				reset.Children(func() {
					ui.Icon(iconRefresh).Style(
						s.Width(popoverFont(c, 13)), s.Height(popoverFont(c, 13)),
						s.TextColor(popoverInk(a, c, func(pp palette) s.Color { return pp.accent })),
					)
					ui.Text(T("Restore Defaults")).Style(
						s.FontSize(popoverFont(c, 13)), s.SingleLine(true),
						s.TextColor(popoverInk(a, c, func(pp palette) s.Color { return pp.text })),
						s.MinWidth(0), s.Shrink(1), s.Grow(1),
					)
				})
				reset.OnClick(func() { a.resetSidebarEntries() })
			})
		}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6, EdgeMargin: 8})
	})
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

// sourceSwitcher 在多个音源之间切换，统一放在侧栏安全区下方，避免挤入系统按钮之间。
func (a *app) sourceSwitcher() {
	if len(a.libs) < 2 {
		return
	}
	c := ui.Current()
	p := a.pal
	const height = 30
	chosen := ui.NewSignal(a.library.id)
	ui.Watch(func() string {
		a.watchModel()
		return a.library.id
	}, func(next, _ string) {
		if chosen.Peek() != next {
			chosen.Set(next)
		}
	})
	ui.Watch(chosen.Get, func(next, prev string) {
		if next != prev && next != a.library.id {
			a.switchSource(next)
		}
	})
	sel := ui.SelectBase(chosen)
	triggerAttrs := []s.Attr{
		s.Width(s.Fill), s.Height(height), s.Padding(0, 8), s.Gap(7), s.Radius(uiControlRadius),
		s.Align(s.Center), s.Justify(s.Start), s.NoShrink(true),
		ui.Animate(hoverTransition),
		s.Dynamic(func() s.Attr {
			if sel.Open() {
				return s.Of(s.Background(p.shellActive()), s.BorderWidth(1), s.BorderColor(p.hairline))
			}
			return s.Background(s.Transparent)
		}),
		s.Hover(s.Background(p.shellHover())),
		s.Pressed(s.Background(p.shellActive()), s.Scale(0.97)),
	}
	sel.Trigger.Key("source").Label(T("Music Source")).Description(func() string {
		a.watchModel()
		return a.name()
	}).Style(triggerAttrs...).Children(func() {
		ui.Text(func() string {
			a.watchModel()
			return a.name()
		}).TooltipTruncated().Style(
			s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0),
			s.TextColor(p.text),
		)
		ui.Icon(iconUpDown).Style(s.Width(12), s.Height(12), s.NoShrink(true), s.TextColor(p.muted))
	})
	sel.Popup(func(panel ui.Element) {
		attrs := append(popoverPanelAttrs(a, c), s.Margin(6, 0, 0, 0), s.MinWidth(sidebarWidth-28), s.MaxWidth(sidebarWidth+60))
		panel.Label(T("Music Source")).Style(attrs...).KeepScrollbars(true).ScrollbarAxes(false, true)
		panel.MaterialFunc(a.floatingGlassMaterial(c, func() palette { return popoverPalette(a, c) }))
		for _, lib := range a.libs {
			name := lib.name()
			isCur := lib == a.library
			item := sel.Item(lib.id).Label(name).FocusRing(false).Style(popoverRowAttrs(a, c)...)
			item.Children(func() {
				checkOp := float32(1)
				if !isCur {
					checkOp = 0
				}
				ui.Icon(iconCheck).Style(
					s.Width(popoverFont(c, 13)), s.Height(popoverFont(c, 13)),
					s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.text })),
					s.NoShrink(true), s.Opacity(checkOp),
				)
				ui.Text(name).Style(
					s.FontSize(popoverFont(c, 13)), s.TextColor(popoverInk(a, c, func(p palette) s.Color { return p.text })),
					s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
				)
			})
		}
	}, ui.Placement{Offset: 4, EdgeMargin: 8})
}
