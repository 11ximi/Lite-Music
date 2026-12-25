package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

// 正在播放页的歌曲菜单可复制含歌手的标题及音源提供的链接。
func TestSongMenuCopies(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	tr := song("1859", "宝船", "DOUDOU", "小明")
	tr.URL = "https://example.com/song/1859"
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := newTester(t, a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()

	for _, c := range []struct{ item, want string }{
		{"Copy Title", "宝船"},
		{"Copy Title and Artists", "宝船 - DOUDOU, 小明"},
		{"Copy Link", "https://example.com/song/1859"},
	} {
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(c.item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
		if copied != c.want {
			t.Errorf("%s copied %q, want %q", c.item, copied, c.want)
		}
	}
}

// 右击歌曲行只打开菜单，不播放；音源无歌曲页面时不提供复制链接。
func TestSongMenuOnRightClick(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	linked := song("2", "宝船", "DOUDOU")
	linked.URL = "https://example.com/song/2"
	a.playlists["42"] = &music.Playlist{ID: "42", Name: "飙升榜", Tracks: []music.Track{song("1", "一张相片", "林宥嘉"), linked}}
	a.route = route{page: pagePlaylist, src: "fake", id: "42"}
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("一张相片"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Copy Link"); err == nil {
		t.Error("offered the link of a song with none")
	}
	tt.CloseMenu()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Copy Link"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	tt.Frame()
	if copied != linked.URL {
		t.Errorf("copied %q, want %q", copied, linked.URL)
	}
	if a.pl.Current() != nil {
		t.Error("the right click played the song")
	}
}

// 歌曲菜单按音源提供的信息打开歌手页和专辑页。
func TestSongMenuGoesToPages(t *testing.T) {
	a := newTestApp()
	tr := music.Track{ID: "1", Name: "宝船", Artists: []music.Artist{{ID: "12", Name: "DOUDOU"}}, Album: music.Album{ID: "8", Name: "迷跡波"}, Duration: 200000}
	a.playlists["42"] = &music.Playlist{ID: "42", Name: "飙升榜", Tracks: []music.Track{tr}}
	a.route = route{page: pagePlaylist, src: "fake", id: "42"}
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Go to Artist: DOUDOU"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	if a.route != (route{page: pageArtist, src: "fake", id: "12"}) {
		t.Fatalf("went to %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()

	without(a, "album")
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Go to Album: 迷跡波"); err == nil {
		t.Error("offered the page of an album its source has no pages of")
	}
	tt.CloseMenu()
}

// 下载保存音源音频流，建议文件名不能逃出所选目录；此前 AC/DC 会被当作 AC 文件夹。
func TestSongMenuDownloads(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("the song"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	suggested := make(chan string, 1)
	real := saveSongAs
	saveSongAs = func(a *app, name string) string {
		suggested <- name
		return filepath.Join(dir, "picked.mp3")
	}
	defer func() { saveSongAs = real }()

	a := newTestApp()
	ch := posts(a)
	fake(a).stream = func(id, quality string) (*music.Stream, error) {
		return &music.Stream{URL: srv.URL, Type: "mp3"}, nil
	}
	a.playlists["42"] = &music.Playlist{ID: "42", Name: "飙升榜", Tracks: []music.Track{song("1", "Back in Black", "AC/DC")}}
	a.route = route{page: pagePlaylist, src: "fake", id: "42"}
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("Back in Black"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Download…"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	if name := wait(t, suggested, "where to save it"); name != "AC_DC - Back in Black.mp3" {
		t.Errorf("suggested %q", name)
	}
	until(t, ch, func() bool { return strings.HasPrefix(a.toast, "Downloaded") })
	if len(a.notices) == 0 || a.notices[0].Kind != noticeDownload || a.notices[0].Err || a.notices[0].Body != "AC/DC" {
		t.Fatalf("download notice missing: %+v", a.notices)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "picked.mp3")); string(b) != "the song" {
		t.Errorf("saved %q", b)
	}
}

// 音源不支持音频流时不提供下载。
func TestSongMenuDownloadsOnlyWhatStreams(t *testing.T) {
	a := newTestApp()
	delete(a.libs[0].caps, "stream")
	a.playlists["42"] = &music.Playlist{ID: "42", Name: "飙升榜", Tracks: []music.Track{song("1", "宝船", "DOUDOU")}}
	a.route = route{page: pagePlaylist, src: "fake", id: "42"}
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Download…"); err == nil {
		t.Error("offered to download without stream support")
	}
	tt.CloseMenu()
}
