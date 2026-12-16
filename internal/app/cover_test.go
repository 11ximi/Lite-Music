package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// coverApp 创建播放三首歌中第二首的页面。
func coverApp(t *testing.T) (*app, *ui.Tester, ui.Rect) {
	a := newTestApp()
	a.pl.Cue([]music.Track{{ID: "1", Name: "一"}, {ID: "2", Name: "二"}, {ID: "3", Name: "三"}})
	a.pl.Next()
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := newTester(t, a.view, 860, 560)
	// 关闭 CPU 绘制较慢的三维倾斜和摆动，保留手势行为。
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	r, ok := tt.Find("Album Cover")
	if !ok {
		t.Fatal("no cover")
	}
	return a, tt, r
}

// drag 从矩形中心分帧拖动 dx，静止 hold 后松手。
func drag(tt *ui.Tester, r ui.Rect, dx float32, hold time.Duration) {
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.MoveTo(ui.Point{X: x + dx*float32(i)/6, Y: y})
	}
	if hold > 0 {
		tt.Advance(hold)
	}
	tt.Release(ui.Point{X: x + dx, Y: y})
	tt.Advance(time.Second)
	tt.Frame()
}

// 向左甩封面切下一首，向右甩切上一首，不受当前播放进度影响。
func TestFlingCover(t *testing.T) {
	a, tt, r := coverApp(t)
	if a.pl.Current().ID != "2" {
		t.Fatalf("playing %s", a.pl.Current().ID)
	}
	drag(tt, r, -r.W*0.8, 0)
	if id := a.pl.Current().ID; id != "3" {
		t.Fatalf("flung left: playing %s", id)
	}
	if r2, ok := tt.Find("Album Cover"); !ok || r2.X < r.X-2 || r2.X > r.X+2 {
		t.Errorf("the next cover rests at %v, not %v", r2, r)
	}
	drag(tt, r, r.W*0.8, 0)
	if id := a.pl.Current().ID; id != "2" {
		t.Errorf("flung right: playing %s", id)
	}
}

// 短距离拖动后静止松手会回弹，不切歌。
func TestCoverSpringsBack(t *testing.T) {
	a, tt, r := coverApp(t)
	drag(tt, r, -r.W*0.3, 300*time.Millisecond)
	if id := a.pl.Current().ID; id != "2" {
		t.Fatalf("a short drag changed the song to %s", id)
	}
	if r2, _ := tt.Find("Album Cover"); r2.X < r.X-2 || r2.X > r.X+2 {
		t.Errorf("the cover rests at %v, not %v", r2, r)
	}
}

// 触控板双指横滑也能甩动封面。
func TestSwipeCover(t *testing.T) {
	a, tt, r := coverApp(t)
	x, y := r.X+r.W/2, r.Y+r.H/2
	for range 10 {
		tt.Scroll(ui.Point{X: x, Y: y}, r.W*0.06, 0)
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if id := a.pl.Current().ID; id != "3" {
		t.Errorf("swiped left: playing %s", id)
	}
}

// 菜单或快捷键切歌时，下一首封面从右进入，上一首从左进入并归位。
func TestCoverSlidesWithTheSong(t *testing.T) {
	a, tt, r := coverApp(t)
	tt.SetPreferences(ui.Preferences{})
	for _, step := range []struct {
		name string
		play func()
		id   string
		dir  float32
	}{{"next", a.pl.Next, "3", 1}, {"prev", a.pl.Prev, "2", -1}} {
		step.play()
		a.playChanged()
		a.modelChanged()
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
		tt.Frame()
		if id := a.pl.Current().ID; id != step.id {
			t.Fatalf("%s: playing %s", step.name, id)
		}
		if r2, _ := tt.Find("Album Cover"); (r2.X-r.X)*step.dir < r.W*0.1 {
			t.Errorf("%s: the cover comes in at %v, from %v", step.name, r2.X, r.X)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if r2, _ := tt.Find("Album Cover"); r2.X < r.X-2 || r2.X > r.X+2 {
			t.Errorf("%s: the cover rests at %v, not %v", step.name, r2, r)
		}
	}
}
