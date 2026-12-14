package app

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 卡拉 OK 进度只在该字自己的起止时间内从 0 走到 1。
func TestDesktopLyricsWordProgress(t *testing.T) {
	word := lyrics.Word{Text: "你", Start: 2 * time.Second, End: 3 * time.Second}
	for _, c := range []struct {
		pos  time.Duration
		want float32
	}{
		{time.Second, 0},
		{2500 * time.Millisecond, 0.5},
		{3 * time.Second, 1},
		{4 * time.Second, 1},
	} {
		if got := desktopLyricsWordProgress(word, c.pos); got != c.want {
			t.Errorf("progress at %v = %v, want %v", c.pos, got, c.want)
		}
	}
	instant := lyrics.Word{Start: time.Second, End: time.Second}
	if got := desktopLyricsWordProgress(instant, time.Second); got != 1 {
		t.Errorf("zero-length word at its start = %v, want 1", got)
	}
}

// 工具栏的滚动方式按钮立即保存为逐字高亮模式。
func TestDesktopLyricsModePicker(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	a.pl.Seek(12 * time.Second)
	a.pl.SetLyrics(lyrics.Build("[00:00.00]第一句\n[00:10.00]第二句\n", ""))
	tt := ui.NewTester(a.desktopLyricsView, desktopLyricsWidth, desktopLyricsHeight)
	settled(tt)
	tt.MoveTo(ui.Point{X: desktopLyricsWidth / 2, Y: desktopLyricsHeight / 2})
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Lyrics Scroll Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Word Highlight"); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.DesktopLyricsMode; got != "karaoke" {
		t.Errorf("mode %q after choosing word highlight, want karaoke", got)
	}
}

// 颜色点立即保存，选自定义后出现 hex 输入和取色入口。
func TestDesktopLyricsColorPicker(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	a.pl.Seek(12 * time.Second)
	a.pl.SetLyrics(lyrics.Build("[00:00.00]第一句\n[00:10.00]第二句\n", ""))
	tt := ui.NewTester(a.desktopLyricsView, desktopLyricsWidth, desktopLyricsHeight)
	settled(tt)
	tt.MoveTo(ui.Point{X: desktopLyricsWidth / 2, Y: desktopLyricsHeight / 2})
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Text Color"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Mint"); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.DesktopLyricsColor; got != "mint" {
		t.Errorf("color %q after choosing mint, want mint", got)
	}
	if err := tt.Click("Custom Color"); err != nil {
		t.Fatal(err)
	}
	if a.settings.DesktopLyricsColor != "custom" {
		t.Errorf("color %q after choosing custom, want custom", a.settings.DesktopLyricsColor)
	}
	if _, ok := tt.Find("Custom Lyrics Color"); !ok {
		t.Error("the custom color input did not appear")
	}
}

// 工具栏吸管把平台取回的颜色写回自定义颜色，并在主线程应用。
func TestDesktopLyricsEyedropper(t *testing.T) {
	a := newTestApp()
	a.settings.DesktopLyricsColor = "custom"
	a.settings.DesktopLyricsCustomColor = "#123456"
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	a.pl.Seek(12 * time.Second)
	a.pl.SetLyrics(lyrics.Build("[00:00.00]第一句\n[00:10.00]第二句\n", ""))
	ch := posts(a)
	var done func(s.Color, bool)
	old := desktopLyricsPickColor
	desktopLyricsPickColor = func(fn func(s.Color, bool)) { done = fn }
	defer func() { desktopLyricsPickColor = old }()

	tt := ui.NewTester(a.desktopLyricsView, desktopLyricsWidth, desktopLyricsHeight)
	settled(tt)
	tt.MoveTo(ui.Point{X: desktopLyricsWidth / 2, Y: desktopLyricsHeight / 2})
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Text Color"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Pick Color from Screen"); err != nil {
		t.Fatal(err)
	}
	if done == nil {
		t.Fatal("the eyedropper did not start")
	}
	done(s.Hex("#0a0b0c"), true)
	runPost(t, ch)
	if a.settings.DesktopLyricsCustomColor != "#0a0b0c" {
		t.Errorf("custom color %q after picking, want #0a0b0c", a.settings.DesktopLyricsCustomColor)
	}
}

// 自定义颜色只有在输入完整的 #rrggbb 后才用于歌词，否则回退主题强调色。
func TestDesktopLyricsCustomAccent(t *testing.T) {
	for _, c := range []struct {
		value string
		want  s.Color
	}{
		{"#12AbEf", s.Hex("#12abef")},
		{"#12345", paletteFor(ui.DarkTheme()).accent},
		{"#xyzxyz", paletteFor(ui.DarkTheme()).accent},
	} {
		a := &app{settings: settings{DesktopLyricsColor: "custom", DesktopLyricsCustomColor: c.value}}
		if got := a.desktopLyricsAccent(); got != c.want {
			t.Errorf("accent for %q = %v, want %v", c.value, got, c.want)
		}
	}
}
