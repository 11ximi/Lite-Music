package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/lyrics"
	"github.com/11ximi/lite-music/internal/music"
)

// 舞台沿用 Folia 经典样式：Flow 逐词弹入点亮、Steps 错落入场、Tilt 分段逐字放大。
// 律动是用户显式选择的舞台模式，播放时按位置持续驱动动画，即使桌面关闭了通用动画效果；
// 暂停、无歌词或热评覆盖时仍停止请求帧。

// stageNextFrame 按变化调度：弹入和高光变化时立即刷新，仅漂移时每秒少量帧，否则等下个词提前 lead 时刷新。
func stageNextFrame(lines []lyrics.Line, cur int, pos, lead time.Duration) (anim bool, wait time.Duration) {
	if cur < 0 {
		if len(lines) > 0 {
			return false, max(time.Millisecond, min(100*time.Millisecond, lines[0].At-pos))
		}
		return false, 0
	}
	next, drifting := time.Duration(-1), false
	for i := max(cur-1, 0); i <= min(cur+1, len(lines)-1); i++ {
		for _, w := range lines[i].Words {
			start, end := w.Start-lead, max(w.End, w.Start+150*time.Millisecond)
			switch {
			case pos >= start && pos < max(start+700*time.Millisecond, end+900*time.Millisecond):
				// 弹入、逐字填充或高光淡出期间。
				return true, 0
			case pos >= end && pos < end+5*time.Second:
				drifting = true
			case pos < start && (next < 0 || start-pos < next):
				next = start - pos
			}
		}
	}
	if !drifting && next <= 0 {
		return false, 0
	}
	wait = 100 * time.Millisecond // 漂移与间奏呼吸
	if !drifting && next > 0 {
		wait = min(next, 250*time.Millisecond)
	}
	return false, wait
}

func (a *app) stage(p palette, scale, width, height float32) {
	c := ui.Current()
	pl := a.pl
	box := ui.Box().Key("stage").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Background(p.paper()), style.Overflow(style.Clip),
	)
	q := a.startQuiet(func() *music.Track { return pl.Current() }, pl.Lyrics)
	quietHidden := ui.NewMemo(func() bool { return q.shown.Get() && q.dim.Get() > 0.98 })

	tick := ui.NewSignal(uint64(0))
	frameTick := ui.NewSignal(uint64(0))
	nextFrame := ui.OnFrame(func(ui.Frame) bool {
		frameTick.Set(frameTick.Peek() + 1)
		return false
	})
	nextFrame.Stop()
	var timerCancel func()
	ui.OnCleanup(func() {
		nextFrame.Stop()
		if timerCancel != nil {
			timerCancel()
			timerCancel = nil
		}
	})

	ui.Effect(func() {
		frameTick.Get()
		a.watchModel()
		a.watchPlay()
		tick.Get()
		hidden := quietHidden.Get()
		visible := a.watchVisible()
		if timerCancel != nil {
			timerCancel()
			timerCancel = nil
		}
		lines, _ := pl.Lyrics()
		if !c.WindowActive().Get() || !visible || len(lines) == 0 || !pl.Playing() || hidden {
			nextFrame.Stop()
			return
		}
		pos := pl.Position()
		cur := lyrics.Index(lines, pos)
		lead := 80 * time.Millisecond
		if a.settings.StageStyle == "tilt" {
			lead = tiltLead
		}
		if anim, wait := stageNextFrame(lines, cur, pos, lead); anim {
			nextFrame.Start()
		} else if wait > 0 {
			timerCancel = c.After(wait, func() {
				timerCancel = nil
				tick.Set(tick.Peek() + 1)
			})
		}
	})

	box.Children(func() {
		type stageViewKey struct {
			frame, tick uint64
			model, play uint64
			sz          ui.Size
		}
		ui.DynamicOn(func() stageViewKey {
			return stageViewKey{
				frame: frameTick.Get(), tick: tick.Get(),
				model: a.watchModel(), play: a.watchPlay(), sz: ui.Size{Width: width, Height: height},
			}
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
				f := min(float32(64), max(float32(36), sz.Width*0.045))
				// 新行进入时旧行退出。
				if cur > 0 {
					gone := float32((pos - lines[cur].At).Seconds()) / 0.4
					if gone < 1 {
						a.stageLine(&lines[cur-1], pos, f, sz.Width, stageH, 1-easeOutCubic(gone), p, scale)
					}
				}
				switch {
				case cur < 0:
					a.stageInterlude(pos, 0, lines[0].At, p)
				case cur+1 < len(lines) && pos > lines[cur].End+time.Second && lines[cur+1].At-lines[cur].End > 4*time.Second:
					// 距离下一行较久，显示间奏。
					a.stageInterlude(pos, lines[cur].End, lines[cur+1].At, p)
				default:
					a.stageLine(&lines[cur], pos, f, sz.Width, stageH, 1, p, scale)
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

// wordShape 为同一行固定词语位置与倾角，last 标记行末。
type wordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32
	last                       bool
}

func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

type stageShapeKey struct {
	at time.Duration
	f  float32
}

// stageShapesFor 缓存同一行在相同字号下的排版，逐帧动画只读取结果。
func (a *app) stageShapesFor(l *lyrics.Line, f float32) []wordShape {
	key := stageShapeKey{at: l.At, f: f}
	if shapes, ok := a.stageShapeCache[key]; ok {
		return shapes
	}
	shapes := stageShapes(l, f)
	if a.stageShapeCache == nil || len(a.stageShapeCache) >= 64 {
		a.stageShapeCache = make(map[stageShapeKey][]wordShape, 8)
	}
	a.stageShapeCache[key] = shapes
	return shapes
}

func stageShapes(l *lyrics.Line, f float32) []wordShape {
	seed := float64(l.At / time.Millisecond)
	shapes := make([]wordShape, len(l.Words))
	widths := make([]float32, len(l.Words))
	for i, w := range l.Words {
		widths[i] = ui.ShapeText(w.Text, style.Of(style.Font(brandFont), style.FontSize(f), style.FontWeight(800)), 0).Width
	}
	for i := range l.Words {
		ws := seed + float64(i)
		shapes[i] = wordShape{
			x:      (lineRandom(ws, 1) - 0.5) * 36,
			y:      (lineRandom(ws, 2) - 0.5) * 36,
			rotate: (lineRandom(ws, 3) - 0.5) * 10,
			scale:  1.1 + lineRandom(ws, 4)*0.2,
			drift:  (lineRandom(ws, 5) - 0.5) * 10,
		}
	}
	spaceWords(shapes, widths, f*0.08)
	if len(shapes) > 0 {
		shapes[len(shapes)-1].last = true
	}
	return shapes
}

// spaceWords 为词语放大和位移预留相邻间距，避免演唱时相互重叠。
func spaceWords(shapes []wordShape, widths []float32, gap float32) {
	for i := range shapes {
		grow := widths[i] * (shapes[i].scale*1.4 - 1) / 2
		next, toward := float32(0), float32(0)
		if i+1 < len(shapes) {
			next = widths[i+1] * (shapes[i+1].scale*1.4 - 1) / 2
			toward = shapes[i].x - shapes[i+1].x
		}
		shapes[i].margin = max(2*gap, grow+next+toward+gap)
	}
}

// stageLine 按播放位置绘制整行，fade 控制透明度。
func (a *app) stageLine(l *lyrics.Line, pos time.Duration, f, w, h, fade float32, p palette, scale float32) {
	scale = min(scale, 1.6)
	if scale <= 0 {
		scale = 1
	}
	switch a.settings.StageStyle {
	case "partita":
		a.partitaLine(l, pos, f*scale, h, fade, p)
		return
	case "tilt":
		a.tiltLine(l, pos, w, fade, p, a.settings.StageSparks, scale)
		return
	}
	seed := float64(l.At / time.Millisecond)
	shapes := a.stageShapesFor(l, f*scale)
	// 行可以居左、居中或居右，并略作上下偏移。
	justify := [3]style.Alignment{style.Start, style.Center, style.End}[int(seed)%3]
	lift := [3]float32{-0.14, 0, 0.12}[int(seed*2)%3] * h

	ui.Row().Key(l.At).Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(56),
		style.Padding(0, w*0.1), style.Wrap(true), style.Justify(justify),
		style.AlignContent(style.Center), style.Align(style.Center),
		style.Opacity(fade), style.Y(lift),
	).PassThrough(true).Children(func() {
		for i, word := range l.Words {
			a.stageWord(word, shapes[i], pos, f*scale, p)
		}
	})
}

// stageWord 按播放位置绘制待唱、演唱中和已唱状态。
func (a *app) stageWord(word lyrics.Word, s wordShape, pos time.Duration, f float32, p palette) {
	const lookahead = 80 * time.Millisecond
	start := word.Start - lookahead
	end := max(word.End, word.Start+150*time.Millisecond)
	since := float32((pos - start).Seconds())
	after := float32((pos - end).Seconds())
	singing := float32(max(0.08, (end - word.Start).Seconds()))

	// 待唱时缩小、偏移、旋转并隐藏。
	x := s.x + float32(math.Sin(float64(s.y)))*100
	y := s.y + float32(math.Cos(float64(s.x)))*50
	fadeScale, rotate, opacity := float32(0.5), s.rotate+20, float32(0)
	color := p.muted
	if since > 0 {
		// 演唱时弹入目标位置、放大并逐步点亮。
		e := springStep(since)
		x, y = lerp(x, s.x, e), lerp(y, s.y, e)
		fadeScale, rotate = lerp(0.5, s.scale*1.4, e), lerp(s.rotate+20, s.rotate, e)
		opacity = clamp01(since / 0.1)
		color = p.muted.Mix(p.accent, clamp01(since/singing))
	}
	if after > 0 {
		// 唱过后恢复大小、略暗并缓慢漂移。
		q := easeOutCubic(after / 0.5)
		fadeScale = lerp(s.scale*1.4, s.scale, q)
		opacity = lerp(1, 0.82, q)
		rotate = s.rotate + s.drift*clamp01(after/5)
		color = p.accent.Mix(p.muted, easeOutCubic(after/0.8))
	}

	box := ui.Box().Style(style.MarginEnd(s.margin), style.Opacity(opacity), style.X(x), style.Y(y), style.Rotate(rotate), style.Scale(fadeScale))
	box.Children(func() {
		ui.Text(word.Text).Key("body").Style(style.Font(brandFont), style.FontSize(f), style.FontWeight(800), style.NoWrap(true), style.TextColor(color))
	})
	if a.settings.StageSparks {
		wordSparks(box, since, float64(word.Start/time.Millisecond), s.last, p)
	}
}

// stageInterlude 在间奏显示呼吸三点，并随下一行接近逐步填满。
func (a *app) stageInterlude(pos, from, to time.Duration, p palette) {
	c := ui.Current()
	progress := clamp01(float32((pos - from).Seconds() / max(0.1, (to-from).Seconds())))
	breath := 1 + 0.12*float32(math.Sin(float64(c.Now().UnixMilli())/420))
	ui.Row().Key("interlude").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Align(style.Center), style.Justify(style.Center), style.Gap(18),
	).PassThrough(true).Children(func() {
		for i := range 3 {
			lit := clamp01(progress*3 - float32(i))
			color := p.controlBorder.Mix(p.accent, lit)
			ui.Box().Key(i).Style(style.Width(16), style.Height(16), style.Radius(8), style.Background(color), style.Scale(breath))
		}
	})
}
