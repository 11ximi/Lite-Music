package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 点击歌手名打开歌手页：关闭正在播放页，点击歌曲行中的名字也不会播放歌曲。
func TestArtistNameOpensTheirPage(t *testing.T) {
	a := newTestApp()
	duet := music.Track{ID: "1", Name: "广寒宫", Artists: []music.Artist{{ID: "11", Name: "甲"}, {ID: "12", Name: "乙"}}, Duration: 200000}
	a.pl.Cue([]music.Track{duet})
	a.pl.SetLyrics(nil)
	a.artists["12"] = &artistData{page: &music.ArtistPage{
		Artist: music.Artist{ID: "12", Name: "乙"},
		Tracks: []music.Track{{ID: "2", Name: "起风了", Artists: []music.Artist{{ID: "13", Name: "丙"}}, Duration: 200000}},
	}}
	tt := newTester(t, a.view, 1200, 800)
	a.nowPlaying = true
	a.modelChanged()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("乙"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.nowPlaying || a.route != (route{page: pageArtist, src: "fake", id: "12"}) {
		t.Fatalf("after the click: Now Playing open %v, page %+v", a.nowPlaying, a.route)
	}

	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("丙")
	if !ok {
		t.Fatal("no artist in the row")
	}
	tt.ClickAt(ui.Point{X: r.X + 4, Y: r.Y + r.H/2})
	tt.Frame()
	if a.route != (route{page: pageArtist, src: "fake", id: "13"}) {
		t.Fatalf("a row's artist opened %+v", a.route)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != duet.ID {
		t.Errorf("a click on a row's artist played %+v", cur)
	}

	// 返回上一位歌手。
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.id != "12" {
		t.Errorf("back went to %+v", a.route)
	}
}

// 歌手页的专辑标签列出可打开的专辑，返回后仍保留所选标签。
func TestArtistAlbums(t *testing.T) {
	a := newTestApp()
	a.artists["12"] = &artistData{page: &music.ArtistPage{
		Artist: music.Artist{ID: "12", Name: "乙"},
		Tracks: []music.Track{song("1", "老歌")},
		Albums: []music.Album{{ID: "8", Name: "迷跡波"}},
	}}
	a.open(route{page: pageArtist, id: "12"})
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("迷跡波"); ok {
		t.Fatal("the albums show before their tab is chosen")
	}
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageAlbum, src: "fake", id: "8"}) {
		t.Fatalf("the album opened %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if _, ok := tt.Find("迷跡波"); !ok {
		t.Error("the tab went back to the songs")
	}
}

// 关注操作立即生效，请求期间阻止重复点击，音源拒绝时回滚。
func TestFollowArtist(t *testing.T) {
	asked := make(chan bool, 4)
	var answer error
	a := newTestApp()
	ch := posts(a)
	fake(a).follow = func(id string, on bool) error { asked <- on; return answer }
	a.account = &music.Account{ID: "1"}
	a.artists["12"] = &artistData{page: &music.ArtistPage{Artist: music.Artist{ID: "12", Name: "乙"}}}
	a.open(route{page: pageArtist, id: "12"})
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Follow"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	artist := &a.artists["12"].page.Artist
	if !artist.Following || !wait(t, asked, "the follow") {
		t.Fatal("not followed")
	}
	if err := tt.Click("Following"); err != nil {
		t.Fatal(err)
	}
	if len(asked) > 0 || !artist.Following {
		t.Error("unfollowed before the follow landed")
	}
	runPost(t, ch)
	tt.Frame()

	answer = errors.New("offline")
	if err := tt.Click("Following"); err != nil {
		t.Fatal(err)
	}
	if artist.Following || wait(t, asked, "the unfollow") {
		t.Fatal("not unfollowed at once")
	}
	runPost(t, ch)
	if !artist.Following {
		t.Error("an unfollow the source refused stayed")
	}
}
