package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/lyrics"
)

func TestLyricDragAcrossLineChange(t *testing.T) {
	a := scrollingLyrics(100)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	p := ui.Point{X: 1180 - 24 - 6, Y: 42 + npTopGap + npTabHeight + 16}
	tt.PressButton(p, 0, 1)
	p.Y += 180
	tt.MoveTo(p)
	y := a.lyricScroll.Y()
	if y <= 0 {
		t.Fatal("drag did not move lyrics")
	}
	a.pl.Hold(5 * time.Second)
	a.playChanged()
	tt.Advance(4 * time.Second)
	settled(tt)
	if a.lyricScroll.Y() != y {
		t.Errorf("follow interrupted drag: %v -> %v", y, a.lyricScroll.Y())
	}
	tt.ReleaseButton(p, 0)
	tt.Advance(5 * time.Second)
	settled(tt)
	if a.lyricScroll.Y() >= y {
		t.Error("lyrics did not resume following")
	}
}

func TestLyricWordProgressKeepsFocus(t *testing.T) {
	a := scrollingLyrics(20)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	if err := tt.Focus("Line 2"); err != nil {
		t.Fatal(err)
	}
	line, ok := tt.Find("Line 0")
	if !ok {
		t.Fatal("current lyric missing")
	}
	before := tt.Image()
	a.pl.Hold(4 * time.Second)
	tt.Advance(100 * time.Millisecond)
	after := tt.Image()
	if !tt.Focused("Line 2") {
		t.Fatal("word update lost keyboard focus")
	}
	for y := int(line.Y); y < int(line.Y+line.H); y++ {
		for x := int(line.X); x < int(line.X+line.W); x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				return
			}
		}
	}
	t.Fatal("word highlight did not advance")
}

func BenchmarkLyricsWordTick(b *testing.B) {
	a := scrollingLyrics(100)
	tt := newTester(b, a.view, 1180, 780)
	settled(tt)
	b.ReportAllocs()
	for b.Loop() {
		a.pl.Hold((a.pl.Position() + 40*time.Millisecond) % (4 * time.Second))
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	}
}

func TestLyricsReadingFrames(t *testing.T) {
	dir := framesDir(t)
	defer i18n.SetLanguage(i18n.Language())
	i18n.SetLanguage(i18n.Chinese)
	for _, dark := range []bool{false, true} {
		a := arcNPBase()
		lines := []lyrics.Line{}
		for i, text := range []string{"一束光落在街角", "风经过沉睡的车站", "远处的海还没有醒", "我把脚步放得很轻", "让夜色慢慢靠岸", "把星光留在窗边", "等第一班渡船", "带走昨夜的风", "天边升起一线蓝", "我们沿着堤岸走远", "听潮水漫过长街", "再回头看一眼"} {
			at := time.Duration(i) * 5 * time.Second
			lines = append(lines, lyrics.Line{At: at, End: at + 5*time.Second, Text: text})
		}
		lines[4].Translation = "Let the night drift slowly ashore"
		lines[5].Translation = "Leave the starlight by the window"
		lines[4].Words = lyrics.SpreadWords(lines[4].Text, lines[4].At, lines[4].End)
		a.pl.SetLyrics(lines)
		a.pl.Hold(23 * time.Second)
		arcNPFrame(t, dir, "reading-"+arcNPTheme(dark), a, 1180, 780, dark, 1, nil)
	}
}
