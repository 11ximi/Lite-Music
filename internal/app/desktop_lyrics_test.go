package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/lyrics"
	"github.com/11ximi/lite-music/internal/music"
)

// 桌面歌词跳过间奏等空行，前奏时把首句作为下一行，唱完最后一句后没有下一行。
func TestDesktopLyricsLines(t *testing.T) {
	lines := []lyrics.Line{
		{At: 0, Text: "前奏"},
		{At: 10 * time.Second, Text: ""},
		{At: 20 * time.Second, Text: "第一句"},
		{At: 30 * time.Second, Text: "第二句"},
		{At: 40 * time.Second, Text: "  "},
	}
	for _, c := range []struct {
		name      string
		cur       int
		now, next string
		at        time.Duration
		hasAt     bool
	}{
		{"before the first line", -1, "", "前奏", 0, true},
		{"during the intro", 0, "前奏", "第一句", 20 * time.Second, true},
		{"on a blank line", 1, "前奏", "第一句", 20 * time.Second, true},
		{"on the first line", 2, "第一句", "第二句", 30 * time.Second, true},
		{"after the last line", 3, "第二句", "", 0, false},
	} {
		now, next := desktopLyricsLines(lines, c.cur)
		if now != c.now || next != c.next {
			t.Errorf("%s: now %q, next %q, want %q and %q", c.name, now, next, c.now, c.next)
		}
		at, ok := desktopLyricsNextAt(lines, c.cur)
		if ok != c.hasAt || at != c.at {
			t.Errorf("%s: next at %v (%t), want %v (%t)", c.name, at, ok, c.at, c.hasAt)
		}
	}
}

// 未知主题、明暗和越界字号回退到默认，合法值保持不变。
func TestDesktopLyricsSettings(t *testing.T) {
	s := settings{DesktopLyricsAppearance: "sepia", DesktopLyricsSize: 5, DesktopLyricsMode: "spin"}
	if got := s.desktopLyricsAppearanceID(); got != "dark" {
		t.Errorf("appearance %q, want dark", got)
	}
	if got := s.desktopLyricsSize(); got != desktopLyricsDefaultSize {
		t.Errorf("size %v, want %v", got, desktopLyricsDefaultSize)
	}
	if got := s.desktopLyricsModeID(); got != "smooth" {
		t.Errorf("mode %q, want smooth", got)
	}
	s = settings{DesktopLyricsAppearance: "light", DesktopLyricsSize: 40, DesktopLyricsMode: "line"}
	if s.desktopLyricsAppearanceID() != "light" || s.desktopLyricsSize() != 40 || s.desktopLyricsModeID() != "line" {
		t.Errorf("chosen settings changed: %+v", s)
	}
}

// 指针移到桌面歌词上会显示工具栏；切换单行和字号立即保存并应用。
func TestDesktopLyricsToolbar(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	a.pl.Seek(12 * time.Second)
	a.pl.SetLyrics(lyrics.Build("[00:00.00]第一句\n[00:10.00]第二句\n", ""))
	tt := newTester(t, a.desktopLyricsView, desktopLyricsWidth, desktopLyricsHeight)
	settled(tt)
	tt.MoveTo(ui.Point{X: desktopLyricsWidth / 2, Y: desktopLyricsHeight / 2})
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("One Line"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.DesktopLyricsSingle {
		t.Error("the toolbar did not switch to one line")
	}
	if one, ok := tt.AccessNamed("One Line"); !ok || !one.Selected {
		t.Error("the one-line button did not show its selected state")
	}
	if two, ok := tt.AccessNamed("Two Lines"); !ok || two.Selected {
		t.Error("the two-line button stayed selected after switching")
	}
	size := a.settings.desktopLyricsSize()
	if err := tt.Click("Larger Lyrics"); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.DesktopLyricsSize; got != size+1 {
		t.Errorf("font size %v after A+, want %v", got, size+1)
	}
}

// 播放栏的桌面歌词按钮切换开关，不需要先打开正在播放或设置。
func TestPlayerBarDesktopLyricsToggle(t *testing.T) {
	restore := desktopLyricsAvailable
	desktopLyricsAvailable = func() bool { return true }
	defer func() { desktopLyricsAvailable = restore }()
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	a.pl.Seek(5 * time.Second)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	if err := tt.Click("Desktop Lyrics"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.DesktopLyrics {
		t.Error("the player bar button did not turn desktop lyrics on")
	}
}

// 桌面歌词窗口的空白区域与歌词画布都能拖动窗口；工具栏按钮仍正常点击。
func TestDesktopLyricsWindowDrag(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	a.pl.Seek(12 * time.Second)
	a.pl.SetLyrics(lyrics.Build("[00:00.00]第一句\n[00:10.00]第二句\n", ""))
	tt := newTester(t, a.desktopLyricsView, desktopLyricsWidth, desktopLyricsHeight)
	settled(tt)
	for _, p := range []ui.Point{{X: 20, Y: 20}, {X: desktopLyricsWidth / 2, Y: desktopLyricsHeight / 2}} {
		before := tt.WindowDrags()
		if !tt.DragRegionAt(p) {
			t.Fatalf("desktop lyrics point %v did not drag window", p)
		}
		tt.Press(p, 0)
		tt.Release(p)
		if tt.WindowDrags() != before+1 {
			t.Fatalf("desktop lyrics drag at %v moved window %d times", p, tt.WindowDrags()-before)
		}
	}
	tt.MoveTo(ui.Point{X: desktopLyricsWidth / 2, Y: desktopLyricsHeight / 2})
	tt.Advance(time.Second)
	tt.Frame()
	one, ok := tt.Find("One Line")
	if !ok {
		t.Fatalf("desktop lyrics toolbar button missing: %q", tt.Texts())
	}
	if tt.DragRegionAt(one.Center()) {
		t.Fatal("desktop lyrics toolbar button became a drag region")
	}
	if err := tt.Click("One Line"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.DesktopLyricsSingle {
		t.Fatal("desktop lyrics toolbar button did not click")
	}
}
