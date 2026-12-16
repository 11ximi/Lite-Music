package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 正在播放页覆盖底层时不构建底层页面，关闭后恢复原滚动位置。
func TestCoveredPageKeepsItsPlace(t *testing.T) {
	a := newTestApp()
	tracks := make([]music.Track, 200)
	for i := range tracks {
		tracks[i] = music.Track{ID: fmt.Sprint(i + 1), Name: fmt.Sprintf("曲目%d", i+1)}
	}
	a.playlists["42"] = &music.Playlist{ID: "42", Name: "飙升榜", Tracks: tracks}
	// 首页的滚动方式与列表不同。
	for i := range 40 {
		a.mine = append(a.mine, music.Playlist{ID: fmt.Sprint(100 + i), Name: fmt.Sprintf("歌单%d", i+1), Mine: true})
	}
	a.mineCollapsed = true
	a.pl.Cue([]music.Track{{ID: "9999", Name: "一张相片"}})
	tt := newTester(t, a.view, 1200, 800)

	for _, r := range []route{{page: pagePlaylist, id: "42"}, {page: pageHome}} {
		a.open(r)
		tt.Frame()
		tt.Wheel(ui.Point{X: 700, Y: 400}, 0, 2400, false, 0)
		tt.Advance(time.Second)
		tt.Frame()
		before := shown(tt)

		a.nowPlaying = true
		a.modelChanged()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if tt.HasText("Liked Songs") {
			t.Errorf("%+v: the sidebar is built under Now Playing", r)
		}

		a.nowPlaying = false
		a.modelChanged()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if after := shown(tt); after != before {
			t.Errorf("%+v: shows\n%s\nafter Now Playing, was\n%s", r, after, before)
		}
		if before == firstShown(t, a) {
			t.Errorf("%+v: the wheel did not scroll it", r)
		}
	}
}

// shown 返回窗口内文本及位置。
func shown(tt *ui.Tester) string {
	var s string
	for _, text := range tt.Texts() {
		if r, ok := tt.Find(text); ok {
			s += fmt.Sprintf("%s@%.0f,%.0f ", text, r.X, r.Y)
		}
	}
	return s
}

// firstShown 返回页面未滚动时显示的文本。
func firstShown(t *testing.T, a *app) string {
	b := *a
	b.trackListScroll = ui.NewScrollState()
	b.pageScroll = ui.NewScrollState()
	b.modelRev, b.playRev = nil, nil
	tt := newTester(t, b.view, 1200, 800)
	tt.Frame()
	return shown(tt)
}
