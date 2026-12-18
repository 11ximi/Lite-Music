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

// featureCard 显示首页首个歌曲分区，使用首张封面配色和淡色大日期；宽屏中显示推荐歌曲。
// 悬停时封面展开、唱片滑出转动，播放中持续旋转并扩散沟槽，点击卡片打开全部歌曲。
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

	card := ui.ButtonBase().Key("daily").Style(
		style.Height(dailyHeight), style.Radius(dailyRadius), style.TextColor(white),
		style.Background(func() style.Color { return deepAnim.Get() }),
		style.Shadow(style.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -14, Color: a.pal.cardShade}),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Shadow: true}),
		style.Hover(style.Shadow(style.BoxShadow{X: 0, Y: 22, Blur: 46, Spread: -14, Color: a.pal.cardShade})),
	).FocusRing(false).Label(sec.Title)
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
			cx := r.X + r.W - dailyPadX - 120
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
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, dailyPadX), style.Gap(28), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text(i18n.Today(now)).Style(style.FontSize(12), style.FontWeight(600), style.LetterSpacing(0.3), style.TextColor(white.Alpha(0.66)), style.MaxLines(1))
				ui.Text(sec.Title).Style(style.FontSize(32), style.FontWeight(800), style.LetterSpacing(-0.8), style.LineHeight(1.15))
				ui.Text(dailyArtists(songs)).Style(style.FontSize(13), style.TextColor(white.Alpha(0.8)), style.MaxLines(1))
				ui.Row().Style(style.Gap(10), style.Margin(12, 0, 0, 0)).Children(func() {
					a.dailyPlayButton(songs)
					if a.library.signedOut() {
						pillButton(iconUser, T("Sign In"), white.Alpha(0.16), white).Key("sign-in").OnClick(func() {
							a.promptSignIn(a.library)
						})
					}
				})
			})
			ui.Show(showPicks.Get, func() {
				a.dailyPicks(songs)
			})
			ui.Show(showStack.Get, func() {
				a.dailyStack(songs, hovered, outAnim)
			})
		})
	})
	morePage := sec.MorePage
	card.OnClick(func() {
		if morePage != "" {
			a.open(route{page: pageBrowse, id: morePage})
		} else {
			a.open(route{page: pageSection, id: pageID, query: strconv.Itoa(at)})
		}
	})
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

// 推荐卡片尺寸，封面叠放位置手动排布。
const (
	dailyHeight = 212
	dailyRadius = 24
	dailyPadX   = 32
	stackWidth  = 300
	sleeveLeft  = 64 // 首张封面在叠放中的位置
	sleeveSize  = 156
	recordSize  = 146
)

// dailyRate 限制唱片和播放按钮的绘制频率；120 Hz 全速重绘卡片浪费开销，减半仍流畅，降到四分之一则标签有跳步。
const dailyRate = 60

// recordOut 返回唱片中心相对封套中心的水平偏移。
func recordOut(out float32) float32 { return 30 + 46*out }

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

// drawDailyBackdrop 绘制封面渐变、模糊图、唱片光晕、外扩沟槽，以及随 sweep 扫过的反光。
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

// 沟槽每 ripplePeriod 扩散一圈，按逻辑点推进并减慢到六秒一圈，将 Retina 下大范围重绘从每秒约 20 次降到 3 次。
const (
	rippleGap    = 18
	ripplePeriod = 6.0 // 秒
)

// step 平滑接近目标转速并推进到 now，返回是否仍在转动。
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

// dailyPlayButton 播放或暂停推荐歌曲，播放时显示动态均衡条。
func (a *app) dailyPlayButton(songs []music.Track) {
	ink := style.Hex("#1d1d1f")
	hovered := ui.NewSignal(false)
	labelFn := func() string {
		a.watchPlay()
		ours, playing := a.dailyPlaying(songs)
		switch {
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
	).Label(labelFn)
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

// dailyPicks 显示带编号的推荐歌曲，当前歌曲使用均衡条，点击从该曲开始播放。
func (a *app) dailyPicks(songs []music.Track) {
	ui.Column().Key("picks").Style(style.Width(236), style.NoShrink(true), style.Gap(2)).Children(func() {
		for i := range min(3, len(songs)) {
			idx := i
			tr := &songs[i]
			row := ui.ButtonBase().Key(tr.ID).Style(
				style.Direction(style.Horizontal), style.Gap(12), style.Padding(7, 12), style.Radius(12), style.Align(style.Center),
				style.Background(white.Alpha(0)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
				style.Hover(style.Background(white.Alpha(0.1))),
			).FocusRing(false).Label(tr.Name).ContextMenu(a.songItems(tr, ""))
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
					ui.Text(tr.Name).Style(style.FontSize(13), style.FontWeight(600), style.MaxLines(1))
					a.artistLinks(tr, white.Alpha(0.6), white).Style(style.FontSize(11.5), style.MaxLines(1))
				})
			})
			row.OnClick(func() {
				a.playTrack(songs, idx)
			})
		}
	})
}

// dailyStack 绘制封套、伸出的唱片与后两张封面，悬停时呈扇形展开。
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
		sleeve := ui.Box().Key("sleeve").Style(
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

// drawRecord 绘制黑胶及旋转封面标签，沟槽光照保持固定方向。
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
