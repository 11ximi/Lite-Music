package app

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/netease"
)

// framesDir 读取 MM_FRAMES 指定的截图目录，未设置则跳过测试。
func framesDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	return dir
}

// 设置 MM_FRAMES 后，保存尚无音乐时的首页。
func TestHomeEmptyFrame(t *testing.T) {
	dir := framesDir(t)
	a := localApp(t)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	saveFrame(t, dir, "home-empty.png", tt.Image())
}

// 设置 MM_FRAMES 后，保存音源卡片在浅色、深色和窄窗口下的图标与布局。
func TestSourceCardsFrames(t *testing.T) {
	dir := framesDir(t)
	for _, size := range [][2]int{{640, 640}, {780, 640}, {1200, 780}} {
		for _, dark := range []bool{false, true} {
			a := localApp(t)
			a.allLibs = a.libs
			cloud := newFakeSource(netease.ID)
			cloud.info.Name = "NetEase Cloud Music"
			addFake(a, cloud).account = &music.Account{ID: "listener", Name: "Music Listener"}
			other := newFakeSource("headphones")
			other.info.Name = "Online Music"
			addFake(a, other)
			a.settings.DisabledSources = []string{other.info.ID}
			a.libs = a.libs[:len(a.libs)-1]
			a.settingsPage = "sources"
			tt := newTester(t, a.settingsView, float32(size[0]), float32(size[1]))
			tt.SetDark(dark)
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("sources-dark-%t-%dx%d.png", dark, size[0], size[1]), tt.Image())
		}
	}
}

// framesTracks 提供虚构乐队的带封面歌曲。
func framesTracks(a *app) []music.Track {
	covers := []struct{ from, to s.Color }{
		{s.RGB(40, 90, 170), s.RGB(220, 120, 160)},
		{s.RGB(230, 150, 70), s.RGB(120, 40, 90)},
		{s.RGB(30, 130, 110), s.RGB(210, 220, 140)},
	}
	band := music.Artist{ID: "1", Name: "The Polar Lights"}
	var tracks []music.Track
	for i, name := range []string{"Northern Lights", "Slow Tide", "A Long Way North", "Paper Boats", "The Harbor at Night", "Quiet Hours", "Last Ferry Home", "Snowfield"} {
		url := fmt.Sprintf("cover:%d", i%len(covers))
		giveCover(a, url, coverImage(covers[i%len(covers)].from, covers[i%len(covers)].to))
		tracks = append(tracks, music.Track{
			ID: fmt.Sprint(i + 1), Source: "fake", Name: name, Artists: []music.Artist{band},
			Album:    music.Album{ID: fmt.Sprint(10 + i%len(covers)), Name: "Polar Night", ImageURL: url},
			Duration: int64(180000 + 21000*i),
		})
	}
	return tracks
}

// 设置 MM_FRAMES 后，保存歌单页。
func TestPlaylistFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	tracks := framesTracks(a)
	a.mine = []music.Playlist{
		{ID: "10", Name: "Evening Walks", ImageURL: "cover:0", Mine: true},
		{ID: "11", Name: "Focus", ImageURL: "cover:1", Mine: true},
	}
	a.saved = []music.Playlist{{ID: "20", Name: "Staff Picks", ImageURL: "cover:2", Saved: true}}
	a.playlists["10"] = &music.Playlist{ID: "10", Name: "Evening Walks", Owner: "Alex", Description: "For the long way home.", ImageURL: "cover:0", Mine: true, Tracks: tracks}
	a.route = route{page: pagePlaylist, src: "fake", id: "10"}
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	saveFrame(t, dir, "playlist.png", tt.Image())
}

// 设置 MM_FRAMES 后，保存歌词跟随歌曲的播放页。
func TestNowPlayingFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	tracks := framesTracks(a)
	a.pl.Cue(tracks)
	a.pl.SetLyrics(lyrics.Build(
		"[00:04.00]The sky goes green at the edges\n[00:09.00]And everyone stops to look\n[00:14.00]Nobody says a word\n[00:19.00]Nobody needs to\n[00:24.00]We stand out on the ice\n[00:29.00]Until the light goes home",
		"",
	))
	a.pl.Hold(10 * time.Second)
	a.nowPlaying, a.npPane = true, paneLyrics
	tt := newTester(t, a.view, 1180, 780)
	tt.SetDark(true)
	tt.Advance(2 * time.Second)
	tt.Frame()
	saveFrame(t, dir, "now-playing.png", tt.Image())
}

// 设置 MM_FRAMES 后，保存无封面本地歌曲的播放页。
func TestNowPlayingNoCoverFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	tracks := framesTracks(a)
	for i := range tracks {
		tracks[i].Album.ImageURL = ""
	}
	a.pl.Cue(tracks)
	a.pl.Hold(10 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := newTester(t, a.view, 1180, 780)
	tt.SetDark(true)
	tt.Advance(2 * time.Second)
	tt.Frame()
	saveFrame(t, dir, "now-playing-no-cover.png", tt.Image())
}

// 设置 MM_FRAMES 后，每 50 ms 截图，分别拼接播放页从播放器封面展开和缩回的过程。
func TestNowPlayingMotionFrames(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.pl.Cue(framesTracks(a))
	a.pl.SetLyrics(nil)
	a.pl.Hold(10 * time.Second)
	a.npPane = paneQueue
	tt := newTester(t, a.view, 1180, 780)
	tt.SetDark(true)
	settled(tt)
	sheet := func(name string) {
		var shots []image.Image
		for range 12 {
			shots = append(shots, tt.Image())
			tt.Advance(50 * time.Millisecond)
		}
		saveFrame(t, dir, name, contactSheet(shots, 4))
	}
	if err := tt.Click("Open Now Playing"); err != nil {
		t.Fatal(err)
	}
	sheet("np-open.png")
	settled(tt)
	a.nowPlaying = false
	a.modelChanged()
	tt.Frame()
	sheet("np-close.png")

	// 下拉到一半后松手，使其收回播放器。
	a.nowPlaying = true
	a.modelChanged()
	settled(tt)
	tt.Press(ui.Point{X: 450, Y: 300}, 0)
	tt.Frame()
	for i := 1; i <= 10; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.MoveTo(ui.Point{X: 450, Y: 300 + float32(i)*24})
		tt.Frame()
	}
	saveFrame(t, dir, "np-pulled.png", tt.Image())
	tt.Release(ui.Point{X: 450, Y: 540})
	tt.Frame()
	sheet("np-let-go.png")
}

// contactSheet 按 cols 列拼接截图，每张缩至原尺寸的三分之一。
func contactSheet(shots []image.Image, cols int) image.Image {
	b := shots[0].Bounds()
	cw, ch := b.Dx()/3, b.Dy()/3
	rows := (len(shots) + cols - 1) / cols
	out := image.NewRGBA(image.Rect(0, 0, cw*cols, ch*rows))
	for i, shot := range shots {
		x0, y0 := (i%cols)*cw, (i/cols)*ch
		for y := range ch {
			for x := range cw {
				out.Set(x0+x, y0+y, shot.At(x*3, y*3))
			}
		}
	}
	return out
}

// 设置 MM_FRAMES 后，保存电台和普通播放页；此前电台标签会将封面挤到标签栏附近。
func TestNowPlayingRadioFrames(t *testing.T) {
	dir := framesDir(t)
	for _, size := range [][2]int{{880, 580}, {900, 650}, {1200, 800}, {1400, 900}, {600, 1400}} {
		for _, radio := range []bool{false, true} {
			a := newTestApp()
			a.pl.Cue(framesTracks(a))
			a.pl.Hold(10 * time.Second)
			if radio {
				a.pl.AttachRadio(radioName("fake", &music.Station{ID: "station", Name: "Evening Radio"}), func(func([]music.Track)) {})
			}
			a.nowPlaying, a.npPane = true, paneQueue
			tt := newTester(t, a.view, float32(size[0]), float32(size[1]))
			tt.SetDark(true)
			settled(tt)
			tt.MoveTo(ui.Point{X: float32(size[0]) / 2, Y: 70})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("np-radio-%t-%dx%d.png", radio, size[0], size[1]), tt.Image())
		}
	}
}

// 设置 MM_FRAMES 后，保存各复古样式在歌曲三分之一处播放和暂停的画面。
func TestRetroPlayerFrames(t *testing.T) {
	dir := framesDir(t)
	for _, style := range playerStyles[1:] {
		for _, playing := range []bool{true, false} {
			a := newTestApp()
			a.settings.PlayerStyle = style.id
			a.pl.Cue(framesTracks(a))
			a.pl.SetLyrics(nil)
			a.pl.Seek(60 * time.Second)
			name := "retro-" + style.id + "-paused.png"
			if playing {
				a.pl.Hold(60 * time.Second)
				name = "retro-" + style.id + ".png"
			}
			a.nowPlaying, a.npPane = true, paneQueue
			tt := newTester(t, a.view, 1180, 780)
			tt.SetDark(true)
			settled(tt)
			saveFrame(t, dir, name, tt.Image())
		}
	}
}
