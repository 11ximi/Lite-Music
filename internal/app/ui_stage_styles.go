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

// 舞台保留 Flow（逐行）、Steps（云阶分块）和 Tilt（倾斜分段）三种静态排版偏好。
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
