package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
	a.bumpLib()
	offset := len(d.episodes)
	go func() {
		page, err := answered(lib.src.Show(id, offset))
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err, d.thenPlay = a.problem(lib, err, T("Couldn't load this podcast")), false
				a.bumpLib()
				return
			}
			show := page.Show
			d.show = &show
			d.episodes = append(d.episodes, page.Episodes...)
			d.page.loaded, d.page.more = true, page.More && len(page.Episodes) > 0
			a.playLoaded(d)
			a.bumpLib()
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
	a.bumpLib()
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
				a.showToast(T("Subscribed"), false)
			default:
				lib.subscribed = slices.DeleteFunc(lib.subscribed, func(s music.Show) bool { return s.ID == id })
				a.showToast(T("Unsubscribed"), false)
			}
			a.bumpLib()
		})
	}()
}

type showRowKey struct {
	kind int // 0: header, 1: episode, 2: footer
	idx  int
}

func (a *app) showPage() {
	a.ensureSignals()
	p := a.pal
	surf := settingsCardSurface(p)
	id := a.route.id
	lib := a.library
	d := lib.shows[id]
	if d == nil {
		a.loadShow(lib, id)
		d = lib.shows[id]
	}
	ui.Dynamic(func() {
		a.sigUI.libRev.Get()
		if d.show == nil {
			if !d.page.loading {
				a.centered(d.page.err, func() { a.loadShow(lib, id) })
				return
			}
			s := a.pageShimmer()
			a.trackSkeleton(s, true, func() { a.detailHeaderSkeleton(s, 136) })
			return
		}
		show := d.show
		header := func() {
			a.detailHero(show.ImageURL).Children(func() {
				ui.Box().Style(style.Width(136), style.Height(136), style.Shrink(0), style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
					a.coverFill(show.ImageURL, 600, 14)
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(T("Podcast")).Style(style.FontSize(11.5), style.Font(monoFont), style.FontWeight(600), style.LetterSpacing(0.8), style.LineHeight(1.2), style.TextColor(p.accent))
					ui.Text(show.Name).Tooltip(show.Name).Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.5), style.SingleLine(true), style.LineHeight(1.2))
					meta := show.Publisher
					if n := show.EpisodeCount; n > 0 {
						if meta != "" {
							meta += " · "
						}
						meta += episodeCount(n)
					}
					if meta != "" {
						ui.Text(meta).Style(style.FontSize(13), style.LineHeight(1.2), style.TextColor(p.muted), style.SingleLine(true))
					}
					if desc := strings.TrimSpace(show.Description); desc != "" {
						ui.Text(strings.ReplaceAll(desc, "\n", " ")).Tooltip(desc).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true), style.LineHeight(1.2))
					}
					ui.Row().Style(style.Gap(6), style.Wrap(true), style.Margin(4, 0, 0, 0)).Children(func() {
						pillButton(iconPlay, T("Play"), p.accent, p.onAccent).Key("play").Style(style.Height(32), style.Padding(0, 12), style.NoShrink(true)).OnClick(func() {
							a.playEpisodes(d)
						})
						if a.can("subscribeShow") {
							icon, label := iconPlus, T("Subscribe")
							if show.Subscribed {
								icon, label = iconCheck, T("Subscribed")
							}
							pillButton(icon, label, surf.bg, p.text).Key("subscribe").Style(
								style.Height(32), style.Padding(0, 12), style.NoShrink(true), style.BorderWidth(1), style.BorderColor(surf.border),
							).OnClick(func() {
								a.toggleSubscribe(lib, d)
							})
						}
					})
				})
			})
			a.section(T("Episodes"))
		}
		top, bottom := a.insets()
		items := func() []showRowKey {
			a.sigUI.libRev.Get()
			out := make([]showRowKey, 0, len(d.episodes)+2)
			out = append(out, showRowKey{kind: 0})
			for i := range d.episodes {
				out = append(out, showRowKey{kind: 1, idx: i})
			}
			out = append(out, showRowKey{kind: 2})
			return out
		}
		ui.List(items, func(it showRowKey) showRowKey { return it }, func(it showRowKey, _ ui.ListRow) {
			switch it.kind {
			case 0:
				ui.Column().Children(func() {
					a.startMark()
					header()
				})
			case 2:
				ui.Column().Children(func() {
					a.pageFoot(&d.page, func() { a.loadEpisodes(lib, id) })
					ui.Show(func() bool { a.sigUI.libRev.Get(); return d.page.loaded && len(d.episodes) == 0 }, func() {
						a.empty(T("No episodes yet"))
					})
					a.endMark()
				})
			default:
				if it.idx < len(d.episodes) {
					a.episodeRow(d, it.idx)
				}
			}
		}).Style(style.Grow(1), style.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12)).
			Key(a.route).TrackScroll(a.pageScroll).ScrollbarInsets(style.Pad(top, 0, bottom, 0))
	})
}

func episodeCount(n int) string {
	if n == 1 {
		return T("1 episode")
	}
	return Tf("%d episodes", n)
}

func (a *app) episodeRow(d *showData, i int) {
	a.ensureSignals()
	p := a.pal
	tr := &d.episodes[i]
	isPlaying := func() bool {
		a.sigUI.trackKeySig.Get()
		a.sigUI.playRev.Get()
		return sameTrack(a.pl.Current(), tr)
	}
	row := ui.ButtonBase().Key(tr.ID).Style(
		style.Height(60), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(12), style.Align(style.Center),
		style.BorderWidth(1),
		style.Dynamic(func() style.Attr {
			if isPlaying() {
				return style.Of(style.Background(p.accent.Alpha(0.11)), style.BorderColor(p.accent.Alpha(0.30)))
			}
			return style.Of(style.Background(style.Transparent), style.BorderColor(style.Transparent))
		}),
		style.Hover(style.Background(p.hover)),
	).FocusRing(false).Label(tr.Name).Disabled(tr.Unavailable).ContextMenu(a.songItems(tr, ""))
	row.Children(func() {
		cover := tr.Album.ImageURL
		if cover == "" {
			cover = d.show.ImageURL
		}
		a.cover(cover, 96, 40, 6)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(tr.Name).Style(
				style.FontSize(13.5), style.FontWeight(500), style.SingleLine(true),
				style.TextColor(func() style.Color {
					if isPlaying() {
						return p.accent
					}
					return p.text
				}),
			)
			if tr.Published != "" {
				ui.Text(tr.Published).Style(style.FontSize(12), style.TextColor(p.muted))
			}
		})
		ui.Show(isPlaying, func() {
			a.nowPlayingBars()
		})
		ui.Text(clock(time.Duration(tr.Duration)*time.Millisecond)).Style(style.FontSize(12), style.Font(monoFont), style.FontFeatures("tnum"), style.TextColor(p.muted))
	})
	row.OnClick(func() {
		a.playTrack(d.episodes, i)
	})
}

func (a *app) showRow(show *music.Show) {
	p := a.pal
	surf := settingsCardSurface(p)
	row := ui.ButtonBase().Key(show.ID).Style(
		style.Padding(10, 12), style.Margin(0, 0, 8, 0), style.Gap(14), style.Radius(16), style.Align(style.Center),
		style.Background(surf.bg), style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
		style.Hover(style.Background(p.hover), style.BorderColor(p.accent.Alpha(0.28))),
	).FocusRing(false).Label(show.Name)
	row.Children(func() {
		a.cover(show.ImageURL, 160, 64, 8)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(show.Name).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
			var meta []string
			if show.Publisher != "" {
				meta = append(meta, show.Publisher)
			}
			if show.EpisodeCount > 0 {
				meta = append(meta, episodeCount(show.EpisodeCount))
			}
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
			if show.Description != "" {
				ui.Text(show.Description).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
			}
		})
	})
	row.OnClick(func() {
		a.open(route{page: pageShow, id: show.ID})
	})
}

// showPane 在播放页以节目简介替代歌词。
func (a *app) showPane(tr *music.Track) {
	ui.ScrollView().Key(tr.ID).Style(style.Grow(1), style.Padding(4, 12, 48, 0)).Children(func() {
		desc := strings.TrimSpace(tr.Description)
		if desc == "" {
			desc = T("This episode has no description")
		}
		ui.Text(desc).Style(style.FontSize(15), style.LineHeight(1.7), style.TextColor(white.Alpha(0.75)))
	})
}

// loadSubscribed 首次加载已订阅节目。
func (a *app) loadSubscribed(lib *library) {
	if lib.subscribedOnce || lib.subscribedBusy {
		return
	}
	lib.subscribedBusy, lib.subscribedErr = true, ""
	a.bumpLib()
	go func() {
		shows, err := lib.src.Shows()
		a.post(func() {
			lib.subscribedBusy = false
			if err != nil {
				lib.subscribedErr = a.problem(lib, err, T("Couldn't load your podcasts"))
				a.bumpLib()
				return
			}
			lib.subscribed, lib.subscribedOnce = shows, true
			a.bumpLib()
		})
	}()
}

func (a *app) showsPage() {
	a.ensureSignals()
	c := ui.Current()
	lib := a.library
	if !lib.subscribedOnce && !lib.subscribedBusy {
		a.centered(lib.subscribedErr, func() { a.loadSubscribed(lib) })
		return
	}
	top, bottom := a.insets()
	ui.ScrollView().Key(a.route).TrackScroll(a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		a.heading(a.builtinTitle("shows"), "")
		ui.Dynamic(func() {
			a.sigUI.libRev.Get()
			c.Size().Get()
			cols := a.columns(150)
			if !lib.subscribedOnce {
				a.playlistCardsSkeleton(a.pageShimmer(), cols*2, 150, true)
				return
			}
			if len(lib.subscribed) == 0 {
				a.empty(T("Podcasts you subscribe to will show here"))
				return
			}
			ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28), style.PaddingTop(4)).Children(func() {
				for i := range lib.subscribed {
					a.showCard(&lib.subscribed[i])
				}
			})
		})
	})
}

func (a *app) showCard(show *music.Show) {
	p := a.pal
	surf := settingsCardSurface(p)
	id := show.ID
	lib := a.library
	a.coverCardWith(show.Name, show.ImageURL, iconPodcast, show.Publisher, func() { a.playShow(lib, id) }).
		Key(id).
		Style(
			style.Padding(12, 10), style.Radius(16), style.Background(surf.bg),
			style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
			style.Hover(style.BorderColor(p.accent.Alpha(0.28))),
		).
		OnClick(func() { a.open(route{page: pageShow, id: id}) })
}
