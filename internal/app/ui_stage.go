package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// stage 显示当前歌词行、译文和下一行；样式保留 Flow / Steps / Tilt 三种静态排版，
// 删除逐词模糊、光晕、旋转和摇摆；Sparks 只绘制当前行周围的固定主题色小火花，不请求动画帧。

func stageNextWait(lines []lyrics.Line, cur int, pos time.Duration) time.Duration {
	var next time.Duration
	take := func(d time.Duration) {
		if d > 0 && (next == 0 || d < next) {
			next = d
		}
	}
	if cur < 0 && len(lines) > 0 {
		take(lines[0].At - pos)
	}
	if cur >= 0 {
		if cur+1 < len(lines) {
			take(lines[cur+1].At - pos)
		}
		for _, wd := range lines[cur].Words {
			take(wd.Start - pos)
			take(wd.End - pos)
		}
	}
	if next <= 0 {
		return 0
	}
	return max(time.Millisecond, next+10*time.Millisecond)
}

func (a *app) stage(tr *music.Track, p palette, scale float32) {
	c := ui.Current()
	pl := a.pl
	box := ui.Box().Key("stage").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Background(p.paper()), style.Overflow(style.Clip),
	)
	q := a.startQuiet(func() *music.Track { return pl.Current() }, pl.Lyrics)

	tick := ui.NewSignal(uint64(0))
	var tickCancel func()
	ui.OnCleanup(func() {
		if tickCancel != nil {
			tickCancel()
			tickCancel = nil
		}
	})
	ui.Effect(func() {
		a.watchModel()
		a.watchPlay()
		tick.Get()
		if tickCancel != nil {
			tickCancel()
			tickCancel = nil
		}
		if !pl.Playing() {
			return
		}
		lines, _ := pl.Lyrics()
		if len(lines) == 0 {
			return
		}
		pos := pl.Position()
		cur := lyrics.Index(lines, pos)
		if wait := stageNextWait(lines, cur, pos); wait > 0 {
			tickCancel = c.After(wait, func() {
				tickCancel = nil
				tick.Set(tick.Peek() + 1)
			})
		}
	})

	box.Children(func() {
		type stageViewKey struct {
			rev uint64
			sz  ui.Size
		}
		ui.DynamicOn(func() stageViewKey {
			return stageViewKey{rev: a.watchModel() ^ (a.watchPlay() << 1) ^ (tick.Get() << 2), sz: c.Size().Get()}
		}, func(sk stageViewKey) {
			sz := sk.sz
			lines, loaded := pl.Lyrics()
			if len(lines) == 0 {
				col := quietUnder(ui.Column().Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.Align(style.Center), style.Justify(style.Center), style.Padding(0, 24),
				), q)
				col.Children(func() {
					if !loaded {
						f := min(float32(56), max(float32(28), sz.Width*0.045))
						stageSkeleton(npShimmer(), f, min(float32(720), sz.Width*0.7))
						return
					}
					ui.Text(T("No lyrics. Enjoy the music.")).Style(
						style.FontSize(libraryTextSize(22)), style.FontWeight(600), style.TextColor(p.muted),
						style.TextAlign(style.Center),
					)
				})
				a.stageQuiet(q, func() float32 { return min(float32(64), max(float32(44), sz.Width*0.06)) }, func() float32 { return min(float32(720), sz.Width*0.7) })
				return
			}
			pos := pl.Position()
			cur := lyrics.Index(lines, pos)
			lang := lyrics.Lang(lines)
			content := quietUnder(ui.Box().Key("stage-content").Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			), q)
			content.Children(func() {
				stageW := float32(min(float64(960), float64(sz.Width)*0.88))
				if stageW < 240 {
					stageW = max(sz.Width-32, 160)
				}
				stageH := max(float32(120), sz.Height-80)
				switch a.settings.StageStyle {
				case "partita":
					a.stageFlow(lang, lines, cur, pos, stageW, stageH, p, scale, true)
				case "tilt":
					a.stageTilt(lang, lines, cur, pos, stageW, stageH, p, scale)
				default:
					a.stageFlow(lang, lines, cur, pos, stageW, stageH, p, scale, false)
				}
				// 底部译文与下一行保持静态。
				ui.Column().Key("stage-foot").Style(
					style.Position(style.Absolute), style.Bottom(16), style.Left(0), style.Right(0),
					style.Align(style.Center), style.Gap(4), style.Padding(0, 16),
				).PassThrough(true).Children(func() {
					if cur >= 0 && lines[cur].Translation != "" {
						ui.Text(lines[cur].Translation).Lang(lang).Style(
							style.FontSize(libraryTextSize(18)), style.FontWeight(600), style.TextColor(p.muted),
							style.TextAlign(style.Center),
						)
					}
					if cur+1 < len(lines) {
						ui.Text(lines[cur+1].Text).Lang(lang).TooltipTruncated().Style(
							style.FontSize(libraryTextSize(14)), style.FontWeight(500), style.TextColor(p.muted),
							style.SingleLine(true), style.TextAlign(style.Center), style.MaxWidth(stageW),
						)
					}
				})
			})
			a.stageQuiet(q, func() float32 { return min(float32(64), max(float32(44), sz.Width*0.06)) }, func() float32 { return min(float32(760), sz.Width*0.6) })
		})
	})
}

func stageWordColor(pos time.Duration, wd lyrics.Word, p palette) style.Color {
	if pos >= wd.Start {
		return p.accent
	}
	return p.muted
}

func (a *app) stageWords(words []lyrics.Word, pos time.Duration, size float32, weight int, p palette) {
	ui.Row().Style(
		style.Wrap(true), style.Justify(style.Center), style.Align(style.Center),
		style.AlignContent(style.Center), style.Gap(0),
	).PassThrough(true).Children(func() {
		for i, wd := range words {
			ui.Text(wd.Text).Key(i).Style(
				style.FontSize(size), style.FontWeight(weight), style.NoWrap(true),
				style.LineHeight(1.25), style.TextColor(stageWordColor(pos, wd, p)),
			)
		}
	})
}

func (a *app) stageFlow(lang string, lines []lyrics.Line, cur int, pos time.Duration, w, h float32, p palette, scale float32, steps bool) {
	base := min(float32(56), max(float32(30), w*0.055)) * min(scale, 1.6)
	_ = lang
	if cur < 0 || cur >= len(lines) {
		a.stageInterlude(pos, 0, lines[0].At, p)
		return
	}
	l := &lines[cur]
	container := ui.Box().Key("stage-line").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Padding(4, 16, 56, 16), style.Align(style.Center), style.Justify(style.Center),
	).PassThrough(true)
	if steps {
		rows := partitaRows(l, h)
		if len(rows) == 0 {
			a.stageWords(l.Words, pos, base, 700, p)
			return
		}
		container.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				for ri, row := range rows {
					words := l.Words[row.from:row.to]
					scale := clamp32(row.scale*0.85, 0.85, 1.18)
					ui.Box().Key(ri).Style(style.Width(style.Fill), style.Margin(0, float32(ri%2)*12, 0, 0)).Children(func() {
						a.stageWords(words, pos, base*scale, 700, p)
					})
				}
			})
		})
	} else {
		container.Children(func() {
			a.stageWords(l.Words, pos, base, 700, p)
		})
	}
	if a.settings.StageSparks {
		container.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			a.stageSparks(pt, r, l.At, p.accent)
		})
	}
}

func (a *app) stageTilt(lang string, lines []lyrics.Line, cur int, pos time.Duration, w, h float32, p palette, scale float32) {
	_ = lang
	_ = h
	if cur < 0 || cur >= len(lines) {
		a.stageInterlude(pos, 0, lines[0].At, p)
		return
	}
	l := &lines[cur]
	size := min(w*0.068, 84) * min(scale, 1.5)
	avail := w * 0.96
	partWidth := func(part tiltPart) float32 {
		text := ""
		for _, wd := range l.Words[part.from:part.to] {
			text += wd.Text
		}
		tw := ui.ShapeText(text, style.Of(style.Font(brandFont), style.FontSize(size), style.FontWeight(style.Weight(500))), 0).Width
		return tw
	}
	parts := tiltParts(l, func(parts []tiltPart) bool {
		for _, part := range parts {
			if partWidth(part) > avail {
				return false
			}
		}
		return true
	})
	maxW := float32(0)
	for _, part := range parts {
		maxW = max(maxW, partWidth(part))
	}
	if maxW > avail && maxW > 0 {
		size *= max(0.5, avail/maxW)
	}
	container := ui.Box().Key("stage-line").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Padding(4, 16, 56, 16), style.Align(style.Center), style.Justify(style.Center),
	).PassThrough(true)
	container.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			for pi, part := range parts {
				words := l.Words[part.from:part.to]
				weight := 700
				if part.lean {
					weight = 500
				}
				pSize := size
				if part.tail {
					pSize *= 1.12
				}
				ui.Row().Key(pi).Style(
					style.Wrap(true), style.Justify(style.Center), style.Align(style.Center),
					style.Italic(part.lean), style.Gap(0),
				).PassThrough(true).Children(func() {
					for wi, wd := range words {
						ui.Text(wd.Text).Key(wi).Style(
							style.FontSize(pSize), style.FontWeight(weight), style.NoWrap(true),
							style.LetterSpacing(func() float32 {
								if part.lean {
									return pSize * 0.02
								}
								return 0
							}()),
							style.LineHeight(1.25), style.Italic(part.lean),
							style.TextColor(stageWordColor(pos, wd, p)),
						)
					}
				})
			}
		})
	})
	if a.settings.StageSparks {
		container.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			a.stageSparks(pt, r, l.At, p.accent)
		})
	}
}

// stageSparks 在当前行外围绘制少量静态主题色短线；不随时间变化，不需要持续帧。
func (a *app) stageSparks(pt *ui.Painter, r ui.Rect, seed time.Duration, accent style.Color) {
	n := 6
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	radius := min(r.W, r.H) * 0.28
	if radius <= 0 {
		return
	}
	for i := range n {
		s := float64(seed/time.Millisecond) + float64(i)*13.7
		ang := 2 * math.Pi * (float64(i) + float64(lineRandom(s, 1))*0.4) / float64(n)
		r0 := radius * (0.92 + 0.12*float32(lineRandom(s, 2)))
		r1 := r0 + radius*0.16*(0.6+0.4*float32(lineRandom(s, 3)))
		dx, dy := float32(math.Cos(ang)), float32(math.Sin(ang))
		pt.Line(cx+dx*r0, cy+dy*r0, cx+dx*r1, cy+dy*r1, 1.5, accent.Alpha(0.55))
	}
}

func (a *app) stageInterlude(pos, from, to time.Duration, p palette) {
	progress := clamp01(float32((pos - from).Seconds() / max(0.1, (to-from).Seconds())))
	ui.Row().Key("interlude").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Align(style.Center), style.Justify(style.Center), style.Gap(10),
	).PassThrough(true).Children(func() {
		for i := range 3 {
			lit := clamp01(progress*3 - float32(i))
			color := p.controlBorder
			if lit > 0 {
				color = p.controlBorder.Mix(p.accent, lit)
			}
			ui.Box().Key(i).Style(style.Width(10), style.Height(10), style.Radius(5), style.Background(color))
		}
	})
}
