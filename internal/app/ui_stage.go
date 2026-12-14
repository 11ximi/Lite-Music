package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 舞台沿用 Folia 经典样式，逐词弹入、点亮、回落并漂移；画面只由播放位置决定，跳转和正常播放得到相同帧。

// wordShape 为同一行固定词语位置与倾角，last 标记行末。
type wordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32
	last                       bool
}

// lineRandom 以行和单词为种子，保证每次布局一致。
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}

// springStep 使用 Folia 的刚度 200、阻尼 20，略微过冲并约半秒归稳。
func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

type stageShapeKey struct {
	at    time.Duration
	text  string
	words int
	f2    int
}

type stageWidthKey struct {
	text   string
	f2     int
	weight style.Weight
}

var (
	stageShapeCache = map[stageShapeKey][]wordShape{}
	stageWidthCache = map[stageWidthKey]float32{}
)

func stageWordWidth(text string, f float32, weight style.Weight) float32 {
	k := stageWidthKey{text: text, f2: int(math.Round(float64(f) * 2)), weight: weight}
	if w, ok := stageWidthCache[k]; ok {
		return w
	}
	if len(stageWidthCache) >= 512 {
		clear(stageWidthCache)
	}
	w := ui.ShapeText(text, style.Of(style.FontSize(f), style.FontWeight(weight)), 0).Width
	stageWidthCache[k] = w
	return w
}

func stageShapes(l *lyrics.Line, f float32) []wordShape {
	key := stageShapeKey{at: l.At, text: l.Text, words: len(l.Words), f2: int(math.Round(float64(f) * 2))}
	if cached, ok := stageShapeCache[key]; ok {
		return cached
	}
	seed := float64(l.At / time.Millisecond)
	shapes := make([]wordShape, len(l.Words))
	widths := make([]float32, len(l.Words))
	for i, w := range l.Words {
		widths[i] = stageWordWidth(w.Text, f, 800)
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
	if len(stageShapeCache) >= 64 {
		clear(stageShapeCache)
	}
	stageShapeCache[key] = shapes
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

func (a *app) stage(tr *music.Track, accent style.Color) {
	a.ensureSignals()
	c := ui.Current()
	pl := a.pl
	tick := ui.NewSignal[uint64](0)
	var frameLoop *ui.FrameLoop
	var cancelAfter func()
	stopSched := func() {
		if frameLoop != nil {
			frameLoop.Stop()
		}
		if cancelAfter != nil {
			cancelAfter()
			cancelAfter = nil
		}
	}
	ui.OnCleanup(stopSched)

	box := ui.Box().Key("stage").Style(style.Grow(1))
	a.npRise(box, 1)
	box.Children(func() {
		ui.Dynamic(func() {
			tick.Get()
			a.sigUI.playRev.Get()
			a.sigUI.posSig.Get()
			a.sigUI.settingsRev.Get()
			a.sigUI.rev.Get()
			sz := c.Size().Get()
			w, h := sz.Width, sz.Height
			f := min(64, max(36, w*0.045))
			curTrack := pl.Current()
			if curTrack == nil {
				curTrack = tr
			}
			lines, loaded := pl.Lyrics()
			// 静默区间用热评占据中央，歌词接近隐藏，见 ui_quiet.go。
			dim, quiet := a.quietShown(box, curTrack, lines, loaded)
			if len(lines) == 0 {
				stopSched()
				quietUnder(ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center)), dim).Children(func() {
					if !loaded {
						stageSkeleton(npShimmer(), f, w)
						return
					}
					ui.Text(T("No lyrics. Enjoy the music.")).Style(style.FontSize(28), style.FontWeight(800), style.TextColor(white.Alpha(0.4)))
				})
				a.stageQuiet(dim, f, w)
				return
			}
			pos := pl.Position()
			cur := lyrics.Index(lines, pos)
			// 热评下没有运动内容，只需调度静默结束的那一帧。
			stopSched()
			if pl.Playing() && !(quiet && dim > 0.98) {
				// 倾斜样式在演唱前稍提前显示片段。
				lead := 80 * time.Millisecond
				if a.settings.StageStyle == "tilt" {
					lead = tiltLead
				}
				immediate, wait := stageNextFrame(lines, cur, pos, lead)
				if immediate {
					if frameLoop == nil {
						frameLoop = ui.OnFrame(func(ui.Frame) bool {
							tick.Set(tick.Peek() + 1)
							return false
						})
					} else {
						frameLoop.Start()
					}
				} else if wait > 0 {
					cancelAfter = c.After(wait, func() {
						cancelAfter = nil
						tick.Set(tick.Peek() + 1)
					})
				}
			}

			// 日文歌词统一使用日文字体，翻译使用界面语言字体。
			lang := lyrics.Lang(lines)
			defer a.stageQuiet(dim, f, w)
			quietUnder(ui.Box().Key("sung").Lang(lang).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true), dim).Children(func() {
				// 新行进入时旧行退出。
				if cur > 0 {
					gone := float32((pos - lines[cur].At).Seconds()) / 0.4
					if gone < 1 {
						a.stageLine(&lines[cur-1], pos, f, w, h, 1-easeOutCubic(gone), accent)
					}
				}
				switch {
				case cur < 0:
					a.interlude(pos, 0, lines[0].At)
				case cur+1 < len(lines) && pos > lines[cur].End+time.Second && lines[cur+1].At-lines[cur].End > 4*time.Second:
					// 距离下一行较久，显示间奏。
					a.interlude(pos, lines[cur].End, lines[cur+1].At)
				default:
					a.stageLine(&lines[cur], pos, f, w, h, 1, accent)
				}

				// 翻译和下一行放在底部。
				ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(24), style.Align(style.Center), style.Gap(8)).PassThrough(true).Children(func() {
					if cur >= 0 && lines[cur].Translation != "" {
						ui.Text(lines[cur].Translation).Key("translation").Lang(c.Locale()).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(white.Alpha(0.72)), style.TextAlign(style.Center))
					}
					if cur+1 < len(lines) {
						ui.Text(lines[cur+1].Text).Key("next").Style(style.FontSize(14), style.TextColor(white.Alpha(0.32)), style.TextAlign(style.Center), style.SingleLine(true))
					}
				})
			})
		})
	})
}

// stageNextFrame 按变化调度：弹入和高光变化时立即刷新，仅漂移时每秒少量帧，否则等下个词提前 lead 时刷新。
func stageNextFrame(lines []lyrics.Line, cur int, pos, lead time.Duration) (immediate bool, wait time.Duration) {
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
	wait = 100 * time.Millisecond // 漂移与间奏呼吸
	if !drifting && next > 0 {
		wait = min(next, 250*time.Millisecond)
	}
	return false, wait
}

// stageLine 按播放位置绘制整行，fade 控制透明度。
func (a *app) stageLine(l *lyrics.Line, pos time.Duration, f, w, h, fade float32, accent style.Color) {
	if len(l.Words) == 0 && l.Text != "" {
		// 纯行歌词未拆词时自动按时间均匀切分，避免舞台主歌词留空。
		synth := *l
		synth.Words = synthesizeStageWords(l)
		l = &synth
	}
	switch a.settings.StageStyle {
	case "partita":
		a.partitaLine(l, pos, f, h, fade, accent)
		return
	case "tilt":
		tiltLine(l, pos, w, fade, accent, a.settings.StageSparks)
		return
	}
	seed := float64(l.At / time.Millisecond)
	shapes := stageShapes(l, f)
	// 行可以居左、居中或居右，并略作上下偏移。
	justify := []style.Alignment{style.Start, style.Center, style.End}[int(seed)%3]
	lift := []float32{-0.14, 0, 0.12}[int(seed*2)%3] * h

	ui.Row().Key(l.At).Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Padding(0, w*0.1), style.Wrap(true), style.Justify(justify), style.AlignContent(style.Center), style.Align(style.Center),
		style.Opacity(fade), style.Translate(0, lift),
	).PassThrough(true).Children(func() {
		for i, word := range l.Words {
			a.stageWord(i, word, shapes[i], pos, f, accent)
		}
	})
}

// synthesizeStageWords 为纯行歌词按时间均匀拆分词语，确保舞台模式永不留空。
func synthesizeStageWords(l *lyrics.Line) []lyrics.Word {
	parts := strings.Fields(l.Text)
	if len(parts) <= 1 {
		runes := []rune(strings.TrimSpace(l.Text))
		if len(runes) == 0 {
			return nil
		}
		parts = make([]string, len(runes))
		for i, r := range runes {
			parts[i] = string(r)
		}
	}
	dur := max(l.End-l.At, 2*time.Second)
	step := dur / time.Duration(len(parts))
	out := make([]lyrics.Word, len(parts))
	for i, part := range parts {
		start := l.At + time.Duration(i)*step
		out[i] = lyrics.Word{
			Text:  part,
			Start: start,
			End:   start + step,
		}
	}
	return out
}

// stageWord 按播放位置绘制待唱、演唱中和已唱状态。
func (a *app) stageWord(key int, word lyrics.Word, s wordShape, pos time.Duration, f float32, accent style.Color) {
	const lookahead = 80 * time.Millisecond
	start := word.Start - lookahead
	end := max(word.End, word.Start+150*time.Millisecond)
	since := float32((pos - start).Seconds())
	after := float32((pos - end).Seconds())
	singing := float32(max(0.08, (end - word.Start).Seconds()))

	// 待唱时缩小、偏移、旋转并隐藏。
	x := s.x + float32(math.Sin(float64(s.y)))*100
	y := s.y + float32(math.Cos(float64(s.x)))*50
	scale, rotate, opacity, blur := float32(0.5), s.rotate+20, float32(0), float32(10)
	color := white.Alpha(0.5)
	glow := float32(0)
	if since > 0 {
		// 演唱时弹入目标位置、放大并逐步点亮。
		e := springStep(since)
		x, y = lerp(x, s.x, e), lerp(y, s.y, e)
		scale, rotate = lerp(0.5, s.scale*1.4, e), lerp(s.rotate+20, s.rotate, e)
		opacity = clamp01(since / 0.1)
		blur = 10 * (1 - clamp01(since/0.2))
		color = white.Alpha(lerp(0.5, 1, clamp01(since/singing)))
		glow = clamp01(since / max(0.08, 0.3*singing))
	}
	if after > 0 {
		// 唱过后恢复大小、略暗并缓慢漂移。
		q := easeOutCubic(after / 0.5)
		scale = lerp(s.scale*1.4, s.scale, q)
		opacity = lerp(1, 0.82, q)
		rotate = s.rotate + s.drift*clamp01(after/5)
		color = white.Alpha(lerp(1, 0.5, easeOutCubic(after/0.8)))
		glow = 1 - clamp01(after/0.9)
	}

	box := ui.Box().Key(key).Style(
		style.MarginEnd(s.margin),
		style.Opacity(opacity),
		style.Pose(style.Transform{X: x, Y: y, Rotate: rotate, Scale: scale}),
	)
	box.Children(func() {
		text := ui.Text(word.Text).Key("body").Style(style.FontSize(f), style.FontWeight(800), style.NoWrap(true), style.TextColor(color))
		if blur > 0.3 {
			text.Blur(blur)
		}
		if glow > 0.01 {
			// 重复绘制发光文字并模糊，形成光晕。
			ui.Text(word.Text).Key("glow").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.FontSize(f), style.FontWeight(800), style.NoWrap(true), style.TextColor(accent.Alpha(0.85*glow))).Blur(f * 0.2).PassThrough(true)
		}
	})
	if a.settings.StageSparks {
		stageSparks(box, float32((pos - word.Start).Seconds()), float64(word.Start/time.Millisecond), s.last, accent)
	}
}

// interlude 在间奏显示呼吸三点，并随下一行接近逐步填满。
func (a *app) interlude(pos, from, to time.Duration) {
	c := ui.Current()
	progress := clamp01(float32((pos - from).Seconds() / max(0.1, (to-from).Seconds())))
	breath := 1 + 0.12*float32(math.Sin(float64(c.Now().UnixMilli())/420))
	ui.Row().Key("interlude").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(18)).PassThrough(true).Children(func() {
		for i := range 3 {
			lit := clamp01(progress*3 - float32(i))
			ui.Box().Key(i).Style(style.Width(16), style.Height(16), style.Radius(8), style.Background(white.Alpha(0.2+0.7*lit)), style.Scale(breath))
		}
	})
}
