package app

import (
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

const sidebarWidth = 232

// uiFont 是界面的字体族，随应用打包；中文由系统字体补全。
const uiFont = "0xProto Nerd Font"

func (a *app) view(c *ui.Context) {
	t := *c.Theme()
	npOpen, npSettled := a.npState(c)
	// 这一帧是否画壁纸：播放页完全展开时不画，窗口整个被它盖住。
	wallpaper := a.wallpaper.bmp != nil && (!npOpen || !npSettled)
	a.pal = a.settings.materialPalette(c, paletteFor(&t), wallpaper)
	p := a.pal
	useAccent(&t, p)
	t.Font = uiFont
	t.Selection = p.accent.Alpha(0.3)
	c.SetTheme(&t)

	a.shortcuts(c)

	// 窗口重新激活后刷新可能在站外修改的歌单。
	active := c.WindowActive()
	if active && a.wasBehind {
		a.freshen()
	}
	a.wasBehind = !active

	// 系统材质不可用或壁纸接管背景时，显式铺满窗口，避免透明区域残留。
	a.glass = glassPanes(c, wallpaper)
	c.Root().Background(p.bg)
	if a.settings.translucent(c) && !wallpaper {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	if b := a.settings.shortcut("play"); b.Key != "" && !c.Focused(a.searchBox) && !a.naming.open {
		// 容器上的绑定优先于按钮的 Space 点击；文本编辑器仍优先处理输入。
		if key, ok := shortcutKeys[b.Key]; ok {
			root.OnShortcut(b.Mods, key, a.pl.TogglePlay)
			c.OnShortcut(b.Mods, key, a.pl.TogglePlay)
		}
	}
	root.Children(func() {
		if wallpaper {
			a.wallpaperBackground(c)
		}
		// 页面定位铺满，绘制在壁纸之上：普通子元素先画，定位元素后画，
		// 壁纸若留在默认布局里会被页面盖住，侧栏玻璃也读不到它。
		page := ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).AlignItems(ui.Stretch)
		page.Children(func() {
			if npOpen && npSettled {
				// 播放页覆盖时停止构建底层，避免每帧开销翻倍；滚动位置由 app 保存，关闭后原位恢复。
				return
			}
			side := ui.Column(c).Width(sidebarWidth)
			switch {
			case a.glass:
				side.Material(sidebarGlass(p, wallpaper, a.settings))
			case wallpaper:
				side.Background(p.sidebar.Alpha(0.15))
			default:
				// 材质模式下侧栏也叠一层同色调的半透明底色，避免与内容区色调断层。
				side.Background(p.sidebar)
			}
			side.Children(func() { a.sidebar(c) })
			// 固定内容容器键，避免侧栏弹窗开关重建页面并重置边缘淡入。
			background := p.bg
			if wallpaper {
				background = ui.Transparent
			}
			ui.Box(c.Key("main")).Grow(1).Background(background).Children(func() {
				a.content(c)
				// 上下栏使用定位布局，绘制在可滚动内容上方。
				a.pageTop(c)
				a.playerBar(c)
			})
		})
		a.nowPlayingLayer(c, npOpen, npSettled)
	})
	if !a.signIn.inSettings {
		a.signInDialog(c, a.pal)
	}
	a.playlistNameDialog(c)
	a.deletePlaylistDialog(c)
	a.closeMainDialog(c, p)
	if a.toast != "" {
		kind := toastTypeInfo
		if a.toastErr {
			kind = toastTypeError
		}
		c.AddToast(ui.Toast{ID: a.toast, Title: a.toast, Type: kind})
		a.toast, a.toastErr = "", false
	}
	toastLeft, toastBottom := float32(sidebarWidth), float32(playerBarHeight+14)
	if npOpen {
		toastLeft, toastBottom = 0, 28
	}
	appToastViewport(c, p, toastLeft, toastBottom, 420)
	a.askLikes()
	a.syncWindows()
}

func (a *app) shortcuts(c *ui.Context) {
	// 处理鼠标侧键、键盘前进后退、页面滑动和媒体键。
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	for _, action := range shortcutActions {
		if action.id == "play" {
			continue
		}
		if b := a.settings.shortcut(action.id); b.Key != "" {
			if key, ok := shortcutKeys[b.Key]; ok {
				c.OnShortcut(b.Mods, key, func() { a.shortcutRun(action.id, c) })
			}
		}
	}
	if a.nowPlaying {
		c.OnShortcut(0, ui.KeyEscape, func() { a.nowPlaying = false })
		// ⌘加数字按位置选择播放页标签。
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// open 保存后退历史并打开页面，即使目标已打开也关闭播放页；跨音源页面同时激活该音源。
func (a *app) open(r route) {
	a.nowPlaying = false
	if r.src == "" {
		r.src = a.route.src
	}
	if r == a.route {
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

func (a *app) sidebar(c *ui.Context) {
	// 窗口按钮在侧栏上方时留出按钮区域，否则顶部间距与侧边一致。
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// 侧栏空白区域可拖动窗口，延续标题栏行为。
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Children(func() {
		a.sourceSwitcher(c)
		if a.can("search") {
			a.searchField(c)
		}

		ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Grow(1).Margin(0, -6).Padding(0, 6).Gap(4).Children(func() {
			for _, n := range a.sidebarItems() {
				a.navItem(c, n.icon, n.label, n.route)
			}
			if a.searched.query != "" && a.searched.src == a.id {
				a.navItem(c, iconSearch, T("Search Results"), a.searched)
			}
			if a.can("playlists") {
				a.myPlaylists(c, T("My Playlists"), a.mine, true, &a.mineCollapsed)
				a.myPlaylists(c, T("Saved Playlists"), a.saved, false, &a.savedCollapsed)
			}
		})

		a.accountRow(c)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying && (r.page != pageBrowse || a.route.id == r.id)
	b := ui.ButtonBase(c.Key(label)).Height(34).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	switch {
	case selected:
		bg = p.press
	case b.Hovered():
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(color)
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.open(r)
	}
}

// clearSearch 清空输入和侧栏结果入口，仅当前在结果页时返回首页。
func (a *app) clearSearch() {
	a.searched, a.query = route{}, ""
	a.dismissSuggestions()
	if a.route.page == pageSearch && !a.nowPlaying {
		a.open(route{page: pageHome})
	}
}

const playerBarHeight = 84

const pageGap = 8

// insets 返回上下浮栏占用高度，页面留出内边距后仍可滚动到栏下方。
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	top = topBar(c)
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
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// 按钮占满边缘区域，其他内容按图标中心对齐。
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

const topBarHeight = 36

// startMark 标记滚动内容起点，上移后说明顶部栏下有内容。
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// endMark 标记滚动内容终点，低于播放器顶部时说明播放器下有内容。
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown 在内容延伸到栏下或指针悬停时显示边缘，静止且无内容时隐藏。
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop 提供可拖动窗口的顶部磨砂边缘，并按历史显示返回按钮。
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.settings.edgeBackground(c, a.pal.bg)})
	// 只有内容滚到栏下时才显示边缘；指针停留不改变顶栏外观。
	edge.Opacity(edgeShown(edge, a.underTop))
	if len(a.history) > 0 || len(a.forward) > 0 {
		ui.Row(c).Absolute().Top(0).Left(20).Height(topBar(c)).AlignItems(ui.Center).Children(func() {
			back := iconButton(c.Key("back"), iconBack, 18, a.pal.muted, T("Back")).Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Opacity(0.35)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 18, a.pal.muted, T("Forward")).Clicked() {
				a.goForward()
			}
		})
	}
}

func (a *app) content(c *ui.Context) {
	// 在构建阶段重置新页面滚动位置；不能在打开时重置，因为列表头标签可能在列表构建中打开页面。
	if a.scrolled != a.route {
		a.trackList, a.pageScroll, a.scrolled = ui.ListState{}, ui.ScrollState{}, a.route
	}
	// 页面滚动时标记内容边界。
	a.underTop, a.underBottom = false, false
	switch a.route.page {
	case pageHome:
		a.homePage(c)
	case pagePlaylist:
		a.playlistPage(c)
	case pageSearch:
		a.searchPage(c)
	case pageStations:
		a.stationsPage(c)
	case pageArtist:
		a.artistPage(c)
	case pageAlbum:
		a.albumPage(c)
	case pageShow:
		a.showPage(c)
	case pageShows:
		a.showsPage(c)
	case pageLiked:
		a.likedPage(c)
	case pageSavedAlbums:
		a.savedAlbumsPage(c)
	case pagePurchasedAlbums:
		a.purchasedAlbumsPage(c)
	case pageBrowse:
		a.browsePage(c)
	case pageSection:
		a.sectionPage(c)
	}
}

// centered 显示加载错误和重试入口；需要登录或设置时提供对应恢复操作。
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13).TextAlign(ui.Center).MaxWidth(520)
		ui.Row(c).Gap(10).Children(func() {
			a.remedy(c)
			if retry != nil && ui.Button(c.Key("retry"), T("Retry")).Clicked() {
				retry()
			}
		})
	})
}

// remedy 按音源错误提供可修复问题的操作入口。
func (a *app) remedy(c *ui.Context) {
	lib := a.library
	switch {
	case lib.needsSignIn && lib.signedOut():
		if ui.PrimaryButton(c.Key("sign-in"), T("Sign In")).Clicked() {
			a.promptSignIn(lib)
		}
	case lib.needsSetup:
		if ui.PrimaryButton(c.Key("setup"), T("Music Sources")).Clicked() {
			a.openSourceSettings()
		}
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
func (a *app) sourceSwitcher(c *ui.Context) {
	if len(a.libs) < 2 {
		return
	}
	p := a.pal
	const height = 24
	chosen := a.library.id
	sel := ui.SelectBase(c.Key("source"), &chosen)
	b := sel.Trigger.Height(height).PaddingX(7).Gap(4).Radius(7).AlignItems(ui.Center).
		FocusRing(false).Label(T("Music Source"))
	if left := c.TitleBar().Left; left > 0 {
		b.Absolute().Top((topBar(c) - height) / 2).Left(left + 12).MaxWidth(sidebarWidth - left - 22)
	} else {
		b.AlignSelf(ui.Start).Margin(0, 0, 4, -7).MaxWidth(sidebarWidth - 28)
	}
	color := p.muted
	if b.Hovered() || sel.Open() {
		b.Background(p.hover)
		color = p.text
	}
	b.Children(func() {
		ui.Text(c, a.name()).FontSize(12.5).FontWeight(600).TextColor(color).SingleLine().Shrink(1).MinWidth(0)
		ui.Icon(c, iconUpDown).Size(11, 11).TextColor(p.faint)
	})
	pop := popoverColors(p.dark)
	sel.Popup(func(panel ui.Element) {
		panel.Margin(6, 0, 0, 0).Padding(5).Gap(1).MinWidth(180).MaxWidth(sidebarWidth+60).
			Radius(12).Background(pop.fill).Border(0.5, pop.edge).Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.2))
		for _, lib := range a.libs {
			name := lib.name()
			item := sel.Item(lib.id).Label(name).Height(30).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center)
			if item.Highlighted() {
				item.Background(p.press)
			}
			item.Children(func() {
				check := ui.Icon(c, iconCheck).Size(14, 14).TextColor(p.text).Shrink(0)
				if lib != a.library {
					check.Opacity(0)
				}
				ui.Text(c, name).FontSize(13).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0)
			})
		}
	})
	if b.Changed() {
		a.switchSource(chosen)
	}
}
