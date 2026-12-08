package speech

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
)

// 字幕按字符数限制长度：句末换行，足够长时可在逗号处断行，超长时优先在空格处断行。
const (
	lineMin  = 12
	lineMax  = 32
	lineTiny = 4 // 更短的行尝试并入前行
)

// Lines 将语音片段切成字幕行，长句按逗号拆分，按估算音节数分配时间。
func Lines(segs []Segment) []lyrics.Line {
	var out []lyrics.Line
	for _, s := range segs {
		parts := split(s.Text)
		total := 0
		for _, p := range parts {
			total += spoken(p)
		}
		at, said := s.Start, 0
		for _, p := range parts {
			said += spoken(p)
			end := s.Start + time.Duration(float64(s.End-s.Start)*float64(said)/float64(max(total, 1)))
			text := strings.TrimRightFunc(p, func(r rune) bool { return strings.ContainsRune("。，、；：,.;: ", r) })
			if text != "" {
				out = append(out, lyrics.Line{At: at, End: end, Text: text})
			}
			at = end
		}
	}
	return out
}

const (
	enders  = "。！？!?…；;"
	closers = "”’」』）)"
)

func split(text string) []string {
	var parts []string
	var cur strings.Builder
	n := 0 // cur 中的字符数
	cut := func() {
		if p := strings.TrimSpace(cur.String()); p != "" {
			if k := len(parts); k > 0 && spoken(p) < lineTiny && utf8.RuneCountInString(parts[k-1])+n <= lineMax {
				parts[k-1] += p
			} else {
				parts = append(parts, p)
			}
		}
		cur.Reset()
		n = 0
	}
	runes := []rune(strings.TrimSpace(text))
	for i, r := range runes {
		cur.WriteRune(r)
		n++
		next := ' '
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		switch {
		case strings.ContainsRune(closers, next):
			// 右引号或右括号留在当前句末。
		case strings.ContainsRune(enders, r) && (r != '…' || next != '…'),
			strings.ContainsRune(closers, r) && i > 0 && strings.ContainsRune(enders, runes[i-1]):
			cut()
		case strings.ContainsRune("，、：,:", r) && n >= lineMin:
			cut()
		case n >= lineMax && (unicode.IsSpace(r) || unicode.Is(unicode.Han, r)):
			cut()
		}
	}
	cut()
	return parts
}

// spoken 估算音节数：中日韩文字每字一个，其余单词约每三个字母一个；忽略标点和空格。
func spoken(text string) int {
	n, word := 0, 0
	for _, r := range text + " " {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			n++
			fallthrough
		case !unicode.IsLetter(r) && !unicode.IsNumber(r):
			n += (word + 2) / 3
			word = 0
		default:
			word++
		}
	}
	return n
}
