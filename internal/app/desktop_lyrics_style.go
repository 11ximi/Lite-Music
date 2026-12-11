package app

import (
	"fmt"
	"strings"
	"time"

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
var desktopLyricsPickColor func(done func(color ui.Color, ok bool))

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

func (a *app) desktopLyricsThemeAccent() ui.Color {
	base := ui.DarkTheme()
	if a.settings.desktopLyricsAppearanceID() == "light" {
		base = ui.LightTheme()
	}
	return paletteFor(base).accent
}

func (a *app) desktopLyricsAccent() ui.Color {
	s := a.settings
	if s.DesktopLyricsColor == "custom" {
		if hex, ok := desktopLyricsHex(s.DesktopLyricsCustomColor); ok {
			return ui.Hex(hex)
		}
	}
	for _, color := range desktopLyricColors {
		if color.id == s.DesktopLyricsColor && color.hex != "" {
			return ui.Hex(color.hex)
		}
	}
	return a.desktopLyricsThemeAccent()
}

func (a *app) desktopLyricsStyleControls(c *ui.Context, look desktopLyricsLook) {
	s := &a.settings
	themeAccent := a.desktopLyricsThemeAccent()
	customAccent := themeAccent
	if hex, ok := desktopLyricsHex(s.DesktopLyricsCustomColor); ok {
		customAccent = ui.Hex(hex)
	}
	for _, color := range desktopLyricColors {
		swatch := themeAccent
		switch {
		case color.id == "custom":
			swatch = customAccent
		case color.hex != "":
			swatch = ui.Hex(color.hex)
		}
		dot := ui.ButtonBase(c.Key("lyrics-color-"+color.id)).Size(14, 14).Radius(7).FocusRing(false).
			Label(T(color.label)).Background(swatch)
		if s.DesktopLyricsColor == color.id {
			dot.Border(2, look.text)
		} else {
			dot.Border(1, look.border)
		}
		if dot.Clicked() {
			s.DesktopLyricsColor = color.id
			a.changed()
		}
	}
	if s.DesktopLyricsColor != "custom" {
		return
	}
	// 未输入完整的颜色只留在输入框里，合法的 #rrggbb 才写入设置。
	well := ui.Box(c.Key("lyrics-custom"))
	type editState struct {
		text, saved string
		color       ui.Color
	}
	edit := ui.Local(well, "hex", func() editState {
		return editState{s.DesktopLyricsCustomColor, s.DesktopLyricsCustomColor, look.accent}
	})
	if edit.saved != s.DesktopLyricsCustomColor {
		edit.text, edit.saved = s.DesktopLyricsCustomColor, s.DesktopLyricsCustomColor
		edit.color = look.accent
	}
	well.Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			if ui.TextInput(c.Key("lyrics-hex"), &edit.text).Width(90).Placeholder("#rrggbb").Label(T("Custom Lyrics Color")).Changed() {
				if hex, ok := desktopLyricsHex(edit.text); ok {
					s.DesktopLyricsCustomColor, edit.saved = hex, hex
					edit.color = ui.Hex(hex)
					a.changed()
				}
			}
			if ui.ColorWell(c.Key("lyrics-color-well"), &edit.color).Size(24, 24).Label(T("Choose Lyrics Color")).Changed() {
				hex := fmt.Sprintf("#%02x%02x%02x", edit.color.R, edit.color.G, edit.color.B)
				s.DesktopLyricsCustomColor = hex
				edit.text, edit.saved = hex, hex
				a.changed()
			}
			pick := ui.ButtonBase(c.Key("lyrics-eyedropper")).Padding(3, 7).Radius(7).FocusRing(false).
				Label(T("Pick Color from Screen")).Disabled(desktopLyricsPickColor == nil)
			pick.Children(func() { ui.Text(c, "◎").FontSize(13).TextColor(look.muted) })
			if pick.Clicked() && desktopLyricsPickColor != nil {
				desktopLyricsPickColor(func(color ui.Color, ok bool) {
					if !ok {
						return
					}
					a.post(func() {
						s.DesktopLyricsColor = "custom"
						s.DesktopLyricsCustomColor = fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)
						a.changed()
					})
				})
			}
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

func (a *app) desktopLyricsWords(c *ui.Context, look desktopLyricsLook, size float32, line lyrics.Line, lang string, pos time.Duration) {
	spans := make([]ui.Span, len(line.Words))
	var delay time.Duration
	for i, word := range line.Words {
		progress := desktopLyricsWordProgress(word, pos)
		spans[i] = ui.Span{Text: word.Text, Color: look.next.MixOklab(look.current, progress)}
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
	ui.RichText(c.Key("lyrics-words"), spans...).Lang(lang).FontSize(size).FontWeight(800).LineHeight(1.2).
		TextAlign(ui.Center).MaxWidth(desktopLyricsWidth-128).TextShadow(0, 2, 6, look.shadow)
	if a.pl.Playing() && delay > 0 {
		c.After(delay)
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

func (a *app) drawDesktopLyrics(c *ui.Context, look desktopLyricsLook, size float32, now, next string, tr *music.Track, loaded bool) {
	mode := a.settings.desktopLyricsModeID()
	single := a.settings.DesktopLyricsSingle
	lines, _ := a.pl.Lyrics()
	pos := a.pl.Position()
	lang := lyrics.Lang(lines)
	cur := lyrics.Index(lines, pos)
	lineIndex := min(cur, len(lines)-1)
	for lineIndex >= 0 && strings.TrimSpace(lines[lineIndex].Text) == "" {
		lineIndex--
	}
	// 固定歌词画布与行槽位，背景和中心线不随歌词长度、首句等待或最后一句改变。
	const width = float32(desktopLyricsWidth - 100)
	container := ui.Column(c.Key("lyrics-content")).Width(width).Height(desktopLyricsCanvasHeight(size, single)).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Gap(6)
	type transition struct {
		text, next string
		track      *music.Track
		index      int
		mode       string
		previous   string
		start      time.Time
	}
	state := ui.Local(container, "transition", func() transition {
		return transition{text: now, next: next, track: tr, index: lineIndex, mode: mode}
	})
	if state.text != now || state.index != lineIndex || state.track != tr || state.mode != mode {
		previous := ""
		if (mode == "smooth" || mode == "line") && state.mode == mode && state.track == tr && lineIndex == state.index+1 && state.next == now {
			previous = state.text
		}
		*state = transition{text: now, next: next, track: tr, index: lineIndex, mode: mode, previous: previous, start: c.Now()}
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
			c.After(16 * time.Millisecond)
		}
	}
	textWidth := width - 80
	drawText := func(key, value string, fontSize float32, weight int, color ui.Color, words bool) {
		// 每句独立缩小到可用宽度，始终保持一行，避免长短句切换时换行挤走下一句。
		measured, _ := c.MeasureText(0, ui.Span{Text: value, Font: uiFont, Size: fontSize, Weight: weight})
		if measured > textWidth {
			fontSize *= textWidth / measured
		}
		if words && lineIndex >= 0 && len(lines[lineIndex].Words) > 0 {
			a.desktopLyricsWords(c, look, fontSize, lines[lineIndex], lang, pos)
		} else {
			ui.Text(c.Key(key), value).FontSize(fontSize).FontWeight(weight).LineHeight(1.2).NoWrap().
				TextAlign(ui.Center).MaxWidth(textWidth).TextColor(color).TextShadow(0, 2, 6, look.shadow)
		}
	}
	slot := func(key, value string, fontSize float32, weight int, color ui.Color, words, animate bool) {
		height := desktopLyricsSlotHeight(fontSize)
		row := ui.Box(c.Key(key)).Width(width - 48).Height(height).Shrink(0).Clip()
		row.Children(func() {
			text := func(key, value string, offset float32, color ui.Color) {
				ui.Row(c.Key(key)).Absolute().Left(0).Right(0).Top(offset).Height(height).Justify(ui.Center).AlignItems(ui.Center).
					Children(func() { drawText(key+"-text", value, fontSize, weight, color, words) })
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
	container.Children(func() {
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
}
