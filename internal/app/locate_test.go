package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// locatePlaylist 创建足够长的已缓存歌单，避免定位测试依赖后台刷新。
func locatePlaylist(a *app, lib *library, id string) route {
	tracks := make([]music.Track, 80)
	for i := range tracks {
		tracks[i] = song(fmt.Sprint(i), fmt.Sprintf("%s歌曲%02d", lib.id, i))
		tracks[i].Source = lib.id
	}
	lib.playlists[id] = &music.Playlist{ID: id, Name: id, Tracks: tracks}
	lib.freshPl[id] = true
	return route{page: pagePlaylist, src: lib.id, id: id}
}

// 定位只滚动当前列表，重复定位仍能找回歌曲，不能像旧实现一样切页或打开队列。
func TestLocateCurrentList(t *testing.T) {
	a := newTestApp()
	without(a, "isLiked")
	r := locatePlaylist(a, a.library, "列表")
	a.open(r)
	a.pl.Cue(a.playlists[r.id].Tracks)
	a.pl.Jump(60)
	a.pl.Hold(37 * time.Second)
	current, queue := a.pl.Current(), a.pl.Queue()
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	button, ok := tt.Find("Locate Current Song")
	if !ok || button.X < 1000 || button.Y+button.H > 800-playerBarHeight {
		t.Fatalf("定位键未处于列表右下角：%+v，存在 %v", button, ok)
	}
	for range 2 {
		tt.Scroll(ui.Point{X: 800, Y: 400}, 0, -100000)
		settled(tt)
		if err := tt.Click("Locate Current Song"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		tt.Frame()
		row, ok := tt.Find(current.Name)
		if !ok || row.Y < topBarHeight || row.Y+row.H > 800-playerBarHeight {
			t.Fatalf("当前歌曲未滚入列表可见区域：%+v，存在 %v", row, ok)
		}
	}
	if a.route != r || a.nowPlaying || a.pl.Current() != current || !sameList(queue, a.pl.Queue()) || a.pl.Position() != 37*time.Second {
		t.Fatal("定位改变了页面或播放状态")
	}
}

// 定位栏不拦截歌曲时长的点击；此前最小窗口的定位键盖住第 5 首歌曲的时长。
func TestLocateRailKeepsDurationClickable(t *testing.T) {
	a := newTestApp()
	tracks := framesTracks(a)
	a.playlists["list"] = &music.Playlist{ID: "list", Name: "Playlist", Tracks: tracks}
	a.freshPl["list"] = true
	a.open(route{page: pagePlaylist, src: "fake", id: "list"})
	a.pl.Cue(tracks)
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	button, ok := tt.Find("Locate Current Song")
	if !ok {
		t.Fatal("locate button missing")
	}
	duration, ok := tt.Find(clock(tracks[4].Length()))
	if !ok || duration.X+duration.W+8 > button.X {
		t.Fatalf("duration overlaps locate rail: duration=%+v button=%+v", duration, button)
	}
	first, ok := tt.Find(tracks[0].Name)
	if !ok {
		t.Fatal("first track missing")
	}
	tt.ClickAt(ui.Point{X: button.X + button.W/2, Y: first.Y + first.H/2})
	if a.pl.Current().ID != tracks[0].ID || a.pl.Playing() {
		t.Fatal("clicking the empty locate rail changed playback")
	}
	tt.ClickAt(ui.Point{X: duration.X + duration.W/2, Y: duration.Y + duration.H/2})
	if a.pl.Current().ID != tracks[4].ID {
		t.Fatalf("clicking duration selected %q, want %q", a.pl.Current().ID, tracks[4].ID)
	}
}

// 设置 MM_FRAMES 后保存深浅主题和窄窗口的悬浮定位键，人工检查其位置与列表的关系。
func TestLocateFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		for _, width := range []int{780, 1200} {
			a := newTestApp()
			r := locatePlaylist(a, a.library, "列表")
			a.open(r)
			a.pl.Cue(a.playlists[r.id].Tracks)
			a.pl.Jump(60)
			tt := ui.NewTesterWith(a.view, float32(width), 800, ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("locate-%v-%d.png", dark, width), tt.Image())
		}
	}
}

// 每日推荐等浏览页把歌曲放在分区里，定位键同样要滚到正在播放的那一首。
func TestLocateOnBrowsePage(t *testing.T) {
	a := newTestApp()
	tracks := make([]music.Track, 60)
	for i := range tracks {
		tracks[i] = song(fmt.Sprint(i), fmt.Sprintf("推荐歌曲%02d", i))
		tracks[i].Source = a.library.id
	}
	a.library.browses["daily"] = &browseData{
		page: &music.Browse{Sections: []music.Section{{Title: "每日推荐", Tracks: tracks}}},
		at:   time.Now(),
	}
	a.open(route{page: pageBrowse, id: "daily"})
	a.pl.Cue(tracks)
	a.pl.Jump(45)
	current := a.pl.Current()
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if _, ok := tt.Find("Locate Current Song"); !ok {
		t.Fatal("浏览页没有定位键")
	}
	if err := tt.Click("Locate Current Song"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Frame()
	row, ok := tt.Find(current.Name)
	if !ok || row.Y < topBarHeight || row.Y+row.H > 800-playerBarHeight {
		t.Fatalf("浏览页没有滚到当前歌曲：%+v，存在 %v", row, ok)
	}
}

// 当前列表不含正在播放的歌曲或没有播放歌曲时，隐藏定位入口，跨音源同 ID 不能误匹配。
func TestLocateHiddenOutsideCurrentList(t *testing.T) {
	for _, reason := range []string{"未播放", "其他歌曲", "跨音源"} {
		t.Run(reason, func(t *testing.T) {
			a := newTestApp()
			r := locatePlaylist(a, a.library, "列表")
			a.open(r)
			if reason != "未播放" {
				tr := a.playlists[r.id].Tracks[0]
				if reason == "其他歌曲" {
					tr.ID = "absent"
				} else {
					tr.Source = "other"
				}
				a.pl.Cue([]music.Track{tr})
			}
			tt := ui.NewTester(a.view, 1200, 800)
			settled(tt)
			if _, ok := tt.Find("Locate Current Song"); ok {
				t.Fatal("不匹配的列表仍显示定位键")
			}
		})
	}
}
