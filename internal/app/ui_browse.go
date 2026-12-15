package app

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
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
	d.loading, d.err = true, ""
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
			d.page, d.at = b, time.Now()
			recordPageLoad("browse", lib.id, page, "ready", started)
		})
	}()
}

func (a *app) browsePage(c *ui.Context) {
	lib := a.library
	id := a.route.id
	d := lib.browses[id]
	if d == nil || d.page == nil {
		if d != nil && !d.loading {
			a.centered(c, d.err, func() { a.loadBrowse(lib, id, true) })
			return
		}
		a.trackSkeleton(c, a.pageShimmer(c), true, func(c *ui.Context) {})
		return
	}
	a.browseRows(c, d.page, id, func(c *ui.Context) { a.browseHeader(c, d.page) })
}

// browseHeader 显示页面标题和副标题。
func (a *app) browseHeader(c *ui.Context, page *music.Browse) {
	a.heading(c, page.Title, page.Subtitle)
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
func (a *app) browseRows(c *ui.Context, page *music.Browse, pageID string, header func(c *ui.Context)) {
	cols := a.columns(c, 156)
	layout := a.browseRowsCache.layout(page, pageID, cols)
	top, bottom := a.insets(c)
	a.underTop, a.underBottom = true, true
	rows := len(layout) + 1
	now := c.Now()
	ui.List(c.Key(a.route), &a.trackList, rows, func(i int) {
		if i == 0 {
			ui.Column(c).PaddingX(12).Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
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
			ui.Box(c).Padding(0, 12, below, 12).Children(func() { a.featureCard(c, sec, pageID, r.section, now) })
		case rowTitle:
			a.browseTitle(c, sec, pageID, r.section == 0)
		case rowTrack:
			a.trackRow(c, sec.Tracks, r.from, true, "")
		default:
			a.cardRow(c, sec, r, cols)
		}
	}).Grow(1).Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0)
	// 歌曲以行号和曲目下标分开存放，定位当前歌曲要先在布局里找到它的行。
	a.locateButton(c, a.locateCache.browse(page, layout, a.pl.Current()), bottom)
}

// browseTitle 在分区还有更多内容时提供查看全部；首页推荐歌单可强制刷新。
func (a *app) browseTitle(c *ui.Context, sec *music.Section, pageID string, first bool) {
	margin := float32(34)
	if first {
		margin = 0
	}
	ui.Row(c).Margin(margin, 12, 14, 12).AlignItems(ui.Baseline).Children(func() {
		ui.Text(c, sec.Title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Grow(1).Shrink(1).MinWidth(0)
		if pageID == "" && len(sec.Playlists) > 0 {
			loading := a.library.homeLoading
			refresh := roundButton(c.Key("refresh-recommended"), 16, a.pal.muted, T("Refresh Recommended Playlists")).Disabled(loading)
			refresh.Children(func() {
				// 加载时转圈，让点击后的重新请求看得见。
				if loading {
					ui.Spinner(c).Size(15, 15)
					return
				}
				ui.Icon(c, iconRefresh).Size(16, 16)
			})
			if refresh.Clicked() {
				a.homeToast = true
				a.loadHome(a.library)
			}
		}
		if sec.MorePage != "" {
			more := ui.ButtonBase(c.Key("more")).Padding(2, 8).Radius(6).FocusRing(false).Label(T("See All"))
			if more.Hovered() {
				more.Background(a.pal.hover)
			}
			more.Children(func() { ui.Text(c, T("See All")).FontSize(13).TextColor(a.pal.muted) })
			if more.Clicked() {
				a.open(route{page: pageBrowse, id: sec.MorePage})
			}
		}
	})
}

const cardRowGap = 28

// 最后一行不足时仍保持卡片列宽。
func (a *app) cardRow(c *ui.Context, sec *music.Section, r browseRow, cols int) {
	ui.Grid(c).Columns(cols).GapX(20).Margin(0, 12, cardRowGap, 12).Children(func() {
		for i := r.from; i < r.to; i++ {
			switch r.kind {
			case rowAlbums:
				a.albumCard(c.Key(sec.Albums[i].ID), &sec.Albums[i])
			case rowArtists:
				a.artistCard(c.Key(sec.Artists[i].ID), &sec.Artists[i])
			case rowPlaylists:
				a.playlistCard(c.Key(sec.Playlists[i].ID), &sec.Playlists[i])
			case rowShows:
				a.showCard(c.Key(sec.Shows[i].ID), &sec.Shows[i])
			case rowLinks:
				l := &sec.Links[i]
				if a.coverCardWith(c.Key(l.Page), l.Title, l.ImageURL, navIcon(l.Icon), l.Subtitle, nil) {
					a.open(route{page: pageBrowse, id: l.Page})
				}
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

// sectionPage 展示推荐分区全部歌曲，页头沿用封面配色与日期布局。
func (a *app) sectionPage(c *ui.Context) {
	sec := a.sectionOf(a.route)
	if sec == nil {
		a.centered(c, T("This page is gone"), nil)
		return
	}
	p := a.pal
	now := c.Now()
	about := i18n.Songs(len(sec.Tracks))
	a.trackRows(c, sec.Tracks, true, func(c *ui.Context) {
		ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
			a.dayCover(c, sec.Tracks, now)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				ui.Text(c, i18n.Today(now)).FontSize(12).FontWeight(600).LetterSpacing(0.3).TextColor(p.muted).MaxLines(1)
				ui.Text(c, sec.Title).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
				ui.Text(c, about).FontSize(13).TextColor(p.muted).MaxLines(2)
				ui.Row(c).Gap(10).Margin(8, 0, 0, 0).Children(func() { a.playButtons(c, sec.Tracks) })
			})
		})
	})
}
