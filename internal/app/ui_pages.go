package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/local"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/player"
)

const pagePad = 40

var (
	cardLiftAnim = &ui.Transition{Animation: ui.Snappy, Pose: true, Shadow: true, Opacity: true}
	rowBgAnim    = &ui.Transition{Animation: ui.Animation{Duration: 100 * time.Millisecond}, Colors: true, Opacity: true}
)

// columns 计算页面可容纳的最少 min 逻辑像素宽卡片列数。
func (a *app) columns(min float32) int {
	if a.sigUI.winSize != nil {
		return a.columnsFor(a.sigUI.winSize.Get().Width, min)
	}
	return a.columnsFor(ui.Current().Size().Get().Width, min)
}

func (a *app) columnsFor(w, min float32) int {
	inner := w - a.activeSidebarWidth() - a.activeCompanionWidth(w) - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) activeSidebarWidth() float32 {
	a.ensureSignals()
	if a.sigUI.sidebarOpenSig.Get() {
		return sidebarWidth
	}
	return railTotalWidth
}

func (a *app) activeSidebarWidthPeek() float32 {
	if a.sigUI.ready && a.sigUI.sidebarOpenSig.Peek() {
		return sidebarWidth
	}
	return railTotalWidth
}

func (a *app) activeCompanionWidth(winW float32) float32 {
	a.ensureSignals()
	if winW >= companionMinWindowWidth && a.sigUI.companionOpenSig.Get() {
		return companionWidthFor(winW)
	}
	return 0
}

func (a *app) activeCompanionWidthPeek(winW float32) float32 {
	if winW >= companionMinWindowWidth && a.sigUI.ready && a.sigUI.companionOpenSig.Peek() {
		return companionWidthFor(winW)
	}
	return 0
}

func (a *app) heading(title, sub string) {
	c := ui.Current()
	compactFn := func() bool { return c.Size().Get().Height <= 620 }
	ui.Column().Style(
		style.Gap(3),
		style.Dynamic(func() style.Attr {
			if compactFn() {
				return style.Margin(0, 0, 10, 0)
			}
			return style.Margin(0, 0, 18, 0)
		}),
	).Children(func() {
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(11.5), style.FontWeight(600), style.Font(monoFont), style.TextColor(a.pal.muted), style.LetterSpacing(0.5))
		}
		ui.Text(title).Style(
			style.FontWeight(700), style.LetterSpacing(-0.6),
			style.Dynamic(func() style.Attr {
				if compactFn() {
					return style.FontSize(23)
				}
				return style.FontSize(28)
			}),
		)
	})
}

func (a *app) section(title string) ui.Element {
	return ui.Text(title).Style(style.FontSize(18), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(30, 0, 14, 0))
}

func (a *app) homeHello(now time.Time) {
	hello := greeting(now)
	if a.account != nil && a.account.Name != "" {
		hello = Tf("%s, %s", hello, a.account.Name)
	}
	eyebrow := i18n.Today(now)
	if a.library != nil {
		eyebrow = fmt.Sprintf("%s  ·  %s", eyebrow, a.library.name())
	}
	a.heading(hello, eyebrow)
}

// homePage 优先显示自定义首页，否则显示最近播放和歌单，无内容则引导开始使用。
func (a *app) homePage() {
	a.ensureSignals()
	c := ui.Current()
	now := c.Now()
	lib := a.library
	if lib.home != nil && len(lib.home.Sections) > 0 {
		a.browseRows(lib.home, "", func() { a.homeHello(now) })
		return
	}
	loading := lib.homeLoading || !lib.started || lib.accountUnknown()
	// 等待自定义首页确认无内容后才回退，避免先显示歌单再被替换。
	nothing := len(lib.recent) == 0 && len(lib.mine) == 0 && len(lib.saved) == 0 || lib.can("home") && loading
	if nothing && !loading {
		if lib.homeErr != "" {
			a.centered(lib.homeErr, func() { a.loadHome(lib) })
			return
		}
		a.emptyHome()
		return
	}
	top, bottom := a.insets()
	ui.ScrollView().Key(a.route).TrackScroll(a.pageScroll).Style(
		style.Grow(1),
		style.Padding(top+pageGap, pagePad-12, bottom+48, pagePad-12),
	).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		ui.Box().Style(style.Padding(0, 12, 0, 12)).Children(func() { a.homeHello(now) })
		if nothing {
			a.homeSkeleton(a.pageShimmer(), lib.can("home"))
			return
		}
		if len(lib.recent) > 0 {
			ui.Box().Style(style.Padding(0, 12, 0, 12)).Children(func() { a.section(T("Recently Played")).Style(style.Margin(0, 0, 8, 0)) })
			recent := lib.recent[:min(len(lib.recent), 8)]
			sel := ui.NewSelector(a.sigUI.trackKeySig)
			for i := range recent {
				a.trackRowWithSelector(recent, i, true, "", sel)
			}
		}
		lists := append(append([]music.Playlist(nil), lib.mine...), lib.saved...)
		if len(lists) > 0 {
			ui.Column().Style(style.Padding(4, 12, 0, 12)).Children(func() {
				a.section(T("Playlists"))
				size := ui.Current().Size()
				ui.Box().Style(
					style.Dynamic(func() style.Attr {
						return style.Columns(style.Repeat(a.columnsFor(size.Get().Width, 168), style.Fr(1)))
					}),
					style.GapX(20), style.GapY(28),
				).Children(func() {
					for i := range lists {
						a.playlistCard(&lists[i])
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

func (a *app) emptyHome() {
	p := a.pal
	lib := a.library
	top, bottom := a.insets()
	ui.Column().Key("empty-home").Style(
		style.Grow(1), style.Padding(top, 40, bottom, 40),
		style.Align(style.Center), style.Justify(style.Center), style.Gap(10),
	).Children(func() {
		ui.Box().Style(
			style.Width(72), style.Height(72), style.Radius(20),
			style.Align(style.Center), style.Justify(style.Center),
			style.Background(p.hover), style.Margin(0, 0, 8, 0),
		).Children(func() {
			icon := iconNote
			if lib.id == local.ID {
				icon = iconFolder
			}
			ui.Icon(icon).Style(style.Width(32), style.Height(32), style.TextColor(p.muted))
		})
		switch {
		case lib.id == local.ID && a.local != nil && a.local.Scanning():
			ui.Text(T("Looking for music…")).Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-0.3))
			ui.Text(T("Songs will show here as they're found.")).Style(style.FontSize(13.5), style.TextColor(p.muted), style.TextAlign(style.Center))
		case lib.id == local.ID:
			title, sub := T("Add a music folder"), T("Choose where your music lives, and it will all be here: MP3, FLAC, Ogg, WAV and M4A files, with their tags, covers and lyrics.")
			if a.local != nil && len(a.local.Folders()) > 0 {
				title, sub = T("No music found"), T("There are no music files in the folders you chose. Try another.")
			}
			ui.Text(title).Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-0.3))
			ui.Text(sub).Style(style.FontSize(13.5), style.TextColor(p.muted), style.TextAlign(style.Center), style.MaxWidth(420), style.LineHeight(1.45))
			pillButton(iconPlus, T("Add a Music Folder"), p.accent, p.onAccent).Key("add-folder").Style(style.Margin(10, 0, 0, 0)).OnClick(func() {
				a.addMusicFolder()
			})
		case lib.signedOut():
			ui.Text(Tf("Sign in to %s", lib.name())).Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-0.3))
			pillButton(iconUser, T("Sign In"), p.accent, p.onAccent).Key("sign-in").Style(style.Margin(10, 0, 0, 0)).OnClick(func() {
				a.promptSignIn(lib)
			})
		default:
			ui.Text(T("Nothing here yet")).Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-0.3))
			if a.can("search") {
				ui.Text(T("Search for something to play.")).Style(style.FontSize(13.5), style.TextColor(p.muted))
			}
		}
	})
}

// playlistCard 悬停时抬升封面并显示播放按钮。
func (a *app) playlistCard(pl *music.Playlist) {
	lib := a.library
	id := pl.ID
	a.coverCard(pl.Name, pl.ImageURL, playlistLine(pl), func() { a.loadPlaylist(lib, id, true) }).
		Key(id).
		OnClick(func() { a.open(route{page: pagePlaylist, id: id}) })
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

// coverCard 显示封面、标题和副标题，封面按钮单独触发播放，返回卡片元素供绑定 OnClick。
func (a *app) coverCard(name, cover, sub string, play func()) ui.Element {
	return a.coverCardWith(name, cover, iconNote, sub, play)
}

// coverCardWith 在音源未提供封面时显示指定图标，悬停效果完全由 GroupHover 零绑定驱动。
func (a *app) coverCardWith(name, cover string, icon *ui.SVG, sub string, play func()) ui.Element {
	p := a.pal
	rim := style.RGBA(28, 27, 25, 0.08)
	if p.dark {
		rim = style.RGBA(255, 255, 255, 0.12)
	}
	elevated := style.BoxShadow{Y: 16, Blur: 32, Spread: -6, Color: p.cardShade}
	card := ui.ButtonBase().Group().Style(
		style.Direction(style.Vertical), style.Gap(9),
		style.Align(style.Stretch), style.Justify(style.Start), style.Background(style.Transparent),
	).FocusRing(false).Label(name)
	card.Children(func() {
		art := ui.Box().Style(
			style.AspectRatio(1), style.Radius(16), style.BorderWidth(1), style.BorderColor(rim),
			style.Shadow(style.BoxShadow{Y: 8, Blur: 22, Spread: -6, Color: p.cardShade}),
			style.GroupHover(style.Y(-4), style.BorderColor(p.accent.Alpha(0.45)), style.Shadow(elevated)),
			ui.Animate(cardLiftAnim),
		)
		art.Children(func() {
			a.coverFill(cover, 400, 16)
			if cover == "" {
				ui.Row().Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.Justify(style.Center), style.Align(style.Center),
				).Children(func() {
					ui.Icon(icon).Style(style.Width(40), style.Height(40), style.TextColor(p.faint))
				})
			}
			if play != nil {
				a.coverPlayButton(play)
			}
		})
		ui.Text(name).Style(style.FontSize(13.5), style.FontWeight(600), style.MaxLines(2), style.LineHeight(1.32))
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-4, 0, 0, 0))
		}
	})
	return card
}

// coverFill 让图片自行处理圆角；父级裁剪随悬停变换移动时会触发 CPU 绘制。
func (a *app) coverFill(url string, px int, radius float32) {
	a.ensureSignals()
	keyURL := sized(url, px)
	getBmp := func() *ui.Bitmap {
		a.sigUI.artRev.Get()
		return bitmap(a.art.get(keyURL, false))
	}
	in := artFadeIn(getBmp)
	box := ui.Box().Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Radius(radius),
		style.Background(a.pal.hover),
	)
	box.Children(func() { artImageReactive(getBmp, radius, in) })
}

// coverPlayButton 从卡片播放歌单或节目，不打开详情页；随卡片 GroupHover 零绑定浮现。
func (a *app) coverPlayButton(play func()) {
	b := ui.ButtonBase().Key("play").Style(
		style.Position(style.Absolute), style.Bottom(10), style.Right(10),
		style.Width(38), style.Height(38), style.Radius(999),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(a.pal.accent), style.TextColor(style.RGB(255, 255, 255)),
		style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)}),
		style.Opacity(0), style.Scale(0.8), style.Y(6),
		style.GroupHover(style.Opacity(1), style.Scale(1), style.Y(0)),
		style.Hover(style.Opacity(1), style.Scale(1.06), style.Y(0)),
		ui.Animate(cardLiftAnim),
	).Label(T("Play")).FocusRing(false)
	b.Children(func() { ui.Icon(iconPlay).Style(style.Width(15), style.Height(15), style.Margin(0, 0, 0, 2)) })
	b.OnClick(func() {
		play()
	})
}

func (a *app) playlistPage() {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(a.plErr[id], func() { a.loadPlaylist(a.library, id, false) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	a.trackRows(pl.Tracks, true, func() { a.playlistHeader(pl) })
}

// playlistHero keeps the cover glow inside the shared compact glass banner.
func (a *app) playlistHero() ui.Element {
	p := a.pal
	surf := settingsCardSurface(p)
	alpha := float32(0.10)
	if p.dark {
		alpha = 0.20
	}
	return ui.Row().Style(
		style.Radius(20), style.Padding(18, 20), style.Margin(0, 0, 18, 0),
		style.Background(surf.bg), style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
		style.Gap(20), style.Align(style.Center),
	).Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.15, Y: 0.45}, Radius: 260, Oklab: true,
			Stops: []ui.GradientStop{
				{Color: p.accent.Alpha(alpha), At: 0},
				{Color: p.accent.Alpha(0), At: 1},
			},
		}, 20)
	})
}

func (a *app) playlistHeader(pl *music.Playlist) {
	p := a.pal
	a.playlistHero().Children(func() {
		ui.Box().Style(
			style.Width(136), style.Height(136), style.Shrink(0), style.Radius(14),
			style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade}),
		).Children(func() {
			a.coverFill(pl.ImageURL, 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(T("Playlist")).Style(style.FontSize(11.5), style.FontWeight(600), style.Font(monoFont), style.TextColor(p.accent), style.LetterSpacing(0.8))
			ui.Text(pl.Name).Tooltip(pl.Name).Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.5), style.SingleLine(true), style.LineHeight(1.2))
			var meta []string
			if pl.Owner != "" {
				meta = append(meta, pl.Owner)
			}
			meta = append(meta, i18n.Songs(len(pl.Tracks)))
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(13), style.TextColor(p.muted), style.SingleLine(true))
			if d := strings.TrimSpace(pl.Description); d != "" {
				ui.Text(strings.ReplaceAll(d, "\n", " ")).Tooltip(d).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true), style.LineHeight(1.2))
			}
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
				buttons := ui.Row().Style(style.Gap(8)).Disabled(pl.PermissionsPending)
				if pl.PermissionsPending {
					buttons.Tooltip(T("Loading…"))
				}
				buttons.Children(func() { a.playButtons(pl.Tracks) })
				if mine := a.editable(pl.ID); mine != nil && (a.can("renamePlaylist") || a.can("deletePlaylist")) {
					more := iconButton(iconMore, 18, p.muted, T("More")).Key("playlist-more")
					more.Menu(func(m *ui.Menu) { a.playlistMenu(m, mine) })
				}
			})
		})
	})
}

// playButtons 提供顺序和随机播放。
func (a *app) playButtons(tracks []music.Track) {
	p := a.pal
	surf := settingsCardSurface(p)
	pillButton(iconPlay, T("Play"), p.accent, p.onAccent).Key("play-all").Style(style.Height(32)).OnClick(func() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(tracks, firstPlayable(tracks))
	})
	pillButton(iconShuffle, T("Shuffle"), surf.bg, p.text).Key("shuffle-all").Style(
		style.Height(32), style.BorderWidth(1), style.BorderColor(surf.border),
	).OnClick(func() {
		a.pl.PlayShuffled(tracks)
	})
}

func (a *app) likedPage() {
	lib := a.library
	header := func() {
		p := a.pal
		a.playlistHero().Children(func() {
			ui.Box().Style(
				style.Width(136), style.Height(136), style.Shrink(0), style.Radius(14),
				style.Align(style.Center), style.Justify(style.Center),
				style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade}),
				style.TextColor(white),
				ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, From: style.Oklch(0.72, 0.17, 10), To: style.Oklch(0.58, 0.22, 350)}),
			).Children(func() { ui.Icon(iconHeartFill).Style(style.Width(54), style.Height(54)) })
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(T("Playlist")).Style(style.FontSize(11.5), style.FontWeight(600), style.Font(monoFont), style.TextColor(p.accent), style.LetterSpacing(0.8))
				ui.Text(a.builtinTitle("liked")).Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.5), style.SingleLine(true))
				if lib.likedPaged.loaded {
					ui.Text(i18n.Songs(len(lib.likedList))).Style(style.FontSize(13), style.TextColor(p.muted))
				}
				if len(lib.likedList) > 0 {
					ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() { a.playButtons(lib.likedList) })
				}
			})
		})
	}
	if !lib.likedPaged.loaded {
		if lib.likedPaged.err != "" {
			a.centered(lib.likedPaged.err, func() { a.loadLikedPage(lib) })
			return
		}
		a.trackSkeleton(a.pageShimmer(), true, header)
		return
	}
	a.trackRows(lib.likedList, true, header, func() {
		a.pageFoot(&lib.likedPaged, func() { a.loadLikedPage(lib) })
		if len(lib.likedList) == 0 {
			a.empty(T("Songs you like will show here"))
		}
	})
}

// loadLikedPage 分页加载喜欢歌曲。
func (a *app) loadLikedPage(lib *library) {
	if lib.likedPaged.loading {
		return
	}
	lib.likedPaged.loading, lib.likedPaged.err = true, ""
	a.bumpLib()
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

type trackListRow struct {
	kind  int // 0=header, 1=track, 2=footer
	index int
	key   string
}

// trackRows 让页头与歌曲一同滚动，点击从指定歌曲开始播放列表。
func (a *app) trackRows(tracks []music.Track, covers bool, header func(), footer ...func()) {
	a.ensureSignals()
	// 歌曲菜单可从当前歌单移除该曲。
	var pid string
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	top, bottom := a.insets()
	a.underTop, a.underBottom = true, true
	items := make([]trackListRow, 0, len(tracks)+1+len(footer))
	items = append(items, trackListRow{kind: 0, key: "header"})
	for i := range tracks {
		items = append(items, trackListRow{kind: 1, index: i, key: fmt.Sprintf("t:%d:%s:%s", i, tracks[i].Source, tracks[i].ID)})
	}
	for i := range footer {
		items = append(items, trackListRow{kind: 2, index: i, key: fmt.Sprintf("f:%d", i)})
	}
	sel := ui.NewSelector(a.sigUI.trackKeySig)
	list := ui.List(items, func(it trackListRow) string { return it.key }, func(it trackListRow, _ ui.ListRow) {
		switch it.kind {
		case 0:
			ui.Column().Children(func() {
				a.startMark()
				header()
			})
		case 1:
			a.trackRowWithSelector(tracks, it.index, covers, pid, sel)
			if len(footer) == 0 && it.index == len(tracks)-1 {
				a.endMark()
			}
		case 2:
			footer[it.index]()
			if it.index == len(footer)-1 {
				a.endMark()
			}
		}
	})
	list.Key(a.route).TrackScroll(a.pageScroll).
		Style(style.Grow(1), style.Padding(top+pageGap, pagePad-12+locateRailWidth, bottom+32, pagePad-12)).
		ScrollbarInsets(style.Pad(top, 0, bottom, 0))
	a.sigUI.trackScrollTo = func(i int, align style.Alignment) {
		list.ScrollTo(i, align)
	}
	// 第零行是页头，歌曲行比曲目下标多一；只滚动当前列表，不改变页面或播放状态。
	a.locateButton(tracks, bottom)
}

// 定位键与列表共享右侧预留栏，按钮显示与切歌均不改变内容列宽。
const (
	locateRailWidth  = 56
	locateButtonSize = 38
	locateRailRight  = pagePad - 12 + (locateRailWidth-locateButtonSize)/2
)

// locateButton 在列表右侧预留栏铺定位键，点击把正在播放的行滚到中间；
// 当前列表无正在播放歌曲时自动隐藏，且随切歌响应式切换。
func (a *app) locateButton(tracks []music.Track, bottom float32) {
	a.ensureSignals()
	p := a.pal
	ui.Show(func() bool {
		a.sigUI.trackKeySig.Get()
		return a.locateCache.track(tracks, a.pl.Current()) >= 0
	}, func() {
		pop := popoverColors(p.dark)
		locate := iconButton(iconLocate, 18, p.text, T("Locate Current Song")).Key("locate").
			Style(
				style.Position(style.Absolute), style.Right(locateRailRight), style.Bottom(bottom+16),
				style.Width(locateButtonSize), style.Height(locateButtonSize), style.Radius(locateButtonSize/2),
				style.Background(pop.fill), style.BorderWidth(1), style.BorderColor(pop.edge),
				style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: -2, Color: p.cardShade}),
			)
		locate.OnClick(func() {
			if at := a.locateCache.track(tracks, a.pl.Current()); at >= 0 && a.sigUI.trackScrollTo != nil {
				a.sigUI.trackScrollTo(at+1, style.Center)
			}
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

func (a *app) trackRow(tracks []music.Track, i int, covers bool, pid string) {
	a.ensureSignals()
	a.trackRowWithSelector(tracks, i, covers, pid, ui.NewSelector(a.sigUI.trackKeySig))
}

func (a *app) trackRowWithSelector(tracks []music.Track, i int, covers bool, pid string, sel *ui.Selector[string]) {
	c := ui.Current()
	p := a.pal
	tr := &tracks[i]
	trKey := tr.Source + ":" + tr.ID
	isPlaying := func() bool { return sel.Is(trKey) }
	size := c.Size()
	wideFn := func() bool {
		w := size.Get().Width
		return w-a.activeSidebarWidth()-a.activeCompanionWidth(w) > 760 && a.route.page != pageAlbum
	}
	row := ui.ButtonBase().Group().Key(tr.ID).Style(
		style.Height(48), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(12), style.Align(style.Center),
		style.BorderWidth(1),
		style.Dynamic(func() style.Attr {
			if isPlaying() {
				return style.Of(style.Background(p.accent.Alpha(0.11)), style.BorderColor(p.accent.Alpha(0.30)))
			}
			return style.Of(style.Background(style.Transparent), style.BorderColor(style.Transparent))
		}),
		style.Hover(style.Background(p.hover)),
		ui.Animate(rowBgAnim),
	).FocusRing(false).Label(tr.Name).
		ContextMenu(a.songItems(tr, pid))
	if tr.Unavailable {
		row.Style(style.Opacity(0.42))
	}
	a.wantLike(tr)
	row.Children(func() {
		ui.Box().Style(style.Width(26), style.Height(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Show(isPlaying, func() {
				a.nowPlayingBars()
			}, func() {
				if !tr.Unavailable {
					ui.Textf("%d", i+1).Style(
						style.FontSize(12), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.faint),
						style.Opacity(1),
						style.GroupHover(style.Opacity(0)),
					)
					ui.Icon(iconPlay).Style(
						style.Position(style.Absolute),
						style.Width(13), style.Height(13), style.TextColor(p.text),
						style.Opacity(0),
						style.GroupHover(style.Opacity(1)),
					)
				} else {
					ui.Textf("%d", i+1).Style(style.FontSize(12), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.faint))
				}
			})
		})
		if covers {
			a.cover(tr.Album.ImageURL, 96, 36, 6)
		}
		ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(tr.Name).Style(
				style.FontSize(13.5), style.FontWeight(500), style.SingleLine(true),
				style.TextColor(func() style.Color {
					if isPlaying() {
						return p.accent
					}
					return p.text
				}),
			)
			a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
		ui.Show(wideFn, func() {
			album := ui.RichText(func() {
				if tr.Album.ID == "" || !a.trackLib(tr).can("album") {
					ui.Text(tr.Album.Name)
				} else {
					a.link(tr.Album.Name, p.muted, p.text, route{page: pageAlbum, src: tr.Source, id: tr.Album.ID})
				}
			}).Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
			_ = album
		})
		// 已喜欢歌曲常显心形按钮，其他歌曲通过 GroupHover 零绑定显隐。
		ui.Box().Style(
			style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center),
			style.Dynamic(func() style.Attr {
				a.sigUI.libRev.Get()
				if a.isLiked(tr) {
					return style.Opacity(1)
				}
				return style.Opacity(0)
			}),
			style.GroupHover(style.Opacity(1)),
		).Children(func() {
			a.likeButton(tr, 15, p.muted)
		})
		ui.Text(clock(tr.Length())).Style(style.FontSize(12), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(44), style.TextAlign(style.End))
	})
	row.OnClick(func() {
		if !tr.Unavailable {
			a.playTrack(tracks, i)
		}
	})
}

// nowPlayingBars 在当前歌曲行绘制动态均衡条。
func (a *app) nowPlayingBars() {
	color := a.pal.accent
	ui.Box().Style(style.Width(16), style.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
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
