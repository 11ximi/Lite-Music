package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/local"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/player"
)

const pagePad = 40

// columns 计算页面可容纳的最少 min 逻辑像素宽卡片列数。
func (a *app) columns(c *ui.Context, min float32) int {
	w, _ := c.Size()
	inner := w - sidebarWidth - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if sub != "" {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6)
	})
}

func (a *app) section(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(34, 0, 14, 0)
}

func (a *app) homeHello(c *ui.Context, now time.Time) {
	hello := greeting(now)
	if a.account != nil && a.account.Name != "" {
		hello = Tf("%s, %s", hello, a.account.Name)
	}
	a.heading(c, hello, i18n.Today(now))
}

// homePage 优先显示自定义首页，否则显示最近播放和歌单，无内容则引导开始使用。
func (a *app) homePage(c *ui.Context) {
	now := c.Now()
	lib := a.library
	if lib.home != nil && len(lib.home.Sections) > 0 {
		a.browseRows(c, lib.home, "", func(c *ui.Context) { a.homeHello(c, now) })
		return
	}
	loading := lib.homeLoading || !lib.started || lib.accountUnknown()
	// 等待自定义首页确认无内容后才回退，避免先显示歌单再被替换。
	nothing := len(lib.recent) == 0 && len(lib.mine) == 0 && len(lib.saved) == 0 || lib.can("home") && loading
	if nothing && !loading {
		if lib.homeErr != "" {
			a.centered(c, lib.homeErr, func() { a.loadHome(lib) })
			return
		}
		a.emptyHome(c)
		return
	}
	top, bottom := a.insets(c)
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad-12, bottom+48, pagePad-12).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		ui.Box(c).PaddingX(12).Children(func() { a.homeHello(c, now) })
		if nothing {
			a.homeSkeleton(c, a.pageShimmer(c), lib.can("home"))
			return
		}
		if len(lib.recent) > 0 {
			ui.Box(c).PaddingX(12).Children(func() { a.section(c, T("Recently Played")).Margin(0, 0, 8, 0) })
			recent := lib.recent[:min(len(lib.recent), 8)]
			for i := range recent {
				a.trackRow(c, recent, i, true, "")
			}
		}
		lists := append(append([]music.Playlist(nil), lib.mine...), lib.saved...)
		if len(lists) > 0 {
			ui.Column(c).PaddingX(12).Children(func() {
				a.section(c, T("Playlists"))
				ui.Grid(c).Columns(a.columns(c, 168)).GapX(20).GapY(28).Children(func() {
					for i := range lists {
						a.playlistCard(c.Key(lists[i].ID), &lists[i])
					}
				})
			})
		}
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

func (a *app) emptyHome(c *ui.Context) {
	p := a.pal
	lib := a.library
	top, bottom := a.insets(c)
	ui.Column(c.Key("empty-home")).Grow(1).Padding(top, 40, bottom, 40).Center().Gap(10).Children(func() {
		ui.Box(c).Size(72, 72).Radius(20).Center().Background(p.hover).Margin(0, 0, 8, 0).Children(func() {
			icon := iconNote
			if lib.id == local.ID {
				icon = iconFolder
			}
			ui.Icon(c, icon).Size(32, 32).TextColor(p.muted)
		})
		switch {
		case lib.id == local.ID && a.local != nil && a.local.Scanning():
			ui.Text(c, T("Looking for music…")).FontSize(22).FontWeight(700).LetterSpacing(-0.3)
			ui.Text(c, T("Songs will show here as they're found.")).FontSize(13.5).TextColor(p.muted).TextAlign(ui.Center)
		case lib.id == local.ID:
			title, sub := T("Add a music folder"), T("Choose where your music lives, and it will all be here: MP3, FLAC, Ogg, WAV and M4A files, with their tags, covers and lyrics.")
			if a.local != nil && len(a.local.Folders()) > 0 {
				title, sub = T("No music found"), T("There are no music files in the folders you chose. Try another.")
			}
			ui.Text(c, title).FontSize(22).FontWeight(700).LetterSpacing(-0.3)
			ui.Text(c, sub).FontSize(13.5).TextColor(p.muted).TextAlign(ui.Center).MaxWidth(420).LineHeight(1.45)
			if pillButton(c.Key("add-folder"), iconPlus, T("Add a Music Folder"), p.accent, p.onAccent).Margin(10, 0, 0, 0).Clicked() {
				a.addMusicFolder()
			}
		case lib.signedOut():
			ui.Text(c, Tf("Sign in to %s", lib.name())).FontSize(22).FontWeight(700).LetterSpacing(-0.3)
			if pillButton(c.Key("sign-in"), iconUser, T("Sign In"), p.accent, p.onAccent).Margin(10, 0, 0, 0).Clicked() {
				a.promptSignIn(lib)
			}
		default:
			ui.Text(c, T("Nothing here yet")).FontSize(22).FontWeight(700).LetterSpacing(-0.3)
			if a.can("search") {
				ui.Text(c, T("Search for something to play.")).FontSize(13.5).TextColor(p.muted)
			}
		}
	})
}

// playlistCard 悬停时抬升封面并显示播放按钮。
func (a *app) playlistCard(c *ui.Context, pl *music.Playlist) {
	lib := a.library
	id := pl.ID
	if a.coverCard(c, pl.Name, pl.ImageURL, playlistLine(pl), func() { a.loadPlaylist(lib, id, true) }) {
		a.open(route{page: pagePlaylist, id: id})
	}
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

// coverCard 显示封面、标题和副标题，封面按钮单独触发播放，返回其余区域是否被点击。
func (a *app) coverCard(c *ui.Context, name, cover, sub string, play func()) bool {
	return a.coverCardWith(c, name, cover, iconNote, sub, play)
}

// coverCardWith 在音源未提供封面时显示指定图标。
func (a *app) coverCardWith(c *ui.Context, name, cover string, icon *ui.SVG, sub string, play func()) bool {
	p := a.pal
	// 同一行卡片会拉伸到最高内容的高度，内容需顶对齐。
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(10)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() {
			a.coverFill(c, cover, 400, 10)
			if cover == "" {
				ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon).Size(40, 40).TextColor(p.faint)
				})
			}
			if play != nil {
				a.coverPlayButton(c, hovered, play)
			}
		})
		ui.Text(c, name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		if sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
		}
	})
	return card.Clicked()
}

// coverFill 让图片自行处理圆角；父级裁剪随悬停变换移动时会触发 CPU 绘制。
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	bmp := bitmap(a.art.get(sized(url, px), false))
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
	}
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// coverPlayButton 从卡片播放歌单或节目，不打开详情页。
func (a *app) coverPlayButton(c *ui.Context, shown bool, play func()) {
	b := ui.ButtonBase(c.Key("play")).Absolute().Bottom(10).Right(10).Size(38, 38).Radius(999).Center().
		Background(a.pal.accent).TextColor(ui.RGB(255, 255, 255)).Label(T("Play")).FocusRing(false).
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.3))
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6}
	if shown || b.Hovered() {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			pose.Scale = 1.05
		}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconPlay).Size(15, 15).Margin(0, 0, 0, 2) })
	if b.Clicked() {
		play()
	}
}

func (a *app) playlistPage(c *ui.Context) {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(c, a.plErr[id], func() { a.loadPlaylist(a.library, id, false) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.trackRows(c, pl.Tracks, true, func(c *ui.Context) { a.playlistHeader(c, pl) })
}

func (a *app) playlistHeader(c *ui.Context, pl *music.Playlist) {
	p := a.pal
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		ui.Box(c).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, pl.ImageURL, 600, 14)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(c, T("Playlist")).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, pl.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			var meta []string
			if pl.Owner != "" {
				meta = append(meta, pl.Owner)
			}
			meta = append(meta, i18n.Songs(len(pl.Tracks)))
			ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted)
			if d := strings.TrimSpace(pl.Description); d != "" {
				ui.Text(c, strings.ReplaceAll(d, "\n", " ")).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
			}
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				a.playButtons(c, pl.Tracks)
				if mine := a.editable(pl.ID); mine != nil && (a.can("renamePlaylist") || a.can("deletePlaylist")) {
					more := iconButton(c.Key("more"), iconMore, 18, p.muted, T("More"))
					more.Menu(func(m *ui.Menu) { a.playlistMenu(m, mine) })
				}
			})
		})
	})
}

// playButtons 提供顺序和随机播放。
func (a *app) playButtons(c *ui.Context, tracks []music.Track) {
	p := a.pal
	if pillButton(c.Key("play"), iconPlay, T("Play"), p.accent, p.onAccent).Clicked() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(tracks, firstPlayable(tracks))
		a.rememberPlayingFrom(a.route)
	}
	if pillButton(c.Key("shuffle"), iconShuffle, T("Shuffle"), p.hover.Over(p.bg), p.text).Clicked() {
		a.pl.PlayShuffled(tracks)
		a.rememberPlayingFrom(a.route)
	}
}

func (a *app) likedPage(c *ui.Context) {
	lib := a.library
	header := func(c *ui.Context) {
		p := a.pal
		ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
			ui.Box(c).Size(212, 212).Radius(14).Center().Shadow(0, 18, 40, -10, p.cardShade).TextColor(white).
				LinearGradient(ui.LinearGradient{Angle: 135, Oklab: true, From: ui.Oklch(0.72, 0.17, 10), To: ui.Oklch(0.58, 0.22, 350)}).
				Children(func() { ui.Icon(c, iconHeartFill).Size(84, 84) })
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				ui.Text(c, T("Playlist")).FontSize(12).FontWeight(600).TextColor(p.accent)
				ui.Text(c, a.builtinTitle("liked")).FontSize(30).FontWeight(800).LetterSpacing(-0.6)
				if lib.likedPaged.loaded {
					ui.Text(c, i18n.Songs(len(lib.likedList))).FontSize(13).TextColor(p.muted)
				}
				if len(lib.likedList) > 0 {
					ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() { a.playButtons(c, lib.likedList) })
				}
			})
		})
	}
	if !lib.likedPaged.loaded {
		if lib.likedPaged.err != "" {
			a.centered(c, lib.likedPaged.err, func() { a.loadLikedPage(lib) })
			return
		}
		a.trackSkeleton(c, a.pageShimmer(c), true, header)
		return
	}
	a.trackRows(c, lib.likedList, true, header, func(c *ui.Context) {
		a.pageFoot(c, &lib.likedPaged, func() { a.loadLikedPage(lib) })
		if len(lib.likedList) == 0 {
			a.empty(c, T("Songs you like will show here"))
		}
	})
}

// loadLikedPage 分页加载喜欢歌曲。
func (a *app) loadLikedPage(lib *library) {
	if lib.likedPaged.loading {
		return
	}
	lib.likedPaged.loading, lib.likedPaged.err = true, ""
	offset := len(lib.likedList)
	if offset == 0 {
		lib.likedAt = time.Now()
	}
	go func() {
		page, err := answered(lib.src.Liked(offset))
		a.post(func() {
			lib.likedPaged.loading = false
			if err != nil {
				lib.likedPaged.err = a.problem(lib, err, T("Couldn't load your liked songs"))
				return
			}
			lib.likedList = append(lib.likedList, page.Tracks...)
			lib.likedPaged.loaded, lib.likedPaged.more = true, page.More && len(page.Tracks) > 0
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
func (a *app) trackRows(c *ui.Context, tracks []music.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	// 歌曲菜单可从当前歌单移除该曲。
	var pid string
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	if a.locateSong {
		a.locateSong = false
		if i := trackIndex(tracks, a.pl.Current()); i >= 0 {
			// 第零行是页头，歌曲行比曲目下标多一。
			a.trackList.ScrollTo(i+1, ui.Start)
		} else {
			a.locateInQueue()
		}
	}
	top, bottom := a.insets(c)
	// 视口外的行及边界标记不构建，滚离首尾时据此判断内容仍在上下栏后方。
	a.underTop, a.underBottom = true, true
	rows := len(tracks) + 1 + len(footer)
	ui.List(c.Key(a.route), &a.trackList, rows, func(i int) {
		if i == 0 {
			ui.Column(c).Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > len(tracks) {
			footer[i-len(tracks)-1](c)
			return
		}
		a.trackRow(c, tracks, i-1, covers, pid)
	}).Grow(1).Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0)
}

// rememberPlayingFrom 记录可滚动歌曲页及其队列快照，不把首页卡片误认作歌曲列表。
func (a *app) rememberPlayingFrom(r route) {
	if r.src == "" {
		r.src = a.id
	}
	a.playingFrom, a.playingQueue = r, a.pl.Queue()
}

// routeTracks 只返回已缓存的歌曲列表；缓存失效时仍可在队列中找到当前曲目。
func (a *app) routeTracks(r route) []music.Track {
	lib := a.libOf(r.src)
	if lib == nil {
		return nil
	}
	switch r.page {
	case pagePlaylist:
		if pl := lib.playlists[r.id]; pl != nil {
			return pl.Tracks
		}
	case pageAlbum:
		if d := lib.albums[r.id]; d != nil && d.album != nil {
			return d.album.Tracks
		}
	case pageArtist:
		if d := lib.artists[r.id]; d != nil && d.page != nil {
			return d.page.Tracks
		}
	case pageLiked:
		return lib.likedList
	case pageSearch:
		if d := lib.searches[r]; d != nil && r.kind == music.SearchTracks {
			return d.res.Tracks
		}
	case pageSection:
		page := lib.home
		if r.id != "" {
			if d := lib.browses[r.id]; d != nil {
				page = d.page
			}
		}
		at, err := strconv.Atoi(r.query)
		if page != nil && err == nil && at >= 0 && at < len(page.Sections) {
			return page.Sections[at].Tracks
		}
	}
	return nil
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

// locateCurrentSong 优先返回播放来源，沿用浏览历史；无法还原来源时定位到队列。
func (a *app) locateCurrentSong() {
	if a.pl.Current() == nil {
		return
	}
	r := a.playingFrom
	if sameList(a.playingQueue, a.pl.Queue()) && trackIndex(a.routeTracks(r), a.pl.Current()) >= 0 {
		if r.page == pageArtist {
			a.libOf(r.src).artists[r.id].tab = artistSongs
		}
		a.open(r)
		a.locateSong = true
		return
	}
	a.locateInQueue()
}

// locateInQueue 每次主动定位都重新滚到当前行，包括在队列中手动滚远后。
func (a *app) locateInQueue() {
	a.locateSong = false
	a.nowPlaying, a.npPane, a.queueAt = true, paneQueue, -1
}

// sameTrack 同时比较音源和曲目 ID。
func sameTrack(x, y *music.Track) bool {
	return x != nil && y != nil && x.ID == y.ID && x.Source == y.Source
}

func (a *app) trackRow(c *ui.Context, tracks []music.Track, i int, covers bool, pid string) {
	p := a.pal
	tr := &tracks[i]
	w, _ := c.Size()
	// 专辑页不重复显示专辑列。
	wide := w-sidebarWidth > 820 && a.route.page != pageAlbum
	playing := sameTrack(a.pl.Current(), tr)
	row := ui.ButtonBase(c.Key(tr.ID)).Height(54).PaddingX(12).Gap(14).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(tr.Name).
		ContextMenu(a.songItems(tr, pid))
	hovered := row.Hovered()
	bg := ui.Transparent
	switch {
	case playing:
		bg = p.accent.Alpha(0.09)
	case hovered:
		bg = p.hover
	}
	row.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
	if tr.Unavailable {
		row.Opacity(0.42)
	}
	a.wantLike(tr)
	row.Children(func() {
		ui.Box(c).Width(26).Center().Children(func() {
			switch {
			case playing:
				a.nowPlayingBars(c)
			case hovered && !tr.Unavailable:
				ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.text)
			default:
				ui.Textf(c, "%d", i+1).FontSize(13).FontFeatures("tnum").TextColor(p.faint)
			}
		})
		if covers {
			a.cover(c, tr.Album.ImageURL, 96, 38, 6)
		}
		ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
			name := p.text
			if playing {
				name = p.accent
			}
			ui.Text(c, tr.Name).FontSize(14).FontWeight(500).TextColor(name).SingleLine()
			a.artistLinks(c, tr, p.muted, p.text).FontSize(12.5).SingleLine().Shrink(1).MinWidth(0)
		})
		if wide {
			album := ui.RichText(c).Grow(2).Basis(0).MinWidth(0).FontSize(12.5).TextColor(p.muted).SingleLine()
			album.Children(func() {
				if tr.Album.ID == "" || !a.trackLib(tr).can("album") {
					ui.Text(c, tr.Album.Name)
				} else {
					a.link(c.Key("album"), tr.Album.Name, p.muted, p.text, route{page: pageAlbum, src: tr.Source, id: tr.Album.ID})
				}
			})
		}
		// 已喜欢歌曲常显心形按钮，其他歌曲悬停时显示。
		ui.Box(c).Size(32, 32).Center().Children(func() {
			if a.isLiked(tr) || hovered {
				a.likeButton(c.Key("like"), tr, 15, p.muted)
			}
		})
		ui.Text(c, clock(tr.Length())).FontSize(12.5).FontFeatures("tnum").TextColor(p.faint).Width(44).TextAlign(ui.End)
	})
	if row.Clicked() && !tr.Unavailable {
		a.playTrack(tracks, i)
	}
}

// nowPlayingBars 在当前歌曲行绘制动态均衡条。
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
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
