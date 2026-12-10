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

// clickLocate 通过播放器的无障碍入口触发定位并等待列表完成布局。
func clickLocate(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Locate Current Song"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Frame()
}

// 定位回到开始播放的歌单并滚到自动切换后的歌曲，跨音源返回仍可后退到刚才浏览的歌单。
func TestLocateCurrentSongReturnsToPlaylist(t *testing.T) {
	for _, crossSource := range []bool{false, true} {
		t.Run(fmt.Sprint(crossSource), func(t *testing.T) {
			a := newTestApp()
			without(a, "isLiked")
			origin := locatePlaylist(a, a.library, "原歌单")
			destLib := a.library
			if crossSource {
				_, destLib = addOther(a)
			}
			dest := locatePlaylist(a, destLib, "其他歌单")
			a.open(origin)
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			if err := tt.Click("fake歌曲00"); err != nil {
				t.Fatal(err)
			}
			// 切歌沿用同一队列，定位应跟随当前歌曲，而非最初点击的行。
			a.pl.Jump(60)
			a.pl.Hold(37 * time.Second)
			current, queue := a.pl.Current(), a.pl.Queue()
			a.open(dest)
			tt.Frame()
			clickLocate(t, tt)
			if a.route != origin || a.library.id != "fake" || a.nowPlaying {
				t.Fatalf("定位后页面 %+v，音源 %q，播放页 %v", a.route, a.library.id, a.nowPlaying)
			}
			if a.pl.Current() != current || !sameList(queue, a.pl.Queue()) || a.pl.Position() != 37*time.Second {
				t.Fatal("定位改变了歌曲、队列或进度")
			}
			row, ok := tt.Find(current.Name)
			if !ok || row.Y < 0 || row.Y+row.H > 800-playerBarHeight {
				t.Fatalf("当前歌曲未滚入可操作区域：%+v，存在 %v", row, ok)
			}
			// 在同一页滚远后再次定位，不能只依赖切页时的滚动重置。
			tt.Scroll(800, 400, 0, -100000)
			settled(tt)
			clickLocate(t, tt)
			if _, ok := tt.Find(current.Name); !ok {
				t.Fatal("同页重复定位没有找回当前歌曲")
			}
			if err := tt.Click("Back"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route != dest || a.library != destLib {
				t.Fatalf("后退未恢复浏览页：%+v", a.route)
			}
		})
	}
}

// 来源缺失、歌曲已移除或队列被替换时定位到当前队列，不能跳回无关旧歌单。
func TestLocateCurrentSongFallsBackToQueue(t *testing.T) {
	for _, reason := range []string{"恢复会话", "歌曲移除", "音源停用", "替换队列", "音源相同ID"} {
		t.Run(reason, func(t *testing.T) {
			a := newTestApp()
			without(a, "isLiked")
			origin := locatePlaylist(a, a.library, "原歌单")
			a.pl.Cue(a.playlists[origin.id].Tracks)
			a.rememberPlayingFrom(origin)
			switch reason {
			case "恢复会话":
				a.playingQueue = nil
			case "歌曲移除":
				a.playlists[origin.id].Tracks = nil
			case "音源停用":
				_, other := addOther(a)
				a.library = other
				a.libs = []*library{other}
				a.route = route{page: pageHome, src: other.id}
			case "替换队列":
				a.pl.Cue(append([]music.Track(nil), a.pl.Queue()...))
			case "音源相同ID":
				// 同 ID 的另一音源歌曲不能当作原歌单中的当前曲目。
				other := append([]music.Track(nil), a.playlists[origin.id].Tracks...)
				for i := range other {
					other[i].Source = "other"
				}
				a.playlists[origin.id].Tracks = other
			}
			a.pl.Jump(60)
			current, queue := a.pl.Current(), a.pl.Queue()
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			before := a.route
			clickLocate(t, tt)
			if !a.nowPlaying || a.npPane != paneQueue || a.route != before {
				t.Fatalf("未保留浏览页并打开队列：%+v，播放页 %v，面板 %d", a.route, a.nowPlaying, a.npPane)
			}
			if a.pl.Current() != current || !sameList(queue, a.pl.Queue()) {
				t.Fatal("定位队列改变了播放内容")
			}
			row, ok := tt.Find(current.Name)
			if !ok || row.Y < 0 || row.Y+row.H > 800 {
				t.Fatalf("队列未滚到当前歌曲：%+v，存在 %v", row, ok)
			}
		})
	}
}

// 没有歌曲时定位入口不可触发导航或打开空播放页。
func TestLocateCurrentSongWithoutTrack(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	before := a.route
	if err := tt.Click("Locate Current Song"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != before || a.nowPlaying || len(a.history) != 0 {
		t.Fatal("未播放时定位改变了页面")
	}
}
