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
		a.modelChanged()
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
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
	a.modelChanged()
}

func (a *app) searchPage() {
	r := a.route
	lib := a.library
	d := lib.searches[r]
	if d == nil {
		a.loadSearch(r, false)
		d = lib.searches[r]
	}
	header := func() { a.searchHeader(d) }
	more := func() {
		a.moreResults(lib, r, d)
		a.modelChanged()
	}
	if r.kind == music.SearchTracks {
		if !d.page.loaded && d.page.loading {
			a.trackSkeleton(a.pageShimmer(), true, header)
			return
		}
		empty := ""
		if d.page.loaded && len(d.res.Tracks) == 0 {
			empty = T("Nothing found")
		}
		a.trackRows(d.res.Tracks, true, header, func() {
			a.pageFoot(&d.page, more, empty)
		})
		return
	}
	res := &d.res
	count := 0
	var key func(int) string
	var render func(int)
	switch r.kind {
	case music.SearchArtists:
		count = len(res.Artists)
		key = func(i int) string { return res.Artists[i].ID }
		render = func(i int) { a.artistCard(&res.Artists[i]) }
	case music.SearchAlbums:
		count = len(res.Albums)
		key = func(i int) string { return res.Albums[i].ID }
		render = func(i int) { a.albumCard(&res.Albums[i]) }
	case music.SearchPlaylists:
		count = len(res.Playlists)
		key = func(i int) string { return res.Playlists[i].ID }
		render = func(i int) { a.playlistCard(&res.Playlists[i]) }
	case music.SearchShows:
		count = len(res.Shows)
		key = func(i int) string { return res.Shows[i].ID }
		render = func(i int) { a.showRow(&res.Shows[i]) }
	}
	if !d.page.loaded && d.page.loading {
		spec := collectionSkeletonSpec{grid: true, minWidth: 156, header: header}
		switch r.kind {
		case music.SearchArtists:
			spec.minWidth, spec.round = 132, true
		case music.SearchAlbums, music.SearchPlaylists:
			spec.minWidth = 156
		case music.SearchShows:
			spec.grid = false
		}
		a.collectionSkeleton(a.pageShimmer(), spec)
		return
	}
	grid, minWidth := true, float32(156)
	switch r.kind {
	case music.SearchArtists:
		minWidth = 132
	case music.SearchShows:
		grid = false
	}
	empty := ""
	if d.page.loaded && count == 0 {
		empty = T("Nothing found")
	}
	a.virtualCollection(collectionSpec{
		grid: grid, minWidth: minWidth, count: count, itemKey: key, header: header, item: render,
		footer: func() { a.pageFoot(&d.page, more, empty) }, paged: &d.page,
	})
}

// searchHeader 按音源能力提供可切换的搜索类型。
func (a *app) searchHeader(d *searchData) {
	r := a.route
	sub := T("Search")
	if d.page.loaded && r.kind == music.SearchTracks {
		sub = Tf("Search · %s", i18n.Songs(len(d.res.Tracks)))
	}
	a.heading("“"+r.query+"”", sub)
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
	ui.Row().Style(style.Margin(0, 0, 18, 0)).Children(func() {
		segmented(at, func(next int) {
			r.kind = kinds[next]
			a.show(r)
		}, labels...)
	})
}

// artistCard 点击圆形歌手照片后打开歌手页。
func (a *app) artistCard(ar *music.Artist) {
	p := a.pal
	id := ar.ID
	hovered := ui.NewSignal(false)
	card := ui.ButtonBase().Key(id).Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).Label(ar.Name)
	card.OnHover(func(in bool) { hovered.Set(in) })
	card.Children(func() {
		art := ui.Box().Style(
			style.AspectRatio(1), style.Radius(999),
			style.Dynamic(func() style.Attr {
				if hovered.Get() {
					return style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 28, Spread: -6, Color: p.cardShade})
				}
				return style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: -2, Color: p.cardShade})
			}),
		)
		art.Children(func() { a.coverFill(ar.ImageURL, 400, 999) })
		ui.Text(ar.Name).TooltipTruncated().Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.AlignSelf(style.Center))
	})
	card.OnClick(func() {
		if a.can("artist") {
			a.open(route{page: pageArtist, id: id})
		}
	})
}
