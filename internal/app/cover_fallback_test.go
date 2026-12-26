package app

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

func fallbackTestCover(c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func fallbackTestView(a *app, spec mediaCardSpec) func() {
	return func() {
		theme := ui.LightTheme()
		applyTheme(theme, a.pal)
		ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.bg)).Children(func() {
			ui.Row().Style(style.Padding(24)).Children(func() {
				ui.Box().Style(style.Width(160)).Children(func() { a.mediaCard(spec) })
			})
		})
	}
}

func TestLikedSongCoverFallback(t *testing.T) {
	for _, page := range []pageKind{pageHome, pageLiked, pagePlaylist} {
		a := newTestApp()
		a.library.id = "netease"
		a.route = route{page: page, src: a.library.id}
		a.home = &music.Browse{Sections: []music.Section{{Title: "Discover"}}}
		a.likedPaged.loaded = true
		a.likedList = []music.Track{song("1", "Missing"), song("2", "Broken"), song("3", "Good")}
		a.likedList[1].Album.ImageURL = "cover:broken"
		a.likedList[2].Album.ImageURL = "cover:good"
		if page == pagePlaylist {
			a.route.id = "fixed"
			a.playlists["fixed"] = &music.Playlist{ID: "fixed", Name: "Fixed", Fixed: true, Mine: true, ImageURL: "cover:black", Tracks: a.likedList}
			giveCover(a, "cover:black", fallbackTestCover(color.RGBA{A: 255}))
		}
		blue := color.RGBA{40, 100, 230, 255}
		giveCover(a, "cover:good", fallbackTestCover(blue))
		a.art.art[sized("cover:broken", 600)] = &artwork{failed: true}
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		var cover ui.Rect
		for _, item := range tt.AccessAll() {
			if item.Bounds.X < mainContentLeft() {
				continue
			}
			if page == pageHome && item.Role == ui.RoleButton && item.Name == T("Liked Songs") ||
				page != pageHome && item.Role == ui.RoleImage && item.Name == T("Cover") {
				cover = item.Bounds
				break
			}
		}
		if cover.W == 0 {
			t.Fatalf("page %v: cover not found", page)
		}
		if got := tt.Image().RGBAAt(int(cover.Center().X), int(cover.Y+cover.H/4)); got != blue {
			t.Errorf("page %v: expected next song artwork, got %v", page, got)
		}
	}
}

func TestFirstCoverOfTracks(t *testing.T) {
	pl := music.Playlist{Tracks: []music.Track{
		{Album: music.Album{ImageURL: ""}},
		{Album: music.Album{ImageURL: "first"}},
		{Album: music.Album{ImageURL: "second"}},
	}}
	if got := firstCoverOfTracks(pl.Tracks); got != "first" {
		t.Fatalf("firstCoverOfTracks=%q want first", got)
	}
	if got := firstCoverOfTracks([]music.Track{{Album: music.Album{}}}); got != "" {
		t.Fatalf("firstCoverOfTracks empty=%q", got)
	}
}

// 歌单缺少封面或封面加载失败时使用首曲真实专辑封面；正常封面保持不变。
func TestPlaylistFallbackCoverPixels(t *testing.T) {
	red := color.RGBA{220, 50, 50, 255}
	gray := color.RGBA{130, 130, 130, 255}
	for _, tc := range []struct {
		name    string
		cover   string
		fail    bool
		wantRed bool
	}{
		{"missing cover uses first track", "", false, true},
		{"failed cover uses first track", "fallback:broken", true, true},
		{"normal cover stays", "fallback:normal", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.pal = paletteFor(ui.LightTheme())
			giveCover(a, "fallback:track", fallbackTestCover(red))
			if tc.cover != "" {
				giveCover(a, tc.cover, fallbackTestCover(gray))
				if tc.fail {
					a.art.art[sized(tc.cover, 400)] = &artwork{failed: true}
				}
			}
			spec := mediaCardSpec{
				key: mediaCardKey{"fallback", tc.name}, title: "夜航歌单", cover: tc.cover, meta: "36 首",
				fallback: "fallback:track", icon: iconNote, onOpen: func() {},
			}
			tt := newTester(t, fallbackTestView(a, spec), 260, 300)
			settled(tt)
			card, ok := tt.AccessByRole(ui.RoleButton, "夜航歌单")
			if !ok {
				t.Fatal("card missing")
			}
			img := tt.Image()
			pixel := img.RGBAAt(int(card.Bounds.X+card.Bounds.W/2), int(card.Bounds.Y+card.Bounds.H/4))
			isRed := pixel.R > pixel.G+25 && pixel.R > pixel.B+25
			if isRed != tc.wantRed {
				t.Fatalf("pixel=%v wantRed=%t", pixel, tc.wantRed)
			}
		})
	}
}

// 缺封面歌单卡片走真实列表路径时也使用首曲封面。
func TestPlaylistCardMissingCoverUsesTrackArtwork(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	giveCover(a, "fallback:list", fallbackTestCover(color.RGBA{40, 100, 230, 255}))
	pl := music.Playlist{ID: "p1", Name: "无封面歌单", TrackCount: 12, Tracks: []music.Track{
		{ID: "1", Name: "Song", Album: music.Album{ImageURL: "fallback:list"}},
	}}
	a.library.browses["list"] = &browseData{page: &music.Browse{
		Title: "推荐", Sections: []music.Section{{Playlists: []music.Playlist{pl}}},
	}}
	a.route = route{page: pageBrowse, src: "fake", id: "list"}
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	card, ok := tt.AccessByRole(ui.RoleButton, "无封面歌单")
	if !ok {
		t.Fatal("playlist card missing")
	}
	img := tt.Image()
	pixel := img.RGBAAt(int(card.Bounds.X+card.Bounds.W/2), int(card.Bounds.Y+card.Bounds.H/4))
	if pixel.B <= pixel.R+25 {
		t.Fatalf("playlist card did not use blue track cover: %v", pixel)
	}
}

// 真实列表歌单不带曲目时，缺封面或封面失败会按需请求首曲预览并回退。
func TestPlaylistCardMissingOrFailedCoverRequestsPreview(t *testing.T) {
	blue := color.RGBA{40, 100, 230, 255}
	for _, tc := range []struct {
		name, cover string
		failed      bool
	}{
		{"missing cover", "", false},
		{"failed cover", "fallback:broken", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.pal = paletteFor(ui.LightTheme())
			giveCover(a, "fallback:preview", fallbackTestCover(blue))
			if tc.failed {
				a.art.art[sized(tc.cover, mediaCoverBasePx)] = &artwork{failed: true}
			}
			calls := 0
			ps := &previewFakeSource{fakeSource: fake(a), preview: func(id string, limit int) ([]music.Track, error) {
				calls++
				if id != "p2" || limit != 1 {
					t.Errorf("preview id=%q limit=%d", id, limit)
				}
				return []music.Track{{ID: "1", Name: "First", Album: music.Album{ImageURL: "fallback:preview"}}}, nil
			}}
			a.library.src = ps
			pl := music.Playlist{ID: "p2", Name: "无封面推荐", ImageURL: tc.cover, TrackCount: 10}
			a.library.browses["list"] = &browseData{page: &music.Browse{
				Title: "推荐", Sections: []music.Section{{Playlists: []music.Playlist{pl}}},
			}}
			a.route = route{page: pageBrowse, src: "fake", id: "list"}
			ch := posts(a)
			tt := newTester(t, a.view, 1180, 780)
			tt.Frame()
			until(t, ch, func() bool { return len(a.library.previewTracks["p2"]) > 0 })
			settled(tt)
			card, ok := tt.AccessByRole(ui.RoleButton, "无封面推荐")
			if !ok {
				t.Fatal("playlist card missing")
			}
			img := tt.Image()
			pixel := img.RGBAAt(int(card.Bounds.X+card.Bounds.W/2), int(card.Bounds.Y+card.Bounds.H/4))
			if pixel.B <= pixel.R+25 {
				t.Fatalf("playlist card did not use blue preview cover: %v", pixel)
			}
			if calls != 1 {
				t.Fatalf("preview requested %d times", calls)
			}
		})
	}
}
