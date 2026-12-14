package app

import (
	"fmt"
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

func (a *app) desktopLyricsStyleControls() {
	s := &a.settings
	for _, color := range desktopLyricColors {
		color := color
		dot := ui.ButtonBase().Key("lyrics-color-"+color.id).Style(
			style.Width(14), style.Height(14), style.Radius(7),
			style.Dynamic(func() style.Attr {
				a.sigUI.desktopRev.Get()
				a.sigUI.settingsRev.Get()
				look := a.desktopLyricsLook()
				themeAccent := a.desktopLyricsThemeAccent()
				swatch := themeAccent
				switch {
				case color.id == "custom":
					if hex, ok := desktopLyricsHex(s.DesktopLyricsCustomColor); ok {
						swatch = style.Hex(hex)
					}
				case color.hex != "":
					swatch = style.Hex(color.hex)
				}
				bw, bc := float32(1), look.border
				if s.DesktopLyricsColor == color.id {
					bw, bc = 2, look.text
				}
				return style.Of(style.Background(swatch), style.BorderWidth(bw), style.BorderColor(bc))
			}),
		).FocusRing(false).Label(T(color.label))
		dot.OnClick(func() {
			s.DesktopLyricsColor = color.id
			a.changed()
		})
	}
	ui.Show(func() bool {
		a.sigUI.desktopRev.Get()
		a.sigUI.settingsRev.Get()
		return s.DesktopLyricsColor == "custom"
	}, func() {
		// 未输入完整的颜色只留在输入框里，合法的 #rrggbb 才写入设置。
		saved := s.DesktopLyricsCustomColor
		textSig := ui.NewSignal(s.DesktopLyricsCustomColor)
		colorSig := ui.NewSignal(a.desktopLyricsAccent())
		ui.Watch(func() uint64 {
			return a.sigUI.desktopRev.Get() + a.sigUI.settingsRev.Get()
		}, func(_, _ uint64) {
			if saved != s.DesktopLyricsCustomColor {
				saved = s.DesktopLyricsCustomColor
				textSig.Set(saved)
				colorSig.Set(a.desktopLyricsAccent())
			}
		})
		ui.Box().Key("lyrics-custom").Children(func() {
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.TextInput(textSig).Placeholder("#rrggbb").OnChange(func() {
					if hex, ok := desktopLyricsHex(textSig.Peek()); ok {
						s.DesktopLyricsCustomColor, saved = hex, hex
						colorSig.Set(style.Hex(hex))
						a.changed()
					}
				}).Key("lyrics-hex").Style(style.Width(90)).Label(T("Custom Lyrics Color"))

				ui.ColorWell(colorSig).Key("lyrics-color-well").Style(style.Width(24), style.Height(24)).Label(T("Choose Lyrics Color")).OnChange(func() {
					col := colorSig.Peek()
					hex := fmt.Sprintf("#%02x%02x%02x", col.R, col.G, col.B)
					s.DesktopLyricsCustomColor, saved = hex, hex
					textSig.Set(hex)
					a.changed()
				})

				pick := ui.ButtonBase().Key("lyrics-eyedropper").Style(style.Padding(3, 7), style.Radius(7)).FocusRing(false).
					Label(T("Pick Color from Screen")).Disabled(desktopLyricsPickColor == nil)
				pick.Children(func() {
					ui.Text("◎").Style(
						style.FontSize(13),
						style.Dynamic(func() style.Attr {
							a.sigUI.desktopRev.Get()
							a.sigUI.settingsRev.Get()
							return style.TextColor(a.desktopLyricsLook().muted)
						}),
					)
				})
				pick.OnClick(func() {
					if desktopLyricsPickColor == nil {
						return
					}
					desktopLyricsPickColor(func(color style.Color, ok bool) {
						if !ok {
							return
						}
						a.post(func() {
							s.DesktopLyricsColor = "custom"
							s.DesktopLyricsCustomColor = fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)
							a.changed()
						})
					})
				})
			})
		})
	})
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

func (a *app) desktopLyricsWords(look desktopLyricsLook, size float32, line lyrics.Line, lang string, pos time.Duration, tick *ui.Signal[uint64]) {
	c := ui.Current()
	spans := make([]ui.Span, len(line.Words))
	var delay time.Duration
	for i, word := range line.Words {
		progress := desktopLyricsWordProgress(word, pos)
		spans[i] = ui.Span{Text: word.Text, Style: style.TextColor(look.next.MixOklab(look.current, progress))}
		if progress < 1 {
			next := 30 * time.Millisecond
			if pos < word.Start {
				next = word.Start - pos
			}
			if delay == 0 || next < delay {
				delay = next
			}
		}
	}
	ui.Spans(spans).Key("lyrics-words").Lang(lang).Style(
		style.FontSize(size), style.FontWeight(800), style.LineHeight(1.2),
		style.TextAlign(style.Center), style.MaxWidth(desktopLyricsWidth-128),
		ui.TextShadow(0, 2, 6, look.shadow),
	)
	if a.pl.Playing() && delay > 0 {
		cancel := c.After(delay, func() {
			tick.Set(tick.Peek() + 1)
		})
		ui.OnCleanup(cancel)
	}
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

func (a *app) drawDesktopLyrics(tick *ui.Signal[uint64]) {
	c := ui.Current()
	// 固定歌词画布与行槽位，背景和中心线不随歌词长度、首句等待或最后一句改变。
	const width = float32(desktopLyricsWidth - 100)
	type transition struct {
		ready      bool
		text, next string
		track      *music.Track
		index      int
		mode       string
		previous   string
		start      time.Time
	}
	state := &transition{}

	container := ui.Column().Key("lyrics-content").Style(
		style.Width(width),
		style.Height(func() style.Length {
			a.sigUI.desktopRev.Get()
			a.sigUI.settingsRev.Get()
			return style.Px(desktopLyricsCanvasHeight(float32(a.settings.desktopLyricsSize()), a.settings.DesktopLyricsSingle))
		}),
		style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(6),
	)

	container.Children(func() {
		ui.Dynamic(func() {
			a.sigUI.desktopRev.Get()
			a.sigUI.settingsRev.Get()
			a.sigUI.playRev.Get()
			a.sigUI.playingSig.Get()
			a.sigUI.posSig.Get()
			tick.Get()

			look := a.desktopLyricsLook()
			size := float32(a.settings.desktopLyricsSize())
			mode := a.settings.desktopLyricsModeID()
			single := a.settings.DesktopLyricsSingle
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

			if !state.ready {
				*state = transition{ready: true, text: now, next: next, track: tr, index: lineIndex, mode: mode}
			} else if state.text != now || state.index != lineIndex || state.track != tr || state.mode != mode {
				previous := ""
				if (mode == "smooth" || mode == "line") && state.mode == mode && state.track == tr && lineIndex == state.index+1 && state.next == now {
					previous = state.text
				}
				*state = transition{ready: true, text: now, next: next, track: tr, index: lineIndex, mode: mode, previous: previous, start: c.Now()}
			}
			state.next = next

			progress := float32(1)
			if state.previous != "" {
				duration := 280 * time.Millisecond
				if mode == "line" {
					duration = 200 * time.Millisecond
				}
				progress = min(1, max(0, float32(c.Now().Sub(state.start))/float32(duration)))
				if progress < 1 {
					cancel := c.After(16*time.Millisecond, func() {
						tick.Set(tick.Peek() + 1)
					})
					ui.OnCleanup(cancel)
				} else {
					state.previous = ""
				}
			}

			textWidth := width - 80
			drawText := func(key, value string, fontSize float32, weight int, color style.Color, words bool) {
				// 每句独立缩小到可用宽度，始终保持一行，避免长短句切换时换行挤走下一句。
				if value != "" {
					measured := ui.ShapeText(value, style.Of(style.Font(uiFont), style.FontSize(fontSize), style.FontWeight(style.Weight(weight))), 0).Width
					if measured > textWidth && measured > 0 {
						fontSize *= textWidth / measured
					}
				}
				if words && lineIndex >= 0 && len(lines[lineIndex].Words) > 0 {
					a.desktopLyricsWords(look, fontSize, lines[lineIndex], lang, pos, tick)
				} else {
					ui.Text(value).Key(key).Style(
						style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.LineHeight(1.2),
						style.NoWrap(true), style.TextAlign(style.Center), style.MaxWidth(textWidth),
						style.TextColor(color), ui.TextShadow(0, 2, 6, look.shadow),
					)
				}
			}
			slot := func(key, value string, fontSize float32, weight int, color style.Color, words, animate bool) {
				height := desktopLyricsSlotHeight(fontSize)
				row := ui.Box().Key(key).Style(style.Width(width-48), style.Height(height), style.NoShrink(true), style.Overflow(style.Clip))
				row.Children(func() {
					text := func(key, value string, offset float32, color style.Color) {
						ui.Row().Key(key).Style(
							style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(offset),
							style.Height(height), style.Justify(style.Center), style.Align(style.Center),
						).Children(func() { drawText(key+"-text", value, fontSize, weight, color, words) })
					}
					if animate && progress < 1 {
						ease := progress
						leaving := color
						if mode == "smooth" {
							ease = progress * progress * (3 - 2*progress)
							leaving = color.Alpha(1 - ease)
						}
						text("leaving", state.previous, -height*ease, leaving)
						text("entering", value, height*(1-ease), color)
					} else {
						text("text", value, 0, color)
					}
				})
			}

			if now == "" {
				value := next
				if value == "" {
					switch {
					case loaded:
						value = T("No lyrics. Enjoy the music.")
					case tr != nil:
						value = tr.Name
					default:
						value = T("Not Playing")
					}
				}
				// 等待首句也使用同一套颜色和字号，不再绕过样式分支。
				slot("current", value, size, 800, look.current, false, false)
				if !single {
					slot("next", "", size*0.7, 600, look.next, false, false)
				}
				return
			}
			slot("current", now, size, 800, look.current, mode == "karaoke", mode == "smooth" || mode == "line")
			if !single {
				slot("next", next, size*0.7, 600, look.next, false, false)
			}
		})
	})
}
