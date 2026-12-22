package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 电台通过音源 StationNext 持续取歌；播放器名称编码音源、站点及显示名，供重启恢复。

// radioName 将电台信息编码为播放器名称。
func radioName(src string, st *music.Station) string {
	return src + "\x00" + st.ID + "\x00" + st.Name
}

// radioParts 解析播放器中的电台名称。
func radioParts(name string) (src, id, label string) {
	parts := strings.SplitN(name, "\x00", 3)
	if len(parts) != 3 {
		return "", "", ""
	}
	return parts[0], parts[1], parts[2]
}

func radioLabel(name string) string {
	_, _, label := radioParts(name)
	return label
}

func playable(tracks []music.Track) []music.Track {
	var out []music.Track
	for _, t := range tracks {
		if !t.Unavailable {
			out = append(out, t)
		}
	}
	return out
}

// radioFeed 在协程中取歌，再由主线程调用 got；失败时返回空结果。
func (a *app) radioFeed(name string) func(got func([]music.Track)) {
	return func(got func([]music.Track)) {
		src, id, _ := radioParts(name)
		lib := a.libOf(src)
		if lib == nil {
			got(nil)
			return
		}
		go func() {
			// 本批可能全不可播，此时再取一批。
			var tracks []music.Track
			var err error
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				var more []music.Track
				more, err = lib.src.StationNext(id)
				if err != nil {
					break
				}
				tracks = playable(more)
			}
			a.post(func() {
				if err != nil {
					a.problem(lib, err, T("The station didn't answer"))
				}
				got(tracks)
			})
		}()
	}
}

// playStation 播放目标电台，若已在播放则继续。
func (a *app) playStation(lib *library, st *music.Station) {
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	name := radioName(lib.id, st)
	if a.pl.Radio() == name {
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.radioStarting = name
	a.modelChanged()
	feed := a.radioFeed(name)
	feed(func(tracks []music.Track) {
		if a.radioStarting != name {
			return
		}
		a.radioStarting = ""
		if len(tracks) == 0 {
			a.showToast(T("This station can't play right now. Try again later."), true)
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
	})
}

// exitRadio 退出电台但保留当前歌曲播放。
func (a *app) exitRadio() {
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	a.toast = Tf("Left %s", radioLabel(name))
	a.modelChanged()
}

// loadStations 首次加载音源电台。
func (a *app) loadStations(lib *library) {
	if lib.stationsBusy || lib.stationsOnce {
		return
	}
	lib.stationsBusy = true
	generation := lib.contentGeneration
	go func() {
		stations, err := lib.src.Stations()
		a.post(func() {
			if lib.contentGeneration != generation {
				return
			}
			lib.stationsBusy = false
			if err != nil {
				lib.stationsErr = a.problem(lib, err, T("Couldn't load the stations"))
				return
			}
			lib.stations, lib.stationsOnce, lib.stationsErr = stations, true, ""
		})
	}()
}

// stationsPage 展示当前电台或开始入口，并列出音源其他电台。
func (a *app) stationsPage() {
	lib := a.library
	if !lib.stationsOnce {
		retry := func() {
			a.loadStations(lib)
			a.modelChanged()
		}
		if lib.stationsErr != "" {
			a.centered(lib.stationsErr, retry, lib.stationsBusy)
			return
		}
		if !lib.stationsBusy {
			a.centered(lib.stationsErr, retry)
			return
		}
	}
	header := func() {
		// 少量电台在标题旁切换，较多时使用卡片下方网格。
		few := len(lib.stations) > 1 && len(lib.stations) <= maxSwitchedStations
		ui.Row().Style(style.Align(style.End)).Children(func() {
			ui.Box().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() { a.heading(a.builtinTitle("stations"), T("Music without end")) })
			if few {
				a.stationSwitch(lib)
			}
		})
	}
	if !lib.stationsOnce {
		a.collectionSkeleton(a.pageShimmer(), collectionSkeletonSpec{grid: true, minWidth: 156, header: header})
		return
	}
	stations := lib.stations
	if len(stations) > 0 {
		afterHeading := header
		header = func() {
			afterHeading()
			a.radioCard(lib)
			if len(stations) > maxSwitchedStations {
				a.section(T("Stations"))
			}
		}
	}
	count := 0
	if len(stations) > maxSwitchedStations {
		count = len(stations)
	}
	empty := ""
	if len(stations) == 0 {
		empty = T("No stations yet")
	}
	a.virtualCollection(collectionSpec{
		grid: true, minWidth: 156, count: count,
		itemKey: func(i int) string { return stations[i].ID },
		header:  header,
		item:    func(i int) { a.stationCard(&stations[i]) },
		footer:  func() { a.collectionStatus(empty) },
	})
}

const maxSwitchedStations = 4

// stationSwitch 在电台播放中改选时立即切台。
func (a *app) stationSwitch(lib *library) {
	src, playing, _ := radioParts(a.pl.Radio())
	labels := make([]string, len(lib.stations))
	for i, st := range lib.stations {
		labels[i] = st.Name
		if src == lib.id && st.ID == playing {
			a.stationAt = i
		}
	}
	a.stationAt = min(a.stationAt, len(labels)-1)
	at := a.stationAt
	ui.Box().Style(style.Margin(0, 0, 22, 0)).Children(func() {
		segmented(at, func(next int) {
			a.stationAt = next
			a.modelChanged()
			if src == lib.id {
				a.playStation(lib, &lib.stations[next])
			}
		}, labels...)
	})
}

// stationCard 点击后播放电台。
func (a *app) stationCard(st *music.Station) {
	lib := a.library
	station := *st
	a.mediaCard(mediaCardSpec{
		key: mediaCardKey{"station", station.ID}, title: station.Name, meta: station.Description, icon: iconRadio,
		onPlay: func() { a.playStation(lib, &station) },
		onOpen: func() { a.playStation(lib, &station) },
	})
}

// radioCard 显示当前电台歌曲，未播放时提供首个电台入口。
func (a *app) radioCard(lib *library) {
	c := ui.Current()
	pl := a.pl
	p := a.pal
	src, _, _ := radioParts(pl.Radio())
	onRadio := src == lib.id
	var tr *music.Track
	if onRadio {
		tr = pl.Current()
	}
	card := ui.Box().Key("radio-card").Role(ui.RoleRegion).Label(T("Radio")).Style(
		style.Width(style.Fill), style.Radius(uiPanelRadius), style.BorderWidth(1), style.BorderColor(p.hairline),
		style.Background(p.raised), style.TextColor(p.text),
	)
	card.Children(func() {
		type bannerLayout struct {
			pad, gap, cover, scale float32
		}
		ui.DynamicOn(func() bannerLayout {
			cover := detailCoverSize(c)
			pad, gap := float32(16), float32(12)
			if mainContentWidth(c) < 700 {
				pad, gap = 12, 12
			}
			return bannerLayout{pad: pad, gap: gap, cover: cover, scale: max(1, c.Preferences().TextScale)}
		}, func(k bannerLayout) {
			ui.Row().Style(style.Padding(k.pad), style.Gap(k.gap), style.Align(style.Start)).Children(func() {
				a.radioCovers(tr, k.cover)
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
					first := &lib.stations[min(a.stationAt, len(lib.stations)-1)]
					label := first.Name
					if onRadio {
						label = radioLabel(pl.Radio())
					}
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						ui.Icon(iconRadio).Style(style.Width(13), style.Height(13), style.NoShrink(true), style.TextColor(p.muted))
						ui.Text(label).TooltipTruncated().Style(style.FontSize(libraryTextSize(12)), style.FontWeight(500), style.TextColor(p.muted), style.MaxLines(1), style.MinWidth(0), style.Shrink(1))
					})
					if tr == nil {
						ui.Text(T("Hear something new")).Style(style.FontSize(libraryTextSize(18)), style.FontWeight(600), style.LineHeight(1.25), style.LetterSpacing(-0.2), style.MaxLines(2), style.MinWidth(0))
						if first.Description != "" {
							ui.Text(first.Description).TooltipTruncated().Style(style.FontSize(libraryTextSize(12.5)), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.MinWidth(0))
						}
						ui.Row().Style(style.Wrap(true), style.Margin(8, 0, 0, 0)).Children(func() {
							label := T("Start Listening")
							if a.radioStarting != "" {
								label = T("Tuning in…")
							}
							a.heroAction(iconPlay, label, p.accent, p.onAccent, true).Key("start-radio").OnClick(func() {
								a.playStation(lib, first)
							})
						})
						return
					}
					ui.Text(tr.Name).TooltipTruncated().Style(style.FontSize(libraryTextSize(18)), style.FontWeight(600), style.LineHeight(1.25), style.LetterSpacing(-0.2), style.MaxLines(2), style.MinWidth(0))
					switch {
					case pl.Loading():
						ui.Text(T("Buffering…")).Style(style.FontSize(libraryTextSize(12.5)), style.TextColor(p.muted), style.MaxLines(1))
					case pl.Err() != "":
						ui.Text(pl.Err()).Tooltip(pl.Err()).Style(style.FontSize(libraryTextSize(12.5)), style.TextColor(p.accent), style.MaxLines(2), style.LineHeight(1.35), style.MinWidth(0))
					default:
						a.artistLinks(tr, p.muted, p.text, true).Style(style.FontSize(libraryTextSize(12.5)), style.MaxLines(2), style.LineHeight(1.35), style.MinWidth(0))
					}
					ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(10, 0, 0, 0)).Children(func() {
						a.likeButton(tr, 16, p.muted)
						play := ui.ButtonBase().Key("play").Style(
							style.Width(40), style.Height(40), style.Align(style.Center), style.Justify(style.Center),
							style.Radius(999), style.Background(p.accent), style.TextColor(p.onAccent),
							ui.Animate(&ui.Transition{Animation: hoverAnim, Colors: true, Pose: true}),
							style.Hover(style.Background(p.accent.Mix(p.onAccent, 0.12))),
							style.Pressed(style.Scale(0.97)),
						).Label(T("Play/Pause"))
						play.Children(func() {
							playPauseReactive(func() bool {
								a.watchPlay()
								return pl.Playing()
							}, 18)
						})
						play.OnClick(func() {
							pl.TogglePlay()
						})
						actionIconButton(iconNext, p.muted, T("Next")).Key("next").OnClick(func() {
							pl.Next()
						})
					})
				})
			})
		})
	})
}

// radioCovers 在当前封面后静态叠放略偏移的下一张封面，不随播放旋转或弹跳。
func (a *app) radioCovers(tr *music.Track, size float32) {
	p := a.pal
	ui.Box().Key("radio-covers").Style(style.Width(size+8), style.Height(size+8), style.NoShrink(true)).Children(func() {
		var next *music.Track
		if tr != nil {
			if order, at := a.pl.PlayOrder(); at >= 0 && at+1 < len(order) {
				next = &a.pl.Queue()[order[at+1]]
			}
		}
		if next != nil {
			back := ui.Box().Key("back-"+next.ID).Style(
				style.Position(style.Absolute), style.Top(8), style.Left(8),
				style.Width(size), style.Height(size), style.Radius(10),
				style.Background(p.hover), style.BorderWidth(1), style.BorderColor(p.hairline), style.Opacity(0.65),
			)
			back.Children(func() { a.coverFill(next.Album.ImageURL, 400, 12) })
		}
		front := ui.Box().Key("front").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0),
			style.Width(size), style.Height(size), style.Radius(10),
			style.Background(p.hover), style.BorderWidth(1), style.BorderColor(p.hairline),
		)
		if tr == nil {
			front.Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconRadio).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(p.muted))
			})
			return
		}
		front.Children(func() { a.coverFill(tr.Album.ImageURL, 600, 10) })
	})
}
