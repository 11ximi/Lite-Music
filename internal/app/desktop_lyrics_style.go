package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

var desktopLyricModes = []struct{ id, label string }{
	{"smooth", N("Smooth Scroll")},
	{"karaoke", N("Word Highlight")},
	{"line", N("Line by Line")},
}

func (s settings) desktopLyricsModeID() string {
	for _, mode := range desktopLyricModes {
		if mode.id == s.DesktopLyricsMode {
			return mode.id
		}
	}
	return "smooth"
}

func desktopLyricsModeIndex(id string) int {
	for i, mode := range desktopLyricModes {
		if mode.id == id {
			return i
		}
	}
	return 0
}

// desktopLyricsPickColor 由平台侧注入屏幕取色；回调应在主线程执行，ok 为 false 表示取消。
var desktopLyricsPickColor func(done func(color style.Color, ok bool))

// desktopLyricsHex 只接受不透明的六位颜色，输入到一半时不会传给 ui.Hex。
func desktopLyricsHex(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) != 7 || value[0] != '#' {
		return "", false
	}
	for _, ch := range value[1:] {
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f') {
			return "", false
		}
	}
	return value, true
}

func (a *app) desktopLyricsThemeAccent() style.Color {
	base := ui.DarkTheme()
	if a.settings.desktopLyricsAppearanceID() == "light" {
		base = ui.LightTheme()
	}
	return paletteFor(base).accent
}

func (a *app) desktopLyricsAccent() style.Color {
	s := a.settings
	if s.DesktopLyricsColor == "custom" {
		if hex, ok := desktopLyricsHex(s.DesktopLyricsCustomColor); ok {
			return style.Hex(hex)
		}
	}
	for _, color := range desktopLyricColors {
		if color.id == s.DesktopLyricsColor && color.hex != "" {
			return style.Hex(color.hex)
		}
	}
	return a.desktopLyricsThemeAccent()
}

// desktopLyricsWordProgress 使用歌词源里的逐字时间，零时长也按已唱完处理。
func desktopLyricsWordProgress(word lyrics.Word, pos time.Duration) float32 {
	if pos < word.Start {
		return 0
	}
	if word.End <= word.Start || pos >= word.End {
		return 1
	}
	return float32(pos-word.Start) / float32(word.End-word.Start)
}

func (a *app) desktopLyricsWords(lookSig *ui.Signal[desktopLyricsLook], tickSig *ui.Signal[uint64], size float32, line lyrics.Line, lang string) {
	ui.Spans(func() []ui.Span {
		a.watchPlay()
		tickSig.Get()
		look := lookSig.Get()
		pos := a.pl.Position()
		spans := make([]ui.Span, len(line.Words))
		for i, word := range line.Words {
			progress := desktopLyricsWordProgress(word, pos)
			color := look.next.MixOklab(look.current, progress)
			spans[i] = ui.Span{Text: word.Text, Style: style.Of(style.TextColor(color), ui.TextShadow(0, 1, 2, desktopLyricsTextShadow(color, look.pal)))}
		}
		return spans
	}).Key("lyrics-words").Lang(lang).Style(
		style.FontSize(size), style.FontWeight(800), style.LineHeight(1.2), style.TextAlign(style.Center),
		style.MaxWidth(desktopLyricsWidth-128),
		style.Font(brandFont),
	)
}

// desktopLyricsSlotHeight 是一个歌词槽位的高度，与槽位内的行高和内边距一致。
func desktopLyricsSlotHeight(size float32) float32 {
	return size*1.2 + 8
}

// desktopLyricsCanvasHeight 是当前行和下一行占用的固定画布高度，
// 不再使用固定的大画布，避免小字号时歌词与底部工具栏隔得太远。
func desktopLyricsCanvasHeight(size float32, single bool) float32 {
	height := desktopLyricsSlotHeight(size)
	if !single {
		height += 6 + desktopLyricsSlotHeight(size*0.7)
	}
	return height
}

func (a *app) drawDesktopLyrics(lookSig *ui.Signal[desktopLyricsLook], tickSig *ui.Signal[uint64]) {
	c := ui.Current()
	type transition struct {
		text, next string
		track      *music.Track
		index      int
		mode       string
		previous   string
		init       bool
	}
	var state transition
	var cancelTick func()
	ui.OnCleanup(func() {
		if cancelTick != nil {
			cancelTick()
			cancelTick = nil
		}
	})

	trans := ui.NewAnimated(float32(1), ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.Linear})
	type lyricsKey struct {
		trackID   string
		now, next string
		previous  string
		lineIndex int
		wordsLen  int
		mode      string
		lang      string
		size      float32
		single    bool
		loaded    bool
		light     bool
		accent    style.Color
	}
	curState := ui.NewSignal(lyricsKey{})

	computeKey := func() (lyricsKey, []lyrics.Line, int, time.Duration) {
		mode := a.settings.desktopLyricsModeID()
		single := a.settings.DesktopLyricsSingle
		size := float32(a.settings.desktopLyricsSize())
		look := lookSig.Peek()
		tr := a.pl.Current()
		lines, loaded := a.pl.Lyrics()
		pos := a.pl.Position()
		lang := lyrics.Lang(lines)
		cur := lyrics.Index(lines, pos)
		now, next := desktopLyricsLines(lines, cur)
		lineIndex := min(cur, len(lines)-1)
		for lineIndex >= 0 && strings.TrimSpace(lines[lineIndex].Text) == "" {
			lineIndex--
		}
		var trackID string
		if tr != nil {
			trackID = tr.Source + "\x00" + tr.ID
		}
		wordsLen := 0
		if lineIndex >= 0 && lineIndex < len(lines) {
			wordsLen = len(lines[lineIndex].Words)
		}
		k := lyricsKey{
			trackID:   trackID,
			now:       now,
			next:      next,
			lineIndex: lineIndex,
			wordsLen:  wordsLen,
			mode:      mode,
			lang:      lang,
			size:      size,
			single:    single,
			loaded:    loaded,
			light:     look.light,
			accent:    look.accent,
		}
		return k, lines, cur, pos
	}

	type triggerKey struct {
		model uint64
		play  uint64
		tick  uint64
		look  desktopLyricsLook
	}
	ui.Watch(func() triggerKey {
		return triggerKey{
			model: a.watchModel(),
			play:  a.watchPlay(),
			tick:  tickSig.Get(),
			look:  lookSig.Get(),
		}
	}, func(_, _ triggerKey) {
		k, lines, cur, pos := computeKey()
		tr := a.pl.Current()
		if !state.init {
			state = transition{text: k.now, next: k.next, track: tr, index: k.lineIndex, mode: k.mode, init: true}
		} else if state.text != k.now || state.index != k.lineIndex || state.track != tr || state.mode != k.mode {
			previous := ""
			if (k.mode == "smooth" || k.mode == "line") && state.mode == k.mode && state.track == tr && k.lineIndex == state.index+1 && state.next == k.now {
				previous = state.text
			}
			state = transition{text: k.now, next: k.next, track: tr, index: k.lineIndex, mode: k.mode, previous: previous, init: true}
			if previous != "" {
				duration := 280 * time.Millisecond
				if k.mode == "line" {
					duration = 200 * time.Millisecond
				}
				trans.Jump(0)
				trans.Animate(1, ui.Animation{Duration: duration, Ease: ui.Linear})
			} else {
				trans.Jump(1)
			}
		}
		state.next = k.next
		k.previous = state.previous
		curState.Set(k)

		// 只在播放时等下一行开始或逐字高亮推进，暂停或无歌词时不安排帧。
		if cancelTick != nil {
			cancelTick()
			cancelTick = nil
		}
		if a.pl.Playing() {
			var delay time.Duration
			if at, ok := desktopLyricsNextAt(lines, cur); ok && at > pos {
				delay = at - pos + 20*time.Millisecond
			}
			if k.mode == "karaoke" && k.now != "" && k.lineIndex >= 0 && k.lineIndex < len(lines) && len(lines[k.lineIndex].Words) > 0 {
				var wordDelay time.Duration
				for _, word := range lines[k.lineIndex].Words {
					progress := desktopLyricsWordProgress(word, pos)
					if progress < 1 {
						next := 30 * time.Millisecond
						if pos < word.Start {
							next = word.Start - pos
						}
						if wordDelay == 0 || next < wordDelay {
							wordDelay = next
						}
					}
				}
				if wordDelay > 0 && (delay == 0 || wordDelay < delay) {
					delay = wordDelay
				}
			}
			if delay > 0 {
				cancelTick = c.After(delay, func() {
					tickSig.Set(tickSig.Peek() + 1)
				})
			}
		}
	})

	// 固定歌词画布与行槽位，背景和中心线不随歌词长度、首句等待或最后一句改变。
	const width = float32(desktopLyricsWidth - 100)
	textWidth := width - 80
	container := ui.Column().Key("lyrics-content").Style(
		style.Width(width),
		style.Height(func() style.Length {
			a.watchModel()
			return style.Px(desktopLyricsCanvasHeight(float32(a.settings.desktopLyricsSize()), a.settings.DesktopLyricsSingle))
		}),
		style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(6),
		style.Radius(16), style.Padding(0, 8), style.BorderWidth(1),
		style.BorderColor(func() style.Color { return lookSig.Get().pal.hairline }),
		// 桌面歌词窗口保持透明，但歌词承载区必须有与壁纸无关的对比底，
		// 否则黑白或高纹理壁纸会让同一行文字在局部突然消失。
		style.Background(func() style.Color { return desktopLyricsPlate(lookSig.Get()) }),
	)
	container.Children(func() {
		ui.DynamicOn(curState.Get, func(k lyricsKey) {
			look := lookSig.Peek()
			tr := a.pl.Current()
			lines, _ := a.pl.Lyrics()
			drawText := func(key, value string, fontSize float32, weight int, color style.Color, words bool) {
				// 每句独立缩小到可用宽度，始终保持一行，避免长短句切换时换行挤走下一句。
				measured := ui.ShapeText(value, style.Of(style.Font(brandFont), style.FontSize(fontSize), style.FontWeight(style.Weight(weight))), 0).Width
				if measured > textWidth && measured > 0 {
					fontSize *= textWidth / measured
				}
				if words && k.lineIndex >= 0 && k.lineIndex < len(lines) && len(lines[k.lineIndex].Words) > 0 {
					a.desktopLyricsWords(lookSig, tickSig, fontSize, lines[k.lineIndex], k.lang)
				} else {
					ui.Text(value).Key(key).Style(
						style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.LineHeight(1.2),
						style.NoWrap(true), style.TextAlign(style.Center), style.MaxWidth(textWidth),
						style.TextColor(color), style.Font(brandFont), ui.TextShadow(0, 1, 2, desktopLyricsTextShadow(color, look.pal)),
					)
				}
			}
			slot := func(key, value string, fontSize float32, weight int, color style.Color, words, animate bool) {
				height := desktopLyricsSlotHeight(fontSize)
				row := ui.Box().Key(key).Style(style.Width(width-48), style.Height(height), style.NoShrink(true), style.Overflow(style.Clip))
				row.Children(func() {
					if animate && k.previous != "" {
						mode := k.mode
						easeOf := func(p float32) float32 {
							if mode == "smooth" {
								return p * p * (3 - 2*p)
							}
							return p
						}
						ui.Show(func() bool { return !trans.Settled() }, func() {
							attrs := []style.Attr{
								style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0),
								style.Height(height), style.Justify(style.Center), style.Align(style.Center),
								ui.LivePose(func() style.Transform {
									return style.Transform{Y: -height * easeOf(trans.Get())}
								}),
							}
							if mode == "smooth" {
								attrs = append(attrs, ui.LiveOpacity(func() float32 {
									return max(0, 1-easeOf(trans.Get()))
								}))
							}
							ui.Row().Key("leaving").Style(attrs...).Children(func() {
								drawText("leaving-text", k.previous, fontSize, weight, color, false)
							})
						})
						ui.Row().Key("entering").Style(
							style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0),
							style.Height(height), style.Justify(style.Center), style.Align(style.Center),
							ui.LivePose(func() style.Transform {
								return style.Transform{Y: height * (1 - easeOf(trans.Get()))}
							}),
						).Children(func() {
							drawText("entering-text", value, fontSize, weight, color, words)
						})
					} else {
						ui.Row().Key("text").Style(
							style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0),
							style.Height(height), style.Justify(style.Center), style.Align(style.Center),
						).Children(func() {
							drawText("text-text", value, fontSize, weight, color, words)
						})
					}
				})
			}
			if k.now == "" {
				value := k.next
				if value == "" {
					switch {
					case k.loaded:
						value = T("No lyrics. Enjoy the music.")
					case tr != nil:
						value = tr.Name
					default:
						value = T("Not Playing")
					}
				}
				// 等待首句也使用同一套颜色和字号，不再绕过样式分支。
				slot("current", value, k.size, 800, look.current, false, false)
				if !k.single {
					slot("next", "", k.size*0.7, 600, look.next, false, false)
				}
				return
			}
			slot("current", k.now, k.size, 800, look.current, k.mode == "karaoke", k.mode == "smooth" || k.mode == "line")
			if !k.single {
				slot("next", k.next, k.size*0.7, 600, look.next, false, false)
			}
		})
	})
}
