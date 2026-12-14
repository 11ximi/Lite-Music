package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// featureCard presents the daily mix and a capability-aware shortcut on an ambient canvas.
func (a *app) featureCard(sec *music.Section, pageID string, at int, now time.Time) {
	a.ensureSignals()
	c := ui.Current()
	p := a.pal
	songs := sec.Tracks
	if len(songs) == 0 {
		return
	}
	innerWidth := func() float32 {
		w := c.Size().Get().Width
		return w - a.activeSidebarWidth() - a.activeCompanionWidth(w) - 2*pagePad
	}
	glowAlpha := float32(0.14)
	if p.dark {
		glowAlpha = 0.26
	}
	compactFn := func() bool { return c.Size().Get().Height <= 620 }
	cardHeight := func() style.Length {
		if compactFn() {
			return style.Px(100)
		}
		return style.Px(dailyHeight)
	}
	ui.Row().Style(style.Height(cardHeight), style.Gap(14)).Children(func() {
		card := dailyBentoCard(p, cardHeight).Key("daily").Style(style.Grow(1.6)).Label(sec.Title)
		card.Children(func() {
			glow := dailyGlow(func() style.Color {
				art := a.art.get(sized(songs[0].Album.ImageURL, 600), true)
				if art != nil && !art.failed {
					return art.tint
				}
				return p.accent
			}, glowAlpha)
			ui.Effect(func() { a.sigUI.artRev.Get(); glow.Repaint() })
			ui.Row().Style(
				style.Grow(1), style.MinWidth(0), style.Align(style.Center),
				style.Dynamic(func() style.Attr {
					if compactFn() {
						return style.Of(style.Padding(12, 16), style.Gap(13))
					}
					return style.Of(style.Padding(16, 18), style.Gap(16))
				}),
			).Children(func() {
				a.cover(songs[0].Album.ImageURL, 400, 84, 12).Style(
					style.NoShrink(true), style.BorderWidth(1), style.BorderColor(white.Alpha(0.22)),
					style.Shadow(style.BoxShadow{Y: 5, Blur: 14, Spread: -5, Color: p.cardShade}),
					style.Dynamic(func() style.Attr {
						if compactFn() {
							return style.Of(style.Width(68), style.Height(68))
						}
						return style.Of(style.Width(84), style.Height(84))
					}),
				)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Text(i18n.Today(now)).Style(style.FontSize(10.5), style.Font(monoFont), style.TextColor(p.accent), style.SingleLine(true))
					ui.Text(sec.Title).Style(style.FontSize(17.5), style.FontWeight(700), style.SingleLine(true))
					ui.Text(dailySummary(songs)).Style(style.FontSize(12), style.TextColor(p.muted), style.MaxLines(2))
				})
				a.dailyPlayButton(songs)
			})
		})
		card.OnClick(func() {
			if sec.MorePage != "" {
				a.open(route{page: pageBrowse, id: sec.MorePage})
			} else {
				a.open(route{page: pageSection, id: pageID, query: strconv.Itoa(at)})
			}
		})
		ui.Show(func() bool { return innerWidth() >= 580 }, func() { a.dailyShortcut(songs, cardHeight, compactFn) })
	})
}

// dailyBentoCard shares the elevated glass surface and a restrained hover lift.
func dailyBentoCard(p palette, heightFn func() style.Length) ui.Element {
	surf := settingsCardSurface(p)
	return ui.ButtonBase().Style(
		style.Height(heightFn), style.Basis(0), style.Grow(1), style.MinWidth(0),
		style.Radius(dailyRadius), style.Background(surf.bg), style.TextColor(p.text),
		style.BorderWidth(1), style.BorderColor(surf.border), style.Shadow(surf.shadow),
		style.Hover(style.Translate(0, -2), style.BorderColor(p.accent.Alpha(0.25))),
		ui.Animate(btnTransition),
	)
}

// dailyGlow paints a static, cover-tinted Oklab glow behind a card's content.
func dailyGlow(tint func() style.Color, alpha float32) ui.Element {
	return ui.Box().Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(dailyRadius),
	).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		color := tint()
		pt.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.18, Y: 0.25}, Radius: 220, Oklab: true,
			Stops: []ui.GradientStop{{Color: color.Alpha(alpha), At: 0}, {Color: color.Alpha(0), At: 1}},
		}, dailyRadius)
	})
}

// dailyShortcut selects a single useful destination for the active source.
func (a *app) dailyShortcut(songs []music.Track, heightFn func() style.Length, compactFn func() bool) {
	p := a.pal
	lib := a.library
	eyebrow, title, icon := T("MIX"), T("Recently Played"), iconNote
	from, to := style.Hex("#d99a40"), style.Hex("#278f91")
	subtitle := func() string { return T("Start Listening") }
	open := func() { a.pl.PlayShuffled(songs); a.bumpPlayback() }
	play := open
	switch {
	case a.can("stations"):
		eyebrow, title, icon = T("FM"), T("Stations"), iconRadio
		from, to = style.Hex("#6366f1"), style.Hex("#22c9d5")
		open = func() { a.open(route{page: pageStations}) }
		play = open
	case a.can("liked"):
		eyebrow, title, icon = T("LIBRARY"), a.builtinTitle("liked"), iconHeartFill
		from, to = style.Hex("#f47775"), style.Hex("#d94581")
		subtitle = func() string { a.sigUI.libRev.Get(); return i18n.Songs(len(lib.likedList)) }
		open = func() { a.open(route{page: pageLiked}) }
		play = func() {
			if len(lib.likedList) == 0 {
				open()
				return
			}
			a.pl.PlayQueue(lib.likedList, firstPlayable(lib.likedList))
			a.bumpPlayback()
		}
	}
	h, _, _ := hsv(float64(p.accent.R)/255, float64(p.accent.G)/255, float64(p.accent.B)/255)
	tint := hsvColor(math.Mod(h+140, 360), 0.6, 0.9)
	alpha := float32(0.12)
	if p.dark {
		alpha = 0.22
	}
	card := dailyBentoCard(p, heightFn).Key("daily-shortcut").Label(title).OnClick(open)
	card.Children(func() {
		dailyGlow(func() style.Color { return tint }, alpha)
		ui.Row().Style(
			style.Grow(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				if compactFn() {
					return style.Padding(12, 16)
				}
				return style.Padding(16, 18)
			}),
		).Children(func() {
			ui.Box().Style(
				style.Width(48), style.Height(48), style.NoShrink(true), style.Radius(12),
				style.Align(style.Center), style.Justify(style.Center), style.TextColor(white),
				style.BorderWidth(1), style.BorderColor(white.Alpha(0.24)),
				style.Shadow(style.BoxShadow{Y: 5, Blur: 14, Spread: -5, Color: from.Alpha(0.3)}),
				ui.GradientFill(ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{{Color: from, At: 0}, {Color: to, At: 1}}}),
			).Children(func() { ui.Icon(icon).Style(style.Width(24), style.Height(24)) })
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(eyebrow).Style(style.FontSize(10.5), style.Font(monoFont), style.TextColor(p.accent), style.SingleLine(true))
				ui.Text(title).Style(style.FontSize(16), style.FontWeight(700), style.MaxLines(2))
				ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(p.muted), style.MaxLines(2))
			})
			dailyRoundPlay(p, func() bool { return false }).Key("shortcut-play").Label(T("Play")).OnClick(play).Children(func() {
				ui.Icon(iconPlay).Style(style.Width(16), style.Height(16))
			})
		})
	})
}

// dailyRoundPlay keeps play controls at a fixed size in both playback states.
func dailyRoundPlay(p palette, playing func() bool) ui.Element {
	bg, rim := style.RGBA(28, 27, 25, 0.07), style.RGBA(28, 27, 25, 0.10)
	if p.dark {
		bg, rim = white.Alpha(0.10), white.Alpha(0.2)
	}
	return ui.ButtonBase().Style(
		style.Width(36), style.Height(36), style.NoShrink(true), style.Radius(18),
		style.Align(style.Center), style.Justify(style.Center),
		style.TextColor(func() style.Color {
			if playing() {
				return white
			}
			return p.text
		}),
		style.Background(func() style.Color {
			if playing() {
				return p.accent
			}
			return bg
		}),
		style.BorderWidth(1), style.BorderColor(rim),
		style.Hover(style.Background(p.accent), style.TextColor(white)), style.Pressed(style.Scale(0.95)),
		ui.Animate(btnTransition),
	)
}

// dayCover 用首张封面的模糊配色和大日期作为推荐分区页头。
func (a *app) dayCover(songs []music.Track, now time.Time) {
	a.ensureSignals()
	artFn := func() *artwork {
		a.sigUI.artRev.Get()
		if len(songs) == 0 {
			return nil
		}
		return a.art.get(sized(songs[0].Album.ImageURL, 600), true)
	}
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	deep := ui.AnimateColorTo(func() style.Color { d, _, _ := dailyColors(artFn()); return d }, fade)
	rich := ui.AnimateColorTo(func() style.Color { _, r, _ := dailyColors(artFn()); return r }, fade)
	box := ui.Box().Style(
		style.Width(212), style.Height(212), style.Radius(14),
		style.Align(style.Center), style.Justify(style.Center),
		style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: a.pal.cardShade}),
	)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		var blurred *ui.Bitmap
		if len(songs) > 0 {
			blurred = backdrop(a.art.get(sized(songs[0].Album.ImageURL, 600), true))
		}
		p.Clip(r, 14, func() {
			p.FillGradient(r, ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
				{Color: deep.Peek(), At: 0}, {Color: rich.Peek(), At: 1},
			}}, 0)
			if blurred != nil {
				p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.34)})
			}
		})
		p.Border(r, white.Alpha(0.1), 1, 14)
	})
	ui.Effect(func() {
		deep.Get()
		rich.Get()
		a.sigUI.artRev.Get()
		box.Repaint()
	})
	box.Children(func() {
		ui.Text(fmt.Sprint(now.Day())).Style(style.FontSize(112), style.FontWeight(800), style.LetterSpacing(-5), style.TextColor(white), style.LineHeight(1))
	})
}

// Shared with the home loading skeleton.
const (
	dailyHeight = 124
	dailyRadius = 18
	dailyRate   = 60
)

// dailyPlaying 判断当前播放列表是否属于推荐歌曲及是否正在播放。
func (a *app) dailyPlaying(songs []music.Track) (ours, playing bool) {
	q, cur := a.pl.Queue(), a.pl.Current()
	if cur == nil || len(q) != len(songs) || len(q) == 0 || q[0].ID != songs[0].ID || q[len(q)-1].ID != songs[len(q)-1].ID {
		return false, false
	}
	return true, a.pl.Playing()
}

// dailyColors 生成白字可读的深色、浓色和亮色；灰封面或尚未加载时使用应用红色。
func dailyColors(art *artwork) (deep, rich, glow style.Color) {
	h, s := 356.0, 0.74
	if art != nil && !art.failed {
		th, ts, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
		if ts > 0.15 {
			h, s = th, min(max(ts*1.2, 0.5), 0.78)
		}
	}
	return hsvColor(h, s, 0.24), hsvColor(math.Mod(h+16, 360), s*0.9, 0.5), hsvColor(math.Mod(h+32, 360), s*0.55, 1)
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// spinState 保存唱片角度、沟槽位移和相对转速，速度渐入并缓慢停止。
type spinState struct {
	angle, ripple, speed float64
	last                 time.Time
}

// dailySummary lists a few artists and the track count.
func dailySummary(songs []music.Track) string {
	var names []string
	seen := map[string]bool{}
	for i := range songs {
		if len(songs[i].Artists) == 0 {
			continue
		}
		n := songs[i].Artists[0].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return i18n.Songs(len(songs))
	}
	return Tf("%s and more · %s", strings.Join(names, ", "), i18n.Songs(len(songs)))
}

// dailyPlayButton toggles the mix without navigating and shows a crisp play/pause glyph.
func (a *app) dailyPlayButton(songs []music.Track) {
	a.ensureSignals()
	p := a.pal
	playing := func() bool {
		a.sigUI.playRev.Get()
		_, playing := a.dailyPlaying(songs)
		return playing
	}
	b := dailyRoundPlay(p, playing).Key("daily-play").Label(func() string {
		if playing() {
			return T("Pause")
		}
		return T("Play")
	})
	b.Children(func() {
		ui.Icon(func() *ui.SVG {
			if playing() {
				return iconPause
			}
			return iconPlay
		}).Style(style.Width(16), style.Height(16))
	})
	b.OnClick(func() {
		if ours, _ := a.dailyPlaying(songs); ours {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
		a.bumpPlayback()
	})
}
