package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func decorateLongCollection(a *app, scene string) {
	longA := "傍晚沿着海岸线慢慢走回家 · Evening Walk Along the Coast"
	longB := "在雨停后的站台听见远处的列车 · Distant Trains After the Rain"
	if a.route.page == pageSearch {
		d := a.searches[a.route]
		res := &d.res
		switch a.route.kind {
		case music.SearchArtists:
			for i := 0; i < min(3, len(res.Artists)); i++ {
				res.Artists[i].Name = []string{longA, longB}[i%2]
			}
		case music.SearchAlbums:
			for i := 0; i < min(3, len(res.Albums)); i++ {
				res.Albums[i].Name = []string{longA, longB}[i%2]
				res.Albums[i].Artists = []music.Artist{{Name: "The Northbound Ensemble · 北行乐团"}}
			}
		case music.SearchPlaylists:
			for i := 0; i < min(3, len(res.Playlists)); i++ {
				res.Playlists[i].Name = []string{longA, longB}[i%2]
				res.Playlists[i].Owner = "The Northbound Collective · 北行合集"
			}
		case music.SearchShows:
			for i := 0; i < min(3, len(res.Shows)); i++ {
				res.Shows[i].Name = []string{longA, longB}[i%2]
				res.Shows[i].Publisher = "The Northbound Ensemble · 北行乐团"
				res.Shows[i].Description = "Late night conversations from the northern coast · 来自北海岸的深夜对谈"
			}
		}
		return
	}
	albums := func(list []music.Album) {
		for i := 0; i < min(3, len(list)); i++ {
			list[i].Name = []string{longA, longB}[i%2]
			list[i].Artists = []music.Artist{{Name: "The Northbound Ensemble · 北行乐团"}}
		}
	}
	switch scene {
	case "saved-albums":
		albums(a.savedAlbums)
	case "purchased-albums":
		albums(a.purchasedAlbums)
	case "artist-albums":
		albums(a.artists["artist"].page.Albums)
	case "podcasts":
		for i := 0; i < min(3, len(a.subscribed)); i++ {
			a.subscribed[i].Name = []string{longA, longB}[i%2]
			a.subscribed[i].Publisher = "The Northbound Ensemble · 北行乐团"
		}
	case "radio":
		for i := 0; i < min(3, len(a.stations)); i++ {
			a.stations[i].Name = []string{longA, longB}[i%2]
			a.stations[i].Description = "Late night music and long conversations by the sea · 海边深夜音乐与长谈"
		}
	}
}

func scrollCollectionToEnd(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	panel, _ := tt.Find("Music Library")
	point := ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}
	for range 80 {
		if r, ok := tt.Find(name); ok && r.W > 0 && r.Y+r.H <= panel.Y+panel.H-playerBarHeight {
			break
		}
		tt.Scroll(point, 0, 12000)
		settled(tt)
	}
}

func searchTracksFrameApp() *app {
	a := newTestApp()
	r := route{page: pageSearch, src: "fake", query: "MyGO", kind: music.SearchTracks}
	tracks := make([]music.Track, 80)
	for i := range tracks {
		name := fmt.Sprintf("Collection Track %03d", i)
		if i < 3 {
			name = []string{"傍晚沿着海岸线慢慢走回家 · Evening Walk Along the Coast", "在雨停后的站台听见远处的列车 · Distant Trains After the Rain", "Second Avenue and the Long Quiet Morning · 漫长安静的清晨"}[i]
		}
		tr := song(fmt.Sprintf("t-%03d", i), name, "The Northbound Ensemble · 北行乐团")
		tr.Source = "fake"
		tracks[i] = tr
	}
	a.searches[r] = &searchData{res: music.SearchResult{Tracks: tracks}, page: paged{loaded: true}}
	a.route = r
	return a
}

func radioFrameApp(state string, stations int) *app {
	a := collectionApp("radio", stations)
	a.pl.Cue(sourced(song("1", "Evening Radio Song", "Artist One"), song("2", "Next Track Song", "Artist Two")))
	a.pl.AttachRadio(radioName("fake", &a.stations[0]), func(func([]music.Track)) {})
	switch state {
	case "playing":
		a.pl.Hold(42 * time.Second)
	case "buffering":
		a.pl.Buffer()
	case "error":
		a.pl.Fail("This song isn't available")
	}
	return a
}

func TestArcCollectionsFrames(t *testing.T) {
	dir := framesDir(t)
	kinds := []struct {
		name string
		kind music.SearchKind
	}{
		{"artists", music.SearchArtists},
		{"albums", music.SearchAlbums},
		{"playlists", music.SearchPlaylists},
		{"shows", music.SearchShows},
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, k := range kinds {
			scene := "search-" + k.name
			// 长结果与焦点：浅色覆盖所有类型与宽度，深色保留各类型代表图。
			for _, width := range []float32{1180, 880} {
				if dark && width == 880 && k.name != "albums" {
					continue
				}
				a := collectionApp(scene, 1000)
				decorateLongCollection(a, scene)
				tt := newTesterWith(t, a.view, width, map[bool]float32{true: 780, false: 580}[width == 1180], ui.TesterOptions{Dark: dark})
				settled(tt)
				saveFrame(t, dir, fmt.Sprintf("col-search-%s-long-top-%g-%s.png", k.name, width, theme), tt.Image())
				if width == 1180 {
					panel, _ := tt.Find("Music Library")
					tt.Scroll(ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}, 0, 4200)
					settled(tt)
					saveFrame(t, dir, fmt.Sprintf("col-search-%s-long-mid-%s.png", k.name, theme), tt.Image())
					scrollCollectionToEnd(t, tt, "Collection 0999")
					tt.Focus("Collection 0999")
					saveFrame(t, dir, fmt.Sprintf("col-search-%s-long-bottom-focus-%s.png", k.name, theme), tt.Image())
				}
			}
			if dark && k.name != "albums" {
				continue
			}
			// 加载、空、首载错误、分页错误与 Retry 焦点。
			for _, state := range []string{"loading", "empty", "error", "page-error"} {
				var a *app
				switch state {
				case "loading":
					a = collectionSearchApp(k.kind, 0)
					a.searches[a.route].page = paged{loading: true}
				case "empty":
					a = collectionSearchApp(k.kind, 0)
				case "error":
					a = collectionSearchApp(k.kind, 0)
					a.searches[a.route].page = paged{err: "The search failed: offline"}
				case "page-error":
					a = collectionSearchApp(k.kind, 2)
					a.searches[a.route].page = paged{loaded: true, more: true, err: "The search failed: offline"}
				}
				tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
				settled(tt)
				if state == "page-error" {
					tt.Focus("Retry")
				}
				saveFrame(t, dir, fmt.Sprintf("col-search-%s-%s-%s.png", k.name, state, theme), tt.Image())
			}
		}
		// 200% 长文本搜索网格。
		for _, kind := range []struct {
			name string
			k    music.SearchKind
		}{{"albums", music.SearchAlbums}, {"artists", music.SearchArtists}} {
			a := collectionSearchApp(kind.k, 12)
			decorateLongCollection(a, "search-"+kind.name)
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			tt.SetPreferences(ui.Preferences{TextScale: 2})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("col-search-%s-200-880-%s.png", kind.name, theme), tt.Image())
		}
		// 歌曲对齐对照。
		if !dark {
			a := searchTracksFrameApp()
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{})
			settled(tt)
			saveFrame(t, dir, "col-search-tracks-top-light.png", tt.Image())
		}

		// Saved Albums 全状态与长列表。
		for _, state := range []string{"long", "loading", "empty", "page-error"} {
			var a *app
			if state == "long" {
				a = collectionApp("saved-albums", 1000)
				decorateLongCollection(a, "saved-albums")
			} else {
				a = collectionApp("saved-albums", 0)
				if state == "loading" {
					a.savedAlbumsPaged = paged{loading: true}
				} else if state == "page-error" {
					a = collectionApp("saved-albums", 2)
					decorateLongCollection(a, "saved-albums")
					a.savedAlbumsPaged = paged{loaded: true, more: true, err: "Couldn't load your albums: offline"}
				}
			}
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			if state == "long" {
				saveFrame(t, dir, "col-saved-long-top-"+theme+".png", tt.Image())
				panel, _ := tt.Find("Music Library")
				tt.Scroll(ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}, 0, 4200)
				settled(tt)
				saveFrame(t, dir, "col-saved-long-mid-"+theme+".png", tt.Image())
				scrollCollectionToEnd(t, tt, "Collection 0999")
				tt.Focus("Collection 0999")
				saveFrame(t, dir, "col-saved-long-bottom-focus-"+theme+".png", tt.Image())
				continue
			}
			if state == "page-error" {
				tt.Focus("Retry")
			}
			saveFrame(t, dir, fmt.Sprintf("col-saved-%s-%s.png", state, theme), tt.Image())
		}

		// Purchased Albums：刷新骨架、错误、空与长列表。
		for _, state := range []string{"long", "skeleton", "empty", "error"} {
			var a *app
			if state == "long" {
				a = collectionApp("purchased-albums", 1000)
				decorateLongCollection(a, "purchased-albums")
			} else {
				a = collectionApp("purchased-albums", 0)
				switch state {
				case "skeleton":
					a.purchasedAlbumsPaged = paged{loading: true}
				case "empty":
					a.purchasedAlbumsPaged = paged{loaded: true}
				case "error":
					a.purchasedAlbumsPaged = paged{err: "Couldn't load your purchased albums: offline"}
				}
			}
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			if state == "long" {
				saveFrame(t, dir, "col-purchased-long-top-"+theme+".png", tt.Image())
				panel, _ := tt.Find("Music Library")
				tt.Scroll(ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}, 0, 4200)
				settled(tt)
				saveFrame(t, dir, "col-purchased-long-mid-"+theme+".png", tt.Image())
				continue
			}
			saveFrame(t, dir, fmt.Sprintf("col-purchased-%s-%s.png", state, theme), tt.Image())
		}

		// Artist Albums：长列表、焦点、空态、切 tab 后顶部与 200%。
		a := collectionApp("artist-albums", 1000)
		decorateLongCollection(a, "artist-albums")
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "col-artist-albums-top-"+theme+".png", tt.Image())
		panel, _ := tt.Find("Music Library")
		tt.Scroll(ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}, 0, 4200)
		settled(tt)
		saveFrame(t, dir, "col-artist-albums-mid-"+theme+".png", tt.Image())
		scrollCollectionToEnd(t, tt, "Collection 0999")
		tt.Focus("Collection 0999")
		saveFrame(t, dir, "col-artist-albums-bottom-focus-"+theme+".png", tt.Image())
		empty := collectionApp("artist-albums", 0)
		empty.artists["artist"].page.Albums, empty.artists["artist"].page.Tracks = nil, nil
		tt = newTesterWith(t, empty.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "col-artist-albums-empty-"+theme+".png", tt.Image())
		// 从 Songs 标签切回 Albums 后应位于顶部。
		switched := collectionApp("artist-albums", 1000)
		switched.artists["artist"].tab = artistSongs
		switched.artists["artist"].page.Tracks = sourced(song("1", "Track One"), song("2", "Track Two"))
		tt = newTesterWith(t, switched.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Click("Albums")
		settled(tt)
		saveFrame(t, dir, "col-artist-albums-tab-top-"+theme+".png", tt.Image())
		if !dark {
			a := collectionApp("artist-albums", 8)
			decorateLongCollection(a, "artist-albums")
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{})
			tt.SetPreferences(ui.Preferences{TextScale: 2})
			settled(tt)
			saveFrame(t, dir, "col-artist-albums-200-880-light.png", tt.Image())
		}

		// Podcasts：骨架、空、首载失败、长列表与 200%。
		for _, state := range []string{"long", "loading", "empty", "failure"} {
			var a *app
			if state == "long" {
				a = collectionApp("podcasts", 1000)
				decorateLongCollection(a, "podcasts")
			} else {
				a = collectionApp("podcasts", 0)
				switch state {
				case "loading":
					a.subscribedOnce, a.subscribedBusy, a.subscribed = false, true, nil
				case "failure":
					a.subscribedOnce, a.subscribedBusy, a.subscribedErr = false, false, "Couldn't load your podcasts: offline"
				}
			}
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			if state == "long" {
				saveFrame(t, dir, "col-podcasts-long-top-"+theme+".png", tt.Image())
				scrollCollectionToEnd(t, tt, "Collection 0999")
				tt.Focus("Collection 0999")
				saveFrame(t, dir, "col-podcasts-long-bottom-focus-"+theme+".png", tt.Image())
				continue
			}
			saveFrame(t, dir, fmt.Sprintf("col-podcasts-%s-%s.png", state, theme), tt.Image())
		}
		if !dark {
			a := collectionApp("podcasts", 6)
			decorateLongCollection(a, "podcasts")
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{})
			tt.SetPreferences(ui.Preferences{TextScale: 2})
			settled(tt)
			saveFrame(t, dir, "col-podcasts-200-880-light.png", tt.Image())
		}

		// Radio：少量、多台、长列表、焦点、空/骨架/失败、横幅状态与 200%。
		for _, n := range []int{3, 5, 1000} {
			a := collectionApp("radio", n)
			if n == 3 {
				a.stations[0].Description = "Late night music and long conversations by the sea · 海边深夜音乐与长谈"
			}
			if n == 1000 {
				decorateLongCollection(a, "radio")
			}
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			switch n {
			case 3:
				saveFrame(t, dir, "col-radio-few-"+theme+".png", tt.Image())
			case 5:
				saveFrame(t, dir, "col-radio-many-"+theme+".png", tt.Image())
			case 1000:
				saveFrame(t, dir, "col-radio-long-top-"+theme+".png", tt.Image())
				scrollCollectionToEnd(t, tt, "Collection 0999")
				tt.Focus("Collection 0999")
				saveFrame(t, dir, "col-radio-long-bottom-focus-"+theme+".png", tt.Image())
			}
		}
		for _, state := range []string{"paused", "playing", "buffering", "error"} {
			a := radioFrameApp(state, 3)
			a.stations[0].Description = "Late night music and long conversations by the sea · 海边深夜音乐与长谈"
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, "col-radio-"+state+"-"+theme+".png", tt.Image())
		}
		for _, state := range []string{"empty", "loading", "failure"} {
			a := collectionApp("radio", 0)
			switch state {
			case "loading":
				a.stationsOnce, a.stationsBusy, a.stations = false, true, nil
			case "failure":
				a.stationsOnce, a.stationsBusy, a.stationsErr = false, false, "Couldn't load the stations: offline"
			}
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, "col-radio-"+state+"-"+theme+".png", tt.Image())
		}
		if !dark {
			a := collectionApp("radio", 3)
			a.stations[0].Description = "Late night music and long conversations by the sea · 海边深夜音乐与长谈"
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{})
			tt.SetPreferences(ui.Preferences{TextScale: 2})
			settled(tt)
			saveFrame(t, dir, "col-radio-200-880-light.png", tt.Image())
			a2 := collectionApp("radio", 5)
			tt = newTesterWith(t, a2.view, 880, 580, ui.TesterOptions{})
			settled(tt)
			saveFrame(t, dir, "col-radio-many-880-light.png", tt.Image())
		} else {
			a := collectionApp("radio", 3)
			a.stations[0].Description = "Late night music and long conversations by the sea · 海边深夜音乐与长谈"
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: true})
			tt.SetPreferences(ui.Preferences{TextScale: 2})
			settled(tt)
			saveFrame(t, dir, "col-radio-200-880-dark.png", tt.Image())
		}
	}
}
