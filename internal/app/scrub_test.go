package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 进度条仅在松手时跳转一次，即使指针移出细轨道；拖到末尾也不能提前切歌。
func TestScrubSeeksOnRelease(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船"), {ID: "8", Name: "下一首"}})
	a.pl.SetLyrics(nil)
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	a.nowPlaying = true
	tt := newTester(t, a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	bar, ok := tt.Find("Progress")
	if !ok {
		t.Fatal("no progress bar")
	}
	y := bar.Y + bar.H/2
	at := func(f float32) float32 { return bar.X + bar.W*f }

	tt.Press(ui.Point{X: at(0.25), Y: y}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: at(0.6), Y: y - 40}) // 轨道外，上方
	tt.Frame()
	tt.MoveTo(ui.Point{X: at(1) + 30, Y: y + 30}) // 越过末端，下方
	tt.Frame()
	if pos := a.pl.Position(); pos > 10*time.Second {
		t.Fatalf("seeked to %v while dragging", pos)
	}
	if a.pl.Current().ID != "7" {
		t.Fatal("went to the next song while dragging")
	}
	tt.MoveTo(ui.Point{X: at(0.6), Y: y - 40})
	tt.Frame()
	tt.Release(ui.Point{X: at(0.6), Y: y - 40})
	tt.Frame()
	tt.Frame()
	if pos := a.pl.Position(); pos < 110*time.Second || pos > 130*time.Second {
		t.Errorf("let go at 60%%, at %v", pos)
	}
}
