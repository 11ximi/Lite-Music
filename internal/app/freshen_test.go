package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 歌单加载一段时间后重新打开，先显示缓存再刷新音源内容，以显示站外新增歌曲（issue #9）。
func TestReopenedPlaylistLoadsAnew(t *testing.T) {
	a := editTestApp()
	ch := posts(a)
	a.plAt["10"] = time.Now().Add(-time.Minute)
	asked := make(chan string, 4)
	fake(a).playlist = func(id string) (*music.Playlist, error) {
		asked <- id
		return &music.Playlist{ID: id, Name: "通勤", Mine: true, Tracks: []music.Track{
			song("1", "一张相片", "林宥嘉"),
			song("2", "宝船", "DOUDOU"),
			song("3", "新歌", "某人"),
		}}, nil
	}
	a.route = route{page: pageHome, src: "fake"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("通勤"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("宝船"); !ok {
		t.Fatal("the playlist didn't show as it was while it loads anew")
	}
	if id := <-asked; id != "10" {
		t.Fatalf("asked for playlist %q", id)
	}
	// 打开时还会查询喜欢状态，结果可能先到；执行投递任务直到收到歌单结果。
	until(t, ch, func() bool { return !a.freshPl["10"] })
	tt.Frame()
	if _, ok := tt.Find("新歌"); !ok {
		t.Error("the song added elsewhere didn't show")
	}

	// 立即重新打开不会重复请求。
	if err := tt.Click("睡前"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	<-asked
	until(t, ch, func() bool { return a.playlists["11"] != nil })
	if err := tt.Click("通勤"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case id := <-asked:
		t.Errorf("playlist %q was asked for again right after it loaded", id)
	case <-time.After(50 * time.Millisecond):
	}
}

// 窗口重新激活后刷新用户歌单和当前歌单，反映站外变化。
func TestRefocusLoadsPlaylistsAnew(t *testing.T) {
	a := editTestApp()
	ch := posts(a)
	a.mineAt, a.plAt["10"] = time.Now(), time.Now()
	fake(a).playlists = func() ([]music.Playlist, error) {
		return []music.Playlist{
			{ID: "10", Name: "通勤", Mine: true},
			{ID: "12", Name: "网站上新建", Mine: true},
		}, nil
	}
	fake(a).playlist = func(id string) (*music.Playlist, error) {
		return &music.Playlist{ID: id, Name: "通勤", Mine: true, Tracks: []music.Track{song("3", "新歌", "某人")}}, nil
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.SetWindowActive(false)

	a.mineAt, a.plAt["10"] = time.Now().Add(-time.Minute), time.Now().Add(-time.Minute)
	tt.SetWindowActive(true)
	runPosts(ch)
	tt.Frame()
	if _, ok := tt.Find("网站上新建"); !ok {
		t.Error("the playlist made elsewhere didn't show in the sidebar")
	}
	if _, ok := tt.Find("新歌"); !ok {
		t.Error("the playlist showing didn't load anew")
	}
}

// 歌单刷新结果不能覆盖请求期间的本地修改，因为结果可能来自修改前。
func TestFreshPlaylistKeepsChangeMadeMeanwhile(t *testing.T) {
	a := editTestApp()
	ch := posts(a)
	a.plAt["10"] = time.Now().Add(-time.Minute)
	fake(a).playlist = func(id string) (*music.Playlist, error) {
		return &music.Playlist{ID: id, Name: "通勤", Mine: true, Tracks: []music.Track{
			song("1", "一张相片", "林宥嘉"),
			song("2", "宝船", "DOUDOU"),
		}}, nil
	}
	fake(a).removeFrom = func(string, []string) error { return nil }
	a.loadPlaylist(a.library, "10", false)
	tr := a.playlists["10"].Tracks[1]
	a.removeFrom(a.library, "10", &tr)
	// 无论请求返回顺序如何，删除的歌曲都不能回来。
	runPost(t, ch)
	runPost(t, ch)
	if got := len(a.playlists["10"].Tracks); got != 1 {
		t.Errorf("the playlist has %d songs, want the one left", got)
	}
}

// 重新打开喜欢列表会刷新歌曲和喜欢状态，反映站外增删。
func TestReopenedLikedLoadsAnew(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	lib := a.library
	lib.likedList = []music.Track{song("1", "一张相片", "林宥嘉"), song("2", "宝船", "DOUDOU")}
	lib.likedPaged.loaded = true
	lib.liked = map[string]bool{"1": true, "2": true}
	lib.likedAt = time.Now().Add(-time.Minute)
	fake(a).liked = func(offset int) (*music.Page, error) {
		return &music.Page{Tracks: []music.Track{song("3", "新歌", "某人"), song("1", "一张相片", "林宥嘉")}}, nil
	}
	a.open(route{page: pageLiked, src: "fake"})
	runPost(t, ch)
	if len(lib.likedList) != 2 || lib.likedList[0].ID != "3" {
		t.Errorf("liked songs are %v, want the new list", lib.likedList)
	}
	if _, known := lib.liked["2"]; known {
		t.Error("the song unliked elsewhere still shows liked")
	}
	if !lib.liked["3"] {
		t.Error("the song liked elsewhere doesn't show liked")
	}
}

// runPosts 持续执行投递任务，直到一段时间没有新任务。
func runPosts(ch chan func()) {
	for {
		select {
		case fn := <-ch:
			fn()
		case <-time.After(100 * time.Millisecond):
			return
		}
	}
}
