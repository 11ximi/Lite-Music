package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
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
	lib.stationsBusy, lib.stationsErr = true, ""
	go func() {
		stations, err := lib.src.Stations()
		a.post(func() {
			lib.stationsBusy = false
			if err != nil {
				lib.stationsErr = a.problem(lib, err, T("Couldn't load the stations"))
				return
			}
			lib.stations, lib.stationsOnce = stations, true
		})
	}()
}

// stationsPage 展示当前电台或开始入口，并列出音源其他电台。
func (a *app) stationsPage() {
	lib := a.library
	if !lib.stationsOnce && !lib.stationsBusy {
		a.centered(lib.stationsErr, func() {
			a.loadStations(lib)
			a.modelChanged()
		})
		return
	}
	top, bottom := a.insets()
	a.underTop, a.underBottom = false, false
	ui.ScrollView().Key(a.route).TrackScroll(ensureScroll(&a.pageScroll)).Style(s.Grow(1), s.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(s.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		// 少量电台在标题旁切换，较多时使用卡片下方网格。
		few := len(lib.stations) > 1 && len(lib.stations) <= maxSwitchedStations
		ui.Row().Style(s.Align(s.End)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() { a.heading(a.builtinTitle("stations"), T("Music without end")) })
			if few {
				a.stationSwitch(lib)
			}
		})
		if !lib.stationsOnce {
			ui.DynamicOn(func() int { return a.columns(156) }, func(cols int) {
				a.playlistCardsSkeleton(a.pageShimmer(), cols, 156, false)
			})
			return
		}
		if len(lib.stations) == 0 {
			a.empty(T("No stations yet"))
			return
		}
		a.radioCard(lib)
		if len(lib.stations) <= maxSwitchedStations {
			return
		}
		a.section(T("Stations"))
		ui.Box().Style(
			s.Dynamic(func() s.Attr {
				return s.Columns(s.Repeat(a.columns(156), s.Fr(1)))
			}),
			s.GapX(20), s.GapY(28),
		).Children(func() {
			for i := range lib.stations {
				a.stationCard(&lib.stations[i])
			}
		})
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
	ui.Box().Style(s.Margin(0, 0, 22, 0)).Children(func() {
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
	a.coverCardWith(station.Name, "", iconRadio, station.Description, func() { a.playStation(lib, &station) }).Key(station.ID).OnClick(func() {
		a.playStation(lib, &station)
	})
}

// radioCard 显示当前电台歌曲，未播放时提供首个电台入口。
func (a *app) radioCard(lib *library) {
	pl := a.pl
	src, _, _ := radioParts(pl.Radio())
	onRadio := src == lib.id
	var tr *music.Track
	if onRadio {
		tr = pl.Current()
	}
	var art *artwork
	if tr != nil {
		art = a.art.get(sized(tr.Album.ImageURL, 600), true)
	}
	card := ui.Box().Key("radio-card").Style(s.Height(320), s.Radius(24), s.Background(s.Hex("#232328")), s.TextColor(white), s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 44, Spread: -16, Color: a.pal.cardShade}))
	bd := backdrop(art)
	card.Children(func() {
		if bd == nil {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(24), ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, From: s.Oklch(0.42, 0.14, 20), To: s.Oklch(0.3, 0.1, 300)}))
		}
		artImage(bd, 24, 1)
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(24), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: s.RGBA(0, 0, 0, 0.35), At: 0},
			{Color: s.RGBA(0, 0, 0, 0.1), At: 1},
		}}))
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(36, 40), s.Gap(40), s.Align(s.Center)).Children(func() {
			a.radioCovers(tr)
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
				first := &lib.stations[min(a.stationAt, len(lib.stations)-1)]
				label := first.Name
				if onRadio {
					label = radioLabel(pl.Radio())
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconRadio).Style(s.Width(14), s.Height(14), s.TextColor(white.Alpha(0.75)))
					ui.Text(label).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(white.Alpha(0.75)))
				})
				if tr == nil {
					ui.Text(T("Hear something new")).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6))
					if first.Description != "" {
						ui.Text(first.Description).Style(s.FontSize(13.5), s.TextColor(white.Alpha(0.75)), s.MaxLines(2))
					}
					ui.Row().Style(s.Margin(18, 0, 0, 0)).Children(func() {
						label := T("Start Listening")
						if a.radioStarting != "" {
							label = T("Tuning in…")
						}
						pillButton(iconPlay, label, white, s.Hex("#1d1d1f")).Key("start-radio").OnClick(func() {
							a.playStation(lib, first)
						})
					})
					return
				}
				ui.Text(tr.Name).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
				switch {
				case pl.Loading():
					ui.Text(T("Buffering…")).Style(s.FontSize(14), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
				case pl.Err() != "":
					ui.Text(pl.Err()).Style(s.FontSize(14), s.TextColor(white), s.SingleLine(true))
				default:
					a.artistLinks(tr, white.Alpha(0.7), white, true).Style(s.FontSize(14), s.SingleLine(true))
				}
				ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Margin(20, 0, 0, -8)).Children(func() {
					a.likeButton(tr, 20, white.Alpha(0.8))
					play := ui.ButtonBase().Key("play").Style(
						s.Width(56), s.Height(56), s.Align(s.Center), s.Justify(s.Center),
						s.Radius(999), s.Background(white), s.TextColor(s.Hex("#1d1d1f")),
						ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
						s.Hover(s.Scale(1.05)),
						s.Pressed(s.Scale(0.92)),
					).Label(T("Play/Pause"))
					play.Children(func() {
						playPauseReactive(func() bool {
							a.watchPlay()
							return pl.Playing()
						}, 22)
					})
					play.OnClick(func() {
						pl.TogglePlay()
					})
					iconButton(iconNext, 20, white.Alpha(0.8), T("Next")).Key("next").OnClick(func() {
						pl.Next()
					})
				})
			})
		})
	})
}

// radioCovers 在当前封面后叠放略倾斜的下一张封面。
func (a *app) radioCovers(tr *music.Track) {
	const size = 232
	ui.Box().Style(s.Width(size+36), s.Height(size), s.NoShrink(true)).Children(func() {
		var next *music.Track
		if tr != nil {
			if order, at := a.pl.PlayOrder(); at >= 0 && at+1 < len(order) {
				next = &a.pl.Queue()[order[at+1]]
			}
		}
		if next != nil {
			back := ui.Box().Key(next.ID).Style(
				s.Position(s.Absolute), s.Top(16), s.Left(36),
				s.Width(size-32), s.Height(size-32), s.Radius(14),
				s.Opacity(0.55), s.Background(white.Alpha(0.12)),
				s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -8, Color: s.RGBA(0, 0, 0, 0.4)}),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}, Pose: true}),
				s.Pose(s.Transform{Rotate: 6, X: 14}),
			)
			back.Children(func() { a.coverFill(next.Album.ImageURL, 400, 14) })
		}
		front := ui.Box().Key("front").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0),
			s.Width(size), s.Height(size), s.Radius(16),
			s.Background(white.Alpha(0.12)),
			s.Shadow(s.BoxShadow{X: 0, Y: 20, Blur: 44, Spread: -10, Color: s.RGBA(0, 0, 0, 0.55)}),
		)
		if tr == nil {
			front.Style(s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(iconRadio).Style(s.Width(64), s.Height(64), s.TextColor(white.Alpha(0.85)))
			})
			return
		}
		scale := float32(1)
		if !a.pl.Playing() {
			scale = 0.94
		}
		front.Style(
			ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}}, Pose: true}),
			s.Scale(scale),
		)
		front.Children(func() {
			ui.Box().Key(tr.ID).Style(
				s.Width(s.Fill), s.Height(s.Fill),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
				s.Enter(s.Scale(0.92)),
			).Children(func() { a.coverFill(tr.Album.ImageURL, 600, 16) })
		})
	})
}
