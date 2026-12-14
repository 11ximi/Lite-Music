package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// searchKinds 定义搜索标签及结果页面所需的音源能力。
var searchKinds = []struct {
	kind  music.SearchKind
	label string
	needs string
}{
	{music.SearchTracks, N("Songs"), ""},
	{music.SearchArtists, N("Artists"), "artist"},
	{music.SearchAlbums, N("Albums"), "album"},
	{music.SearchPlaylists, N("Playlists"), "playlist"},
	{music.SearchShows, N("Podcasts"), "show"},
}

// searchData 保存已加载的分页搜索结果。
type searchData struct {
	res  music.SearchResult
	page paged
	used uint64 // 音源内的访问顺序，不依赖系统时间
}

const searchCacheLimit = 16

// touchSearch 保留最近访问的搜索；分页结果与关键词历史分别管理。
func (l *library) touchSearch(r route, d *searchData) {
	var newest uint64
	for _, cached := range l.searches {
		newest = max(newest, cached.used)
	}
	d.used = newest + 1
	for len(l.searches) > searchCacheLimit {
		var oldest route
		var found bool
		for key, cached := range l.searches {
			if key != r && (!found || cached.used < l.searches[oldest].used) {
				oldest, found = key, true
			}
		}
		if !found {
			break
		}
		delete(l.searches, oldest)
	}
}

// search 沿用上次搜索类型。
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	kind := a.searched.kind
	if kind == "" {
		kind = music.SearchTracks
	}
	a.searchFor(route{page: pageSearch, src: a.id, query: q, kind: kind})
}

// searchFor 打开搜索页并记录关键词，重复搜索时重新加载。
func (a *app) searchFor(r route) {
	a.rememberSearch(r.query)
	a.dismissSuggestions()
	if r == a.route {
		a.nowPlaying = false
		a.loadSearch(r, true)
		a.syncSignals()
		return
	}
	a.open(r)
}

// loadSearch 按需或强制加载首页结果。
func (a *app) loadSearch(r route, again bool) {
	lib := a.libOf(r.src)
	if lib == nil {
		return
	}
	if d := lib.searches[r]; d != nil && !again {
		lib.touchSearch(r, d)
		return
	}
	d := &searchData{}
	lib.searches[r] = d
	lib.touchSearch(r, d)
	a.moreResults(lib, r, d)
}

// moreResults 续载当前结果；重新搜索使用新数据对象，旧分页结果不会覆盖。
func (a *app) moreResults(lib *library, r route, d *searchData) {
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	a.bumpLib()
	offset := d.res.Len()
	go func() {
		res, err := answered(lib.src.Search(r.query, r.kind, offset))
		a.post(func() {
			// 已淘汰、重新搜索或退出账号的结果不能回写，也不能弹出过期的登录提示。
			if lib.searches[r] != d {
				return
			}
			d.page.loading = false
			if err != nil {
				d.page.err = a.problem(lib, err, T("The search failed"))
				return
			}
			d.res.Tracks = append(d.res.Tracks, res.Tracks...)
			d.res.Albums = append(d.res.Albums, res.Albums...)
			d.res.Artists = append(d.res.Artists, res.Artists...)
			d.res.Playlists = append(d.res.Playlists, res.Playlists...)
			d.res.Shows = append(d.res.Shows, res.Shows...)
			// 服务端可能声称还有更多，却返回空页。
			d.page.loaded, d.page.more = true, res.More && res.Len() > 0
		})
	}()
}

const searchHistoryLimit = 20

// rememberSearch 去重后将关键词放到历史首位。
func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
	a.bumpSettings()
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
	a.bumpSettings()
}

func (a *app) searchPage() {
	a.ensureSignals()
	r := a.route
	lib := a.library
	if lib.searches[r] == nil {
		a.loadSearch(r, false)
	}
	if r.kind == music.SearchTracks {
		ui.Dynamic(func() {
			a.sigUI.libRev.Get()
			d := lib.searches[r]
			if d == nil {
				a.loadSearch(r, false)
				d = lib.searches[r]
			}
			header := func() { a.searchHeader(d) }
			more := func() { a.moreResults(lib, r, d) }
			if !d.page.loaded && d.page.loading {
				a.trackSkeleton(a.pageShimmer(), true, header)
				return
			}
			a.trackRows(d.res.Tracks, true, header, func() {
				a.pageFoot(&d.page, more)
				a.searchEmpty(d)
			})
		})
		return
	}
	d := lib.searches[r]
	header := func() { a.searchHeader(d) }
	more := func() { a.moreResults(lib, r, d) }
	a.scrollPage(func() {
		header()
		ui.Dynamic(func() {
			a.sigUI.libRev.Get()
			cur := lib.searches[r]
			if cur == nil {
				return
			}
			res := &cur.res
			surf := settingsCardSurface(a.pal)
			switch r.kind {
			case music.SearchArtists:
				ui.Box().Style(
					style.Columns(func() style.TrackList { return style.Repeat(a.columns(132), style.Fr(1)) }),
					style.GapX(20), style.GapY(28), style.PaddingTop(4),
				).Children(func() {
					for i := range res.Artists {
						a.artistCard(&res.Artists[i]).Key(i)
					}
				})
			case music.SearchAlbums:
				a.albumGrid(res.Albums)
			case music.SearchPlaylists:
				ui.Box().Style(
					style.Columns(func() style.TrackList { return style.Repeat(a.columns(156), style.Fr(1)) }),
					style.GapX(20), style.GapY(28), style.PaddingTop(4),
				).Children(func() {
					for i := range res.Playlists {
						ui.Box().Style(
							style.Padding(12, 10), style.Radius(16), style.Background(surf.bg),
							style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
						).Children(func() { a.playlistCard(&res.Playlists[i]) })
					}
				})
			case music.SearchShows:
				for i := range res.Shows {
					a.showRow(&res.Shows[i])
				}
			}
			if !cur.page.loaded && cur.page.loading {
				a.playlistCardsSkeleton(a.pageShimmer(), a.columns(156), 156, false)
			}
		})
		a.pageFoot(&d.page, more)
		ui.Dynamic(func() {
			a.sigUI.libRev.Get()
			if cur := lib.searches[r]; cur != nil {
				a.searchEmpty(cur)
			}
		})
	})
}

func (a *app) searchEmpty(d *searchData) {
	if d.page.loaded && d.res.Len() == 0 {
		a.empty(T("Nothing found"))
	}
}

// searchHeader 按音源能力提供可切换的搜索类型。
func (a *app) searchHeader(d *searchData) {
	r := a.route
	sub := T("Search")
	if d.page.loaded && r.kind == music.SearchTracks {
		sub = Tf("Search · %s", i18n.Songs(len(d.res.Tracks)))
	}
	p := a.pal
	surf := settingsCardSurface(p)
	ui.Column().Style(
		style.Padding(18, 20), style.Margin(0, 0, 18, 0), style.Gap(12), style.Radius(16),
		style.Background(surf.bg), style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
	).Children(func() {
		ui.Text(sub).Style(style.FontSize(11.5), style.Font(monoFont), style.FontWeight(600), style.LetterSpacing(0.8), style.TextColor(p.accent))
		ui.Text("“"+r.query+"”").Tooltip(r.query).Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.5), style.SingleLine(true))
		var kinds []music.SearchKind
		var labels []string
		at := 0
		for _, k := range searchKinds {
			if k.needs == "" || a.can(k.needs) {
				if k.kind == r.kind {
					at = len(kinds)
				}
				kinds = append(kinds, k.kind)
				labels = append(labels, T(k.label))
			}
		}
		if len(kinds) < 2 {
			return
		}
		sel := ui.NewSignal(at)
		parts := ui.SegmentedBase(sel)
		parts.Group.Style(style.Gap(6), style.Wrap(true)).Children(func() {
			for i, label := range labels {
				idx := i
				parts.Segment().Style(
					style.Height(30), style.Padding(0, 12), style.Radius(999), style.Align(style.Center),
					style.BorderWidth(1), style.Background(surf.bg), style.BorderColor(surf.border), style.TextColor(p.muted),
					style.When(func() bool { return sel.Get() == idx },
						style.Background(p.accent.Alpha(0.11)), style.BorderColor(p.accent.Alpha(0.30)), style.TextColor(p.accent)),
					style.Hover(style.Background(p.hover)),
				).OnClick(func() {
					next := r
					next.kind = kinds[idx]
					a.show(next)
					a.syncSignals()
				}).Children(func() {
					ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(600), style.SingleLine(true))
				})
			}
		})
	})
}

// artistCard 点击圆形歌手照片后打开歌手页。
func (a *app) artistCard(ar *music.Artist) ui.Element {
	p := a.pal
	surf := settingsCardSurface(p)
	id := ar.ID
	card := ui.ButtonBase().Group().
		Style(
			style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch),
			style.Padding(12, 10, 12, 10), style.Radius(16), style.Background(surf.bg),
			style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
			style.Hover(style.Y(-3), style.BorderColor(p.accent.Alpha(0.28))),
			ui.Animate(cardLiftTransition),
		).
		FocusRing(false).Label(ar.Name).
		OnClick(func() {
			if a.can("artist") {
				a.open(route{page: pageArtist, id: id})
			}
		})
	card.Children(func() {
		ui.Box().Style(
			style.AspectRatio(1), style.Radius(999),
			style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}),
			style.GroupHover(
				style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}),
			),
			ui.Animate(cardLiftTransition),
		).Children(func() { a.coverFill(ar.ImageURL, 400, 999) })
		ui.Text(ar.Name).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.AlignSelf(style.Center))
	})
	return card
}
