package app

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

type previewFakeSource struct {
	*fakeSource
	preview func(id string, limit int) ([]music.Track, error)
}

func (s *previewFakeSource) PreviewPlaylist(id string, limit int) ([]music.Track, error) {
	return s.preview(id, limit)
}

func chartPreviewTestCover(c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// 排行榜卡片先用官方封面，首曲预览封面就绪后切换到真实首曲专辑封面；
// 请求只发一次，后续重绘与重建不重复请求。
func TestChartCardSwitchesToFirstTrackCover(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	giveCover(a, "chart:official", chartPreviewTestCover(color.RGBA{130, 130, 130, 255}))
	giveCover(a, "chart:first", chartPreviewTestCover(color.RGBA{220, 50, 50, 255}))
	started := make(chan string, 4)
	release := make(chan struct{})
	calls := 0
	ps := &previewFakeSource{fakeSource: fake(a), preview: func(id string, limit int) ([]music.Track, error) {
		calls++
		started <- id
		if limit != 1 {
			t.Errorf("preview limit=%d want 1", limit)
		}
		<-release
		return []music.Track{{ID: "1", Name: "First Song", Album: music.Album{ImageURL: "chart:first"}}}, nil
	}}
	a.library.src = ps
	pl := music.Playlist{ID: "chart-1", Name: "飙升榜", ImageURL: "chart:official", Owner: "网易云音乐", TrackCount: 100}
	a.library.browses["charts"] = &browseData{page: &music.Browse{
		Title: "排行榜", Sections: []music.Section{{Playlists: []music.Playlist{pl}}},
	}}
	a.route = route{page: pageBrowse, src: "fake", id: "charts"}
	ch := posts(a)
	tt := newTester(t, a.view, 1180, 780)
	tt.Frame()
	if id := wait(t, started, "chart preview request"); id != "chart-1" {
		t.Fatalf("requested playlist %q", id)
	}
	tt.Frame()
	card, ok := tt.AccessByRole(ui.RoleButton, "飙升榜")
	if !ok {
		t.Fatal("chart card missing")
	}
	sample := func() color.RGBA {
		img := tt.Image()
		return img.RGBAAt(int(card.Bounds.X+card.Bounds.W/2), int(card.Bounds.Y+card.Bounds.H/4))
	}
	if got := sample(); absDiff(got.R, got.G) > 12 {
		t.Fatalf("initial chart cover should stay official gray, got %v", got)
	}
	close(release)
	until(t, ch, func() bool { return len(a.library.previewTracks["chart-1"]) > 0 })
	settled(tt)
	img := tt.Image()
	got := img.RGBAAt(int(card.Bounds.X+card.Bounds.W/2), int(card.Bounds.Y+card.Bounds.H/4))
	if got.R <= got.G+25 {
		t.Fatalf("chart card did not switch to red first-track cover: %v", got)
	}
	if calls != 1 {
		t.Fatalf("chart preview requested %d times", calls)
	}
}

// 首曲预览失败时保留官方封面，不反复请求。
func TestChartCardPreviewFailureKeepsOfficialCover(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	giveCover(a, "chart:official", chartPreviewTestCover(color.RGBA{130, 130, 130, 255}))
	calls := 0
	ps := &previewFakeSource{fakeSource: fake(a), preview: func(id string, limit int) ([]music.Track, error) {
		calls++
		return nil, errors.New("offline")
	}}
	a.library.src = ps
	pl := music.Playlist{ID: "chart-2", Name: "新歌榜", ImageURL: "chart:official", Owner: "网易云音乐", TrackCount: 100}
	a.library.browses["charts"] = &browseData{page: &music.Browse{
		Title: "排行榜", Sections: []music.Section{{Playlists: []music.Playlist{pl}}},
	}}
	a.route = route{page: pageBrowse, src: "fake", id: "charts"}
	ch := posts(a)
	tt := newTester(t, a.view, 1180, 780)
	tt.Frame()
	until(t, ch, func() bool { return a.library.previewFailed["chart-2"] })
	settled(tt)
	card, ok := tt.AccessByRole(ui.RoleButton, "新歌榜")
	if !ok {
		t.Fatal("chart card missing")
	}
	got := tt.Image().RGBAAt(int(card.Bounds.X+card.Bounds.W/2), int(card.Bounds.Y+card.Bounds.H/4))
	if absDiff(got.R, got.G) > 12 {
		t.Fatalf("failed preview should keep official gray cover: %v", got)
	}
	if calls != 1 {
		t.Fatalf("failed preview retried %d times", calls)
	}
}
