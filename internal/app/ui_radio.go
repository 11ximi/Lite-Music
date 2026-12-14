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
	a.bumpLib()
	feed := a.radioFeed(name)
	feed(func(tracks []music.Track) {
		if a.radioStarting != name {
			return
		}
		a.radioStarting = ""
		if len(tracks) == 0 {
			a.showToast(T("This station can't play right now. Try again later."), true)
			a.bumpLib()
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
		a.bumpPlayback()
		a.bumpLib()
	})
}

// exitRadio 退出电台但保留当前歌曲播放。
func (a *app) exitRadio() {
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	a.showToast(Tf("Left %s", radioLabel(name)), false)
	a.bumpPlayback()
}

// loadStations 首次加载音源电台。
func (a *app) loadStations(lib *library) {
	if lib.stationsBusy || lib.stationsOnce {
		return
	}
	lib.stationsBusy, lib.stationsErr = true, ""
	a.bumpLib()
	go func() {
		stations, err := lib.src.Stations()
		a.post(func() {
			lib.stationsBusy = false
			if err != nil {
				lib.stationsErr = a.problem(lib, err, T("Couldn't load the stations"))
				a.bumpLib()
				return
			}
			lib.stations, lib.stationsOnce = stations, true
			a.bumpLib()
		})
	}()
}

// stationsPage 展示当前电台或开始入口，并列出音源其他电台。
func (a *app) stationsPage() {
	a.ensureSignals()
	c := ui.Current()
	lib := a.library
	if !lib.stationsOnce && !lib.stationsBusy {
		a.centered(lib.stationsErr, func() { a.loadStations(lib) })
		return
	}
	top, bottom := a.insets()
	ui.ScrollView().Key(a.route).TrackScroll(a.pageScroll).Style(s.Grow(1), s.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(s.Pad(top, 0, bottom, 0)).Children(func() {
		a.startMark()
		defer a.endMark()
		ui.Dynamic(func() {
			a.sigUI.libRev.Get()
			a.sigUI.playRev.Get()
			a.sigUI.rev.Get()
			// 少量电台在标题旁切换，较多时使用卡片下方网格。
			few := len(lib.stations) > 1 && len(lib.stations) <= maxSwitchedStations
			ui.Row().Style(s.Align(s.End)).Children(func() {
				ui.Box().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() { a.heading(a.builtinTitle("stations"), T("Music without end")) })
				if few {
					a.stationSwitch(lib)
				}
			})
			if !lib.stationsOnce {
				a.playlistCardsSkeleton(a.pageShimmer(), a.columns(156), 156, false)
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
			c.Size().Get()
			ui.Box().Style(s.Columns(s.Repeat(a.columns(156), s.Fr(1))), s.GapX(20), s.GapY(28), s.PaddingTop(4)).Children(func() {
				for i := range lib.stations {
					a.stationCard(&lib.stations[i])
				}
			})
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
			if curSrc, _, _ := radioParts(a.pl.Radio()); curSrc == lib.id {
				a.playStation(lib, &lib.stations[next])
			}
			a.bumpLib()
		}, labels...)
	})
}

// stationCard 点击后播放电台。
func (a *app) stationCard(st *music.Station) {
	lib := a.library
	p := a.pal
	surf := settingsCardSurface(p)
	station := *st
	a.coverCardWith(st.Name, "", iconRadio, st.Description, func() { a.playStation(lib, &station) }).
		Key(st.ID).
		Style(
			s.Padding(12, 10), s.Radius(16), s.Background(surf.bg),
			s.BorderWidth(1), s.BorderColor(surf.border), s.Shadow(surf.shadow),
			s.Hover(s.BorderColor(p.accent.Alpha(0.28))),
			s.Dynamic(func() s.Attr {
				a.sigUI.playRev.Get()
				if a.pl.Radio() == radioName(lib.id, &station) {
					return s.Of(s.Background(p.accent.Alpha(0.11)), s.BorderColor(p.accent.Alpha(0.30)),
						ui.GradientFill(ui.RadialGradient{
							Center: ui.Point{X: 0.5, Y: 0.25}, Radius: 180, Oklab: true,
							Stops: []ui.GradientStop{{Color: p.accent.Alpha(0.12), At: 0}, {Color: p.accent.Alpha(0), At: 1}},
						}))
				}
				return s.Of()
			}),
		).
		OnClick(func() { a.playStation(lib, &station) })
}

// radioCard 显示当前电台歌曲，未播放时提供首个电台入口。
func (a *app) radioCard(lib *library) {
	a.ensureSignals()
	pl := a.pl
	src, _, _ := radioParts(pl.Radio())
	onRadio := src == lib.id
	var tr *music.Track
	if onRadio {
		tr = pl.Current()
	}
	p := a.pal
	surf := settingsCardSurface(p)
	imageURL := ""
	if tr != nil {
		imageURL = tr.Album.ImageURL
	}
	card := a.detailHero(imageURL).Key("radio-card").Style(
		s.Radius(16), s.TextColor(p.text),
	)
	card.Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(20), s.Align(s.Center)).Children(func() {
			a.radioCovers(tr)
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				first := &lib.stations[min(a.stationAt, len(lib.stations)-1)]
				label := first.Name
				if onRadio {
					label = radioLabel(pl.Radio())
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconRadio).Style(s.Width(14), s.Height(14), s.TextColor(p.muted))
					ui.Text(label).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.muted))
				})
				if tr == nil {
					ui.Text(T("Hear something new")).Style(s.FontSize(24), s.FontWeight(800), s.LetterSpacing(-0.6))
					if first.Description != "" {
						ui.Text(first.Description).Style(s.FontSize(13.5), s.TextColor(p.muted), s.SingleLine(true))
					}
					ui.Row().Style(s.Margin(4, 0, 0, 0)).Children(func() {
						label := T("Start Listening")
						if a.radioStarting != "" {
							label = T("Tuning in…")
						}
						pillButton(iconPlay, label, p.accent, p.onAccent).Key("start-radio").Style(s.Height(32)).OnClick(func() {
							a.playStation(lib, first)
						})
					})
					return
				}
				ui.Text(tr.Name).Tooltip(tr.Name).Style(s.FontSize(24), s.FontWeight(800), s.LetterSpacing(-0.6), s.SingleLine(true), s.LineHeight(1.2))
				switch {
				case pl.Loading():
					ui.Text(T("Buffering…")).Style(s.FontSize(14), s.TextColor(p.muted), s.SingleLine(true))
				case pl.Err() != "":
					ui.Text(pl.Err()).Style(s.FontSize(14), s.TextColor(p.accent), s.SingleLine(true))
				default:
					a.artistLinks(tr, p.muted, p.text, true).Style(s.FontSize(14), s.SingleLine(true))
				}
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center), s.Margin(4, 0, 0, -8)).Children(func() {
					a.likeButton(tr, 20, p.muted)
					play := ui.ButtonBase().Key("play").Style(
						s.Width(36), s.Height(36), s.Align(s.Center), s.Justify(s.Center),
						s.Radius(999), s.Background(p.accent), s.TextColor(p.onAccent), s.BorderWidth(1), s.BorderColor(p.accent.Alpha(0.30)),
						s.Hover(s.Scale(1.05)),
						s.Pressed(s.Scale(0.92)),
						ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
					).Label(T("Play/Pause"))
					play.Children(func() { playPause(func() bool { return a.sigUI.playingSig.Get() }, 22) })
					play.OnClick(func() {
						pl.TogglePlay()
						a.bumpPlayback()
					})
					iconButton(iconNext, 20, p.muted, T("Next")).Key("next").OnClick(func() {
						pl.Next()
						a.bumpPlayback()
					})
					pillButton(nil, Tf("Leave %s", radioLabel(pl.Radio())), surf.bg, p.text).Key("leave-radio").Style(
						s.Height(32), s.NoShrink(true), s.MaxWidth(s.Fill), s.BorderWidth(1), s.BorderColor(surf.border),
					).OnClick(func() { a.exitRadio() })
				})
			})
		})
	})
}

// radioCovers 在当前封面后叠放略倾斜的下一张封面。
func (a *app) radioCovers(tr *music.Track) {
	const size = 136
	ui.Box().Style(s.Width(size+36), s.Height(size), s.NoShrink(true)).Children(func() {
		var next *music.Track
		if tr != nil {
			if order, at := a.pl.PlayOrder(); at >= 0 && at+1 < len(order) {
				next = &a.pl.Queue()[order[at+1]]
			}
		}
		if next != nil {
			back := ui.Box().Key(next.ID).Style(
				s.Position(s.Absolute), s.Top(16), s.Left(36), s.Width(size-32), s.Height(size-32),
				s.Radius(14), s.Opacity(0.55), s.Background(white.Alpha(0.12)),
				s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: -8, Color: s.RGBA(0, 0, 0, 0.4)}),
				s.Pose(s.Transform{Rotate: 6, X: 14}),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}, Pose: true}),
			)
			back.Children(func() { a.coverFill(next.Album.ImageURL, 400, 14) })
		}
		if tr == nil {
			front := ui.Box().Key("front").Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(size), s.Height(size),
				s.Radius(16), s.Background(white.Alpha(0.12)),
				s.Align(s.Center), s.Justify(s.Center),
				s.Shadow(s.BoxShadow{X: 0, Y: 20, Blur: 44, Spread: -10, Color: s.RGBA(0, 0, 0, 0.55)}),
			)
			front.Children(func() {
				ui.Icon(iconRadio).Style(s.Width(64), s.Height(64), s.TextColor(white.Alpha(0.85)))
			})
			return
		}
		front := ui.Box().Key("front").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(size), s.Height(size),
			s.Radius(16), s.Background(white.Alpha(0.12)),
			s.Shadow(s.BoxShadow{X: 0, Y: 20, Blur: 44, Spread: -10, Color: s.RGBA(0, 0, 0, 0.55)}),
			s.Scale(func() float32 {
				if !a.sigUI.playingSig.Get() {
					return 0.94
				}
				return 1
			}),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}}, Pose: true}),
		)
		front.Children(func() {
			ui.Box().Key(tr.ID).Style(
				s.Width(s.Fill), s.Height(s.Fill),
				s.Enter(s.Scale(0.92)),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
			).Children(func() { a.coverFill(tr.Album.ImageURL, 600, 16) })
		})
	})
}
