package app

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/music"
)

// 音源自定义页面可从首页、链接、查看全部或侧栏打开；只构建进入视口的行，以支持上千张专辑。

// browseData 在刷新期间保留旧页面内容。
type browseData struct {
	page    *music.Browse
	at      time.Time // 页面加载时间
	loading bool
	err     string
}

// loadBrowse 复用新鲜缓存，超过 listsFresh 后原位刷新，避免最近播放等内容长期不更新。
func (a *app) loadBrowse(lib *library, page string, again bool) {
	if lib == nil {
		return
	}
	d := lib.browses[page]
	if d == nil {
		d = &browseData{}
		lib.browses[page] = d
	}
	if d.loading || d.page != nil && !again && time.Since(d.at) <= listsFresh {
		if d.page != nil {
			recordPageLoad("browse", lib.id, page, "cache", time.Now())
		}
		return
	}
	d.loading = true
	started := time.Now()
	recordPageLoad("browse", lib.id, page, "start", started)
	go func() {
		b, err := answered(lib.src.Browse(page))
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = a.problem(lib, err, T("Couldn't load this page"))
				return
			}
			d.page, d.at, d.err = b, time.Now(), ""
			recordPageLoad("browse", lib.id, page, "ready", started)
		})
	}()
}

func (a *app) browsePage() {
	lib := a.library
	id := a.route.id
	d := lib.browses[id]
	if d == nil || d.page == nil {
		retry := func() {
			a.loadBrowse(lib, id, true)
			a.modelChanged()
		}
		if d != nil && d.err != "" {
			a.centered(d.err, retry, d.loading)
			return
		}
		if d != nil && !d.loading {
			a.centered(d.err, retry)
			return
		}
		a.trackSkeleton(a.pageShimmer(), true, func() {})
		return
	}
	a.browseRows(d.page, id, func() { a.browseHeader(d.page) })
}

// browseHeader 显示页面标题和副标题。
func (a *app) browseHeader(page *music.Browse) {
	a.heading(page.Title, page.Subtitle)
}

// browseRow 表示分区标题、歌曲行或卡片行。
type browseRow struct {
	kind     rowKind
	section  int
	from, to int
}

type rowKind int

const (
	rowFeature rowKind = iota
	rowTitle
	rowTrack
	rowAlbums
	rowArtists
	rowPlaylists
	rowShows
	rowLinks
)

// browseLayout 将页面拆为行，首页首个歌曲分区使用推荐卡片。
func browseLayout(page *music.Browse, pageID string, cols int) []browseRow {
	var rows []browseRow
	cards := func(kind rowKind, s, n int) {
		for from := 0; from < n; from += cols {
			rows = append(rows, browseRow{kind, s, from, min(from+cols, n)})
		}
	}
	for s := range page.Sections {
		sec := &page.Sections[s]
		if s == 0 && pageID == "" && len(sec.Tracks) > 0 {
			rows = append(rows, browseRow{rowFeature, s, 0, 0})
			if len(sec.Albums)+len(sec.Artists)+len(sec.Playlists)+len(sec.Shows)+len(sec.Links) == 0 {
				continue
			}
		} else if sec.Title != "" || sec.MorePage != "" {
			rows = append(rows, browseRow{rowTitle, s, 0, 0})
		}
		if s != 0 || pageID != "" {
			for i := range sec.Tracks {
				rows = append(rows, browseRow{rowTrack, s, i, i})
			}
		}
		cards(rowAlbums, s, len(sec.Albums))
		cards(rowArtists, s, len(sec.Artists))
		cards(rowPlaylists, s, len(sec.Playlists))
		cards(rowShows, s, len(sec.Shows))
		cards(rowLinks, s, len(sec.Links))
	}
	return rows
}

// browseRowsCache 只保留当前页的布局；目录结果发布后整体替换，不原位修改分区。
type browseRowsCache struct {
	page *music.Browse
	id   string
	cols int
	rows []browseRow
}

func (b *browseRowsCache) layout(page *music.Browse, id string, cols int) []browseRow {
	if b.page != page || b.id != id || b.cols != cols {
		*b = browseRowsCache{page: page, id: id, cols: cols, rows: browseLayout(page, id, cols)}
	}
	return b.rows
}

// browseRows 让页头随内容一同滚动。
func (a *app) browseRows(page *music.Browse, pageID string, header func()) {
	a.listSurface(func() {
		c := ui.Current()
		now := c.Now()
		ui.DynamicOn(func() int {
			return a.columns(156)
		}, func(cols int) {
			layout := a.browseRowsCache.layout(page, pageID, cols)
			top, _ := a.insets()
			a.underTop, a.underBottom = false, false
			rows := len(layout) + 1
			indices := make([]int, rows)
			for i := range indices {
				indices[i] = i
			}
			list := ui.List(indices, func(i int) int { return i }, func(i int, _ ui.ListRow) {
				if i == 0 {
					ui.Column().Style(style.Padding(0, 12, 0, 12)).Children(func() {
						a.startMark()
						header()
					})
					return
				}
				if i == rows-1 {
					defer a.endMark()
				}
				r := layout[i-1]
				sec := &page.Sections[r.section]
				switch r.kind {
				case rowFeature:
					// 卡片已包含分区标题，后续无标题内容仍需保持卡片行间距。
					below := float32(0)
					if i < len(layout) && layout[i].section == r.section {
						below = cardRowGap
					}
					ui.Box().Style(style.Padding(0, 12, below, 12)).Children(func() { a.featureCard(sec, pageID, r.section, now) })
				case rowTitle:
					a.browseTitle(sec, pageID, r.section == 0)
				case rowTrack:
					a.trackRow(sec.Tracks, r.from, true, "")
				default:
					a.cardRow(sec, r, cols, pageID)
				}
			})
			list.Key(a.route).KeepScrollbars(true).TrackScroll(ensureScroll(&a.trackListScroll)).
				Style(style.Grow(1), style.Padding(func() style.Edges { return style.Pad(top+pageGap, pagePadding(c)-12, 32, pagePadding(c)-12) })).
				ScrollbarInsets(style.Pad(top, 0, 0, 0))
			// 歌曲以行号和曲目下标分开存放，定位当前歌曲要先在布局里找到它的行。
			a.locateToolbar(a.locateCache.browse(page, layout, a.pl.Current()), func(at int) {
				list.ScrollTo(at, style.Center)
			})
		})
	})
}

// browseTitle 在分区还有更多内容时提供查看全部；首页推荐歌单可强制刷新。
func (a *app) browseTitle(sec *music.Section, pageID string, first bool) {
	margin := float32(24)
	if first {
		margin = 0
	}
	ui.Row().Style(style.Margin(margin, 12, 10, 12), style.Align(style.Baseline)).Children(func() {
		ui.Text(sec.Title).Style(style.FontSize(libraryTextSize(uiSectionSize)), style.FontWeight(600), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		if pageID == "" && len(sec.Playlists) > 0 {
			loading := a.library.homeLoading
			refresh := actionSquareButton(a.pal.muted, T("Refresh Recommended Playlists")).Key("refresh").Disabled(loading)
			refresh.Children(func() {
				// 加载时转圈，让点击后的重新请求看得见。
				if loading {
					ui.Spinner().Style(style.Width(13), style.Height(13))
					return
				}
				ui.Icon(iconRefresh).Style(style.Width(15), style.Height(15))
			})
			refresh.OnClick(func() {
				a.homeToast = true
				a.loadHome(a.library)
				a.modelChanged()
			})
		}
		if sec.MorePage != "" {
			morePage := sec.MorePage
			more := ui.ButtonBase().Key("more").Style(
				style.Padding(2, 8), style.Radius(6),
				ui.Animate(hoverTransition),
				style.Hover(style.Background(a.pal.hover)),
				style.Pressed(style.Background(a.pal.press), style.Scale(0.97)),
			).Label(T("See All"))
			more.Children(func() {
				ui.Text(T("See All")).Style(style.Padding(2, 6), style.FontSize(libraryTextSize(12)), style.TextColor(a.pal.muted))
			})
			more.OnClick(func() {
				a.open(route{page: pageBrowse, id: morePage})
			})
		}
	})
}

const cardRowGap = 22

// 最后一行不足时仍保持卡片列宽。
func (a *app) cardRow(sec *music.Section, r browseRow, cols int, pageID string) {
	ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.Margin(0, 12, cardRowGap, 12)).Children(func() {
		for i := r.from; i < r.to; i++ {
			switch r.kind {
			case rowAlbums:
				a.albumCard(&sec.Albums[i])
			case rowArtists:
				a.artistCard(&sec.Artists[i])
			case rowPlaylists:
				a.playlistCardOf(&sec.Playlists[i], pageID == "charts")
			case rowShows:
				a.showCard(&sec.Shows[i])
			case rowLinks:
				l := &sec.Links[i]
				linkPage := l.Page
				a.mediaCard(mediaCardSpec{
					key: mediaCardKey{"link", linkPage}, title: l.Title, cover: l.ImageURL, meta: l.Subtitle, icon: navIcon(l.Icon),
					onOpen: func() { a.open(route{page: pageBrowse, id: linkPage}) },
				})
			}
		}
	})
}

func (a *app) sectionOf(r route) *music.Section {
	page := a.library.home
	if r.id != "" {
		if d := a.library.browses[r.id]; d != nil {
			page = d.page
		}
	}
	at, err := strconv.Atoi(r.query)
	if page == nil || err != nil || at < 0 || at >= len(page.Sections) {
		return nil
	}
	return &page.Sections[at]
}

// sectionPage 展示推荐分区全部歌曲，页头使用常规封面与今日信息。
func (a *app) sectionPage() {
	c := ui.Current()
	sec := a.sectionOf(a.route)
	if sec == nil {
		a.infoState("section-gone", iconCalendar, T("This page is gone"))
		return
	}
	now := c.Now()
	a.trackRows(sec.Tracks, true, func() {
		a.detailHeader(false, func(radius float32) {
			if len(sec.Tracks) > 0 {
				a.coverFill(sec.Tracks[0].Album.ImageURL, 600, radius)
			}
		}, func() {
			ui.Text(i18n.Today(now)).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.TextColor(a.pal.muted), style.MaxLines(1))
			detailTitle(sec.Title)
			ui.Text(i18n.Songs(len(sec.Tracks))).Style(style.FontSize(libraryTextSize(13)), style.TextColor(a.pal.muted), style.MaxLines(2))
		}, func() { a.playButtons(sec.Tracks) })
	})
}
