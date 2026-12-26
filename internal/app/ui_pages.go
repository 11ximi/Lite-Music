package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/local"
	"github.com/11ximi/lite-music/internal/music"
)

// columns 计算页面可容纳的最少 min 逻辑像素宽卡片列数。
func (a *app) columns(min float32) int {
	c := ui.Current()
	inner := mainContentWidth(c) - 2*pagePadding(c)
	return max(2, int((inner+20)/(min+20)))
}

// pageHeader 统一纸面内页头的副标题与标题排版，页面只提供文字内容。
func (a *app) pageHeader(title, sub string) {
	ui.Column().Style(style.Gap(2), style.Margin(0, 0, 14, 0)).Children(func() {
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.TextColor(a.pal.muted))
		}
		ui.Text(title).Role(ui.RoleHeading).Level(1).TooltipTruncated().Style(
			style.FontSize(libraryTextSize(uiTitleSize)), style.FontWeight(600),
			style.LineHeight(1.3), style.LetterSpacing(-0.2), style.MaxLines(2), style.MinWidth(0),
		)
	})
}

func (a *app) heading(title, sub string) { a.pageHeader(title, sub) }

func (a *app) section(title string) ui.Element {
	return ui.Text(title).Style(style.FontSize(libraryTextSize(uiSectionSize)), style.FontWeight(600), style.LineHeight(1.35), style.Margin(uiGroupGap, 0, 10, 0), style.MinWidth(0))
}

func (a *app) homeHello(now time.Time) {
	hello := greeting(now)
	if a.account != nil && a.account.Name != "" {
		hello = Tf("%s, %s", hello, a.account.Name)
	}
	ui.Column().Style(style.Gap(3), style.Margin(0, 0, 12, 0)).Children(func() {
		ui.Text(i18n.Today(now)).Style(
			style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.TextColor(a.pal.muted), style.SingleLine(true),
		)
		ui.Text(hello).Role(ui.RoleHeading).Level(1).Style(
			style.FontSize(libraryTextSize(20)), style.FontWeight(600), style.LineHeight(1.25),
			style.LetterSpacing(-0.3), style.TextColor(a.pal.text), style.MaxLines(2),
		)
	})
}

// pickFolders 在协程中打开阻塞的原生文件夹对话框，测试可替换。
var pickFolders = func(a *app, got func([]string)) {
	go func() {
		paths, err := mygoOpenFolders(a)
		if err == nil && len(paths) > 0 {
			a.post(func() { got(paths) })
		}
	}()
}

// addMusicFolder 选择音乐文件夹并开始扫描。
func (a *app) addMusicFolder() {
	pickFolders(a, func(paths []string) {
		if a.local != nil {
			a.local.AddFolders(paths...)
		}
	})
}

func (a *app) emptyHome() {
	lib := a.library
	a.underTop, a.underBottom = false, false
	addFolder := pageStateAction{
		key: "add-folder", label: T("Add a Music Folder"), icon: iconPlus, primary: true, onClick: func() { a.addMusicFolder() },
	}
	switch {
	case lib.id == local.ID && a.local != nil && a.local.Scanning():
		a.pageState(pageStateSpec{
			key: "empty-home-scanning", tone: stateScanning, placement: stateFull, icon: iconFolder,
			title: T("Looking for music…"), message: T("Songs will show here as they're found."),
		})
	case lib.id == local.ID:
		title, sub := T("Add a music folder"), T("Choose where your music lives, and it will all be here: MP3, FLAC, Ogg, WAV and M4A files, with their tags, covers and lyrics.")
		if a.local != nil && len(a.local.Folders()) > 0 {
			title, sub = T("No music found"), T("There are no music files in the folders you chose. Try another.")
		}
		a.pageState(pageStateSpec{
			key: "empty-home-local", tone: stateEmpty, placement: stateFull, icon: iconFolder,
			title: title, message: sub, actions: []pageStateAction{addFolder},
		})
	case lib.signedOut():
		a.pageState(pageStateSpec{
			key: "empty-home-sign-in", tone: stateSignIn, placement: stateFull, icon: iconUser,
			title: Tf("Sign in to %s", lib.name()),
			actions: []pageStateAction{{
				key: "sign-in", label: T("Sign In"), icon: iconUser, primary: true, onClick: func() { a.promptSignIn(lib) },
			}},
		})
	default:
		message := ""
		if a.can("search") {
			message = T("Search for something to play.")
		}
		a.pageState(pageStateSpec{
			key: "empty-home-default", tone: stateEmpty, placement: stateFull, icon: iconNote,
			title: T("Nothing here yet"), message: message,
		})
	}
}

// playlistCard 保留歌单打开与独立播放两个入口。
func (a *app) playlistCard(pl *music.Playlist) {
	a.playlistCardOf(pl, false)
}

// playlistCardOf 在榜单页优先使用首曲真实专辑封面，未就绪时保留官方封面；
// 普通歌单仅在封面缺失或失败时回退到首曲封面。
func (a *app) playlistCardOf(pl *music.Playlist, preferFirstTrack bool) {
	lib := a.library
	id := pl.ID
	tracks := pl.Tracks
	// 列表接口通常不带曲目；已加载过的歌单详情可直接复用首曲封面。
	if len(tracks) == 0 {
		if loaded := lib.playlists[id]; loaded != nil {
			tracks = loaded.Tracks
		}
	}
	needPreview := preferFirstTrack || pl.ImageURL == "" || a.coverFailed(pl.ImageURL, mediaCoverBasePx)
	if needPreview && len(tracks) == 0 {
		if cached := lib.previewTracks[id]; len(cached) > 0 {
			tracks = cached
		} else {
			ui.Effect(func() {
				a.watchModel()
				a.requestPlaylistPreview(lib, id)
			})
		}
	}
	first := firstCoverOfTracks(tracks)
	spec := mediaCardSpec{
		key: mediaCardKey{"playlist", id}, title: pl.Name, cover: pl.ImageURL, meta: playlistLine(pl), icon: iconNote,
		fallback: first,
		onPlay:   func() { a.loadPlaylist(lib, id, true) },
		onOpen:   func() { a.open(route{page: pagePlaylist, id: id}) },
	}
	if preferFirstTrack && first != "" {
		spec.preferCover = first
	}
	a.mediaCard(spec)
}

func firstCoverOfTracks(tracks []music.Track) string {
	for _, tr := range tracks {
		if tr.Album.ImageURL != "" {
			return tr.Album.ImageURL
		}
	}
	return ""
}

// requestPlaylistPreview 为榜单卡片按需获取首曲专辑封面，同一歌单只请求一次。
func (a *app) requestPlaylistPreview(lib *library, id string) {
	if lib == nil || id == "" {
		return
	}
	if len(lib.previewTracks[id]) > 0 || lib.previewLoading[id] || lib.previewFailed[id] {
		return
	}
	src, ok := lib.src.(music.PlaylistPreviewer)
	if !ok {
		return
	}
	if lib.previewLoading == nil {
		lib.previewLoading = map[string]bool{}
	}
	gen := lib.contentGeneration
	lib.previewLoading[id] = true
	go func() {
		tracks, err := src.PreviewPlaylist(id, 1)
		var got []music.Track
		if err == nil && len(tracks) > 0 && tracks[0].Album.ImageURL != "" {
			got = tracks[:1]
		}
		a.post(func() {
			if lib.contentGeneration != gen {
				return
			}
			delete(lib.previewLoading, id)
			if len(got) == 0 {
				if lib.previewFailed == nil {
					lib.previewFailed = map[string]bool{}
				}
				lib.previewFailed[id] = true
				return
			}
			if lib.previewTracks == nil {
				lib.previewTracks = map[string][]music.Track{}
			}
			lib.previewTracks[id] = got
		})
	}()
}

// coverReady 报告封面位图已加载完成；加载中或失败返回 false。
func (a *app) coverReady(url string, px int) bool {
	if url == "" {
		return false
	}
	art := a.art.get(sized(url, px), false)
	return art != nil && !art.failed && art.bmp != nil
}

// coverFailed 报告封面已经加载失败；加载中仍先尝试原封面，失败重绘后再换首曲封面。
func (a *app) coverFailed(url string, px int) bool {
	if url == "" {
		return true
	}
	art := a.art.get(sized(url, px), false)
	return art != nil && art.failed
}

// playlistLine 显示歌曲数和创建者，便于区分他人歌单。
func playlistLine(pl *music.Playlist) string {
	var meta []string
	if pl.TrackCount > 0 {
		meta = append(meta, i18n.Songs(pl.TrackCount))
	}
	if pl.Owner != "" {
		meta = append(meta, pl.Owner)
	}
	return strings.Join(meta, " · ")
}

// coverFill 让图片自行处理圆角；父级裁剪随悬停变换移动时会触发 CPU 绘制。
func (a *app) coverFill(url string, px int, radius float32) {
	bmp := bitmap(a.art.get(sized(url, px), false))
	box := ui.Box().Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Radius(radius),
		style.Dynamic(func() style.Attr {
			if bmp != nil {
				return style.Attr{}
			}
			return style.Background(a.pal.hover)
		}),
	)
	box.Children(func() {
		if bmp != nil {
			artImage(bmp, radius, 1)
		}
	})
}

func (a *app) playlistPage() {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		retry := func() {
			a.loadPlaylist(a.library, id, false)
			a.modelChanged()
		}
		if err := a.plErr[id]; err != "" {
			a.centered(err, retry, a.loadingPl[id])
			return
		}
		if !a.loadingPl[id] {
			a.centered(a.plErr[id], retry)
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	a.trackRows(pl.Tracks, true, func() { a.playlistHeader(pl) }, func() {
		if len(pl.Tracks) == 0 && !pl.PermissionsPending {
			a.emptyState("playlist-empty", iconPlaylist, T("This playlist is empty"))
		}
	})
}

func (a *app) playlistHeader(pl *music.Playlist) {
	p := a.pal
	a.detailHeader(false, func(radius float32) {
		a.coverFill(a.playlistArtwork(pl), 600, radius)
	}, func() {
		ui.Text(T("Playlist")).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.TextColor(p.muted))
		detailTitle(pl.Name)
		var meta []string
		if pl.Owner != "" {
			meta = append(meta, pl.Owner)
		}
		meta = append(meta, i18n.Songs(len(pl.Tracks)))
		ui.Text(strings.Join(meta, " · ")).TooltipTruncated().Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.muted), style.MaxLines(2))
		if d := strings.TrimSpace(pl.Description); d != "" {
			ui.Text(strings.ReplaceAll(d, "\n", " ")).TooltipTruncated().Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.4), style.Margin(2, 0, 0, 0))
		}
	}, func() {
		a.playButtons(pl.Tracks, pl.PermissionsPending)
		if mine := a.editable(pl.ID); mine != nil && (a.can("renamePlaylist") || a.can("deletePlaylist")) {
			more := iconButton(iconMore, 18, p.muted, T("More")).Key("more").Style(style.NoShrink(true))
			more.Menu(func(m *ui.Menu) { a.playlistMenu(m, mine) })
		}
	})
}

// playButtons 提供顺序和随机播放；空列表与尚未确认权限的预览保持禁用。
func (a *app) playButtons(tracks []music.Track, waiting ...bool) {
	p := a.pal
	disabled := len(tracks) == 0 || len(waiting) > 0 && waiting[0]
	detailButton(iconPlay, T("Play"), p.accent, p.onAccent).Key("play-all").Disabled(disabled).OnClick(func() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(tracks, firstPlayable(tracks))
	})
	detailButton(iconShuffle, T("Shuffle"), p.hover.Over(p.bg), p.text).Key("shuffle-all").Disabled(disabled).OnClick(func() {
		a.pl.PlayShuffled(tracks)
	})
}

func (a *app) likedPage() {
	lib := a.library
	header := func() {
		p := a.pal
		a.detailHeader(false, func(radius float32) {
			if url := a.likedCover(lib); a.coverReady(url, 600) {
				a.coverFill(url, 600, radius)
				return
			}
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Radius(radius), style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.hairline),
				style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconHeartFill).Style(style.Width(44), style.Height(44), style.TextColor(p.accent))
			})
		}, func() {
			ui.Text(T("Playlist")).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.TextColor(p.muted))
			detailTitle(a.builtinTitle("liked"))
			if lib.likedPaged.loaded {
				ui.Text(i18n.Songs(len(lib.likedList))).Style(style.FontSize(libraryTextSize(12)), style.TextColor(p.muted))
			}
		}, func() { a.playButtons(lib.likedList) })
	}
	if !lib.likedPaged.loaded {
		retry := func() {
			a.loadLikedPage(lib)
			a.modelChanged()
		}
		if lib.likedPaged.err != "" {
			a.centered(lib.likedPaged.err, retry, lib.likedPaged.loading)
			return
		}
		a.trackSkeleton(a.pageShimmer(), true, header)
		return
	}
	a.trackRows(lib.likedList, true, header, func() {
		if lib.likedPaged.loaded && len(lib.likedList) == 0 && !lib.likedPaged.loading && lib.likedPaged.err == "" && !lib.likedPaged.more {
			a.emptyState("liked-empty", iconHeart, T("Songs you like will show here"))
			return
		}
		a.pageFoot(&lib.likedPaged, func() {
			a.loadLikedPage(lib)
			a.modelChanged()
		})
	})
}

// loadLikedPage 分页加载喜欢歌曲。
func (a *app) loadLikedPage(lib *library) {
	if lib.likedPaged.loading {
		return
	}
	lib.likedPaged.loading = true
	offset := len(lib.likedList)
	if offset == 0 {
		lib.likedAt = time.Now()
	}
	generation := lib.contentGeneration
	go func() {
		page, err := answered(lib.src.Liked(offset))
		a.post(func() {
			if lib.contentGeneration != generation {
				return
			}
			lib.likedPaged.loading = false
			if err != nil {
				lib.likedPaged.err = a.problem(lib, err, T("Couldn't load your liked songs"))
				return
			}
			lib.likedList = append(lib.likedList, page.Tracks...)
			lib.likedPaged.loaded, lib.likedPaged.more = true, page.More && len(page.Tracks) > 0
			lib.likedPaged.err = ""
			if lib.liked == nil {
				lib.liked = map[string]bool{}
			}
			for i := range page.Tracks {
				lib.liked[page.Tracks[i].ID] = true
			}
		})
	}()
}

// freshenLiked 过期后刷新首页结果，期间保留旧列表；不再出现的旧歌曲在心形按钮显示时重查喜欢状态。
func (a *app) freshenLiked(lib *library) {
	if lib.likedFresh || lib.likedPaged.loading || time.Since(lib.likedAt) <= listsFresh {
		return
	}
	lib.likedFresh, lib.likedAt = true, time.Now()
	was := lib.likedList
	who := lib.listener()
	go func() {
		page, err := answered(lib.src.Liked(0))
		a.post(func() {
			lib.likedFresh = false
			// 请求期间发生喜欢修改、加载更多或缓存清除时，当前状态较新，不能覆盖。
			if err != nil || !sameList(lib.likedList, was) || lib.likedPaged.loading || lib.listener() != who {
				return
			}
			lib.likedList = page.Tracks
			lib.likedPaged.more = page.More && len(page.Tracks) > 0
			if lib.liked == nil {
				lib.liked = map[string]bool{}
			}
			now := make(map[string]bool, len(page.Tracks))
			for i := range page.Tracks {
				now[page.Tracks[i].ID] = true
				lib.liked[page.Tracks[i].ID] = true
			}
			for i := range was {
				if !now[was[i].ID] {
					delete(lib.liked, was[i].ID)
				}
			}
		})
	}()
}

// trackRows 让页头与歌曲一同滚动，点击从指定歌曲开始播放列表。
func (a *app) trackRows(tracks []music.Track, covers bool, header func(), footer ...func()) {
	a.listSurface(func() {
		c := ui.Current()
		// 歌曲菜单可从当前歌单移除该曲。
		var pid string
		if a.route.page == pagePlaylist {
			pid = a.route.id
		}
		top, _ := a.insets()
		a.underTop, a.underBottom = false, false
		rows := len(tracks) + 1 + len(footer)
		indices := make([]int, rows)
		for i := range indices {
			indices[i] = i
		}
		list := ui.List(indices, func(i int) int { return i }, func(i int, _ ui.ListRow) {
			if i == 0 {
				ui.Column().Style(style.Padding(0, 12)).Children(func() {
					a.startMark()
					header()
				})
				return
			}
			if i == rows-1 {
				defer a.endMark()
			}
			if i > len(tracks) {
				footer[i-len(tracks)-1]()
				return
			}
			a.trackRow(tracks, i-1, covers, pid)
		})
		list.Key(a.route).KeepScrollbars(true).TrackScroll(ensureScroll(&a.trackListScroll)).
			Style(style.Grow(1), style.Padding(func() style.Edges {
				return style.Pad(top+pageGap, pagePadding(c)-12, 32, pagePadding(c)-12)
			})).
			ScrollbarInsets(style.Pad(top, 0, 0, 0))
		// 第零行是页头，歌曲行比曲目下标多一；只滚动当前列表，不改变页面或播放状态。
		at := a.locateCache.track(tracks, a.pl.Current())
		if at >= 0 {
			at++
		}
		a.locateToolbar(at, func(row int) {
			list.ScrollTo(row, style.Center)
		})
	})
}

// trackIndex 按音源和曲目 ID 查找，避免不同音源的同名 ID 被误定位。
func trackIndex(tracks []music.Track, current *music.Track) int {
	for i := range tracks {
		if sameTrack(&tracks[i], current) {
			return i
		}
	}
	return -1
}

// sameTrack 同时比较音源和曲目 ID。
func sameTrack(x, y *music.Track) bool {
	return x != nil && y != nil && x.ID == y.ID && x.Source == y.Source
}

// nowPlayingBars 在当前歌曲行绘制动态均衡条。
func (a *app) nowPlayingBars() {
	color := a.pal.accent
	active := ui.Current().WindowActive()
	ui.Box().Style(style.Width(16), style.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		if !live || !active.Peek() {
			drawStaticBars(p, r, 3, color)
			return
		}
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		p.AnimationFrame()
	})
}

// drawStaticBars 在暂停/静音时画可识别的静止播放标记，不依赖实时电平形状。
func drawStaticBars(p *ui.Painter, r ui.Rect, n int, color style.Color) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	heights := []float32{0.48, 0.86, 0.62}
	for i := range n {
		h := r.H * heights[min(i, len(heights)-1)]
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// imageScale 是封面像素与逻辑尺寸之比。常量按 2 倍屏给出；普通屏上缩小一半，
// 省下四分之三的封面像素和下载量，高分屏保持原样。
var imageScale float64 = 1

// setImageScale 记录主显示器缩放，限制在 0.5 到 1：低于 2 倍屏时按比例缩小，
// 2 倍及以上不变。窗口移动后新的封面键自然生效，旧缓存随后被淘汰。
func setImageScale(s float64) {
	if s <= 0 {
		s = 1
	}
	imageScale = min(max(s/2, 0.5), 1)
}

// sized 将显示尺寸编码进封面键，缓存不会保留超出需要的尺寸。
func sized(url string, px int) string {
	if url == "" {
		return ""
	}
	// 播放页和页头的大封面按两倍屏取图，缩小会明显发虚。
	if px < 500 {
		px = max(int(float64(px)*imageScale), 16)
	}
	return fmt.Sprintf("%s#%d", url, px)
}
