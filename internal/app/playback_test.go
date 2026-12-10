package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 单曲点击遵循队列设置；此前点击另一张歌单中的歌曲会直接丢掉已有队列。
func TestTrackClickQueueMode(t *testing.T) {
	for _, keep := range []bool{false, true} {
		name := "replace"
		if keep {
			name = "keep"
		}
		t.Run(name, func(t *testing.T) {
			a := newTestApp()
			a.settings.KeepQueue = keep
			old := sourced(song("old-1", "原曲一"), song("old-2", "原曲二"))
			tracks := sourced(song("new-1", "新曲一"), song("new-2", "新曲二"))
			a.pl.Cue(old)
			a.route = route{page: pagePlaylist, src: "fake", id: "new"}
			a.playlists["new"] = &music.Playlist{ID: "new", Name: "另一张歌单", Tracks: tracks}
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			if err := tt.Click("新曲二"); err != nil {
				t.Fatal(err)
			}
			if cur := a.pl.Current(); cur == nil || cur.ID != "new-2" {
				t.Fatalf("current = %+v", cur)
			}
			q := a.pl.Queue()
			if keep {
				if len(q) != 3 || q[0].ID != "old-1" || q[1].ID != "old-2" || q[2].ID != "new-2" {
					t.Fatalf("queue = %+v", q)
				}
				a.pl.Next()
				if cur := a.pl.Current(); cur == nil || cur.ID != "old-2" {
					t.Fatalf("next = %+v", cur)
				}
			} else if len(q) != 2 || q[0].ID != "new-1" || q[1].ID != "new-2" {
				t.Fatalf("queue = %+v", q)
			}
		})
	}
}

// 开启保留队列后，歌单播放按钮仍替换整张列表。
func TestPlayAllReplacesKeptQueue(t *testing.T) {
	a := newTestApp()
	a.settings.KeepQueue = true
	a.pl.Cue(sourced(song("old", "原曲")))
	tracks := sourced(song("new-1", "新曲一"), song("new-2", "新曲二"))
	a.route = route{page: pagePlaylist, src: "fake", id: "new"}
	a.playlists["new"] = &music.Playlist{ID: "new", Name: "另一张歌单", Tracks: tracks}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	q := a.pl.Queue()
	if len(q) != 2 || q[0].ID != "new-1" || q[1].ID != "new-2" || a.pl.Current().ID != "new-1" {
		t.Fatalf("queue = %+v, current = %+v", q, a.pl.Current())
	}
}
