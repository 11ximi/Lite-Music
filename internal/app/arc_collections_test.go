package app

import (
	"errors"
	"fmt"
	"image/color"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

func collectionAlbums(n int) []music.Album {
	out := make([]music.Album, n)
	for i := range out {
		out[i] = music.Album{ID: fmt.Sprintf("col-%04d", i), Name: fmt.Sprintf("Collection %04d", i), Artists: []music.Artist{{ID: "artist", Name: "Artist"}}, Released: "2026-01-01"}
	}
	return out
}

func collectionSearchApp(kind music.SearchKind, n int) *app {
	a := newTestApp()
	r := route{page: pageSearch, src: "fake", query: "MyGO", kind: kind}
	res := music.SearchResult{}
	for i := range n {
		name := fmt.Sprintf("Collection %04d", i)
		switch kind {
		case music.SearchArtists:
			res.Artists = append(res.Artists, music.Artist{ID: fmt.Sprintf("col-%04d", i), Name: name})
		case music.SearchAlbums:
			res.Albums = append(res.Albums, music.Album{ID: fmt.Sprintf("col-%04d", i), Name: name, Artists: []music.Artist{{Name: "Artist"}}, Released: "2026"})
		case music.SearchPlaylists:
			res.Playlists = append(res.Playlists, music.Playlist{ID: fmt.Sprintf("col-%04d", i), Name: name, TrackCount: 10, Owner: "Owner"})
		case music.SearchShows:
			res.Shows = append(res.Shows, music.Show{ID: fmt.Sprintf("col-%04d", i), Name: name, Publisher: "Publisher", EpisodeCount: 12, Description: "Show description"})
		}
	}
	a.searches[r] = &searchData{res: res, page: paged{loaded: true}}
	a.route = r
	return a
}

func collectionApp(scene string, n int) *app {
	a := newTestApp()
	switch scene {
	case "search-artists":
		a = collectionSearchApp(music.SearchArtists, n)
	case "search-albums":
		a = collectionSearchApp(music.SearchAlbums, n)
	case "search-playlists":
		a = collectionSearchApp(music.SearchPlaylists, n)
	case "search-shows":
		a = collectionSearchApp(music.SearchShows, n)
	case "saved-albums":
		a.savedAlbums, a.savedAlbumsPaged = collectionAlbums(n), paged{loaded: true}
		a.route = route{page: pageSavedAlbums, src: "fake"}
	case "purchased-albums":
		a.account = &music.Account{ID: "1"}
		a.purchasedAlbums, a.purchasedAlbumsPaged = collectionAlbums(n), paged{loaded: true}
		a.route = route{page: pagePurchasedAlbums, src: "fake"}
	case "artist-albums":
		albums := collectionAlbums(n)
		a.artists["artist"] = &artistData{
			page: &music.ArtistPage{Artist: music.Artist{ID: "artist", Name: "Artist"}, Tracks: []music.Track{song("t", "Track")}, Albums: albums},
			tab:  artistAlbums,
		}
		a.route = route{page: pageArtist, src: "fake", id: "artist"}
	case "podcasts":
		shows := make([]music.Show, n)
		for i := range shows {
			shows[i] = music.Show{ID: fmt.Sprintf("col-%04d", i), Name: fmt.Sprintf("Collection %04d", i), Publisher: "Publisher", EpisodeCount: 8}
		}
		a.subscribed, a.subscribedOnce = shows, true
		a.route = route{page: pageShows, src: "fake"}
	case "radio":
		stations := make([]music.Station, n)
		for i := range stations {
			stations[i] = music.Station{ID: fmt.Sprintf("col-%04d", i), Name: fmt.Sprintf("Collection %04d", i), Description: "Station description"}
		}
		a.account = &music.Account{ID: "1"}
		a.stations, a.stationsOnce = stations, true
		a.route = route{page: pageStations, src: "fake"}
	}
	a.pl.Cue([]music.Track{song("keep", "Keep Playing")})
	return a
}

func collectionCases() []struct {
	name string
	grid bool
	min  float32
} {
	return []struct {
		name string
		grid bool
		min  float32
	}{
		{"search-artists", true, 132},
		{"search-albums", true, 156},
		{"search-playlists", true, 156},
		{"search-shows", false, 0},
		{"saved-albums", true, 156},
		{"purchased-albums", true, 156},
		{"artist-albums", true, 156},
		{"podcasts", true, 150},
		{"radio", true, 156},
	}
}

func collectionCardRect(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("missing collection card %q: %+v found=%t", name, info.Bounds, ok)
	}
	return info.Bounds
}

func TestArcCollectionsGeometryAndVirtualization(t *testing.T) {
	for _, scene := range collectionCases() {
		for _, width := range []float32{1180, 880} {
			t.Run(fmt.Sprintf("%s-%g", scene.name, width), func(t *testing.T) {
				const count = 1000
				a := collectionApp(scene.name, count)
				queue := append([]music.Track(nil), a.pl.Queue()...)
				height := float32(780)
				pad := float32(pagePad)
				if width < 1000 {
					height, pad = 580, 16
				}
				tt := newTester(t, a.view, width, height)
				settled(tt)
				if _, ok := tt.Find("Locate Current Song"); ok {
					t.Fatal("collection page exposed locate")
				}
				panel, _ := tt.Find("Music Library")
				left := mainContentLeft() + shellBorder + pad
				first := collectionCardRect(t, tt, "Collection 0000")
				if math.Abs(float64(first.X-left)) > 1.5 {
					t.Fatalf("first card left=%g want %g panel=%+v", first.X, left, panel)
				}
				seen := 0
				for _, text := range tt.Texts() {
					if strings.HasPrefix(text, "Collection ") {
						seen++
					}
				}
				if seen == 0 || seen > 110 {
					t.Fatalf("built %d collection labels in view", seen)
				}
				if _, ok := tt.Find("Collection 0999"); ok {
					t.Fatal("far collection item was built before scrolling")
				}
				point := ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}
				for range 80 {
					last, ok := tt.Find("Collection 0999")
					if ok && last.W > 0 && last.H > 0 && last.Y >= panel.Y+shellInset && last.Y+last.H <= panel.Y+panel.H-playerBarHeight-32+1 {
						break
					}
					tt.Scroll(point, 0, 12000)
					settled(tt)
				}
				last := collectionCardRect(t, tt, "Collection 0999")
				panel, _ = tt.Find("Music Library")
				if last.Y+last.H > panel.Y+panel.H-playerBarHeight-32+1 {
					t.Fatalf("last card crosses bottom reserve: %+v panel=%+v", last, panel)
				}
				beforeFocus := tt.Image()
				if err := tt.Focus("Collection 0999"); err != nil {
					t.Fatal(err)
				}
				if changedPixels(beforeFocus, tt.Image(), last) < 20 {
					t.Fatalf("last collection card has no visible focus: %+v", last)
				}
				if !reflect.DeepEqual(a.pl.Queue(), queue) || a.pl.Current() == nil || a.pl.Current().ID != "keep" {
					t.Fatal("scrolling or focusing collection changed playback")
				}
				if err := tt.Click("Collection 0999"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if scene.name == "radio" {
					if a.route.page != pageStations || a.radioStarting != radioName("fake", &a.stations[999]) {
						t.Fatalf("last station click changed route=%+v starting=%q", a.route, a.radioStarting)
					}
				} else {
					want := pageAlbum
					switch scene.name {
					case "search-artists":
						want = pageArtist
					case "search-playlists":
						want = pagePlaylist
					case "search-shows", "podcasts":
						want = pageShow
					}
					if a.route.page != want || a.route.id != "col-0999" {
						t.Fatalf("last item opened %+v want %v col-0999", a.route, want)
					}
				}
				if !reflect.DeepEqual(a.pl.Queue(), queue) || a.pl.Current() == nil || a.pl.Current().ID != "keep" {
					t.Fatal("clicking last collection item replaced queue")
				}
			})
		}
	}
}

func TestArcCollectionsSearchAlignment(t *testing.T) {
	for _, kind := range []music.SearchKind{music.SearchArtists, music.SearchAlbums, music.SearchPlaylists, music.SearchShows} {
		for _, width := range []float32{1180, 880} {
			t.Run(fmt.Sprintf("%v-%g", kind, width), func(t *testing.T) {
				a := collectionSearchApp(kind, 3)
				tt := newTester(t, a.view, width, 700)
				settled(tt)
				pad := float32(pagePad)
				if width < 1000 {
					pad = 16
				}
				left := mainContentLeft() + shellBorder + pad
				heading, ok := tt.Find("“MyGO”")
				if !ok || math.Abs(float64(heading.X-left)) > 1.5 {
					t.Fatalf("heading x=%g want %g found=%t", heading.X, left, ok)
				}
				first := collectionCardRect(t, tt, "Collection 0000")
				if math.Abs(float64(first.X-left)) > 1.5 {
					t.Fatalf("first card x=%g want %g", first.X, left)
				}
			})
		}
	}
	// 歌手专辑页的网格也采用同一左边距。
	for _, width := range []float32{1180, 880} {
		a := collectionApp("artist-albums", 3)
		tt := newTester(t, a.view, width, 700)
		settled(tt)
		pad := float32(pagePad)
		if width < 1000 {
			pad = 16
		}
		first := collectionCardRect(t, tt, "Collection 0000")
		if math.Abs(float64(first.X-(mainContentLeft()+shellBorder+pad))) > 1.5 {
			t.Fatalf("artist album first x=%g width=%g", first.X, width)
		}
	}
}

func TestArcCollectionsGridGapAndPartialRow(t *testing.T) {
	for _, width := range []float32{1180, 880} {
		t.Run(fmt.Sprintf("grid-%g", width), func(t *testing.T) {
			a := collectionSearchApp(music.SearchAlbums, 7)
			tt := newTester(t, a.view, width, 900)
			settled(tt)
			first := collectionCardRect(t, tt, "Collection 0000")
			lastInRow := first
			nextRow := first
			for i := 1; i < 6; i++ {
				r := collectionCardRect(t, tt, fmt.Sprintf("Collection %04d", i))
				if math.Abs(float64(r.Y-first.Y)) <= 1 {
					if r.X > lastInRow.X {
						lastInRow = r
					}
				} else if nextRow.X == first.X && nextRow.Y == first.Y {
					nextRow = r
				}
			}
			if math.Abs(float64(lastInRow.W-first.W)) > 1 {
				t.Fatalf("columns have different widths: %+v vs %+v", first, lastInRow)
			}
			if gap := nextRow.Y - (first.Y + first.H); math.Abs(float64(gap-float32(cardRowGap))) > 1 {
				t.Fatalf("grid row gap=%g want %g first=%+v next=%+v", gap, float32(cardRowGap), first, nextRow)
			}
			partialName := ""
			var partial ui.Rect
			for i := range 7 {
				r := collectionCardRect(t, tt, fmt.Sprintf("Collection %04d", i))
				if r.Y <= first.Y+1 {
					continue
				}
				if partialName == "" || r.Y > partial.Y+1 || math.Abs(float64(r.Y-partial.Y)) <= 1 && r.X < partial.X {
					partialName, partial = fmt.Sprintf("Collection %04d", i), r
				}
			}
			if partialName == "" || math.Abs(float64(partial.X-first.X)) > 1.5 {
				t.Fatalf("partial last row is not left aligned: %q %+v first=%+v", partialName, partial, first)
			}
			last := partial
			before := tt.Image()
			if err := tt.Focus(partialName); err != nil {
				t.Fatal(err)
			}
			if changedPixels(before, tt.Image(), last) < 20 {
				t.Fatal("partial last-row focus not visible")
			}
		})
		t.Run(fmt.Sprintf("show-rows-%g", width), func(t *testing.T) {
			a := collectionSearchApp(music.SearchShows, 4)
			tt := newTester(t, a.view, width, 700)
			settled(tt)
			first := collectionCardRect(t, tt, "Collection 0000")
			second := collectionCardRect(t, tt, "Collection 0001")
			if gap := second.Y - (first.Y + first.H); math.Abs(float64(gap)) > 1 {
				t.Fatalf("show rows added spacing: gap=%g first=%+v second=%+v", gap, first, second)
			}
			before := tt.Image()
			if err := tt.Focus("Collection 0001"); err != nil {
				t.Fatal(err)
			}
			if changedPixels(before, tt.Image(), second) < 20 {
				t.Fatal("show row focus not visible")
			}
		})
	}
}

func TestArcCollectionsPaginationStateAndToast(t *testing.T) {
	t.Run("footer outside viewport does not load and append keeps position", func(t *testing.T) {
		a := newTestApp()
		ch := posts(a)
		r := route{page: pageSearch, src: "fake", query: "paged", kind: music.SearchPlaylists}
		res := music.SearchResult{}
		for i := range 100 {
			res.Playlists = append(res.Playlists, music.Playlist{ID: fmt.Sprintf("p-%03d", i), Name: fmt.Sprintf("Paged %03d", i)})
		}
		a.searches[r] = &searchData{res: res, page: paged{loaded: true, more: true}}
		asked := make(chan int, 4)
		fake(a).search = func(_ string, _ music.SearchKind, offset int) (*music.SearchResult, error) {
			asked <- offset
			out := &music.SearchResult{}
			for i := 100; i < 106; i++ {
				out.Playlists = append(out.Playlists, music.Playlist{ID: fmt.Sprintf("p-%03d", i), Name: fmt.Sprintf("Paged %03d", i)})
			}
			return out, nil
		}
		a.route = r
		a.pl.Cue([]music.Track{song("keep", "Keep Playing")})
		queue := append([]music.Track(nil), a.pl.Queue()...)
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		select {
		case offset := <-asked:
			t.Fatalf("requested next page while footer outside viewport: %d", offset)
		default:
		}
		panel, _ := tt.Find("Music Library")
		point := ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}
		requested := false
		for range 40 {
			tt.Scroll(point, 0, 12000)
			settled(tt)
			select {
			case offset := <-asked:
				requested = true
				if offset != 100 {
					t.Fatalf("next page offset=%d", offset)
				}
			default:
				continue
			}
			break
		}
		if !requested {
			// 分页请求在后台 goroutine 中调用音源，等待调度后再断言。
			select {
			case offset := <-asked:
				if offset != 100 {
					t.Fatalf("next page offset=%d", offset)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("no pagination request was triggered after reaching footer: y=%g maxY=%g loading=%v err=%q", a.trackListScroll.Y(), a.trackListScroll.MaxY(), a.searches[r].page.loading, a.searches[r].page.err)
			}
		}
		// 加载中继续滚动/绘制也不会重入请求。
		for range 5 {
			tt.Advance(time.Second / 10)
			tt.Frame()
		}
		select {
		case offset := <-asked:
			t.Fatalf("requesting while loading duplicated offset=%d", offset)
		default:
		}
		// 记录追加前首个完全可见的卡片，交付结果后位置只允许极小的测量差。
		anchor := ""
		var before ui.Rect
		for i := 100; i >= 0; i-- {
			name := fmt.Sprintf("Paged %03d", i)
			if info, ok := tt.AccessByRole(ui.RoleButton, name); ok && info.Bounds.W > 0 && info.Bounds.Y >= panel.Y+shellInset+40 && info.Bounds.Y+info.Bounds.H <= panel.Y+panel.H-playerBarHeight {
				anchor, before = name, info.Bounds
				break
			}
		}
		if anchor == "" {
			t.Fatal("no fully visible anchor before append")
		}
		for i := 0; i < 3 && a.searches[r].page.loading; i++ {
			runPost(t, ch)
		}
		a.modelChanged()
		settled(tt)
		after := collectionCardRect(t, tt, anchor)
		if math.Abs(float64(after.Y-before.Y)) > 1.5 {
			t.Fatalf("append moved %q from y=%g to y=%g", anchor, before.Y, after.Y)
		}
		if tt.HasText("Loading…") {
			t.Fatalf("finished pagination kept loading label: loading=%v more=%v len=%d texts=%q", a.searches[r].page.loading, a.searches[r].page.more, len(a.searches[r].res.Playlists), tt.Texts())
		}
		if len(a.searches[r].res.Playlists) != 106 || a.searches[r].page.more {
			t.Fatalf("append result length=%d more=%v", len(a.searches[r].res.Playlists), a.searches[r].page.more)
		}
		if !reflect.DeepEqual(a.pl.Queue(), queue) {
			t.Fatal("pagination changed playback queue")
		}
	})

	t.Run("offscreen pagination error toasts once then retries in place", func(t *testing.T) {
		a := newTestApp()
		ch := posts(a)
		r := route{page: pageSearch, src: "fake", query: "fail", kind: music.SearchPlaylists}
		res := music.SearchResult{}
		for i := range 100 {
			res.Playlists = append(res.Playlists, music.Playlist{ID: fmt.Sprintf("p-%03d", i), Name: fmt.Sprintf("Paged %03d", i)})
		}
		a.searches[r] = &searchData{res: res, page: paged{loaded: true, more: true}}
		asked := make(chan int, 4)
		fake(a).search = func(_ string, _ music.SearchKind, offset int) (*music.SearchResult, error) {
			asked <- offset
			return nil, errors.New("offline")
		}
		a.route = r
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		panel, _ := tt.Find("Music Library")
		point := ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}
		for range 40 {
			tt.Scroll(point, 0, 12000)
			settled(tt)
			select {
			case <-asked:
				goto askedOnce
			default:
			}
		}
		// 分页请求在后台 goroutine 中调用音源，等待调度后再断言。
		select {
		case <-asked:
		case <-time.After(2 * time.Second):
			t.Fatalf("pagination request not triggered: y=%g maxY=%g loading=%v err=%q", a.trackListScroll.Y(), a.trackListScroll.MaxY(), a.searches[r].page.loading, a.searches[r].page.err)
		}
	askedOnce:
		// 请求在途时用户回到顶部，错误到达时 footer 已不在视口。
		for range 6 {
			tt.Scroll(point, 0, -100000)
			settled(tt)
		}
		for i := 0; i < 3 && a.searches[r].page.loading; i++ {
			runPost(t, ch)
		}
		a.modelChanged()
		settled(tt)
		errText := a.searches[r].page.err
		toastRect, toastShown := tt.Find(errText)
		if errText == "" || a.searches[r].page.notifiedErr != errText || !toastShown || toastRect.Y < panel.Y+panel.H/2 {
			t.Fatalf("offscreen pagination error toast=%+v shown=%t err=%q notified=%q texts=%q", toastRect, toastShown, errText, a.searches[r].page.notifiedErr, tt.Texts())
		}
		if len(a.searches[r].res.Playlists) != 100 {
			t.Fatal("pagination error removed loaded results")
		}
		// 回到页脚能就地看到强调色错误与重试，等待不会自动重试。
		for range 40 {
			tt.Scroll(point, 0, 12000)
			settled(tt)
			if tt.HasText(errText) {
				break
			}
		}
		if !tt.HasText(errText) {
			t.Fatalf("footer error missing: %q", tt.Texts())
		}
		if _, ok := tt.Find("Retry"); !ok {
			t.Fatal("pagination Retry missing")
		}
		for range 5 {
			tt.Advance(time.Second / 10)
			tt.Frame()
		}
		select {
		case offset := <-asked:
			t.Fatalf("failed pagination auto-retried offset=%d", offset)
		default:
		}
		if err := tt.Click("Retry"); err != nil {
			t.Fatal(err)
		}
		select {
		case offset := <-asked:
			if offset != 100 {
				t.Fatalf("Retry offset=%d want 100", offset)
			}
		case <-time.After(time.Second):
			t.Fatal("Retry did not request the failed offset")
		}
	})

	t.Run("visible footer error stays inline without toast", func(t *testing.T) {
		a := newTestApp()
		ch := posts(a)
		r := route{page: pageSearch, src: "fake", query: "short", kind: music.SearchPlaylists}
		a.searches[r] = &searchData{res: music.SearchResult{Playlists: []music.Playlist{{ID: "p1", Name: "Paged 001"}}}, page: paged{loaded: true, more: true}}
		asked := make(chan int, 4)
		fake(a).search = func(_ string, _ music.SearchKind, offset int) (*music.SearchResult, error) {
			asked <- offset
			return nil, errors.New("offline")
		}
		a.route = r
		tt := newTester(t, a.view, 1180, 900)
		settled(tt)
		wait(t, asked, "short page request")
		for i := 0; i < 3 && a.searches[r].page.loading; i++ {
			runPost(t, ch)
		}
		a.modelChanged()
		settled(tt)
		errText := a.searches[r].page.err
		if !tt.HasText(errText) || strings.Count(strings.Join(tt.Texts(), "|"), errText) != 1 {
			t.Fatalf("visible footer error not shown once: %q", tt.Texts())
		}
	})
}

func TestArcCollectionsResizeAndHistory(t *testing.T) {
	a := collectionApp("search-playlists", 1000)
	queue := append([]music.Track(nil), a.pl.Queue()...)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	panel, _ := tt.Find("Music Library")
	point := ui.Point{X: panel.X + panel.W*0.6, Y: panel.Y + panel.H*0.45}
	for range 10 {
		tt.Scroll(point, 0, 1100)
		tt.Frame()
	}
	settled(tt)
	if a.trackListScroll.Y() < 500 {
		t.Fatalf("scroll setup too small: %g", a.trackListScroll.Y())
	}
	panel, _ = tt.Find("Music Library")
	anchored := ""
	var anchorRect ui.Rect
	for i := range 1000 {
		name := fmt.Sprintf("Collection %04d", i)
		if r, ok := tt.Find(name); ok && r.W > 0 && r.Y+r.H > panel.Y+shellInset && r.Y < panel.Y+panel.H-playerBarHeight {
			if anchored == "" || r.Y < anchorRect.Y-1 || math.Abs(float64(r.Y-anchorRect.Y)) <= 1 && r.X < anchorRect.X {
				anchored, anchorRect = name, r
			}
		}
	}
	if anchored == "" {
		t.Fatal("no visible card anchor")
	}
	tt.Resize(880, 580)
	settled(tt)
	panel, _ = tt.Find("Music Library")
	rowPitch := anchorRect.H + cardRowGap + 2
	after, ok := tt.Find(anchored)
	if !ok || after.W <= 0 || after.Y+after.H <= panel.Y+shellInset || after.Y >= panel.Y+panel.H-playerBarHeight {
		t.Fatalf("resize lost %q: after=%+v panel=%+v", anchored, after, panel)
	}
	if math.Abs(float64(after.Y-anchorRect.Y)) > float64(rowPitch) {
		t.Fatalf("resize moved %q from y=%g to y=%g", anchored, anchorRect.Y, after.Y)
	}
	if !reflect.DeepEqual(a.pl.Queue(), queue) {
		t.Fatal("resize changed queue")
	}
	clickName := ""
	for i := range 1000 {
		name := fmt.Sprintf("Collection %04d", i)
		if r, ok := tt.Find(name); ok && r.W > 0 && r.Y >= panel.Y+shellInset && r.Y+r.H <= panel.Y+panel.H-playerBarHeight-20 {
			clickName = name
			break
		}
	}
	if clickName == "" {
		var found []string
		for i := range 1000 {
			name := fmt.Sprintf("Collection %04d", i)
			if r, ok := tt.Find(name); ok && r.W > 0 {
				found = append(found, fmt.Sprintf("%s:%+v", name, r))
				if len(found) >= 8 {
					break
				}
			}
		}
		t.Fatalf("no fully visible card after resize panel=%+v found=%v", panel, found)
	}
	clickRect, _ := tt.Find(clickName)
	if err := tt.Click(clickName); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.route.page != pagePlaylist {
		t.Fatalf("card click opened %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	settled(tt)
	if a.route.page != pageSearch {
		t.Fatalf("back went to %+v", a.route)
	}
	restored, ok := tt.Find(clickName)
	if !ok || restored.W <= 0 || math.Abs(float64(restored.Y-clickRect.Y)) > float64(rowPitch) {
		t.Fatalf("back lost %q: got=%+v wantY=%g", clickName, restored, clickRect.Y)
	}
}

// 同一列数下返回按可见卡片的实际位置断言，不依赖虚拟列表对未测量行的总高度估计。
func TestArcCollectionsHistoryKeepsCardPosition(t *testing.T) {
	a := collectionApp("search-albums", 1000)
	tt := newTester(t, a.view, 880, 780)
	settled(tt)
	tt.Scroll(ui.Point{X: 700, Y: 300}, 0, 2200)
	settled(tt)
	panel, _ := tt.Find("Music Library")
	name := ""
	var before ui.Rect
	for i := range 1000 {
		candidate := fmt.Sprintf("Collection %04d", i)
		if r, ok := tt.Find(candidate); ok && r.W > 0 && r.Y >= panel.Y+50 && r.Y+r.H <= panel.Y+panel.H-playerBarHeight {
			name, before = candidate, r
			break
		}
	}
	if name == "" {
		t.Fatal("no visible album for history navigation")
	}
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Key(0, ui.KeyBack)
	settled(tt)
	after, ok := tt.Find(name)
	if a.route.page != pageSearch || !ok || math.Abs(float64(after.Y-before.Y)) > 1.5 {
		t.Fatalf("history moved %q: route=%+v before=%+v after=%+v", name, a.route, before, after)
	}
}

func TestArcCollectionsEmptyAndArtistTabTop(t *testing.T) {
	emptyCases := []struct {
		name string
		make func() *app
		msg  string
	}{
		{"search", func() *app { return collectionSearchApp(music.SearchAlbums, 0) }, "Nothing found"},
		{"saved", func() *app {
			a := collectionApp("saved-albums", 0)
			a.savedAlbumsPaged = paged{loaded: true}
			return a
		}, "Albums you save will show here"},
		{"purchased", func() *app {
			a := collectionApp("purchased-albums", 0)
			a.purchasedAlbumsPaged = paged{loaded: true}
			return a
		}, "Albums you purchase on NetEase will show here"},
		{"artist", func() *app {
			a := collectionApp("artist-albums", 0)
			a.artists["artist"].page.Albums = nil
			a.artists["artist"].page.Tracks = nil
			a.artists["artist"].tab = artistAlbums
			return a
		}, "No albums"},
		{"podcasts", func() *app { return collectionApp("podcasts", 0) }, "Podcasts you subscribe to will show here"},
		{"radio", func() *app { return collectionApp("radio", 0) }, "No stations yet"},
	}
	for _, c := range emptyCases {
		t.Run(c.name, func(t *testing.T) {
			a := c.make()
			tt := newTester(t, a.view, 880, 580)
			settled(tt)
			r, ok := tt.Find(c.msg)
			if !ok || r.H == 0 {
				t.Fatalf("empty message missing %q in %q", c.msg, tt.Texts())
			}
			if r.Y > 330 {
				t.Fatalf("empty message left under a blank wall: %+v", r)
			}
		})
	}

	a := collectionApp("artist-albums", 1000)
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	panel, _ := tt.Find("Music Library")
	tt.Scroll(ui.Point{X: panel.X + panel.W/2, Y: panel.Y + panel.H*0.45}, 0, 90)
	settled(tt)
	if a.trackListScroll.Y() <= 10 {
		t.Fatalf("artist albums did not scroll: %g", a.trackListScroll.Y())
	}
	if err := tt.Click("Songs"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.artists["artist"].tab != artistSongs || math.Abs(float64(a.trackListScroll.Y())) > 1.5 {
		t.Fatalf("tab switch kept old offset: tab=%d y=%g", a.artists["artist"].tab, a.trackListScroll.Y())
	}
	tt.Scroll(ui.Point{X: panel.X + panel.W/2, Y: panel.Y + panel.H*0.45}, 0, 90)
	settled(tt)
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.artists["artist"].tab != artistAlbums || math.Abs(float64(a.trackListScroll.Y())) > 1.5 {
		t.Fatalf("second tab switch kept old offset: tab=%d y=%g", a.artists["artist"].tab, a.trackListScroll.Y())
	}
}

func TestArcCollectionsSkeletonGeometryAndBudget(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("saved-%v", dark), func(t *testing.T) {
			loading := collectionApp("saved-albums", 0)
			loading.savedAlbumsPaged = paged{loading: true}
			lt := newTesterWith(t, loading.view, 880, 900, ui.TesterOptions{Dark: dark})
			lt.SetPreferences(ui.Preferences{ReduceMotion: true})
			loading.modelChanged()
			settled(lt)
			loaded := collectionApp("saved-albums", 1)
			ft := newTesterWith(t, loaded.view, 880, 900, ui.TesterOptions{Dark: dark})
			ft.SetPreferences(ui.Preferences{ReduceMotion: true})
			loaded.modelChanged()
			settled(ft)
			card := collectionCardRect(t, ft, "Collection 0000")
			si, fi := lt.Image(), ft.Image()
			panel, _ := ft.Find("Music Library")
			skelColor := si.RGBAAt(int(card.X+card.W/2), int(card.Y+20))
			near := func(c color.RGBA) bool {
				return absDiff(c.R, skelColor.R) <= 3 && absDiff(c.G, skelColor.G) <= 3 && absDiff(c.B, skelColor.B) <= 3
			}
			x := int(card.X + card.W/2)
			deferY := -1
			for y := int(card.Y) - 10; y < int(card.Y+20); y++ {
				if near(si.RGBAAt(x, y)) {
					deferY = y
					break
				}
			}
			if deferY < 0 || math.Abs(float64(deferY-int(card.Y))) > 2 {
				t.Fatalf("skeleton top differs from loaded card: diff=%d card.Y=%g color=%v", deferY, card.Y, skelColor)
			}
			y := int(card.Y + card.H/2)
			deferX := -1
			for x := int(panel.X) + shellBorder; x < int(card.X+card.W/2); x++ {
				if near(si.RGBAAt(x, y)) {
					deferX = x
					break
				}
			}
			if deferX < 0 || math.Abs(float64(deferX-int(card.X))) > 2 {
				t.Fatalf("skeleton left differs from loaded card: diff=%d card.X=%g color=%v", deferX, card.X, skelColor)
			}
			start := int(panel.Y + panel.H - playerBarHeight)
			for yy := start; yy < int(panel.Y+panel.H)-2; yy++ {
				for xx := int(panel.X) + 20; xx < int(panel.X+panel.W)-20; xx++ {
					if si.RGBAAt(xx, yy) != fi.RGBAAt(xx, yy) {
						t.Fatalf("skeleton crossed player boundary at (%d,%d)", xx, yy)
					}
				}
			}
			// 减少动态效果下骨架静止，不请求帧。
			lt.Advance(2 * time.Second)
			lt.Frame()
			lt.Advance(time.Second)
			if lt.FrameRequested() {
				t.Fatal("static reduced-motion skeleton requests frames")
			}
		})
	}
	// 搜索非 track 的骨架列宽与实页首卡一致。
	loading := collectionApp("search-artists", 0)
	loading.searches[loading.route].page = paged{loading: true}
	lt := newTesterWith(t, loading.view, 880, 580, ui.TesterOptions{Dark: false})
	lt.SetPreferences(ui.Preferences{ReduceMotion: true})
	loading.modelChanged()
	settled(lt)
	loaded := collectionSearchApp(music.SearchArtists, 1)
	ft := newTester(t, loaded.view, 880, 580)
	settled(ft)
	card := collectionCardRect(t, ft, "Collection 0000")
	panel, _ := ft.Find("Music Library")
	si := lt.Image()
	// 歌手卡标题槽随文本缩放增高，圆形边界必须在封面自身的中线采样。
	y := int(card.Y + card.W/2)
	skelColor := si.RGBAAt(int(card.X+card.W/2), int(card.Y+20))
	diffX := -1
	for x := int(panel.X) + shellBorder; x < int(card.X+card.W/2); x++ {
		c := si.RGBAAt(x, y)
		if absDiff(c.R, skelColor.R) <= 3 && absDiff(c.G, skelColor.G) <= 3 && absDiff(c.B, skelColor.B) <= 3 {
			diffX = x
			break
		}
	}
	if diffX < 0 || math.Abs(float64(diffX-int(card.X))) > 2 {
		t.Fatalf("artist skeleton left differs: diff=%d card.X=%g color=%v", diffX, card.X, skelColor)
	}
}

func TestArcRadioBannerThemeControlsAndLimit(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("banner-%v", dark), func(t *testing.T) {
			a := collectionApp("radio", 3)
			a.stations[0].Description = "Late night music and long conversations by the sea"
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			settled(tt)
			info, ok := tt.AccessByRole(ui.RoleRegion, T("Radio"))
			if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
				t.Fatalf("radio banner region missing: %+v", info)
			}
			r := info.Bounds
			pixel := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H-5))
			want := a.pal.raised
			if absDiff(pixel.R, want.R) > 2 || absDiff(pixel.G, want.G) > 2 || absDiff(pixel.B, want.B) > 2 {
				t.Fatalf("radio banner surface=%v want raised=%v", pixel, want)
			}
			panel, _ := tt.Find("Music Library")
			if r.X < panel.X+shellBorder || r.X+r.W > panel.X+panel.W-shellBorder+1 {
				t.Fatalf("radio banner outside horizontal panel: card=%+v panel=%+v", r, panel)
			}
			for _, label := range []string{T("Hear something new"), "Late night music and long conversations by the sea"} {
				rr, ok := tt.Find(label)
				if !ok || rr.X < r.X || rr.X+rr.W > r.X+r.W+1 || rr.Y < r.Y || rr.Y+rr.H > r.Y+r.H+1 {
					t.Fatalf("banner text %q overflows: rect=%+v card=%+v found=%t", label, rr, r, ok)
				}
			}
			start, ok := tt.AccessByRole(ui.RoleButton, T("Start Listening"))
			if !ok || start.Bounds.X < r.X || start.Bounds.X+start.Bounds.W > r.X+r.W+1 || start.Bounds.Y+start.Bounds.H > r.Y+r.H+1 {
				t.Fatalf("start button overflows: %+v card=%+v found=%t", start.Bounds, r, ok)
			}
			// 少量电台在标题旁切换，不生成电台卡片网格。
			if _, ok := tt.Find("Stations"); ok {
				t.Fatal("<=4 station page shows Stations grid heading")
			}
			// 只读源不出现写入入口，点击开始不会发出写请求。
			reader := fake(a)
			writes := 0
			reader.like = func(string, bool) error { writes++; return nil }
			reader.create = func(string) (*music.Playlist, error) { writes++; return nil, nil }
			without(a, "like", "createPlaylist", "saveAlbum")
			tt2 := newTester(t, a.view, 880, 580)
			settled(tt2)
			if _, ok := tt2.Find("Like"); ok {
				t.Fatal("read-only radio exposed Like")
			}
			if err := tt2.Click("Start Listening"); err != nil {
				t.Fatal(err)
			}
			tt2.Frame()
			if a.radioStarting == "" || writes != 0 {
				t.Fatalf("start listening: starting=%q writes=%d", a.radioStarting, writes)
			}
		})
	}
	t.Run("playing controls", func(t *testing.T) {
		a := collectionApp("radio", 3)
		a.pl.Cue(sourced(song("1", "Radio Song", "Artist"), song("2", "Next Song", "Artist")))
		a.pl.AttachRadio(radioName("fake", &a.stations[0]), func(func([]music.Track)) {})
		a.pl.Hold(10 * time.Second)
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		if !tt.HasText("Radio Song") {
			t.Fatalf("playing banner missing track: %q", tt.Texts())
		}
		for _, label := range []string{T("Play/Pause"), T("Next"), T("Like")} {
			if _, ok := tt.AccessByRole(ui.RoleButton, label); !ok {
				t.Fatalf("playing banner missing %q", label)
			}
		}
		info, _ := tt.AccessByRole(ui.RoleRegion, T("Radio"))
		r := info.Bounds
		play, _ := tt.AccessByRole(ui.RoleButton, T("Play/Pause"))
		if play.Bounds.X < r.X || play.Bounds.Y+play.Bounds.H > r.Y+r.H+1 {
			t.Fatalf("play control outside banner: %+v banner=%+v", play.Bounds, r)
		}
	})
	t.Run("many stations", func(t *testing.T) {
		a := collectionApp("radio", 5)
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		if !tt.HasText("Stations") {
			t.Fatalf("many stations page missing Stations heading: %q", tt.Texts())
		}
		if _, ok := tt.Find("Collection 0004"); !ok {
			t.Fatal("fifth station card missing")
		}
	})
}

func TestArcCollectionsFrameBudget(t *testing.T) {
	for _, scene := range collectionCases() {
		a := collectionApp(scene.name, 50)
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		tt.Advance(2 * time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Errorf("%s asks for frames while idle", scene.name)
		}
	}
}
