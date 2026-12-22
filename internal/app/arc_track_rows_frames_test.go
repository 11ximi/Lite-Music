package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func trackRowsFrameTracks(long bool) []music.Track {
	names := []string{"First Light", "Slow Harbor", "Evening Walk", "纸飞机", "Northern Line", "Quiet Hours", "Last Ferry", "Snowfield"}
	tracks := make([]music.Track, len(names))
	for i, name := range names {
		tracks[i] = music.Track{
			ID: fmt.Sprintf("track-%d", i+1), Source: "fake", Name: name, Duration: int64(185000 + 23000*i),
			Artists: []music.Artist{{ID: "artist-1", Name: "The Polar Lights"}},
			Album:   music.Album{ID: "album-1", Name: "Polar Night"},
		}
	}
	if long {
		tracks[0].Name = "傍晚沿着海岸线慢慢走回家 · Evening Walk Along the Coast"
		tracks[0].Artists[0].Name = "The Northbound Ensemble · 北行乐团"
		tracks[0].Album.Name = "The Northbound Album · 漫长的夜晚和海岸"
		tracks[0].Duration = 60000000
		tracks[1].Name = "NoSpacesABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
		tracks[1].Unavailable = true
		tracks[2].Name = "在雨停后的站台听见远处的列车 · Distant Trains After the Rain"
	}
	return sourced(tracks...)
}

func trackRowsFrameApp(scene string, long bool, dark bool) (*app, []music.Track) {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	a.liked = map[string]bool{"track-2": true}
	tracks := trackRowsFrameTracks(long)
	covers := []struct{ from, to style.Color }{
		{style.RGB(42, 87, 156), style.RGB(221, 129, 158)},
		{style.RGB(224, 137, 56), style.RGB(100, 44, 88)},
		{style.RGB(30, 128, 108), style.RGB(206, 218, 140)},
	}
	for i := range tracks {
		url := fmt.Sprintf("cover:%d", i%len(covers))
		tracks[i].Album.ImageURL = url
		giveCover(a, url, coverImage(covers[i%len(covers)].from, covers[i%len(covers)].to))
	}
	if long {
		a.liked = map[string]bool{"track-1": true}
	}
	switch scene {
	case "playlist":
		a.playlists["pl"] = &music.Playlist{ID: "pl", Name: "Evening Mix", Owner: "Alex", Tracks: tracks, Mine: true}
		a.mine = []music.Playlist{{ID: "pl", Name: "Evening Mix", Mine: true}}
		a.route = route{page: pagePlaylist, src: "fake", id: "pl"}
	case "album":
		a.albums["album-1"] = &albumData{album: &music.AlbumPage{
			Album:  music.Album{ID: "album-1", Name: "Polar Night", Artists: []music.Artist{{ID: "artist-1", Name: "The Polar Lights"}}, Released: "2026-01-01"},
			Tracks: tracks,
		}}
		a.route = route{page: pageAlbum, src: "fake", id: "album-1"}
	case "artist":
		a.artists["artist-1"] = &artistData{page: &music.ArtistPage{
			Artist: music.Artist{ID: "artist-1", Name: "The Polar Lights"},
			Tracks: tracks,
			Albums: []music.Album{{ID: "album-1", Name: "Polar Night", Artists: []music.Artist{{ID: "artist-1", Name: "The Polar Lights"}}, Released: "2026-01-01"}},
		}}
		a.route = route{page: pageArtist, src: "fake", id: "artist-1"}
	case "search":
		a.route = route{page: pageSearch, src: "fake", query: "Light", kind: music.SearchTracks}
		a.searches[a.route] = &searchData{res: music.SearchResult{Tracks: tracks}, page: paged{loaded: true}}
	case "liked":
		a.likedList, a.likedPaged = tracks, paged{loaded: true}
		a.route = route{page: pageLiked, src: "fake"}
	case "browse":
		a.browses["daily"] = &browseData{page: &music.Browse{Sections: []music.Section{{Title: "Daily Picks", Tracks: tracks}}}, at: time.Now()}
		a.route = route{page: pageSection, src: "fake", id: "daily", query: "0"}
	case "home":
		a.recent = tracks
		a.mine = []music.Playlist{{ID: "pl", Name: "Evening Mix", Mine: true, ImageURL: tracks[0].Album.ImageURL}}
		a.route = route{page: pageHome, src: "fake"}
	case "show":
		show := &music.Show{ID: "show", Name: "Night Harbor", Publisher: "Host"}
		var episodes []music.Track
		for i := range 8 {
			name := fmt.Sprintf("Episode %02d: Evening talk", i+1)
			if long && i == 0 {
				name = "在雨停后的站台听见远处的列车 · Distant Trains After the Rain"
			}
			if long && i == 1 {
				name = "NoSpacesABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
			}
			ep := music.Track{
				ID: fmt.Sprintf("ep-%d", i+1), Source: "fake", ShowID: "show", Name: name,
				Duration: int64(1800000 + 60000*i), Published: "2026-10-01",
			}
			if long && i == 0 {
				ep.Duration = 60000000
			}
			if long && i == 1 {
				ep.Unavailable = true
			}
			episodes = append(episodes, ep)
		}
		a.shows["show"] = &showData{show: show, episodes: episodes, page: paged{loaded: true}}
		a.route = route{page: pageShow, src: "fake", id: "show"}
	}
	_ = dark
	return a, tracks
}

func trackRowsLoadingApp(scene string) *app {
	a, _ := trackRowsFrameApp(scene, true, false)
	switch scene {
	case "playlist":
		delete(a.playlists, "pl")
		a.loadingPl = map[string]bool{"pl": true}
	case "album":
		a.albums["album-1"] = &albumData{loading: true}
	case "artist":
		a.artists["artist-1"] = &artistData{loading: true}
	case "liked":
		a.likedList, a.likedPaged = nil, paged{loading: true}
	case "search":
		d := a.searches[a.route]
		d.res, d.page = music.SearchResult{}, paged{loading: true}
	case "browse":
		a.browses["home"] = &browseData{loading: true}
		a.route = route{page: pageBrowse, src: "fake", id: "home"}
	case "home":
		a.recent, a.mine, a.saved = nil, nil, nil
		a.home = nil
		a.homeLoading = true
		without(a, "home")
		a.route = route{page: pageHome, src: "fake"}
	case "show":
		a.shows["show"] = &showData{page: paged{loading: true}}
	}
	return a
}

func trackFrameAccess(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing %v %q", role, name)
	}
	return info
}

func TestArcTrackRowsFrames(t *testing.T) {
	dir := framesDir(t)
	scenes := []string{"playlist", "album", "artist", "search", "liked", "browse", "home", "show"}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, scene := range scenes {
			for _, width := range []float32{880, 1180} {
				height := float32(580)
				if width == 1180 {
					height = 780
				}
				for _, scale := range []float32{1, 1.25, 1.5, 2} {
					a, _ := trackRowsFrameApp(scene, true, dark)
					tt := newTesterWith(t, a.view, width, height, ui.TesterOptions{Dark: dark})
					tt.SetPreferences(ui.Preferences{TextScale: scale})
					settled(tt)
					saveFrame(t, dir, fmt.Sprintf("rows-%s-%g-s%g-%s.png", scene, width, scale, theme), tt.Image())
				}
				for _, scale := range []float32{1, 1.5, 2} {
					a := trackRowsLoadingApp(scene)
					tt := newTesterWith(t, a.view, width, height, ui.TesterOptions{Dark: dark})
					tt.SetPreferences(ui.Preferences{TextScale: scale, ReduceMotion: true})
					settled(tt)
					saveFrame(t, dir, fmt.Sprintf("rows-%s-skeleton-%g-s%g-%s.png", scene, width, scale, theme), tt.Image())
				}
			}
		}

		// Interaction and state frames on the long-name playlist.
		stateApp := func() (*app, []music.Track, *ui.Tester) {
			a, tracks := trackRowsFrameApp("playlist", true, dark)
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			return a, tracks, tt
		}
		a, tracks, tt := stateApp()
		text := trackFrameAccess(t, tt, ui.RoleButton, tracks[0].Name)
		tt.MoveTo(ui.Point{X: text.Bounds.X + 200, Y: text.Bounds.Y + text.Bounds.H/2})
		settled(tt)
		saveFrame(t, dir, "rows-state-hover-"+theme+".png", tt.Image())

		a, tracks, tt = stateApp()
		a.pl.Cue([]music.Track{tracks[2]})
		a.pl.Hold(30 * time.Second)
		a.playChanged()
		settled(tt)
		saveFrame(t, dir, "rows-state-playing-"+theme+".png", tt.Image())

		a, tracks, tt = stateApp()
		_ = a
		if err := tt.Focus(tracks[0].Name); err != nil {
			t.Fatalf("focus long row: %v", err)
		}
		settled(tt)
		saveFrame(t, dir, "rows-state-open-focus-"+theme+".png", tt.Image())

		a, tracks, tt = stateApp()
		_ = a
		clickTitle := trackFrameAccess(t, tt, ui.RoleButton, tracks[2].Name)
		tt.ClickAt(clickTitle.Bounds.Center())
		if cur := a.pl.Current(); cur == nil || cur.ID != tracks[2].ID {
			t.Fatal("title click did not select track")
		}
		a.playChanged()
		settled(tt)
		saveFrame(t, dir, "rows-state-playing-click-"+theme+".png", tt.Image())

		// Keyboard focus on artist, album, like and the row context menu.
		a, tracks, tt = stateApp()
		_ = a
		if err := tt.Focus(tracks[0].Name); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyTab)
		settled(tt)
		saveFrame(t, dir, "rows-state-artist-focus-"+theme+".png", tt.Image())
		tt.Key(0, ui.KeyTab)
		settled(tt)
		saveFrame(t, dir, "rows-state-album-focus-"+theme+".png", tt.Image())
		tt.Key(0, ui.KeyTab)
		settled(tt)
		saveFrame(t, dir, "rows-state-like-focus-"+theme+".png", tt.Image())
		menuTitle := trackFrameAccess(t, tt, ui.RoleButton, tracks[2].Name)
		tt.SetSystemMenus(false)
		tt.RightClickAt(ui.Point{X: menuTitle.Bounds.X + 200, Y: menuTitle.Bounds.Y + menuTitle.Bounds.H/2})
		saveFrame(t, dir, "rows-state-context-menu-"+theme+".png", tt.Image())
		tt.CloseMenu()

		// Episode playing and hover states.
		ep, _ := trackRowsFrameApp("show", true, dark)
		et := newTesterWith(t, ep.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(et)
		epTitle := trackFrameAccess(t, et, ui.RoleButton, "Episode 03: Evening talk")
		et.MoveTo(ui.Point{X: epTitle.Bounds.X + 200, Y: epTitle.Bounds.Y + epTitle.Bounds.H/2})
		settled(et)
		saveFrame(t, dir, "rows-state-show-hover-"+theme+".png", et.Image())
		ep.pl.Cue([]music.Track{ep.shows["show"].episodes[2]})
		ep.pl.Hold(30 * time.Second)
		ep.playChanged()
		settled(et)
		saveFrame(t, dir, "rows-state-show-playing-"+theme+".png", et.Image())

		// Single-row narrow extreme fallback at 200%.
		extreme, tracks := trackRowsFrameApp("playlist", true, dark)
		extreme.playlists["pl"].Tracks = tracks[:1]
		xt := newTesterWith(t, extreme.view, 640, 420, ui.TesterOptions{Dark: dark})
		xt.SetPreferences(ui.Preferences{TextScale: 2})
		settled(xt)
		xt.Scroll(ui.Point{X: 500, Y: 250}, 0, 2000)
		settled(xt)
		xt.MoveTo(ui.Point{X: 5, Y: 5})
		settled(xt)
		saveFrame(t, dir, "rows-state-extreme-640-s2-"+theme+".png", xt.Image())

		// A thousand rows: bottom index 1005 and a 1000-minute duration.
		many, _ := trackRowsFrameApp("playlist", false, dark)
		longTracks := make([]music.Track, 1005)
		for i := range longTracks {
			longTracks[i] = music.Track{
				ID: fmt.Sprintf("many-%d", i+1), Source: "fake", Name: fmt.Sprintf("Track %04d", i+1),
				Duration: int64(180000 + i*100), Artists: []music.Artist{{ID: "artist-1", Name: "The Polar Lights"}},
				Album: music.Album{ID: "album-1", Name: "Polar Night"},
			}
		}
		longTracks[len(longTracks)-1].Duration = 60000000
		many.playlists["pl"].Tracks = longTracks
		mt := newTesterWith(t, many.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(mt)
		mt.Scroll(ui.Point{X: 850, Y: 400}, 0, 1000000)
		settled(mt)
		mt.MoveTo(ui.Point{X: 5, Y: 5})
		settled(mt)
		saveFrame(t, dir, "rows-state-high-index-1180-"+theme+".png", mt.Image())
	}
}
