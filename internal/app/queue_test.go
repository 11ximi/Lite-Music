package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// drainPosts 执行界面已投递的全部主线程任务；队列修改可能排在重绘等任务之后。
func drainPosts(ch chan func()) {
	for {
		select {
		case fn := <-ch:
			fn()
		default:
			return
		}
	}
}

// 从歌曲列表选择「下一首播放」只改变接下来的顺序，当前歌曲和进度不受影响。
func TestPlayNextKeepsCurrent(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{song("1", "一"), song("2", "二"), song("3", "三"), song("4", "四")}
	a.playlists["42"] = &music.Playlist{ID: "42", Name: "榜单", Tracks: tracks}
	a.route = route{page: pagePlaylist, src: "fake", id: "42"}
	a.pl.Cue(tracks)
	a.pl.Hold(37 * time.Second)
	a.pl.SetLyrics(nil)
	ch := posts(a)
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)

	if err := tt.RightClick("四"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Play Next"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	drainPosts(ch)
	tt.Frame()
	order, at := a.pl.PlayOrder()
	if at != 0 || a.pl.Current().ID != "1" || a.pl.Position() != 37*time.Second || !a.pl.Playing() {
		t.Fatalf("current %v at %d, position %v, playing %v", a.pl.Current(), at, a.pl.Position(), a.pl.Playing())
	}
	if len(order) != 4 || order[1] != 3 {
		t.Fatalf("order %v, want 四 right after the current song", order)
	}
}

// 「添加到播放队列」把队列外的歌曲排在队尾，并跳过已在队列中的歌曲。
func TestAddToQueueAppendsOnce(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{song("1", "一"), song("2", "二"), song("3", "三"), song("4", "四")}
	a.playlists["42"] = &music.Playlist{ID: "42", Name: "榜单", Tracks: tracks}
	a.route = route{page: pagePlaylist, src: "fake", id: "42"}
	a.pl.Cue(tracks[:3])
	a.pl.Hold(30 * time.Second)
	a.pl.SetLyrics(nil)
	ch := posts(a)
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)

	// 四不在队列中：追加到队尾，当前歌曲和进度不变。
	if err := tt.RightClick("四"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add to Queue"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	drainPosts(ch)
	tt.Frame()
	order, at := a.pl.PlayOrder()
	if at != 0 || len(order) != 4 || order[3] != 3 || a.pl.Current().ID != "1" || a.pl.Position() != 30*time.Second || !a.pl.Playing() {
		t.Fatalf("order %v at %d, current %v, position %v", order, at, a.pl.Current(), a.pl.Position())
	}

	// 二已在队列中：再次添加不产生重复。
	if err := tt.RightClick("二"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add to Queue"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	drainPosts(ch)
	tt.Frame()
	if order, at = a.pl.PlayOrder(); at != 0 || len(order) != 4 || len(a.pl.Queue()) != 4 {
		t.Fatalf("duplicate add: order %v at %d, queue %v", order, at, a.pl.Queue())
	}
}

// 播放队列的更多菜单可以调序、移除和清空待播歌曲，当前曲目保持不动。
func TestQueueRowMenuEditsUpcoming(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{song("1", "一"), song("2", "二"), song("3", "三"), song("4", "四"), song("5", "五")}
	a.pl.Cue(tracks)
	a.pl.Hold(30 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	ch := posts(a)
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)

	more := func(name string) {
		t.Helper()
		if err := tt.Click("Queue Actions: " + name); err != nil {
			t.Fatal(err)
		}
	}
	choose := func(item string) {
		t.Helper()
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		drainPosts(ch)
		tt.Frame()
	}

	// 四从第 4 位前移到第 3 位。
	more("四")
	choose("Move Up in Queue")
	order, at := a.pl.PlayOrder()
	if at != 0 || len(order) != 5 || order[2] != 3 || order[3] != 2 {
		t.Fatalf("after moving up: order %v at %d", order, at)
	}

	// 上移到第一位后，再上移不应越过当前曲目。
	more("四")
	choose("Move Up in Queue")
	more("四")
	if err := tt.ChooseMenuItem("Move Up in Queue"); err == nil {
		t.Error("offered to move a song over the current one")
	}
	tt.CloseMenu()

	// 移除四后，队列和播放顺序同时去掉它。
	more("四")
	choose("Remove from Queue")
	order, _ = a.pl.PlayOrder()
	if len(order) != 4 || len(a.pl.Queue()) != 4 || a.pl.Current().ID != "1" {
		t.Fatalf("after removing: order %v, queue %v, current %v", order, a.pl.Queue(), a.pl.Current())
	}

	// 清空待播只保留当前曲目。
	if err := tt.Click("Clear Upcoming Songs"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Clear Upcoming Songs"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	drainPosts(ch)
	tt.Frame()
	order, at = a.pl.PlayOrder()
	if at != 0 || len(order) != 1 || len(a.pl.Queue()) != 1 || a.pl.Current().ID != "1" || !a.pl.Playing() {
		t.Fatalf("after clearing: order %v at %d, queue %v, current %v", order, at, a.pl.Queue(), a.pl.Current())
	}
}

// 当前曲目和电台队列不提供编辑待播的操作。
func TestQueueEditingStaysOffCurrentAndRadio(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{song("1", "一"), song("2", "二"), song("3", "三"), song("4", "四")}
	a.pl.Cue(tracks)
	a.pl.Hold(30 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)

	if err := tt.Click("Queue Actions: 一"); err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"Move Up in Queue", "Remove from Queue"} {
		if err := tt.ChooseMenuItem(item); err == nil {
			t.Errorf("offered %q for the current song", item)
		}
	}
	tt.CloseMenu()

	a.pl.AttachRadio("Late Night", func(func([]music.Track)) {})
	a.playChanged()
	a.modelChanged()
	settled(tt)
	if err := tt.Click("Queue Actions: 二"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Remove from Queue"); err == nil {
		t.Error("offered to edit a radio queue")
	}
	tt.CloseMenu()
	if err := tt.Click("Clear Upcoming Songs"); err == nil {
		t.Error("offered to clear a radio queue")
	}
}

// 旧菜单选中后、投递任务执行前队列被替换时，不应误删新队列同一行的歌曲。
func TestQueueStaleEditDoesNotChangeReplacement(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "一"), song("2", "二"), song("3", "三")})
	a.pl.Hold(30 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	ch := posts(a)
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("Queue Actions: 二"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Remove from Queue"); err != nil {
		t.Fatal(err)
	}
	// 用包含相同 ID 的另一队列替换，确保仅比较身份不足以通过旧操作。
	replacement := []music.Track{song("9", "九"), song("2", "新队列的二"), song("8", "八")}
	a.pl.Cue(replacement)
	drainPosts(ch)
	tt.Frame()
	order, at := a.pl.PlayOrder()
	if len(order) != 3 || len(a.pl.Queue()) != 3 || at != 0 || a.pl.Queue()[1].Name != "新队列的二" {
		t.Fatalf("stale operation changed replacement: %v, order %v at %d", a.pl.Queue(), order, at)
	}
}

// 队列里的定位按钮只滚动队列，不切换页面或当前歌曲。
func TestQueueLocateCurrent(t *testing.T) {
	a := newTestApp()
	var tracks []music.Track
	for i := range 40 {
		tracks = append(tracks, song(fmt.Sprint(i), fmt.Sprintf("歌%02d", i)))
	}
	a.pl.Cue(tracks)
	a.pl.Hold(30 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)

	tt.Scroll(ui.Point{X: 900, Y: 400}, 0, 10000)
	settled(tt)
	if err := tt.Click("Locate Current Song"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	r, ok := tt.Find(tracks[0].Name)
	if !ok {
		t.Fatalf("the current song is not in view; the queue shows %q", tt.Texts())
	}
	if r.Y < 100 || r.Y > 700 {
		t.Errorf("the current song is at %v, not near the middle", r.Y)
	}
	if !a.nowPlaying || a.npPane != paneQueue || a.pl.Current().ID != tracks[0].ID {
		t.Errorf("locating changed the page or the song")
	}
}
