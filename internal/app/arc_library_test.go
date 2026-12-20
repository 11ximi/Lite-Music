package app

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

var libraryDetails = []struct {
	name string
	r    route
}{
	{"playlist", route{page: pagePlaylist, src: "fake", id: "10"}},
	{"album", route{page: pageAlbum, src: "fake", id: "8"}},
	{"artist", route{page: pageArtist, src: "fake", id: "7"}},
	{"podcast", route{page: pageShow, src: "fake", id: "5"}},
	{"liked", route{page: pageLiked, src: "fake"}},
	{"section", route{page: pageSection, src: "fake", id: "daily", query: "0"}},
}

func libraryTestApp(r route, long bool) *app {
	a := catalogApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	tracks := a.albums["8"].album.Tracks
	a.playlists["10"] = &music.Playlist{ID: "10", Name: "Evening Walks", Owner: "Alex", Tracks: tracks, Mine: true}
	a.mine = []music.Playlist{{ID: "10", Name: "Evening Walks", Mine: true}}
	a.likedList, a.likedPaged = tracks, paged{loaded: true}
	a.browses["daily"] = &browseData{page: &music.Browse{Sections: []music.Section{{Title: "Daily Picks", Tracks: tracks}}}, at: time.Now()}
	if long {
		name := "A long listening journey through the city · 在漫长的夜晚听见城市与海岸的回声"
		desc := "A detailed description of this listening session · 为漫长的旅途挑选音乐，跨过城市和海岸，在夜晚继续聆听。"
		a.playlists["10"].Name, a.playlists["10"].Description = name, desc
		a.albums["8"].album.Album.Name = name
		a.artists["7"].page.Artist.Name = name
		a.shows["5"].show.Name, a.shows["5"].show.Description = name, desc
		a.browses["daily"].page.Sections[0].Title = name
		fake(a).info.Navigation = []music.NavItem{{Builtin: "home"}, {Builtin: "liked", Title: name}}
	}
	a.route = r
	return a
}

func TestArcLibraryDetailGeometryAndTextScale(t *testing.T) {
	for _, scene := range libraryDetails {
		for _, width := range []float32{1180, 880} {
			t.Run(fmt.Sprintf("%s-%g", scene.name, width), func(t *testing.T) {
				a := libraryTestApp(scene.r, false)
				tt := newTester(t, a.view, width, 780)
				settled(tt)
				cover, ok := tt.Find("Cover")
				want := float32(176)
				pad := float32(pagePad)
				if width < 1000 {
					want, pad = 144, 16
				}
				if !ok || cover.W != want || cover.H != want || math.Abs(float64(cover.X-mainContentLeft()-shellBorder-pad)) > 1 {
					t.Fatalf("cover geometry: %+v found=%t want size %g pad %g", cover, ok, want, pad)
				}
				title, ok := tt.AccessByRole(ui.RoleHeading, "")
				if !ok || title.Level != 1 || title.Bounds.X < cover.X+cover.W+uiGroupGap-1 {
					t.Fatalf("detail title semantics/position: %+v found=%t", title, ok)
				}
				base := title.Bounds.H
				tt.SetPreferences(ui.Preferences{TextScale: 1.5})
				settled(tt)
				large, _ := tt.AccessByRole(ui.RoleHeading, "")
				if large.Bounds.H < base*1.3 {
					t.Fatalf("TextScale did not enlarge explicit title text: %g -> %g", base, large.Bounds.H)
				}
			})
		}
	}
}

// 长详情在最小窗和真实文本缩放下保留全部操作；按钮整颗折行而非压缩或截断。
func TestArcLibraryLongDetailActions(t *testing.T) {
	for _, scene := range libraryDetails {
		for _, scale := range []float32{1, 1.5, 2} {
			t.Run(fmt.Sprintf("%s-%g", scene.name, scale), func(t *testing.T) {
				a := libraryTestApp(scene.r, true)
				tt := newTester(t, a.view, 880, 580)
				tt.SetPreferences(ui.Preferences{TextScale: scale})
				settled(tt)
				panel, _ := tt.Find("Music Library")
				labels := []string{"Play"}
				if scene.name != "podcast" {
					labels = append(labels, "Shuffle")
				}
				switch scene.name {
				case "playlist":
					labels = append(labels, "More")
				case "album":
					labels = append(labels, "Save")
				case "artist":
					labels = append(labels, "Follow")
				case "podcast":
					labels = append(labels, "Subscribe")
				}
				var prior []ui.Rect
				for _, label := range labels {
					r, ok := tt.Find(label)
					if !ok || r.W <= 0 || r.X < panel.X+12 || r.X+r.W > panel.X+panel.W-12 || r.Y+r.H > panel.Y+panel.H-playerBarHeight+1 {
						t.Errorf("action %q outside content: %+v found=%t", label, r, ok)
					}
					for _, p := range prior {
						if r.X < p.X+p.W-1 && r.X+r.W > p.X+1 && r.Y < p.Y+p.H-1 && r.Y+r.H > p.Y+1 {
							t.Errorf("actions overlap: %q=%+v prior=%+v", label, r, p)
						}
					}
					prior = append(prior, r)
				}
			})
		}
	}
}

func TestArcLibrarySearchAlignment(t *testing.T) {
	var left float32
	for _, kind := range []music.SearchKind{music.SearchTracks, music.SearchArtists, music.SearchAlbums, music.SearchPlaylists, music.SearchShows} {
		a := catalogApp()
		r := route{page: pageSearch, src: "fake", query: "MyGO", kind: kind}
		if kind == music.SearchPlaylists {
			a.searches[r] = &searchData{res: music.SearchResult{Playlists: []music.Playlist{{ID: "p1", Name: "A playlist"}}}, page: paged{loaded: true}}
		}
		a.route = r
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		heading, _ := tt.Find("“MyGO”")
		if left == 0 {
			left = heading.X
		}
		if math.Abs(float64(heading.X-left)) > 0.5 || math.Abs(float64(heading.X-mainContentLeft()-shellBorder-16)) > 1 {
			t.Errorf("search %s title moved: x=%v want %v", kind, heading.X, left)
		}
	}
}

func TestArcLibrarySkeletonGeometry(t *testing.T) {
	for _, artist := range []bool{false, true} {
		r := libraryDetails[0].r
		if artist {
			r = libraryDetails[2].r
		}
		a := libraryTestApp(r, false)
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		before, _ := tt.Find("Cover")
		if artist {
			a.artists["7"].page = nil
			a.artists["7"].loading = true
		} else {
			delete(a.playlists, "10")
			a.loadingPl["10"] = true
		}
		a.modelChanged()
		settled(tt)
		after, ok := tt.Find("Cover")
		if !ok || before != after {
			t.Fatalf("skeleton moved its cover: before=%+v after=%+v found=%t", before, after, ok)
		}
	}
}

// 骨架不得污染工具槽与播放栏；底部图像应与同数据正常页完全一致。
func TestArcLibrarySkeletonClipsBottom(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, scene := range []int{0, 2} {
			a := libraryTestApp(libraryDetails[scene].r, false)
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			settled(tt)
			before := tt.Image()
			if scene == 2 {
				a.artists["7"].page, a.artists["7"].loading = nil, true
			} else {
				delete(a.playlists, "10")
				a.loadingPl["10"] = true
			}
			a.modelChanged()
			settled(tt)
			after := tt.Image()
			panel, _ := tt.Find("Music Library")
			start := int(panel.Y + panel.H - playerBarHeight - listToolsHeight)
			for y := start; y < int(panel.Y+panel.H)-2; y++ {
				for x := int(panel.X) + 20; x < int(panel.X+panel.W)-20; x++ {
					if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
						t.Fatalf("dark=%t scene=%s skeleton crossed bottom boundary at (%d,%d): before=%v after=%v",
							dark, libraryDetails[scene].name, x, y, before.RGBAAt(x, y), after.RGBAAt(x, y))
					}
				}
			}
		}
	}
}

func TestArcLibraryLocateDoesNotCoverRows(t *testing.T) {
	a := newTestApp()
	r := locatePlaylist(a, a.library, "Long playlist")
	a.route = r
	tracks := a.playlists[r.id].Tracks
	tracks[60].Duration = 60_000_000
	a.pl.Cue(tracks)
	a.pl.Jump(60)
	a.pl.Hold(37 * time.Second)
	current, queue := a.pl.Current(), a.pl.Queue()
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	button, ok := tt.Find("Locate Current Song")
	panel, _ := tt.Find("Music Library")
	if !ok || button.Y+button.H > panel.Y+panel.H-playerBarReserve || button.Y < panel.Y+panel.H-playerBarReserve-listToolsHeight-1 {
		t.Fatalf("locate is not in fixed tool slot: %+v panel=%+v", button, panel)
	}
	if err := tt.Focus("Locate Current Song"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	row, ok := tt.Find(current.Name)
	if !ok || row.Y+row.H > button.Y {
		t.Fatalf("located row overlaps tool slot: %+v button=%+v", row, button)
	}
	timeRect, ok := tt.Find("1000:00")
	if !ok || timeRect.H > 22 || timeRect.W < 51 {
		t.Fatalf("long duration does not fit: %+v found=%t", timeRect, ok)
	}
	// 两条水平边都必须可见，不能被列表裁切或下方播放栏盖住。
	for _, y := range []int{int(button.Y) - 1, int(button.Y+button.H) + 1} {
		pixel := tt.Image().RGBAAt(int(button.Center().X), y)
		if int(absDiff(pixel.R, a.pal.focus.R))+int(absDiff(pixel.G, a.pal.focus.G))+int(absDiff(pixel.B, a.pal.focus.B)) > 16 {
			t.Fatalf("locate focus ring clipped at y=%d: %v", y, pixel)
		}
	}
	if !tt.Focused("Locate Current Song") || a.route != r || a.pl.Current() != current || !sameList(queue, a.pl.Queue()) || a.pl.Position() != 37*time.Second {
		t.Fatal("locate changed focus or playback context")
	}
	beforeY := button.Y
	a.pl.Cue([]music.Track{song("absent", "Outside this list")})
	a.modelChanged()
	settled(tt)
	if _, ok := tt.Find("Locate Current Song"); ok {
		t.Fatal("unmatched current track exposed locate")
	}
	// 工具槽始终预留，匹配变化不改变第一行及列表可见下边缘。
	if math.Abs(float64(beforeY-(panel.Y+panel.H-playerBarReserve-listToolsHeight+2))) > 1 {
		t.Fatal("tool slot geometry changed")
	}
}

func TestArcLibraryEmptyPlaylistPreservesQueue(t *testing.T) {
	a := libraryTestApp(libraryDetails[0].r, false)
	a.playlists["10"].Tracks = nil
	a.pl.Cue([]music.Track{song("current", "Keep playing")})
	before := append([]music.Track(nil), a.pl.Queue()...)
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	if !tt.HasText("This playlist is empty") {
		t.Fatal("empty playlist has no explanation")
	}
	for _, label := range []string{"Play", "Shuffle"} {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || !info.Disabled {
			t.Fatalf("empty action %s not disabled: %+v found=%t", label, info, ok)
		}
		tt.Click(label)
		tt.Frame()
	}
	if !reflect.DeepEqual(a.pl.Queue(), before) {
		t.Fatal("empty playlist cleared or started queue")
	}
}

func TestArcLibraryVirtualListAndCardFocus(t *testing.T) {
	a := newTestApp()
	r := locatePlaylist(a, a.library, "Thousand tracks")
	a.playlists[r.id].Tracks = navTracks(1000)
	a.route = r
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	count := 0
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "Track ") {
			count++
		}
	}
	if count == 0 || count > 40 {
		t.Fatalf("virtual list built %d track rows", count)
	}
	a = catalogApp()
	a.route = route{page: pageSearch, src: "fake", query: "MyGO", kind: music.SearchAlbums}
	tt = newTester(t, a.view, 880, 580)
	settled(tt)
	name := a.searches[a.route].res.Albums[0].Name
	rc, _ := tt.Find(name)
	before := tt.Image()
	if err := tt.Focus(name); err != nil {
		t.Fatal(err)
	}
	if changedPixels(before, tt.Image(), rc) < 20 {
		t.Fatal("album card has no visible keyboard focus")
	}
}

func TestArcLibraryFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, scene := range libraryDetails {
			for _, width := range []float32{1180, 880} {
				a := libraryTestApp(scene.r, false)
				tt := newTesterWith(t, a.view, width, 580, ui.TesterOptions{Dark: dark})
				if width == 1180 {
					tt.Resize(1180, 780)
				}
				settled(tt)
				saveFrame(t, dir, fmt.Sprintf("library-%s-%g-%s.png", scene.name, width, theme), tt.Image())
			}
			a := libraryTestApp(scene.r, true)
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			tt.SetPreferences(ui.Preferences{TextScale: 1.5})
			settled(tt)
			saveFrame(t, dir, "library-"+scene.name+"-long-150-"+theme+".png", tt.Image())
		}
		for _, scale := range []float32{1.25, 2} {
			a := libraryTestApp(libraryDetails[0].r, true)
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			tt.SetPreferences(ui.Preferences{TextScale: scale})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("library-playlist-long-%g-%s.png", scale, theme), tt.Image())
		}
		for _, kind := range []music.SearchKind{music.SearchTracks, music.SearchArtists, music.SearchAlbums, music.SearchPlaylists, music.SearchShows} {
			a := catalogApp()
			old := route{page: pageSearch, src: "fake", query: "MyGO", kind: kind}
			d := a.searches[old]
			if d == nil {
				d = &searchData{res: music.SearchResult{Playlists: []music.Playlist{{ID: "p1", Name: "A playlist"}}}, page: paged{loaded: true}}
			}
			r := old
			r.query = "A long search query · 在漫长的夜晚听一首歌"
			a.searches[r] = d
			a.route = r
			a.setQuery(r.query)
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("library-search-%s-%s.png", kind, theme), tt.Image())
		}
		for _, state := range []string{"skeleton", "artist-skeleton", "empty", "failure", "pagination", "permissions"} {
			a := libraryTestApp(libraryDetails[0].r, false)
			switch state {
			case "skeleton":
				delete(a.playlists, "10")
				a.loadingPl["10"] = true
			case "artist-skeleton":
				a.route = libraryDetails[2].r
				a.artists["7"].page, a.artists["7"].loading = nil, true
			case "permissions":
				a.playlists["10"].PermissionsPending = true
			case "empty":
				a.playlists["10"].Tracks = nil
			case "failure":
				delete(a.playlists, "10")
				a.plErr["10"] = "Couldn't load this playlist: offline"
			case "pagination":
				a.route = route{page: pageLiked, src: "fake"}
				a.likedPaged = paged{loaded: true, err: "Couldn't load more songs: offline"}
			}
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			settled(tt)
			if state == "pagination" {
				tt.Scroll(ui.Point{X: 700, Y: 350}, 0, 10000)
				settled(tt)
			}
			saveFrame(t, dir, "library-"+state+"-"+theme+".png", tt.Image())
		}
		a := newTestApp()
		r := locatePlaylist(a, a.library, "Locate playlist")
		a.route = r
		a.pl.Cue(a.playlists[r.id].Tracks)
		a.pl.Jump(60)
		a.pl.Hold(20 * time.Second)
		tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Focus("Locate Current Song")
		tt.Key(0, ui.KeyEnter)
		settled(tt)
		saveFrame(t, dir, "library-locate-focus-"+theme+".png", tt.Image())
		a.pl.Cue([]music.Track{song("outside", "Outside this list")})
		a.modelChanged()
		settled(tt)
		saveFrame(t, dir, "library-locate-unmatched-"+theme+".png", tt.Image())
		a = catalogApp()
		a.route = route{page: pageSearch, src: "fake", query: "MyGO", kind: music.SearchAlbums}
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Focus(a.searches[a.route].res.Albums[0].Name)
		saveFrame(t, dir, "library-card-focus-"+theme+".png", tt.Image())
		a = libraryTestApp(libraryDetails[3].r, false)
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Focus(a.shows["5"].episodes[0].Name)
		saveFrame(t, dir, "library-episode-focus-"+theme+".png", tt.Image())
	}
}
