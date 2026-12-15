package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// showData 保存节目资料和分页集数，每一集都作为普通曲目播放。
type showData struct {
	show        *music.Show
	episodes    []music.Track
	page        paged
	subscribing bool // 订阅或取消订阅正在进行
	thenPlay    bool // 卡片播放按钮等待节目加载
}

func (a *app) loadShow(lib *library, id string) {
	d := lib.shows[id]
	if d == nil {
		d = &showData{}
		lib.shows[id] = d
	}
	if !d.page.loaded {
		a.loadEpisodes(lib, id)
	}
}

// loadEpisodes 分页加载节目集数。
func (a *app) loadEpisodes(lib *library, id string) {
	d := lib.shows[id]
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := len(d.episodes)
	go func() {
		page, err := answered(lib.src.Show(id, offset))
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err, d.thenPlay = a.problem(lib, err, T("Couldn't load this podcast")), false
				return
			}
			show := page.Show
			d.show = &show
			d.episodes = append(d.episodes, page.Episodes...)
			d.page.loaded, d.page.more = true, page.More && len(page.Episodes) > 0
			a.playLoaded(d)
		})
	}()
}

// playEpisodes 从已加载列表中首个可播放集数开始。
func (a *app) playEpisodes(d *showData) {
	if len(d.episodes) > 0 {
		a.pl.PlayQueue(d.episodes, 0)
	}
}

// playShow 从卡片发起播放，等待资料和集数加载后从首集开始。
func (a *app) playShow(lib *library, id string) {
	a.loadShow(lib, id)
	d := lib.shows[id]
	d.thenPlay = true
	a.playLoaded(d)
}

// playLoaded 在数据就绪后执行卡片发起的播放。
func (a *app) playLoaded(d *showData) {
	if d.thenPlay && d.show != nil && d.page.loaded {
		d.thenPlay = false
		a.playEpisodes(d)
	}
}

// toggleSubscribe 立即切换订阅，失败回滚；未登录则提示登录。
func (a *app) toggleSubscribe(lib *library, d *showData) {
	if d.show == nil || d.subscribing {
		return
	}
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	show := d.show
	sub := !show.Subscribed
	show.Subscribed, d.subscribing = sub, true
	id := show.ID
	go func() {
		err := lib.src.SubscribeShow(id, sub)
		a.post(func() {
			d.subscribing = false
			switch {
			case err != nil:
				show.Subscribed = !sub
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
			case sub:
				lib.subscribed = append([]music.Show{*show}, slices.DeleteFunc(lib.subscribed, func(s music.Show) bool { return s.ID == id })...)
				a.toast = T("Subscribed")
			default:
				lib.subscribed = slices.DeleteFunc(lib.subscribed, func(s music.Show) bool { return s.ID == id })
				a.toast = T("Unsubscribed")
			}
		})
	}()
}

func (a *app) showPage(c *ui.Context) {
	p := a.pal
	id := a.route.id
	lib := a.library
	d := lib.shows[id]
	if d == nil {
		a.loadShow(lib, id)
		d = lib.shows[id]
	}
	if d.show == nil {
		if !d.page.loading {
			a.centered(c, d.page.err, func() { a.loadShow(lib, id) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	show := d.show
	cur := a.pl.Current()
	header := func(c *ui.Context) {
		ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 8, 0).Children(func() {
			ui.Box(c).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
				a.coverFill(c, show.ImageURL, 600, 14)
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				ui.Text(c, T("Podcast")).FontSize(12).FontWeight(600).TextColor(p.accent)
				ui.Text(c, show.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
				meta := show.Publisher
				if n := show.EpisodeCount; n > 0 {
					if meta != "" {
						meta += " · "
					}
					meta += episodeCount(n)
				}
				if meta != "" {
					ui.Text(c, meta).FontSize(13).TextColor(p.muted)
				}
				if desc := strings.TrimSpace(show.Description); desc != "" {
					ui.Text(c, strings.ReplaceAll(desc, "\n", " ")).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
				}
				ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
					if pillButton(c.Key("play"), iconPlay, T("Play"), p.accent, p.onAccent).Clicked() {
						a.playEpisodes(d)
					}
					if a.can("subscribeShow") {
						icon, label := iconPlus, T("Subscribe")
						if show.Subscribed {
							icon, label = iconCheck, T("Subscribed")
						}
						if pillButton(c.Key("subscribe"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
							a.toggleSubscribe(lib, d)
						}
					}
				})
			})
		})
		a.section(c, T("Episodes"))
	}
	top, bottom := a.insets(c)
	// 视口外不构建边界标记，滚离首尾时仍保留边缘遮罩。
	a.underTop, a.underBottom = true, true
	rows := len(d.episodes) + 2
	ui.List(c.Key(a.route), &a.trackList, rows, func(i int) {
		switch i {
		case 0:
			ui.Column(c).Children(func() {
				a.startMark(c)
				header(c)
			})
		case rows - 1:
			ui.Column(c).Children(func() {
				a.pageFoot(c, &d.page, func() { a.loadEpisodes(lib, id) })
				if d.page.loaded && len(d.episodes) == 0 {
					a.empty(c, T("No episodes yet"))
				}
				a.endMark(c)
			})
		default:
			a.episodeRow(c.Key(d.episodes[i-1].ID), d, i-1, cur)
		}
	}).Grow(1).Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0)
}

func episodeCount(n int) string {
	if n == 1 {
		return T("1 episode")
	}
	return Tf("%d episodes", n)
}

func (a *app) episodeRow(c *ui.Context, d *showData, i int, cur *music.Track) {
	p := a.pal
	tr := &d.episodes[i]
	playing := sameTrack(cur, tr)
	row := ui.ButtonBase(c).Height(60).PaddingX(12).Gap(14).Radius(8).AlignItems(ui.Center).FocusRing(false).
		Label(tr.Name).Disabled(tr.Unavailable).ContextMenu(a.songItems(tr, ""))
	switch {
	case playing:
		row.Background(p.accent.Alpha(0.08))
	case row.Hovered():
		row.Background(p.hover)
	}
	row.Children(func() {
		cover := tr.Album.ImageURL
		if cover == "" {
			cover = d.show.ImageURL
		}
		a.cover(c, cover, 96, 40, 6)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			title := ui.Text(c, tr.Name).FontSize(13.5).FontWeight(500).SingleLine()
			if playing {
				title.TextColor(p.accent)
			}
			if tr.Published != "" {
				ui.Text(c, tr.Published).FontSize(12).TextColor(p.muted)
			}
		})
		if playing {
			a.nowPlayingBars(c)
		}
		ui.Text(c, clock(time.Duration(tr.Duration)*time.Millisecond)).FontSize(12).FontFeatures("tnum").TextColor(p.muted)
	})
	if row.Clicked() {
		a.playTrack(d.episodes, i)
	}
}

func (a *app) showRow(c *ui.Context, show *music.Show) {
	p := a.pal
	row := ui.ButtonBase(c).Padding(10, 12).Gap(14).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(show.Name)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		a.cover(c, show.ImageURL, 160, 64, 8)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, show.Name).FontSize(14).FontWeight(600).SingleLine()
			var meta []string
			if show.Publisher != "" {
				meta = append(meta, show.Publisher)
			}
			if show.EpisodeCount > 0 {
				meta = append(meta, episodeCount(show.EpisodeCount))
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(12.5).TextColor(p.muted).SingleLine()
			if show.Description != "" {
				ui.Text(c, show.Description).FontSize(12.5).TextColor(p.muted).SingleLine()
			}
		})
	})
	if row.Clicked() {
		a.open(route{page: pageShow, id: show.ID})
	}
}

// showPane 在播放页以节目简介替代歌词。
func (a *app) showPane(c *ui.Context, tr *music.Track) {
	ui.Scroll(c.Key(tr.ID)).Grow(1).Padding(4, 12, 48, 0).Children(func() {
		desc := strings.TrimSpace(tr.Description)
		if desc == "" {
			desc = T("This episode has no description")
		}
		ui.Text(c, desc).FontSize(15).LineHeight(1.7).TextColor(white.Alpha(0.75))
	})
}

// loadSubscribed 首次加载已订阅节目。
func (a *app) loadSubscribed(lib *library) {
	if lib.subscribedOnce || lib.subscribedBusy {
		return
	}
	lib.subscribedBusy, lib.subscribedErr = true, ""
	go func() {
		shows, err := lib.src.Shows()
		a.post(func() {
			lib.subscribedBusy = false
			if err != nil {
				lib.subscribedErr = a.problem(lib, err, T("Couldn't load your podcasts"))
				return
			}
			lib.subscribed, lib.subscribedOnce = shows, true
		})
	}()
}

func (a *app) showsPage(c *ui.Context) {
	lib := a.library
	if !lib.subscribedOnce && !lib.subscribedBusy {
		a.centered(c, lib.subscribedErr, func() { a.loadSubscribed(lib) })
		return
	}
	top, bottom := a.insets(c)
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.heading(c, a.builtinTitle("shows"), "")
		cols := a.columns(c, 150)
		if !lib.subscribedOnce {
			a.playlistCardsSkeleton(c, a.pageShimmer(c), cols*2, 150, true)
			return
		}
		if len(lib.subscribed) == 0 {
			a.empty(c, T("Podcasts you subscribe to will show here"))
			return
		}
		ui.Grid(c).Columns(cols).GapX(20).GapY(28).Children(func() {
			for i := range lib.subscribed {
				a.showCard(c.Key(lib.subscribed[i].ID), &lib.subscribed[i])
			}
		})
	})
}

func (a *app) showCard(c *ui.Context, show *music.Show) {
	id := show.ID
	lib := a.library
	if a.coverCardWith(c, show.Name, show.ImageURL, iconPodcast, show.Publisher, func() { a.playShow(lib, id) }) {
		a.open(route{page: pageShow, id: id})
	}
}
