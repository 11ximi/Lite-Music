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
	"github.com/YisuCoder/Lite-Music/internal/player"
)

// featureGeometry 按可用宽度与文本缩放安排首页推荐卡片，避免窄窗和放大文字挤出动作或推荐曲目。
type featureGeometry struct {
	width, cover, pad float32
	picks, picksBelow bool
	actionsBelow      bool
	picksWidth        float32
	playMinWidth      float32
}

const (
	featureWideWidth   = 1040
	featureCoverWidth  = 620
	featurePicksWidth  = 236
	featureTextMinimum = 320
)

func homeFeatureGeometry(c *ui.Context) featureGeometry {
	width := max(0, mainContentWidth(c)-2*pagePadding(c))
	scale := max(1, c.Preferences().TextScale)
	k := featureGeometry{width: width, cover: 88, pad: 16}
	if width >= featureCoverWidth {
		k.cover, k.pad = 112, 20
	}
	textWidth := width - 2*k.pad - k.cover - 16
	k.picks = width >= featureWideWidth
	k.picksWidth = featurePicksWidth * scale
	if k.picks {
		if textWidth-20-k.picksWidth >= featureTextMinimum*scale {
			textWidth -= 20 + k.picksWidth
		} else {
			k.picksBelow = true
		}
	}
	k.actionsBelow = textWidth < featureTextMinimum*scale
	for _, label := range []string{T("Play"), T("Pause"), T("Playing"), T("Resume")} {
		k.playMinWidth = max(k.playMinWidth, measureTextWidth(label, 14*scale)+14+8+32)
	}
	return k
}

// featureCard 是首页首个歌曲分区的推荐入口。卡片保留打开分区、独立播放和登录等动作，
// 以主题承载表面与自然高度替换全宽渐变、日期装饰和持续旋转的封面。
func (a *app) featureCard(sec *music.Section, pageID string, at int, now time.Time) {
	c := ui.Current()
	songs := sec.Tracks
	if len(songs) == 0 {
		return
	}
	innerWidth := func() float32 { return mainContentWidth(c) - 2*pagePadding(c) }
	showStack := ui.NewMemo(func() bool { return innerWidth() >= 620 })
	showPicks := ui.NewMemo(func() bool { return innerWidth() >= 1040 })
	showDay := ui.NewMemo(func() bool { return innerWidth() >= 900 })
	hovered := ui.NewSignal(false)

	// 封面加载后平滑过渡到其配色。
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	getArt := func() *artwork { return a.art.get(sized(songs[0].Album.ImageURL, 600), true) }
	deepAnim := ui.AnimateColorTo(func() style.Color {
		a.watchModel()
		d, _, _ := dailyColors(getArt())
		return d
	}, fade)
	richAnim := ui.AnimateColorTo(func() style.Color {
		a.watchModel()
		_, r, _ := dailyColors(getArt())
		return r
	}, fade)
	glowAnim := ui.AnimateColorTo(func() style.Color {
		a.watchModel()
		_, _, g := dailyColors(getArt())
		return g
	}, fade)

	// 指针进入时只扫过一次反光。
	sweepAnim := ui.NewAnimated(0, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	ui.Watch(hovered.Get, func(in, _ bool) {
		if in && !c.Preferences().ReduceMotion {
			sweepAnim.Set(1)
		} else {
			sweepAnim.Jump(0)
		}
	})

	// 唱片默认收起，悬停时略伸出，播放时完全伸出。
	outAnim := ui.AnimateTo(func() float32 {
		a.watchPlay()
		ours, _ := a.dailyPlaying(songs)
		switch {
		case ours:
			return 1
		case hovered.Get():
			return 0.6
		default:
			return 0
		}
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.25}})

	card := ui.Box().Key("daily").Role(ui.RoleGroup).Style(
		style.Height(dailyHeight), style.Radius(dailyRadius), style.TextColor(white),
		style.Background(func() style.Color { return deepAnim.Get() }),
		style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -14, Color: a.pal.cardShade}),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Shadow: true}),
		style.Hover(style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 46, Spread: -14, Color: a.pal.cardShade})),
	).Label(sec.Title)
	card.OnHover(hovered.Set)

	card.Children(func() {
		bgEl := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true)
		ui.Effect(func() {
			a.watchModel()
			a.watchPlay()
			deepAnim.Get()
			richAnim.Get()
			glowAnim.Get()
			outAnim.Get()
			sweepAnim.Get()
			hovered.Get()
			showStack.Get()
			showDay.Get()
			bgEl.Repaint()
		})
		bgEl.Draw(func(p *ui.Painter, r ui.Rect) {
			_, playing := a.dailyPlaying(songs)
			spin := &a.dailySpin
			turn := 0.0
			switch {
			case p.ReduceMotion():
			case playing:
				turn = 1
			case hovered.Peek():
				turn = 0.12
			}
			if spin.step(p.Now(), turn) {
				p.AnimationFrameRate(dailyRate)
			}
			out := outAnim.Peek()
			cx := r.X + r.W - dailyPadX - 56
			if showStack.Peek() {
				cx = r.X + r.W - dailyPadX - stackWidth + sleeveLeft + sleeveSize/2 + recordOut(out)
			}
			drawDailyBackdrop(p, r, backdrop(getArt()), deepAnim.Peek(), richAnim.Peek(), glowAnim.Peek(), cx, float32(spin.ripple), sweepAnim.Peek())
			// 大日期放在文字之后，在底部裁切并避开封面。
			if showDay.Peek() {
				day := ui.Span{Text: fmt.Sprint(now.Day()), Style: style.Of(style.FontSize(240), style.FontWeight(800), style.LetterSpacing(-12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.055)))}
				p.Clip(r, dailyRadius, func() { p.RichText(r.X+dailyPadX+300, r.Y+r.H*0.22, 0, day) })
			}
		})
		open := ui.ButtonBase().Key("open").Label(T("Open")+" "+sec.Title).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Padding(0), style.Radius(dailyRadius), style.Background(style.Transparent),
			style.Hover(style.Background(style.Transparent)), style.Pressed(style.Background(style.Transparent)),
		).FocusRingColor(white).FocusRingOffset(-2)
		morePage := sec.MorePage
		open.OnClick(func() {
			if morePage != "" {
				a.open(route{page: pageBrowse, id: morePage})
			} else {
				a.open(route{page: pageSection, id: pageID, query: strconv.Itoa(at)})
			}
		})
		ui.Row().PassThrough(true).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, dailyPadX), style.Gap(28), style.Align(style.Center)).Children(func() {
			ui.Column().PassThrough(true).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text(i18n.Today(now)).Style(style.FontSize(12), style.FontWeight(600), style.LetterSpacing(0.3), style.TextColor(white.Alpha(0.66)), style.MaxLines(1))
				ui.Text(sec.Title).Style(style.FontSize(32), style.FontWeight(800), style.LetterSpacing(-0.8), style.LineHeight(1.15))
				ui.Text(dailyArtists(songs)).Style(style.FontSize(13), style.TextColor(white.Alpha(0.8)), style.MaxLines(1))
				ui.Row().Style(style.Gap(10), style.Margin(12, 0, 0, 0)).Children(func() {
					noPlayable := true
					for i := range songs {
						if !songs[i].Unavailable {
							noPlayable = false
							break
						}
					}
					a.dailyShowcasePlayButton(songs, noPlayable)
					if a.library.signedOut() {
						pillButton(iconUser, T("Sign In"), white.Alpha(0.16), white).Key("sign-in").OnClick(func() {
							a.promptSignIn(a.library)
						})
					}
				})
			})
			ui.Show(showPicks.Get, func() {
				a.dailyShowcasePicks(songs)
			})
			ui.Show(showStack.Get, func() {
				a.dailyStack(songs, hovered, outAnim)
			})
			ui.Show(func() bool { return !showStack.Get() }, func() {
				ui.Box().Role(ui.RoleImage).Label(T("Cover")).Style(style.Width(112), style.Height(112), style.NoShrink(true), style.Radius(12)).Children(func() {
					a.cover(songs[0].Album.ImageURL, 240, 112, 12)
				})
			})
		})
	})
}

// heroAction 是首页推荐中可换行增高的整颗动作按钮；标签过长时文字和按钮一起自然增高。
func (a *app) heroAction(icon *ui.SVG, label string, bg, fg style.Color, primary bool) ui.Element {
	p := a.pal
	hoverFill := bg.Mix(fg, 0.1)
	attrs := []style.Attr{
		style.Direction(style.Horizontal), style.Height(style.Auto), style.MinHeight(uiControlHeight),
		style.MaxWidth(style.Percent(100)), style.Padding(8, 16), style.Gap(8), style.Radius(uiControlRadius),
		style.Align(style.Center), style.TextColor(fg), style.Background(bg),
		style.Hover(style.Background(hoverFill)),
	}
	if !primary {
		attrs = append(attrs, style.BorderWidth(1), style.BorderColor(p.controlBorder))
	}
	b := ui.ButtonBase().Style(attrs...).Label(label)
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(14), style.Height(14), style.NoShrink(true))
		ui.Text(label).Style(
			style.FontSize(libraryTextSize(14)), style.FontWeight(600), style.LineHeight(1.25),
			style.MinWidth(0), style.Shrink(1),
		)
	})
	return b
}

// daily showcase keeps the original discovery card's visual hierarchy and motion.
const (
	dailyHeight  = 212
	dailyRadius  = 24
	dailyPadX    = 32
	stackWidth   = 300
	sleeveLeft   = 64
	sleeveSize   = 156
	recordSize   = 146
	rippleGap    = 18
	ripplePeriod = 6.0
)

type spinState struct {
	angle, ripple, speed float64
	last                 time.Time
}

func recordOut(out float32) float32 { return 30 + 46*out }

func (a *app) dailyShowcasePlayButton(songs []music.Track, noPlayable bool) {
	ink := style.Hex("#1d1d1f")
	hovered := ui.NewSignal(false)
	labelFn := func() string {
		a.watchPlay()
		ours, playing := a.dailyPlaying(songs)
		switch {
		case noPlayable && !ours:
			return T("This song isn't available")
		case playing && hovered.Get():
			return T("Pause")
		case playing:
			return T("Playing")
		case ours:
			return T("Resume")
		default:
			return T("Play")
		}
	}
	// 悬停前后保持宽度，避免按钮变窄离开指针后反复闪烁。
	b := ui.ButtonBase().Key("daily-play").Style(
		style.Height(38), style.MinWidth(112), style.Padding(0, 20, 0, 20), style.Gap(8), style.Radius(999),
		style.Align(style.Center), style.TextColor(ink),
		style.Background(white),
		style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -6, Color: style.RGBA(0, 0, 0, 0.35)}),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}),
		style.Hover(style.Background(style.Hex("#f2f2f4"))),
		style.Pressed(style.Scale(0.95)),
	).Label(labelFn).Disabled(func() bool {
		ours, _ := a.dailyPlaying(songs)
		return noPlayable && !ours
	})
	b.OnHover(hovered.Set)
	b.Children(func() {
		ui.Show(func() bool {
			a.watchPlay()
			_, playing := a.dailyPlaying(songs)
			return playing && !hovered.Get()
		}, func() {
			accent := a.pal.accent
			ui.Box().Style(style.Width(14), style.Height(13)).Draw(func(p *ui.Painter, r ui.Rect) {
				lv, live := a.pl.Levels()
				a.dailyBars.step(p.Now(), lv, live)
				drawBars(p, r, &a.dailyBars, 4, accent, 2.5)
				if live || a.dailyBars.group(0, player.Bands) > 0.01 {
					p.AnimationFrameRate(dailyRate)
				}
			})
		}, func() {
			ui.DynamicOn(func() *ui.SVG {
				a.watchPlay()
				if _, playing := a.dailyPlaying(songs); playing {
					return iconPause
				}
				return iconPlay
			}, func(icon *ui.SVG) {
				ui.Icon(icon).Style(style.Width(14), style.Height(14))
			})
		})
		ui.Text(labelFn).Style(style.FontSize(14), style.FontWeight(650), style.SingleLine(true))
	})
	b.OnClick(func() {
		ours, _ := a.dailyPlaying(songs)
		if ours {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
		a.playChanged()
	})
}

func (a *app) dailyShowcasePicks(songs []music.Track) {
	ui.Column().Key("picks").Style(style.Width(236), style.NoShrink(true), style.Gap(2)).Children(func() {
		for i := range min(3, len(songs)) {
			idx := i
			tr := &songs[i]
			row := ui.ButtonBase().Key(tr.ID).Style(
				style.Direction(style.Horizontal), style.Gap(12), style.Padding(7, 12), style.Radius(12), style.Align(style.Center),
				style.Background(white.Alpha(0)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
				style.Hover(style.Background(white.Alpha(0.1))),
			).Disabled(tr.Unavailable).Tooltip(func() string {
				if tr.Unavailable {
					return T("This song isn't available")
				}
				return ""
			}).FocusRingColor(white).FocusRingOffset(-2).Label(tr.Name).ContextMenu(a.songItems(tr, "")).AccessSelected(func() bool {
				a.watchPlay()
				ours, _ := a.dailyPlaying(songs)
				return ours && sameTrack(a.pl.Current(), tr)
			})
			row.Children(func() {
				ui.Box().Style(style.Width(18), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Show(func() bool {
						a.watchPlay()
						ours, _ := a.dailyPlaying(songs)
						return ours && sameTrack(a.pl.Current(), tr)
					}, func() {
						ui.Icon(iconPlay).Style(style.Width(11), style.Height(11), style.TextColor(white))
					}, func() {
						ui.Textf("%02d", idx+1).Style(style.FontSize(12), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.45)))
					})
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(tr.Name).TooltipTruncated().Style(style.FontSize(13), style.FontWeight(600), style.MaxLines(1))
					if tr.Unavailable {
						ui.Text(T("This song isn't available")).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.8)), style.SingleLine(true))
					} else {
						a.artistLinks(tr, white.Alpha(0.6), white).Style(style.FontSize(11.5), style.MaxLines(1))
					}
				})
			})
			row.OnClick(func() {
				a.playTrack(songs, idx)
				a.playChanged()
				a.modelChanged()
			})
		}
	})
}

func (a *app) dailyStack(songs []music.Track, hovered *ui.Signal[bool], outAnim *ui.Animated) {
	c := ui.Current()
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}
	ui.Box().Key("stack").Style(style.Width(stackWidth), style.Height(sleeveSize), style.NoShrink(true)).Children(func() {
		// 按由远到近顺序绘制后方封面。
		for i := min(2, len(songs)-1); i >= 1; i-- {
			idx := i
			size := float32(sleeveSize - 18*idx)
			cov := ui.Box().Key(idx).Style(
				style.Position(style.Absolute),
				style.Left(sleeveLeft-30*float32(idx)),
				style.Top((sleeveSize-size)/2),
				style.Width(size), style.Height(size),
				style.Radius(10),
				style.Opacity(1-0.12*float32(idx)),
				style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 22, Spread: -6, Color: style.RGBA(0, 0, 0, 0.45)}),
				ui.Animate(&ui.Transition{Animation: spring, Pose: true}),
				style.Pose(func() style.Transform {
					if hovered.Get() && !c.Preferences().ReduceMotion {
						return style.Transform{Rotate: -9 * float32(idx), X: -10 * float32(idx), Y: -2}
					}
					return style.Transform{Rotate: -5 * float32(idx), Y: 2}
				}),
			)
			cov.Children(func() { a.coverFill(songs[idx].Album.ImageURL, 240, 10) })
		}
		// 唱片位于封套后方。
		mid := float32(sleeveLeft + sleeveSize/2)
		rec := ui.Box().Key("record").Style(
			style.Position(style.Absolute),
			style.Left(mid+recordOut(0)-recordSize/2),
			style.Top((sleeveSize-recordSize)/2),
			style.Width(recordSize), style.Height(recordSize),
			style.Radius(recordSize/2),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: -4, Color: style.RGBA(0, 0, 0, 0.5)}),
			style.X(func() float32 { return 46 * outAnim.Get() }),
		)
		ui.Effect(func() {
			a.watchModel()
			a.watchPlay()
			hovered.Get()
			rec.Repaint()
		})
		rec.Draw(func(p *ui.Painter, r ui.Rect) {
			_, playing := a.dailyPlaying(songs)
			drawRecord(p, r, bitmap(a.art.get(sized(songs[0].Album.ImageURL, 240), false)), float32(a.dailySpin.angle))
			if !p.ReduceMotion() && (a.dailySpin.speed > 0 || playing || hovered.Peek()) {
				p.AnimationFrameRate(dailyRate)
			}
		})
		sleeve := ui.Box().Key("sleeve").Role(ui.RoleImage).Label(T("Cover")).Style(
			style.Position(style.Absolute), style.Left(sleeveLeft), style.Top(0),
			style.Width(sleeveSize), style.Height(sleeveSize), style.Radius(12),
			style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 30, Spread: -8, Color: style.RGBA(0, 0, 0, 0.5)}),
			ui.Animate(&ui.Transition{Animation: spring, Pose: true}),
			style.Pose(func() style.Transform {
				f := b2f(hovered.Get() && !c.Preferences().ReduceMotion)
				return style.Transform{Rotate: -2 * f, Y: -3 * f}
			}),
		)
		sleeve.Children(func() {
			a.coverFill(songs[0].Album.ImageURL, 400, 12)
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(12), style.BorderWidth(1), style.BorderColor(white.Alpha(0.14)), ui.GradientFill(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
				{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.42},
				{Color: style.RGBA(0, 0, 0, 0), At: 0.7}, {Color: style.RGBA(0, 0, 0, 0.18), At: 1},
			}})).PassThrough(true)
		})
	})
}

func drawDailyBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow style.Color, cx, ripple, sweep float32) {
	cy := r.Y + r.H/2
	p.Clip(r, dailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 100, Oklab: true, Stops: []ui.GradientStop{
			{Color: deep, At: 0.1}, {Color: rich, At: 0.85}, {Color: rich.Mix(deep, 0.3), At: 1},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.28)})
		}
		// 左侧文字区域加深。
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0}, {Color: deep.Alpha(0), At: 0.6},
		}}, 0)
		p.Shadow(ui.Rect{X: cx - 60, Y: cy - 60, W: 120, H: 120}, 60, 0, 0, 140, 30, glow.Alpha(0.32))
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0, white.Alpha(0.08))
		// 沟槽按整逻辑点推进才重绘周围卡片，避免唱片每转一帧都重绘整张卡片。
		off := float32(math.Floor(float64(ripple)))
		const gap = rippleGap
		for rr := float32(recordSize/2+6) + off; rr < r.W; rr += gap {
			a := 0.05 * (1 - (rr-recordSize/2)/(r.H*1.6))
			if a <= 0.004 {
				break
			}
			// 沟槽离开唱片边缘时淡入。
			a *= min(1, (rr-recordSize/2-6)/gap)
			p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 1, rr)
		}
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	p.Border(r, white.Alpha(0.1), 1, dailyRadius)
}

func (s *spinState) step(now time.Time, to float64) bool {
	dt := now.Sub(s.last).Seconds()
	if s.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 60
	}
	s.last = now
	s.speed += (to - s.speed) * min(1, 2.2*dt)
	if math.Abs(to-s.speed) < 0.002 {
		s.speed = to
	}
	// 每分钟 33⅓ 转。
	s.angle = math.Mod(s.angle+s.speed*dt*200, 360)
	s.ripple = math.Mod(s.ripple+s.speed*dt*rippleGap/ripplePeriod, rippleGap)
	return s.speed > 0
}

func drawRecord(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, style.Hex("#0e0e10"), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 0.7, rr)
	}
	// 相对的两个扇形高光。
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.13), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.13), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, d/2)
	p.Border(r, white.Alpha(0.1), 1, d/2)
	// 固定裁剪范围，仅旋转内部标签封面。
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, style.Hex("#d8262d"), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle).Around(cx, cy), func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	p.Border(label, style.RGBA(0, 0, 0, 0.35), 1.5, lr)
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, style.Hex("#0e0e10"), 2.5)
}

// dayCover 用首张封面的模糊配色和大日期作为推荐分区页头。
func (a *app) dayCover(songs []music.Track, now time.Time) {
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	getArt := func() *artwork {
		if len(songs) == 0 {
			return nil
		}
		return a.art.get(sized(songs[0].Album.ImageURL, 600), true)
	}
	deepAnim := ui.AnimateColorTo(func() style.Color {
		a.watchModel()
		d, _, _ := dailyColors(getArt())
		return d
	}, fade)
	richAnim := ui.AnimateColorTo(func() style.Color {
		a.watchModel()
		_, r, _ := dailyColors(getArt())
		return r
	}, fade)
	box := ui.Box().Style(
		style.Width(style.Fill), style.Height(style.Fill), style.Radius(uiPanelRadius),
		style.Align(style.Center), style.Justify(style.Center),
		style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: a.pal.cardShade}),
	)
	ui.Effect(func() {
		a.watchModel()
		deepAnim.Get()
		richAnim.Get()
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		blurred := backdrop(getArt())
		p.Clip(r, 14, func() {
			p.FillGradient(r, ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
				{Color: deepAnim.Peek(), At: 0}, {Color: richAnim.Peek(), At: 1},
			}}, 0)
			if blurred != nil {
				p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.34)})
			}
		})
		p.Border(r, white.Alpha(0.1), 1, 14)
	})
	box.Children(func() {
		ui.Text(fmt.Sprint(now.Day())).Style(style.FontSize(func() float32 { return detailCoverSize(ui.Current()) * 0.53 }), style.FontWeight(800), style.LetterSpacing(-5), style.TextColor(white), style.LineHeight(1))
	})
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// dailyRate 限制推荐播放按钮的均衡条绘制频率；暂停、失焦或减少动态效果时不请求动画帧。
const dailyRate = 60

// dailyPlaying 判断当前播放列表是否属于推荐歌曲及是否正在播放。
func (a *app) dailyPlaying(songs []music.Track) (ours, playing bool) {
	q, cur := a.pl.Queue(), a.pl.Current()
	if len(songs) == 0 || cur == nil || len(q) != len(songs) || q[0].ID != songs[0].ID || q[len(q)-1].ID != songs[len(songs)-1].ID {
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

// dailyArtists 显示前几位歌手及歌曲数。
func dailyArtists(songs []music.Track) string {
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

// dailyPlayButton 播放或暂停推荐歌曲。标签与图标保持尺寸稳定，均衡条只在播放且窗口活跃时索帧。
func (a *app) dailyPlayButton(songs []music.Track, minWidth float32, noPlayable bool) ui.Element {
	c := ui.Current()
	p := a.pal
	hovered := ui.NewSignal(false)
	ours, _ := a.dailyPlaying(songs)
	labelFn := func() string {
		a.watchPlay()
		ours, playing := a.dailyPlaying(songs)
		switch {
		case noPlayable && !ours:
			return T("This song isn't available")
		case playing && hovered.Get():
			return T("Pause")
		case playing:
			return T("Playing")
		case ours:
			return T("Resume")
		default:
			return T("Play")
		}
	}
	b := ui.ButtonBase().Key("daily-play").Style(
		style.Direction(style.Horizontal), style.Height(style.Auto), style.MinHeight(uiControlHeight),
		style.MinWidth(minWidth), style.MaxWidth(style.Percent(100)), style.Padding(8, 16), style.Gap(8),
		style.Radius(uiControlRadius), style.Align(style.Center), style.TextColor(p.onAccent),
		style.Background(p.accent), style.BorderWidth(1), style.BorderColor(p.accent),
		style.Hover(style.Background(p.accent.Mix(p.onAccent, 0.12))),
		style.Pressed(style.Background(p.accent.Mix(p.onAccent, 0.2))),
		style.Disabled(style.Opacity(1)),
	).Label(labelFn).Disabled(noPlayable && !ours)
	b.OnHover(hovered.Set)
	b.Children(func() {
		type playView struct {
			playing, bars bool
			label         string
		}
		ui.DynamicOn(func() playView {
			a.watchPlay()
			_, playing := a.dailyPlaying(songs)
			label := labelFn()
			bars := playing && !hovered.Get() && c.WindowActive().Get() && !c.Preferences().ReduceMotion
			return playView{playing: playing, bars: bars, label: label}
		}, func(v playView) {
			ui.Box().Key("daily-play-icon").Style(style.Width(14), style.Height(14), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				switch {
				case v.bars:
					ui.Box().Style(style.Width(14), style.Height(13)).Draw(func(p *ui.Painter, r ui.Rect) {
						lv, live := a.pl.Levels()
						a.dailyBars.step(p.Now(), lv, live)
						drawBars(p, r, &a.dailyBars, 4, a.pal.onAccent, 2.5)
						if live || a.dailyBars.group(0, 4) > 0.01 {
							p.AnimationFrameRate(dailyRate)
						}
					})
				default:
					icon := iconPlay
					if v.playing {
						icon = iconPause
					}
					ui.Icon(icon).Style(style.Width(14), style.Height(14))
				}
			})
			ui.Text(v.label).Style(
				style.FontSize(libraryTextSize(14)), style.FontWeight(600), style.LineHeight(1.25),
				style.MinWidth(0), style.Shrink(1),
			)
		})
	})
	b.OnClick(func() {
		ours, _ := a.dailyPlaying(songs)
		if ours {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
		a.playChanged()
	})
	return b
}

// dailyPicks 在宽窗显示前三首推荐歌曲；当前曲目使用主题选中态和可辨认的播放标记。
func (a *app) dailyPicks(songs []music.Track, width float32, below bool) {
	p := a.pal
	styleAttrs := []style.Attr{
		style.Direction(style.Vertical), style.Gap(2), style.MinWidth(0),
	}
	if below {
		styleAttrs = append(styleAttrs, style.Width(style.Fill))
	} else {
		styleAttrs = append(styleAttrs, style.Width(width), style.NoShrink(true))
	}
	ui.Column().Key("picks").Style(styleAttrs...).Children(func() {
		for i := range min(3, len(songs)) {
			idx := i
			tr := &songs[i]
			row := ui.ButtonBase().Key(tr.ID).Style(
				style.Direction(style.Horizontal), style.Height(style.Auto), style.MinHeight(44),
				style.Gap(10), style.Padding(8, 10), style.Radius(uiControlRadius), style.Align(style.Center),
				style.Background(func() style.Color {
					a.watchPlay()
					if dayOurs, _ := a.dailyPlaying(songs); dayOurs && sameTrack(a.pl.Current(), tr) {
						return p.selected
					}
					return style.Transparent
				}),
				style.Hover(style.Background(p.hover)),
				style.Pressed(style.Background(p.press)),
				style.Disabled(style.Opacity(1)),
			).Label(tr.Name).Disabled(tr.Unavailable).ContextMenu(a.songItems(tr, "")).
				AccessSelected(func() bool {
					a.watchPlay()
					ours, _ := a.dailyPlaying(songs)
					return ours && sameTrack(a.pl.Current(), tr)
				})
			if tr.Unavailable {
				row.Tooltip(T("This song isn't available"))
			}
			row.Children(func() {
				ui.DynamicOn(func() bool {
					a.watchPlay()
					ours, _ := a.dailyPlaying(songs)
					return ours && sameTrack(a.pl.Current(), tr)
				}, func(current bool) {
					ui.Box().Key("pick-mark").Style(style.Width(22), style.Height(22), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						if current {
							ui.Icon(iconPlay).Style(style.Width(12), style.Height(12), style.TextColor(p.accent))
						} else {
							ui.Textf("%02d", idx+1).Style(style.FontSize(libraryTextSize(12)), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.muted))
						}
					})
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(tr.Name).TooltipTruncated().Style(
						style.FontSize(libraryTextSize(13)), style.FontWeight(600), style.LineHeight(1.35),
						style.MaxLines(2), style.MinWidth(0),
					)
					if tr.Unavailable {
						ui.Text(T("This song isn't available")).Style(
							style.FontSize(libraryTextSize(12)), style.TextColor(p.accent), style.LineHeight(1.3), style.MaxLines(2),
						)
					} else {
						a.artistLinks(tr, p.muted, p.text).Style(
							style.FontSize(libraryTextSize(12)), style.MaxLines(2), style.LineHeight(1.3), style.MinWidth(0),
						)
					}
				})
			})
			row.OnClick(func() {
				a.playTrack(songs, idx)
				a.playChanged()
				a.modelChanged()
			})
		}
	})
}
