package app

import (
	"math"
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
	a.bumpLib()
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
	a.ensureSignals()
	lib := a.library
	id := a.route.id
	ui.Dynamic(func() {
		a.sigUI.libRev.Get()
		d := lib.browses[id]
		if d == nil || d.page == nil {
			if d != nil && !d.loading {
				a.centered(d.err, func() { a.loadBrowse(lib, id, true) })
				return
			}
			a.trackSkeleton(a.pageShimmer(), true, func() {})
			return
		}
		a.browseRows(d.page, id, func() { a.browseHeader(d.page) })
	})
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
	rowHeroLinks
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
		heroLinks := s == 0 && pageID == "" && len(sec.Links) > 0 && len(sec.Tracks) == 0
		if heroLinks {
			rows = append(rows, browseRow{rowHeroLinks, s, 0, len(sec.Links)})
		} else if s == 0 && pageID == "" && len(sec.Tracks) > 0 {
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
		if !heroLinks {
			cards(rowLinks, s, len(sec.Links))
		}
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

type browseListItem struct {
	index int
	last  bool
	row   browseRow
	cols  int
}

// browseRows 让页头随内容一同滚动。
func (a *app) browseRows(page *music.Browse, pageID string, header func()) {
	a.ensureSignals()
	c := ui.Current()
	top, bottom := a.insets()
	a.underTop, a.underBottom = true, true
	now := c.Now()
	// 混合页面的卡片和分区操作也避让定位栏，防止滚动时被常驻按钮覆盖。
	rightPad := float32(pagePad - 12)
	for i, sec := range page.Sections {
		if len(sec.Tracks) > 0 && (i > 0 || pageID != "") {
			rightPad += locateRailWidth
			break
		}
	}
	itemsFn := func() []browseListItem {
		cols := a.browseColumnsWithInset(rightPad - (pagePad - 12))
		layout := a.browseRowsCache.layout(page, pageID, cols)
		items := make([]browseListItem, len(layout)+1)
		items[0] = browseListItem{index: 0, last: len(layout) == 0, cols: cols}
		for i, r := range layout {
			items[i+1] = browseListItem{index: i + 1, last: i == len(layout)-1, row: r, cols: cols}
		}
		return items
	}
	list := ui.List(itemsFn, func(it browseListItem) int { return it.index }, func(it browseListItem, _ ui.ListRow) {
		if it.index == 0 {
			ui.Column().Style(style.Padding(0, 12, 0, 12)).Children(func() {
				a.startMark()
				header()
			})
			return
		}
		if it.last {
			defer a.endMark()
		}
		r := it.row
		sec := &page.Sections[r.section]
		switch r.kind {
		case rowFeature:
			// 卡片已包含分区标题，后续无标题内容仍需保持卡片行间距。
			below := float32(0)
			layout := a.browseRowsCache.rows
			if it.index < len(layout) && layout[it.index].section == r.section {
				below = cardRowGap
			}
			ui.Box().Style(style.Padding(4, 12, below, 12)).Children(func() { a.featureCard(sec, pageID, r.section, now) })
		case rowHeroLinks:
			below := float32(0)
			layout := a.browseRowsCache.rows
			if it.index < len(layout) {
				next := layout[it.index]
				if next.kind == rowTitle {
					below = 6
				} else if next.section == r.section {
					below = cardRowGap
				}
			}
			ui.Box().Style(style.Padding(0, 12, below, 12)).Children(func() { a.heroLinksRow(sec) })
		case rowTitle:
			a.browseTitle(sec, pageID, r.section == 0)
		case rowTrack:
			a.trackRow(sec.Tracks, r.from, true, "")
		default:
			a.cardRow(sec, r, it.cols)
		}
	})
	list.Key(a.route).TrackScroll(a.pageScroll).
		Style(style.Grow(1), style.Padding(top+pageGap, rightPad, bottom+32, pagePad-12)).
		ScrollbarInsets(style.Pad(top, 0, bottom, 0))
	a.sigUI.trackScrollTo = func(i int, align style.Alignment) {
		list.ScrollTo(i, align)
	}
	// 歌曲以行号和曲目下标分开存放，定位当前歌曲要先在布局里找到它的行。
	a.browseLocateButton(page, pageID, bottom, rightPad-(pagePad-12))
}

func (a *app) browseLocateButton(page *music.Browse, pageID string, bottom, rightInset float32) {
	a.ensureSignals()
	p := a.pal
	findRow := func() int {
		layout := a.browseRowsCache.layout(page, pageID, a.browseColumnsWithInset(rightInset))
		return a.locateCache.browse(page, layout, a.pl.Current())
	}
	ui.Show(func() bool {
		a.sigUI.trackKeySig.Get()
		a.sigUI.playRev.Get()
		return findRow() >= 0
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
			if at := findRow(); at >= 0 && a.sigUI.trackScrollTo != nil {
				a.sigUI.trackScrollTo(at, style.Center)
			}
		})
	})
}

// browseTitle 在分区还有更多内容时提供查看全部；首页推荐歌单可强制刷新。
func (a *app) browseTitle(sec *music.Section, pageID string, first bool) {
	c := ui.Current()
	p := a.pal
	surf := settingsCardSurface(p)
	compactFn := func() bool { return c.Size().Get().Height <= 620 }
	ui.Row().Style(
		style.Gap(8), style.Align(style.Center),
		style.Dynamic(func() style.Attr {
			top := float32(28)
			bottom := float32(12)
			if compactFn() {
				top = 12
				bottom = 6
			}
			if first {
				top = 0
			}
			return style.Margin(top, 12, bottom, 12)
		}),
	).Children(func() {
		ui.Text(sec.Title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		if pageID == "" && len(sec.Playlists) > 0 {
			loading := func() bool {
				a.sigUI.libRev.Get()
				return a.library.homeLoading
			}
			refresh := ui.ButtonBase().Key("refresh").Style(
				style.Width(28), style.Height(28), style.NoShrink(true), style.Radius(14),
				style.Align(style.Center), style.Justify(style.Center), style.TextColor(p.muted),
				style.Background(surf.bg), style.BorderWidth(1), style.BorderColor(surf.border),
				style.Hover(style.Background(p.hover), style.TextColor(p.accent), style.BorderColor(p.accent.Alpha(0.25))),
				style.Pressed(style.Scale(0.95)), ui.Animate(btnTransition),
			).Label(T("Refresh Recommended Playlists")).Disabled(loading)
			refresh.Children(func() {
				// 加载时转圈，让点击后的重新请求看得见。
				ui.Show(loading, func() {
					ui.Spinner().Style(style.Width(15), style.Height(15))
				}, func() {
					ui.Icon(iconRefresh).Style(style.Width(16), style.Height(16))
				})
			})
			refresh.OnClick(func() {
				a.homeToast = true
				a.loadHome(a.library)
				a.bumpLib()
			})
		}
		if sec.MorePage != "" {
			morePage := sec.MorePage
			more := ui.ButtonBase().Key("more").Style(
				style.Height(26), style.Padding(0, 11), style.NoShrink(true), style.Radius(13),
				style.Align(style.Center), style.Justify(style.Center), style.TextColor(p.muted),
				style.Background(surf.bg), style.BorderWidth(1), style.BorderColor(surf.border),
				style.Hover(style.Background(p.hover), style.TextColor(p.accent), style.BorderColor(p.accent.Alpha(0.25))),
				style.Pressed(style.Scale(0.97)), ui.Animate(btnTransition),
			).Label(T("See All"))
			more.Children(func() {
				ui.Text(T("See All")).Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true))
			})
			more.OnClick(func() {
				a.open(route{page: pageBrowse, id: morePage})
			})
		}
	})
}

const cardRowGap = 28

// browseColumns fits four cards in the default desktop layout without shrinking below 152 DIPs.
func (a *app) browseColumns() int {
	return a.browseColumnsWithInset(0)
}

func (a *app) browseColumnsWithInset(rightInset float32) int {
	w := float32(1180)
	if a.sigUI.winSize != nil {
		w = a.sigUI.winSize.Get().Width
	} else {
		w = ui.Current().Size().Get().Width
	}
	inner := w - a.activeSidebarWidth() - a.activeCompanionWidth(w) - 2*pagePad - rightInset
	if inner >= 4*152+3*16 {
		return max(4, int((inner+16)/(152+16)))
	}
	return max(1, int((inner+20)/(152+20)))
}

// 最后一行不足时仍保持卡片列宽。
func (a *app) cardRow(sec *music.Section, r browseRow, cols int) {
	gap := float32(20)
	if cols >= 4 {
		gap = 16
	}
	ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(gap), style.Padding(4, 12, cardRowGap, 12)).Children(func() {
		for i := r.from; i < r.to; i++ {
			switch r.kind {
			case rowAlbums:
				a.albumCard(&sec.Albums[i]).Key(i)
			case rowArtists:
				a.artistCard(&sec.Artists[i]).Key(i)
			case rowPlaylists:
				a.playlistCard(&sec.Playlists[i])
			case rowShows:
				a.showCard(&sec.Shows[i])
			case rowLinks:
				l := &sec.Links[i]
				targetPage := l.Page
				a.coverCardWith(l.Title, l.ImageURL, navIcon(l.Icon), l.Subtitle, nil).Key(i).OnClick(func() {
					a.open(route{page: pageBrowse, id: targetPage})
				})
			}
		}
	})
}

// heroLinksRow gives source-provided home destinations the same horizontal glass hierarchy as daily mixes.
func (a *app) heroLinksRow(sec *music.Section) {
	a.ensureSignals()
	c := ui.Current()
	p := a.pal
	compactFn := func() bool { return c.Size().Get().Height <= 620 }
	heightFn := func() style.Length {
		if compactFn() {
			return style.Px(98)
		}
		return style.Px(114)
	}
	alpha := float32(0.12)
	bg, rim := white.Alpha(0.84), style.RGBA(28, 27, 25, 0.08)
	circleBG, circleRim, circleText := style.RGBA(28, 27, 25, 0.06), style.RGBA(28, 27, 25, 0.10), p.text
	if p.dark {
		alpha = 0.24
		bg, rim = white.Alpha(0.042), white.Alpha(0.10)
		circleBG, circleRim, circleText = white.Alpha(0.09), white.Alpha(0.18), white
	}
	h, _, _ := hsv(float64(p.accent.R)/255, float64(p.accent.G)/255, float64(p.accent.B)/255)
	ui.Row().Style(style.Height(heightFn), style.Gap(14)).Children(func() {
		for i, link := range sec.Links {
			fallback := p.accent
			if i > 0 {
				fallback = hsvColor(math.Mod(h+140, 360), 0.6, 0.9)
			}
			card := dailyBentoCard(p, heightFn).Key(i).Label(link.Title).Style(style.Background(bg), style.BorderColor(rim))
			card.Children(func() {
				tint := func() style.Color {
					art := a.art.get(sized(link.ImageURL, 400), true)
					if art != nil && !art.failed {
						return art.tint
					}
					return fallback
				}
				glow := ui.Box().Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(18),
				).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
					color := tint()
					pt.FillRadialGradient(r, ui.RadialGradient{
						Center: ui.Point{X: 0.16, Y: 0.32}, Radius: 220, Oklab: true,
						Stops: []ui.GradientStop{{Color: color.Alpha(alpha), At: 0}, {Color: color.Alpha(0), At: 1}},
					}, 18)
				})
				ui.Effect(func() { a.sigUI.artRev.Get(); glow.Repaint() })
				ui.Row().Style(
					style.Grow(1), style.MinWidth(0), style.Gap(16), style.Align(style.Center),
					style.Dynamic(func() style.Attr {
						if compactFn() {
							return style.Padding(10, 14)
						}
						return style.Padding(14, 18)
					}),
				).Children(func() {
					coverStyle := style.Of(
						style.NoShrink(true), style.Radius(12), style.BorderWidth(1), style.BorderColor(white.Alpha(0.18)),
						style.Shadow(style.BoxShadow{Y: 5, Blur: 14, Spread: -5, Color: p.cardShade}),
						style.Dynamic(func() style.Attr {
							if compactFn() {
								return style.Of(style.Width(64), style.Height(64))
							}
							return style.Of(style.Width(76), style.Height(76))
						}),
					)
					if link.ImageURL != "" {
						a.cover(link.ImageURL, 400, 76, 12).Style(coverStyle)
					} else {
						ui.Box().Style(
							coverStyle, style.Align(style.Center), style.Justify(style.Center), style.TextColor(white),
							ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
								{Color: fallback, At: 0}, {Color: fallback.Mix(p.text, 0.25), At: 1},
							}}),
						).Children(func() { ui.Icon(navIcon(link.Icon)).Style(style.Width(28), style.Height(28)) })
					}
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
						ui.Text(link.Title).Style(style.FontSize(17), style.FontWeight(700), style.SingleLine(true))
						ui.Text(link.Subtitle).Style(style.FontSize(12), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.35))
					})
					ui.Box().Style(
						style.Width(34), style.Height(34), style.NoShrink(true), style.Radius(17),
						style.Align(style.Center), style.Justify(style.Center), style.TextColor(circleText),
						style.Background(circleBG), style.BorderWidth(1), style.BorderColor(circleRim),
					).PassThrough(true).Children(func() { ui.Icon(iconPlay).Style(style.Width(13), style.Height(13)) })
				})
			})
			card.OnClick(func() { a.open(route{page: pageBrowse, id: link.Page}) })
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
