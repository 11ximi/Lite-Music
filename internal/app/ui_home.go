package app

import (
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/netease"
)

// homePage 优先显示音源自定义首页；默认首页把最近播放和自建/收藏歌单放在同一虚拟列表，
// 不为每个歌单预先建卡。只有确认没有自定义内容时才回退，空首页提供原有登录或添加目录入口。
func (a *app) homePage() {
	c := ui.Current()
	now := c.Now()
	lib := a.library
	if lib.home != nil && len(lib.home.Sections) > 0 {
		if lib.id == netease.ID {
			a.neteaseHomePage(now)
		} else {
			a.browseRows(lib.home, "", func() { a.homeHello(now) })
		}
		return
	}
	loading := lib.homeLoading || !lib.started || lib.accountUnknown()
	nothing := len(lib.recent) == 0 && len(lib.mine) == 0 && len(lib.saved) == 0 || lib.can("home") && loading
	if nothing {
		if lib.homeErr != "" {
			a.centered(lib.homeErr, func() {
				a.loadHome(lib)
				a.modelChanged()
			}, lib.homeLoading)
			return
		}
		if loading {
			a.homeSkeleton(a.pageShimmer(), lib.can("home"), now)
			return
		}
		a.emptyHome()
		return
	}
	a.homeContent(now)
}

// neteaseHomePage 是网易云“发现音乐”的固定首屏结构：问候、两张发现入口卡和推荐歌单。
// 音源返回的排行榜等其他首页链接不进入这里，避免服务端内容变化破坏页面层级。
func (a *app) neteaseHomePage(now time.Time) {
	c := ui.Current()
	lib := a.library
	var daily music.Link
	var playlists []music.Playlist
	for _, sec := range lib.home.Sections {
		for _, link := range sec.Links {
			if link.Page == "daily" {
				daily = link
			}
		}
		if len(sec.Playlists) > 0 {
			playlists = append(playlists, sec.Playlists...)
		}
	}
	likedMeta := T("Songs you like will show here")
	if lib.likedPaged.loaded {
		likedMeta = i18n.Songs(len(lib.likedList))
	}
	a.listSurface(func() {
		top, _ := a.insets()
		verticalScrollView().Key("netease-discover-scroll").TrackScroll(ensureScroll(&a.trackListScroll)).Style(
			style.Grow(1), style.Width(style.Fill), style.MinHeight(0),
			style.Padding(func() style.Edges { return style.Pad(top+pageGap, pagePadding(c)-12, 32, pagePadding(c)-12) }),
		).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(0)).Children(func() {
				ui.Box().Style(style.Padding(0, 12)).Children(func() { a.homeHello(now) })
				ui.Text(T("Discover")).Role(ui.RoleHeading).Level(2).Style(
					style.FontSize(libraryTextSize(uiSectionSize)), style.FontWeight(600), style.Margin(8, 12, 12, 12),
				)
				// 两张发现入口平分整行并使用 16:9 大封面，避免右侧空出列位；
				// 半行宽度与下方推荐歌单网格的左右边缘保持一致。
				ui.Box().Style(
					style.Columns(style.Repeat(2, style.Fr(1))), style.GapX(20), style.Margin(0, 12, 28, 12),
				).Children(func() {
					a.mediaCard(mediaCardSpec{
						key: mediaCardKey{"discover", "daily"}, title: T("Daily Picks"), cover: daily.ImageURL,
						meta: T("Recommendations for your taste"), icon: iconCalendar, aspect: 16.0 / 9.0,
						onOpen: func() { a.open(route{page: pageBrowse, id: "daily"}) },
					})
					a.mediaCard(mediaCardSpec{
						key: mediaCardKey{"discover", "liked"}, title: T("Liked Songs"), cover: a.likedCover(lib),
						meta: likedMeta, icon: iconHeartFill, aspect: 16.0 / 9.0,
						onOpen: func() { a.open(route{page: pageLiked}) },
					})
				})
				ui.Row().Style(style.Margin(0, 12, 4, 12), style.Align(style.Baseline)).Children(func() {
					ui.Text(T("Recommended Playlists")).Role(ui.RoleHeading).Level(2).Style(
						style.FontSize(libraryTextSize(uiSectionSize)), style.FontWeight(600), style.Grow(1),
					)
					loading := lib.homeLoading
					refresh := actionSquareButton(a.pal.muted, T("Refresh Recommended Playlists")).Key("refresh").Disabled(loading)
					refresh.Children(func() {
						if loading {
							ui.Spinner().Style(style.Width(13), style.Height(13))
							return
						}
						ui.Icon(iconRefresh).Style(style.Width(15), style.Height(15))
					})
					refresh.OnClick(func() {
						a.homeToast = true
						a.loadHome(lib)
						a.modelChanged()
					})
				})
				ui.DynamicOn(func() int { return a.columns(156) }, func(cols int) {
					ui.Box().Style(
						style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(cardRowGap), style.Margin(0, 12, 12, 12),
					).Children(func() {
						for i := range playlists {
							pl := &playlists[i]
							a.playlistCard(pl)
						}
					})
				})
			})
		})
	})
}

// 首页和喜欢页共享同一尺寸的缓存。只在上一张确定失败后才试下一张，
// 限制候选数量，避免离线时依次请求整个喜欢列表。
func (a *app) likedCover(lib *library) string {
	const maxCovers = 3
	var tried [maxCovers]string
	n := 0
	for i := range lib.likedList {
		url := lib.likedList[i].Album.ImageURL
		if url == "" || slices.Contains(tried[:n], url) {
			continue
		}
		if !a.coverFailed(url, 600) {
			return url
		}
		tried[n] = url
		n++
		if n == maxCovers {
			break
		}
	}
	return ""
}

// 网易云还会把喜欢列表作为固定歌单返回，官方占位图也可能是一张有效的黑图。
// 优先复用喜欢页的曲目图，预取未完成时可使用已打开歌单里的歌曲。
func (a *app) playlistArtwork(pl *music.Playlist) string {
	if pl.Fixed && a.library.id == netease.ID {
		if url := a.likedCover(a.library); url != "" {
			return url
		}
		if url := firstCoverOfTracks(pl.Tracks); url != "" {
			return url
		}
	}
	return pl.ImageURL
}

// prefetchLiked 让网易云首页的喜欢卡片在打开首页时就有歌曲数与封面。
func (a *app) prefetchLiked(lib *library) {
	if lib.id != netease.ID || lib.account == nil || !lib.can("liked") ||
		lib.likedPaged.loaded || lib.likedPaged.loading || lib.likedPaged.err != "" {
		return
	}
	a.loadLikedPage(lib)
}

type homeRowKind uint8

const (
	homeGreeting homeRowKind = iota
	homeRecentTitle
	homeRecentTrack
	homeListsTitle
	homePlaylistRow
)

// homeRow 只记录行的位置和种类；内容在挂载到视口时读取当前库，因此状态更新不会复制大集合。
type homeRow struct {
	kind     homeRowKind
	from, to int
	cols     int
	last     bool
}

type homeRowsCache struct {
	recent, mine, saved, cols int
	rows                      []homeRow
}

func (h *homeRowsCache) layout(recent, mine, saved, cols int) []homeRow {
	if h.cols == cols && h.recent == recent && h.mine == mine && h.saved == saved && len(h.rows) > 0 {
		return h.rows
	}
	cols = max(cols, 1)
	rows := []homeRow{{kind: homeGreeting}}
	if recent > 0 {
		rows = append(rows, homeRow{kind: homeRecentTitle})
		for i := range recent {
			rows = append(rows, homeRow{kind: homeRecentTrack, from: i, to: i + 1})
		}
	}
	lists := mine + saved
	if lists > 0 {
		rows = append(rows, homeRow{kind: homeListsTitle})
		for from := 0; from < lists; from += cols {
			rows = append(rows, homeRow{kind: homePlaylistRow, from: from, to: min(from+cols, lists), cols: cols})
		}
	}
	if len(rows) > 0 {
		rows[len(rows)-1].last = true
	}
	*h = homeRowsCache{recent: recent, mine: mine, saved: saved, cols: cols, rows: rows}
	return rows
}

// homePlaylistAt 按自建在前、收藏在后的既有顺序索引合并集合，避免每帧复制全部歌单。
func (a *app) homePlaylistAt(i int) (group, ordinal int, pl *music.Playlist) {
	lib := a.library
	if i < 0 {
		return 0, 0, nil
	}
	if i < len(lib.mine) {
		return 0, i, &lib.mine[i]
	}
	i -= len(lib.mine)
	if i < len(lib.saved) {
		return 1, i, &lib.saved[i]
	}
	return 0, 0, nil
}

// homeRowKey 让虚拟列表在重分列后继续跟随原首个可见歌单；曲目行由位置标识，标题各自固定。
type homeRowKey struct {
	kind     homeRowKind
	identity string
	ordinal  int
}

func (a *app) homeRowKey(r homeRow) homeRowKey {
	switch r.kind {
	case homeRecentTrack:
		return homeRowKey{kind: r.kind, ordinal: r.from}
	case homePlaylistRow:
		group, ordinal, pl := a.homePlaylistAt(r.from)
		identity := "m:"
		if group != 0 {
			identity = "s:"
		}
		if pl != nil && pl.ID != "" {
			identity += pl.ID
		} else {
			identity += "#" + strconv.Itoa(ordinal)
		}
		return homeRowKey{kind: r.kind, identity: identity}
	}
	return homeRowKey{kind: r.kind}
}

func (a *app) homeSectionTitle(title string, top float32) ui.Element {
	return ui.Box().Style(style.Padding(0, 12)).Children(func() {
		ui.Text(title).Style(
			style.FontSize(libraryTextSize(uiSectionSize)), style.FontWeight(600), style.LineHeight(1.35),
			style.Margin(top, 0, 10, 0), style.MinWidth(0),
		)
	})
}

func (a *app) homeContent(now time.Time) {
	a.listSurface(func() {
		c := ui.Current()
		top, _ := a.insets()
		a.underTop, a.underBottom = false, false
		lib := a.library
		recent := min(len(lib.recent), 8)
		colsMemo := ui.NewMemo(func() int { return a.columns(168) })
		sideMemo := ui.NewMemo(func() float32 { return pagePadding(c) - 12 })
		var list *ui.ListElement[homeRow, homeRowKey]
		lastCols, anchorItem := 0, -1
		state := ensureScroll(&a.trackListScroll)
		_, resizedAnchor := a.homeAnchors[state]
		correcting := false
		applyAnchor := func(target int) bool {
			for i, r := range a.homeRows.rows {
				if r.kind == homePlaylistRow && r.from <= target && target < r.to {
					list.ScrollTo(i, style.Start)
					return true
				}
			}
			return false
		}
		list = ui.List(func() []homeRow {
			cols := colsMemo.Get()
			// 重分列前记下原首个可见歌单；新列表键与列边界无关，按身份找回后对齐到顶部。
			if lastCols > 0 && cols != lastCols && list != nil {
				if first, _ := list.Visible(); first > 0 && a.homeRows.cols == lastCols {
					for j := first; j < len(a.homeRows.rows); j++ {
						if r := a.homeRows.rows[j]; r.kind == homePlaylistRow {
							anchorItem = r.from
							break
						}
					}
				}
			}
			lastCols = cols
			return a.homeRows.layout(recent, len(lib.mine), len(lib.saved), cols)
		}, func(r homeRow) homeRowKey { return a.homeRowKey(r) }, func(r homeRow, _ ui.ListRow) {
			if r.kind == homeGreeting {
				a.startMark()
			}
			if r.last {
				defer a.endMark()
			}
			switch r.kind {
			case homeGreeting:
				ui.Box().Style(style.Padding(0, 12)).Children(func() { a.homeHello(now) })
			case homeRecentTitle:
				a.homeSectionTitle(T("Recently Played"), 8)
			case homeRecentTrack:
				a.trackRow(lib.recent[:recent], r.from, true, "")
			case homeListsTitle:
				top := float32(24)
				if len(lib.recent) == 0 {
					top = 8
				}
				a.homeSectionTitle(T("Playlists"), top)
			case homePlaylistRow:
				ui.Box().Style(
					style.Columns(style.Repeat(r.cols, style.Fr(1))), style.GapX(20),
					style.Margin(0, 12, cardRowGap, 12),
				).Children(func() {
					for i := r.from; i < r.to; i++ {
						_, _, pl := a.homePlaylistAt(i)
						if pl != nil {
							a.playlistCard(pl)
						}
					}
				})
			}
		})
		list.Key(a.route).KeepScrollbars(true).TrackScroll(ensureScroll(&a.trackListScroll)).
			Style(style.Grow(1), style.Padding(func() style.Edges {
				return style.Pad(top+pageGap, sideMemo.Get(), 32, sideMemo.Get())
			})).
			ScrollbarInsets(style.Pad(top, 0, 0, 0))
		ui.Watch(colsMemo.Get, func(cols, prev int) {
			if prev == 0 || cols == prev || anchorItem < 0 {
				return
			}
			if applyAnchor(anchorItem) {
				if a.homeAnchors == nil {
					a.homeAnchors = map[*ui.ScrollState]int{}
				}
				a.homeAnchors[state] = anchorItem
				resizedAnchor, correcting = true, true
			}
			anchorItem = -1
		})
		ui.Watch(func() float32 { return state.Y() }, func(_, _ float32) {
			if a.route.page != pageHome || a.trackListScroll != state || !list.Valid() {
				return
			}
			if resizedAnchor {
				if target, ok := a.homeAnchors[state]; ok && applyAnchor(target) {
					correcting, resizedAnchor = true, false
				}
				return
			}
			if correcting {
				correcting = false
			} else if _, ok := a.homeAnchors[state]; ok {
				// 用户滚动或布局稳定后，锚点继续跟随当前首个可见歌单行。
				if first, last := list.Visible(); first >= 0 {
					for j := first; j <= last && j < len(a.homeRows.rows); j++ {
						if r := a.homeRows.rows[j]; r.kind == homePlaylistRow {
							a.homeAnchors[state] = r.from
							break
						}
					}
				}
			}
		})
		// 默认首页始终预留空工具槽，不增加定位入口，也不让列表伸入播放栏后方。
		a.locateToolbar(-1, nil)
	})
}
