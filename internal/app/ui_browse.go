package app

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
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

func (a *app) browsePage() {
	lib := a.library
	id := a.route.id
	d := lib.browses[id]
	if d == nil || d.page == nil {
		if d != nil && !d.loading {
			a.centered(d.err, func() {
				a.loadBrowse(lib, id, true)
				a.modelChanged()
			})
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
	c := ui.Current()
	now := c.Now()
	ui.DynamicOn(func() int {
		return a.columns(156)
	}, func(cols int) {
		layout := a.browseRowsCache.layout(page, pageID, cols)
		top, bottom := a.insets()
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
				a.cardRow(sec, r, cols)
			}
		})
		list.Key(a.route).TrackScroll(ensureScroll(&a.trackListScroll)).
			Style(style.Grow(1), style.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12)).
			ScrollbarInsets(style.Pad(top, 0, bottom, 0))
		// 歌曲以行号和曲目下标分开存放，定位当前歌曲要先在布局里找到它的行。
		a.locateButton(a.locateCache.browse(page, layout, a.pl.Current()), bottom, func(at int) {
			list.ScrollTo(at, style.Center)
		})
	})
}

// browseTitle 在分区还有更多内容时提供查看全部；首页推荐歌单可强制刷新。
func (a *app) browseTitle(sec *music.Section, pageID string, first bool) {
	margin := float32(34)
	if first {
		margin = 0
	}
	ui.Row().Style(style.Margin(margin, 12, 14, 12), style.Align(style.Baseline)).Children(func() {
		ui.Text(sec.Title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		if pageID == "" && len(sec.Playlists) > 0 {
			loading := a.library.homeLoading
			refresh := roundButton(16, a.pal.muted, T("Refresh Recommended Playlists")).Key("refresh").Disabled(loading)
			refresh.Children(func() {
				// 加载时转圈，让点击后的重新请求看得见。
				if loading {
					ui.Spinner().Style(style.Width(15), style.Height(15))
					return
				}
				ui.Icon(iconRefresh).Style(style.Width(16), style.Height(16))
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
				style.Hover(style.Background(a.pal.hover)),
			).FocusRing(false).Label(T("See All"))
			more.Children(func() {
				ui.Text(T("See All")).Style(style.FontSize(13), style.TextColor(a.pal.muted))
			})
			more.OnClick(func() {
				a.open(route{page: pageBrowse, id: morePage})
			})
		}
	})
}

const cardRowGap = 28

// 最后一行不足时仍保持卡片列宽。
func (a *app) cardRow(sec *music.Section, r browseRow, cols int) {
	ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.Margin(0, 12, cardRowGap, 12)).Children(func() {
		for i := r.from; i < r.to; i++ {
			switch r.kind {
			case rowAlbums:
				a.albumCard(&sec.Albums[i])
			case rowArtists:
				a.artistCard(&sec.Artists[i])
			case rowPlaylists:
				a.playlistCard(&sec.Playlists[i])
			case rowShows:
				a.showCard(&sec.Shows[i])
			case rowLinks:
				l := &sec.Links[i]
				linkPage := l.Page
				a.coverCardWith(l.Title, l.ImageURL, navIcon(l.Icon), l.Subtitle, nil).Key(linkPage).OnClick(func() {
					a.open(route{page: pageBrowse, id: linkPage})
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

// sectionPage 展示推荐分区全部歌曲，页头沿用封面配色与日期布局。
func (a *app) sectionPage() {
	c := ui.Current()
	sec := a.sectionOf(a.route)
	if sec == nil {
		a.centered(T("This page is gone"), nil)
		return
	}
	p := a.pal
	now := c.Now()
	about := i18n.Songs(len(sec.Tracks))
	a.trackRows(sec.Tracks, true, func() {
		ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
			a.dayCover(sec.Tracks, now)
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				ui.Text(i18n.Today(now)).Style(style.FontSize(12), style.FontWeight(600), style.LetterSpacing(0.3), style.TextColor(p.muted), style.MaxLines(1))
				ui.Text(sec.Title).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
				ui.Text(about).Style(style.FontSize(13), style.TextColor(p.muted), style.MaxLines(2))
				ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() { a.playButtons(sec.Tracks) })
			})
		})
	})
}
