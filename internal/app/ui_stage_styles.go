package app

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
)

// 舞台保留 Flow（逐词）、Steps（云阶分块）和 Tilt（倾斜分段）三种排版偏好。
var stageStyles = []struct{ id, label string }{
	{"", N("Flow")},
	{"partita", N("Steps")},
	{"tilt", N("Tilt")},
}

// stageStyleButton 显示当前样式并打开切换菜单。
func (a *app) stageStyleButton() {
	p := a.pal
	b := ui.ButtonBase().Key("stage-style").Style(
		style.Height(32), style.Padding(0, 10), style.Radius(uiControlRadius),
		style.Gap(4), style.Align(style.Center), style.NoShrink(true),
		style.Background(style.Transparent), style.TextColor(p.muted),
		style.Hover(style.Background(p.hover), style.TextColor(p.text)),
		style.Pressed(style.Background(p.press)),
	).Label(T("Stage Style")).Tooltip(T("Stage Style"))
	b.Children(func() {
		ui.Text(func() string {
			a.watchModel()
			label := stageStyles[0].label
			for _, st := range stageStyles {
				if st.id == a.settings.StageStyle {
					label = st.label
				}
			}
			return T(label)
		}).Style(style.FontSize(libraryTextSize(13)), style.FontWeight(600), style.SingleLine(true))
		ui.Icon(iconDown).Style(style.Width(12), style.Height(12))
	})
	b.Menu(func(m *ui.Menu) {
		a.styleMenu(m)
		for _, st := range stageStyles {
			st := st
			m.Item(T(st.label)).Checked(a.settings.StageStyle == st.id).OnClick(func() {
				if a.settings.StageStyle != st.id {
					a.settings.StageStyle = st.id
					a.settings.save()
					a.modelChanged()
				}
			})
		}
		m.Separator()
		m.Item(T("Sparks")).Checked(a.settings.StageSparks).OnClick(func() {
			a.settings.StageSparks = !a.settings.StageSparks
			a.settings.save()
			a.modelChanged()
		})
	})
}

// stageUnits 将词拆成云阶和倾诉的断行单元 [from, to)：西文按词，中日文按空格和标点，过长时约四字一组；标点随前词，缩写不拆。
func stageUnits(words []lyrics.Word) [][2]int {
	var units [][2]int
	phrase := func(from, to int) {
		// 过长连续字符按约四字拆分。
		n := (to - from + 3) / 4
		if to-from <= 6 {
			n = 1
		}
		for k := range n {
			units = append(units, [2]int{from + (to-from)*k/n, from + (to-from)*(k+1)/n})
		}
	}
	from := 0
	for i, w := range words {
		if i == from && len(units) > 0 && strings.TrimFunc(w.Text, isMark) == "" {
			// 独立标点并入前一单元。
			units[len(units)-1][1] = i + 1
			from = i + 1
			continue
		}
		// 撇号或连字符连接前后单词，如 It’s。
		last, _ := utf8.DecodeLastRuneInString(w.Text)
		if i+1 == len(words) || isMark(last) && !strings.ContainsRune("'’-", last) {
			phrase(from, i+1)
			from = i + 1
		}
	}
	return units
}

// isMark 判断空格或标点断点。
func isMark(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) }

// wordsLength 统计非空格字符数。
func wordsLength(words []lyrics.Word) int {
	n := 0
	for _, w := range words {
		n += utf8.RuneCountInString(strings.TrimSpace(w.Text))
	}
	return n
}

// partitaRow 保存云阶一行的单词区间及位置，指示角位于左侧或右侧。
type partitaRow struct {
	from, to    int
	x, y, scale float32
	left        bool
}

// lineRandom 以行和单词为种子，保证每次布局一致。
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}

// partitaRows 按单元数和可用高度将歌词不均匀拆行，模拟手工排布。
func partitaRows(l *lyrics.Line, h float32) []partitaRow {
	units := stageUnits(l.Words)
	if len(units) == 0 {
		return nil
	}
	seed, k := float64(l.At/time.Millisecond)/1000, 0.0
	random := func() float32 { k++; return lineRandom(seed, k) }
	count := min(len(units), max(1, int(h*0.65/100)))
	rows := make([]partitaRow, 0, count)
	left, unit := len(units), 0
	for i := range count {
		n := left
		if i < count-1 {
			avg := float32(left) / float32(count-i)
			n = min(int(math.Ceil(float64(avg*1.5))), max(1, int(math.Round(float64(avg+(random()-0.5)*avg)))))
		}
		n = max(1, min(n, left-(count-i-1)))
		stagger := 20 + random()*80
		r := partitaRow{
			from:  units[unit][0],
			to:    units[unit+n-1][1],
			x:     stagger,
			y:     (float32(i) - float32(count-1)/2) * 2.5,
			scale: 0.8 + random()*0.9,
			left:  i%2 == 0,
		}
		if r.left {
			r.x = -stagger
		}
		rows = append(rows, r)
		unit += n
		left -= n
	}
	return rows
}

// tiltPart 保存倾诉片段的单词区间和倾斜状态，较短尾段使用更大字号。
type tiltPart struct {
	from, to   int
	lean, tail bool
}

// tiltParts 按字符数均衡拆为一到四段，约三分之一倾斜；最宽片段放不下时继续拆分，最多四段。
func tiltParts(l *lyrics.Line, fits func([]tiltPart) bool) []tiltPart {
	units := stageUnits(l.Words)
	if len(units) == 0 {
		return nil
	}
	seed := float64(l.At/time.Millisecond) / 1000
	chars := wordsLength(l.Words)
	score := math.Log(float64(chars)+4) / math.Log(24) * float64(lineRandom(seed, 1)*0.6+0.7) * 0.75
	n := 4
	for i, at := range []float64{0.45, 1.05, 1.7} {
		if score < at {
			n = i + 1
			break
		}
	}
	var parts []tiltPart
	for {
		parts = splitParts(l.Words, units, min(n, len(units)))
		var lean []int
		for i := range parts {
			if lineRandom(seed, 100+float64(i)) < 0.35 {
				lean = append(lean, i)
			}
		}
		if len(lean) > 0 {
			parts[lean[int(lineRandom(seed, 200)*float32(len(lean)))]].lean = true
		}
		if n >= 4 || n >= len(units) || fits(parts) {
			break
		}
		n++
	}
	if k := len(parts); k > 1 && !parts[k-1].lean {
		last, before := wordsLength(l.Words[parts[k-1].from:parts[k-1].to]), wordsLength(l.Words[parts[k-2].from:parts[k-2].to])
		parts[k-1].tail = last <= 2 && last*2 <= before
	}
	return parts
}

// splitParts 按单元边界均衡拆为 n 段，优先选标点后断点。
func splitParts(words []lyrics.Word, units [][2]int, n int) []tiltPart {
	total := float32(wordsLength(words))
	before := make([]float32, len(units)+1) // 每个单元前的字符数
	for i, u := range units {
		before[i+1] = before[i] + float32(wordsLength(words[u[0]:u[1]]))
	}
	parts := make([]tiltPart, 0, n)
	from := 0 // 下一片段起始单元
	for k := 1; k < n; k++ {
		at, best := -1, float32(0)
		for cut := from + 1; cut <= len(units)-(n-k); cut++ {
			d := float32(math.Abs(float64(before[cut] - total*float32(k)/float32(n))))
			if last, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(words[units[cut-1][1]-1].Text)); unicode.IsPunct(last) {
				d -= total * 0.15
			}
			if at < 0 || d < best {
				at, best = cut, d
			}
		}
		parts = append(parts, tiltPart{from: units[from][0], to: units[at-1][1]})
		from = at
	}
	return append(parts, tiltPart{from: units[from][0], to: units[len(units)-1][1]})
}

// partitaLine 居中堆叠云阶各行，在首词开始时从指示角一侧滑入，词语沿用经典弹入，整行随退出略放大。
func (a *app) partitaLine(l *lyrics.Line, pos time.Duration, f, h, fade float32, p palette) {
	const lookahead = 80 * time.Millisecond
	rows := partitaRows(l, h)
	if wordsLength(l.Words) > 40 {
		f *= 0.8
	}
	f *= 0.8
	grow := 1 + 0.05*(1-fade)
	ui.Column().Key(l.At).Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Padding(4, 16, 56, 16),
		style.Align(style.Center), style.Justify(style.Center),
		style.Opacity(fade), style.Scale(grow),
	).PassThrough(true).Children(func() {
		for ri, row := range rows {
			words := l.Words[row.from:row.to]
			since := float32((pos - (words[0].Start - lookahead)).Seconds())
			end := float32((pos - max(words[len(words)-1].End, words[len(words)-1].Start+150*time.Millisecond)).Seconds())
			side := float32(40)
			if row.left {
				side = -40
			}
			x, rowScale, opacity := row.x+side, float32(0.85), float32(0)
			if since > 0 {
				e := springStep(since)
				x, rowScale, opacity = lerp(row.x+side, row.x, e), lerp(0.85, 1, e), clamp01(since/0.1)
			}
			// 行末下方的指示角随进入绘出，演唱时点亮。
			guide, color, alpha := easeOutCubic(since/0.4), p.text, float32(0.14)
			switch {
			case end > 0:
				alpha = 0.22
			case since > 0:
				color, alpha = p.accent, 1
			}

			shapes := make([]wordShape, len(words))
			widths := make([]float32, len(words))
			seed := float64(words[0].Start/time.Millisecond) / 1000
			for i, w := range words {
				widths[i] = ui.ShapeText(w.Text, style.Of(style.Font(brandFont), style.FontSize(f), style.FontWeight(800)), 0).Width
				ws := seed + float64(i)*7.13
				shapes[i] = wordShape{
					x:      (lineRandom(ws, 1) - 0.5) * 12,
					y:      (lineRandom(ws, 2) - 0.5) * 12,
					rotate: (lineRandom(ws, 3) - 0.5) * 6,
					scale:  row.scale,
					drift:  (lineRandom(ws, 8) - 0.5) * 20,
				}
			}
			spaceWords(shapes, widths, f*0.1)
			shapes[len(shapes)-1].margin = 0
			shapes[len(shapes)-1].last = ri == len(rows)-1

			pad := f * (row.scale*1.4 - 1) / 2
			rowLeft := row.left
			ui.Row().Key(ri).Style(
				style.Align(style.Center), style.Padding(3, 8),
				style.Margin(max(0, pad), 0, max(0, pad)+10, 0),
				style.Opacity(opacity), style.X(x), style.Y(row.y), style.Scale(rowScale),
			).Draw(func(pt *ui.Painter, r ui.Rect) {
				if guide <= 0 {
					return
				}
				c := color.Alpha(alpha * guide)
				bottom := r.Y + r.H
				if rowLeft {
					pt.Line(r.X-8, bottom+16, r.X-8, bottom+16-32*guide, 1, c)
					pt.Line(r.X-16, bottom+8, r.X-16+(r.W+36)*guide, bottom+8, 1, c)
				} else {
					pt.Line(r.X+r.W+8, bottom+16, r.X+r.W+8, bottom+16-32*guide, 1, c)
					pt.Line(r.X+r.W+16, bottom+8, r.X+r.W+16-(r.W+36)*guide, bottom+8, 1, c)
				}
			}).Children(func() {
				for i, w := range words {
					a.stageWord(w, shapes[i], pos, f, p)
				}
			})
		}
	})
}

// tiltLead 控制倾诉片段在首词前提前显示的时间。
const tiltLead = 250 * time.Millisecond

// tiltLine 将片段竖向居中，依次上移并逐字淡入、放大；倾斜段用强调色、更宽字距和交错高度，按需逐词发射火花。
func (a *app) tiltLine(l *lyrics.Line, pos time.Duration, w, fade float32, p palette, sparks bool, scale float32) {
	size := min(w*0.06875, 90) * scale
	avail := w * 0.85
	styleOf := func(part tiltPart) (weight int, spacing float32) {
		if part.lean {
			return 300, 0.15
		}
		return 400, 0.08
	}
	width := func(part tiltPart) float32 {
		weight, spacing := styleOf(part)
		text := ""
		for _, wd := range l.Words[part.from:part.to] {
			text += wd.Text
		}
		text = strings.TrimSpace(text)
		tw := ui.ShapeText(text, style.Of(style.Font(brandFont), style.FontSize(size), style.FontWeight(style.Weight(weight))), 0).Width
		return tw + float32(utf8.RuneCountInString(text))*size*spacing
	}
	widest := func(parts []tiltPart) float32 {
		m := float32(0)
		for _, part := range parts {
			m = max(m, width(part))
		}
		return m
	}
	parts := tiltParts(l, func(parts []tiltPart) bool { return widest(parts) <= avail })
	if m := widest(parts); m > avail {
		size *= max(0.5, avail/m)
	}

	ui.Column().Key(l.At).Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Padding(4, 16, 56, 16),
		style.Align(style.Center), style.Justify(style.Center), style.Gap(14),
		style.Opacity(fade), style.Y(-12*(1-fade)),
	).PassThrough(true).Children(func() {
		for pi, part := range parts {
			a.tiltPartView(l.Words[part.from:part.to], part, pos, size, p, sparks, pi == len(parts)-1)
		}
	})
}

// tiltPartView 按播放位置绘制片段，last 标记行末片段。
func (a *app) tiltPartView(words []lyrics.Word, part tiltPart, pos time.Duration, size float32, p palette, sparks, last bool) {
	ease := func(t float32) float32 { t = clamp01(t); return 1 - (1-t)*(1-t) }
	since := float32((pos - (words[0].Start - tiltLead)).Seconds())
	weight, spacing, gap, color, pulse := 400, float32(0.08), float32(0.25), p.text, float32(0.15)
	in := ease(since / 0.55)
	rise, partScale, stagger := 20*(1-in), float32(1), float32(0.04)
	if part.lean {
		weight, spacing, gap, color, pulse = 300, 0.15, 0.35, p.accent, 0.18
		in = ease(since / 0.6)
		rise, partScale, stagger = 24*(1-in), 0.92+0.08*in, 0.05
	} else if part.tail {
		size *= 1.18
	}
	row := ui.Row().Style(style.Align(style.Center), style.Opacity(in), style.Y(rise), style.Scale(partScale))
	row.Children(func() {
		k := 0 // 累计字符数，不计空格
		for wi, word := range words {
			text := strings.TrimRightFunc(word.Text, unicode.IsSpace)
			n := utf8.RuneCountInString(text)
			each := (word.End - word.Start) / time.Duration(max(n, 1))
			i := 0
			for _, r := range text {
				if unicode.IsSpace(r) {
					ui.Box().Key([2]int{wi, i}).Style(style.Width(size * gap))
					i++
					continue
				}
				// 放大持续至少 0.2 秒、最多 0.9 秒，之后停留在略大的尺寸。
				start := word.Start + time.Duration(i)*each
				d := float32(min(max(each.Seconds(), 0.2), 0.9))
				t := float32((pos - start).Seconds())
				swell := float32(0)
				switch {
				case t < 0:
				case t <= d:
					swell = float32(math.Sin(float64(t / d * math.Pi)))
				default:
					swell = 0.25 * clamp01((t-d)/(d*1.2))
				}
				s := 1 + swell*pulse
				shown := ease((since - float32(k)*stagger) / 0.5)
				attrs := []style.Attr{
					style.Font(brandFont), style.FontSize(size), style.FontWeight(style.Weight(weight)),
					style.NoWrap(true), style.TextColor(color),
					style.MarginEnd(size * spacing), style.Opacity(shown),
				}
				if part.lean {
					// 高低交错，从两倍位移处进入。
					y := size / 6 * (2 - shown)
					if k%2 == 0 {
						y = -y
					}
					attrs = append(attrs, style.Italic(true), style.LineHeight(1.25), ui.Transforms([]style.Transform{{Scale: s}, {Y: y}}))
				} else {
					attrs = append(attrs, style.LineHeight(1.35), style.Scale(s))
				}
				ch := ui.Text(string(r)).Key([2]int{wi, i}).Style(attrs...)
				if sparks && i == 0 {
					wordSparks(ch, t, float64(word.Start/time.Millisecond), last && wi == len(words)-1, p)
				}
				i++
				k++
			}
			if text != word.Text && wi < len(words)-1 {
				ui.Box().Key([2]int{wi, -1}).Style(style.Width(size * gap))
			}
		}
	})
}

const sparkTime = 0.6

// wordSparks 在单词落位时按固定种子产生火花，行末更多更远；只在舞台本就需要的动画帧中绘制。
func wordSparks(e ui.Element, since float32, seed float64, last bool, p palette) {
	if since < 0 || since >= sparkTime {
		return
	}
	t := since / sparkTime
	e.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		n, reach := 9, max(r.W, r.H)*0.75
		if last {
			n, reach = 16, reach*1.6
		}
		out := 1 - (1-t)*(1-t)*(1-t)
		fade := (1 - t) * (1 - t)
		color := p.accent.Mix(p.text, 0.6*(1-t))
		for i := range n {
			angle := 2 * math.Pi * (float64(i) + float64(lineRandom(seed, float64(i)))*0.7) / float64(n)
			dx, dy := float32(math.Cos(angle)), float32(math.Sin(angle))
			// 火花从词语边缘以不同速度射出。
			edge := r.W/2*0.7*abs32(dx) + r.H/2*0.7*abs32(dy)
			head := edge + reach*(0.55+0.45*lineRandom(seed, float64(i)+50))*out
			tail := max(edge, head-reach*0.3*(1-t))
			pt.Line(cx+dx*tail, cy+dy*tail, cx+dx*head, cy+dy*head, 0.8+1.6*(1-t), color.Alpha(0.9*fade))
		}
	})
}

func abs32(v float32) float32 { return max(v, -v) }
