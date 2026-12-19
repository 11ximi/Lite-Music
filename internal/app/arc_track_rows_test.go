package app

import (
	"fmt"
	"image"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func trackRowsFixtureTracks() []music.Track {
	return sourced(
		music.Track{
			ID: "row-1", Name: "Evening Song", Duration: 200000,
			Artists: []music.Artist{{ID: "artist-1", Name: "Northbound Ensemble"}},
			Album:   music.Album{ID: "album-1", Name: "Album One"},
		},
		music.Track{
			ID: "row-2", Name: "Morning Song", Duration: 225000,
			Artists: []music.Artist{{ID: "artist-2", Name: "Coastal Choir"}},
			Album:   music.Album{ID: "album-2", Name: "Album Two"},
		},
		music.Track{
			ID: "row-3", Name: "Rainy Song", Duration: 180000, Unavailable: true,
			Artists: []music.Artist{{ID: "artist-3", Name: "Distant Train"}},
			Album:   music.Album{ID: "album-3", Name: "Album Three"},
		},
	)
}

func trackRowsFixtureApp(page pageKind) (*app, []music.Track) {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	without(a, "isLiked")
	tracks := trackRowsFixtureTracks()
	a.route = route{page: page, src: "fake", id: "pl"}
	switch page {
	case pagePlaylist:
		a.playlists["pl"] = &music.Playlist{ID: "pl", Name: "Rows", Owner: "Alex", Tracks: tracks}
	case pageAlbum:
		a.route.id = "album-1"
		a.albums["album-1"] = &albumData{album: &music.AlbumPage{
			Album:  music.Album{ID: "album-1", Name: "Album One", Artists: []music.Artist{{ID: "artist-1", Name: "Northbound Ensemble"}}, Released: "2026-01-01"},
			Tracks: tracks,
		}}
	case pageArtist:
		a.route.id = "artist-1"
		a.artists["artist-1"] = &artistData{page: &music.ArtistPage{
			Artist: music.Artist{ID: "artist-1", Name: "Northbound Ensemble"},
			Tracks: tracks,
		}}
	case pageSearch:
		a.route = route{page: pageSearch, src: "fake", query: "Evening", kind: music.SearchTracks}
		a.searches[a.route] = &searchData{res: music.SearchResult{Tracks: tracks}, page: paged{loaded: true}}
	case pageLiked:
		a.likedList, a.likedPaged = tracks, paged{loaded: true}
	}
	return a, tracks
}

func trackRowBody(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, title)
	if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("track row %q missing: %+v found=%t", title, info, ok)
	}
	return info
}

func TestArcTrackRowsIndependentActionsAndKeyboard(t *testing.T) {
	a, _ := trackRowsFixtureApp(pagePlaylist)
	liked := make(chan string, 2)
	fake(a).like = func(id string, on bool) error {
		if on {
			liked <- id
		}
		return nil
	}
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	play := trackRowBody(t, tt, "Evening Song")
	if !play.Focusable || play.Disabled {
		t.Fatalf("track action not focusable: %+v", play)
	}
	for _, want := range []struct {
		role ui.AccessRole
		name string
	}{
		{ui.RoleLink, "Northbound Ensemble"},
		{ui.RoleLink, "Album One"},
		{ui.RoleButton, "Like Evening Song"},
	} {
		info, ok := tt.AccessByRole(want.role, want.name)
		if !ok || !info.Focusable || info.Bounds.W <= 0 {
			t.Fatalf("independent action %q role %v missing: %+v found=%t", want.name, want.role, info, ok)
		}
	}
	likeInfo, _ := tt.AccessByRole(ui.RoleButton, "Like Evening Song")
	idle := tt.Image()
	if err := tt.Focus("Evening Song"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Evening Song") {
		t.Fatal("track row did not take focus")
	}
	steps := []string{"Northbound Ensemble", "Album One", "Like Evening Song", "Morning Song"}
	for _, want := range steps {
		tt.Key(0, ui.KeyTab)
		if !tt.Focused(want) {
			t.Fatalf("Tab did not reach %q", want)
		}
		if want == "Like Evening Song" {
			settled(tt)
			if changedPixels(idle, tt.Image(), likeInfo.Bounds) < 12 {
				t.Fatal("focused like button stayed invisible")
			}
		}
	}
	for _, want := range []string{"Like Evening Song", "Album One", "Northbound Ensemble", "Evening Song"} {
		tt.Key(ui.Shift, ui.KeyTab)
		if !tt.Focused(want) {
			t.Fatalf("Shift+Tab did not return to %q", want)
		}
	}
	// Enter and Space each play once from their own row.
	tt.Focus("Evening Song")
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if cur := a.pl.Current(); cur == nil || cur.ID != "row-1" || a.route.page != pagePlaylist {
		t.Fatalf("Enter did not play row one in place: cur=%+v route=%+v", cur, a.route)
	}
	gen := a.pl.QueueGeneration()
	if err := tt.Focus("Evening Song"); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		tt.Key(0, ui.KeyTab)
		if tt.Focused("Morning Song") {
			break
		}
	}
	if !tt.Focused("Morning Song") {
		t.Fatal("keyboard focus did not reach the next row")
	}
	tt.Key(0, ui.KeySpace)
	settled(tt)
	if cur := a.pl.Current(); cur == nil || cur.ID != "row-2" || a.pl.QueueGeneration() != gen+1 {
		t.Fatalf("Space did not play row two once: cur=%+v gen=%d/%d", cur, a.pl.QueueGeneration(), gen)
	}
	a.playChanged()
	settled(tt)
	row, _ := tt.AccessByRole(ui.RoleButton, "Morning Song")
	if !row.Selected {
		t.Fatalf("current track is not exposed as selected: %+v", row)
	}
	// Like only toggles the like state and leaves the queue alone.
	queue := append([]music.Track(nil), a.pl.Queue()...)
	tt.Focus("Like Morning Song")
	tt.Key(0, ui.KeyEnter)
	if id := wait(t, liked, "row like callback"); id != "row-2" {
		t.Fatalf("liked %q", id)
	}
	settled(tt)
	if !a.liked["row-2"] || !reflect.DeepEqual(queue, a.pl.Queue()) {
		t.Fatalf("like changed playback: liked=%v queue=%v", a.liked["row-2"], a.pl.Queue())
	}
	// Artist and album links navigate without touching the queue.
	// Use a fresh page to check each exact link target without ambiguous row state.
	fresh, _ := trackRowsFixtureApp(pagePlaylist)
	freshTT := newTester(t, fresh.view, 1180, 780)
	settled(freshTT)
	queue = append([]music.Track(nil), fresh.pl.Queue()...)
	freshTT.Focus("Evening Song")
	freshTT.Key(0, ui.KeyTab)
	if !freshTT.Focused("Northbound Ensemble") {
		t.Fatal("Tab did not focus the artist link")
	}
	freshTT.Key(0, ui.KeyEnter)
	settled(freshTT)
	if fresh.route.page != pageArtist || fresh.route.id != "artist-1" || !reflect.DeepEqual(queue, fresh.pl.Queue()) {
		t.Fatalf("artist link route=%+v queue=%v", fresh.route, fresh.pl.Queue())
	}
	fresh2, _ := trackRowsFixtureApp(pagePlaylist)
	freshTT2 := newTester(t, fresh2.view, 1180, 780)
	settled(freshTT2)
	queue = append([]music.Track(nil), fresh2.pl.Queue()...)
	freshTT2.Focus("Evening Song")
	freshTT2.Key(0, ui.KeyTab)
	freshTT2.Key(0, ui.KeyTab)
	if !freshTT2.Focused("Album One") {
		t.Fatal("Tab did not focus the album link")
	}
	freshTT2.Key(0, ui.KeySpace)
	settled(freshTT2)
	if fresh2.route.page != pageAlbum || fresh2.route.id != "album-1" || !reflect.DeepEqual(queue, fresh2.pl.Queue()) {
		t.Fatalf("album link route=%+v queue=%v", fresh2.route, fresh2.pl.Queue())
	}
}

func TestArcTrackRowsPointerContextAndVisualHover(t *testing.T) {
	a, _ := trackRowsFixtureApp(pagePlaylist)
	liked := make(chan string, 2)
	fake(a).like = func(id string, on bool) error {
		if on {
			liked <- id
		}
		return nil
	}
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	title, ok := tt.AccessByRole(ui.RoleText, "Evening Song")
	if !ok {
		t.Fatal("title text missing")
	}
	before := a.pl.QueueGeneration()
	tt.ClickAt(title.Bounds.Center())
	settled(tt)
	if cur := a.pl.Current(); cur == nil || cur.ID != "row-1" || a.pl.QueueGeneration() != before+1 {
		t.Fatalf("clicking title did not play once: cur=%+v gen=%d/%d", cur, a.pl.QueueGeneration(), before)
	}
	// Hover reveals the like heart; pressing the heart only toggles like.
	queue := append([]music.Track(nil), a.pl.Queue()...)
	like, _ := tt.AccessByRole(ui.RoleButton, "Like Morning Song")
	likeBefore := tt.Image()
	// Pointer over the row title region of row two.
	focusLike := like.Bounds.Center()
	tt.MoveTo(ui.Point{X: focusLike.X, Y: focusLike.Y})
	settled(tt)
	if changedPixels(likeBefore, tt.Image(), like.Bounds) < 12 {
		t.Fatal("row hover did not reveal like heart")
	}
	tt.ClickAt(like.Bounds.Center())
	if id := wait(t, liked, "like via heart"); id != "row-2" {
		t.Fatalf("liked %q", id)
	}
	settled(tt)
	if !a.liked["row-2"] || a.pl.Current().ID != "row-1" || !reflect.DeepEqual(queue, a.pl.Queue()) {
		t.Fatalf("heart click propagated to playback: liked=%v cur=%+v", a.liked["row-2"], a.pl.Current())
	}
	// Right-click title, link, like and unavailable rows each opens the same single row menu.
	for _, point := range []ui.Point{
		title.Bounds.Center(),
		mustAccess(t, tt, ui.RoleLink, "Album One").Bounds.Center(),
		like.Bounds.Center(),
		mustAccess(t, tt, ui.RoleButton, "Rainy Song").Bounds.Center(),
	} {
		tt.RightClickAt(point)
		menu := tt.Menu()
		if countMenuItem(menu, "Copy Title") != 1 {
			t.Fatalf("row context menu at %v: %q", point, menu)
		}
		tt.CloseMenu()
	}
}

func mustAccess(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing %v %q", role, name)
	}
	return info
}

func accessInRect(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string, area ui.Rect) ui.AccessInfo {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Role == role && info.Name == name && info.Bounds.X >= area.X-1 && info.Bounds.X+info.Bounds.W <= area.X+area.W+1 &&
			info.Bounds.Y >= area.Y-1 && info.Bounds.Y+info.Bounds.H <= area.Y+area.H+1 {
			return info
		}
	}
	t.Fatalf("missing %v %q inside %+v", role, name, area)
	return ui.AccessInfo{}
}

func TestArcTrackRowsUnavailableAndEpisodeReasons(t *testing.T) {
	a, _ := trackRowsFixtureApp(pagePlaylist)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	reason := T("This song isn't available")
	blocked := trackRowBody(t, tt, "Rainy Song")
	if !blocked.Disabled || blocked.Description != reason {
		t.Fatalf("unavailable row semantics: %+v", blocked)
	}
	reasonRect, ok := tt.Find(reason)
	if !ok || reasonRect.W <= 0 || reasonRect.Y < blocked.Bounds.Y || reasonRect.Y+reasonRect.H > blocked.Bounds.Y+blocked.Bounds.H {
		t.Fatalf("reason not inside row: %+v row=%+v found=%t", reasonRect, blocked.Bounds, ok)
	}
	if !rectShowsColor(tt.Image(), reasonRect, a.pal.accent, 90) {
		t.Fatal("unavailable reason does not use the accent color")
	}
	if _, ok := tt.AccessByRole(ui.RoleLink, "Distant Train"); ok {
		t.Fatal("unavailable track still exposes an artist link in its subtitle")
	}
	if _, ok := tt.AccessByRole(ui.RoleLink, "Album Three"); !ok {
		t.Fatal("unavailable track lost its independent album link")
	}
	tt.ClickAt(mustAccess(t, tt, ui.RoleText, "Rainy Song").Bounds.Center())
	settled(tt)
	if a.pl.Current() != nil || len(a.pl.Queue()) != 0 {
		t.Fatalf("unavailable row played: cur=%+v queue=%v", a.pl.Current(), a.pl.Queue())
	}
	tt.RightClickAt(blocked.Bounds.Center())
	if menu := tt.Menu(); countMenuItem(menu, "Copy Title") != 1 {
		t.Fatalf("unavailable menu: %q", menu)
	}
	tt.CloseMenu()

	epApp := newTestApp()
	epP := &music.Show{ID: "show", Name: "Night Harbor", Publisher: "Host"}
	epApp.shows["show"] = &showData{
		show: epP,
		episodes: []music.Track{
			{ID: "ep-1", Name: "Episode One", ShowID: "show", Duration: 600000, Published: "2026-10-01", Unavailable: true},
			{ID: "ep-2", Name: "Episode Two", ShowID: "show", Duration: 700000, Published: "2026-10-02"},
		},
		page: paged{loaded: true},
	}
	epApp.route = route{page: pageShow, src: "fake", id: "show"}
	et := newTester(t, epApp.view, 1180, 780)
	settled(et)
	epReason := T("This episode isn't available")
	epBlocked := trackRowBody(t, et, "Episode One")
	if !epBlocked.Disabled || epBlocked.Description != epReason {
		t.Fatalf("unavailable episode semantics: %+v", epBlocked)
	}
	epReasonRect, ok := et.Find(epReason)
	if !ok || !rectShowsColor(et.Image(), epReasonRect, epApp.pal.accent, 90) {
		t.Fatalf("episode reason missing or not accent: %+v found=%t", epReasonRect, ok)
	}
	if _, ok := et.Find("2026-10-01"); ok {
		t.Fatal("unavailable episode still shows its published date instead of reason")
	}
	et.ClickAt(epBlocked.Bounds.Center())
	settled(et)
	if epApp.pl.Current() != nil || len(epApp.pl.Queue()) != 0 {
		t.Fatalf("unavailable episode played: %+v", epApp.pl.Current())
	}
	et.Focus("Episode Two")
	et.Key(0, ui.KeyEnter)
	settled(et)
	if cur := epApp.pl.Current(); cur == nil || cur.ID != "ep-2" {
		t.Fatalf("available episode did not play: %+v", cur)
	}
}

func countMenuItem(menu []string, name string) int {
	n := 0
	for _, item := range menu {
		if item == name {
			n++
		}
	}
	return n
}

func rectShowsColor(img *image.RGBA, r ui.Rect, want style.Color, tolerance int) bool {
	for y := max(0, int(r.Y)); y < int(r.Y+r.H); y++ {
		for x := max(0, int(r.X)); x < int(r.X+r.W); x++ {
			p := img.RGBAAt(x, y)
			if int(absDiff(p.R, want.R))+int(absDiff(p.G, want.G))+int(absDiff(p.B, want.B)) <= tolerance {
				return true
			}
		}
	}
	return false
}

// Keep the geometry assertions readable without exposing internal styling to tests.
func assertNear(t *testing.T, what string, got, want, tolerance float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > float64(tolerance) {
		t.Fatalf("%s=%g want %g (±%g)", what, got, want, tolerance)
	}
}

func TestArcTrackRowGeometryAndTextScale(t *testing.T) {
	type geometryCase struct {
		width  float32
		height float32
		scale  float32
		album  bool
		cover  bool
		page   pageKind
	}
	cases := []geometryCase{
		{1180, 780, 1, true, true, pagePlaylist},
		{880, 580, 1, false, true, pagePlaylist},
		{1180, 780, 1.25, true, true, pagePlaylist},
		{880, 580, 1.5, false, true, pagePlaylist},
		{1180, 780, 2, true, true, pagePlaylist},
		{880, 580, 2, false, true, pagePlaylist},
		{1180, 780, 1, false, false, pageAlbum},
		{1180, 780, 2, false, false, pageAlbum},
		{640, 420, 2, false, false, pagePlaylist},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s-%g-s%g", pageName(tc.page), tc.width, tc.scale), func(t *testing.T) {
			a, tracks := trackRowsFixtureApp(tc.page)
			if tc.width == 640 {
				a.playlists["pl"].Tracks = tracks[:1]
			}
			tt := newTester(t, a.view, tc.width, tc.height)
			tt.SetPreferences(ui.Preferences{TextScale: tc.scale})
			settled(tt)
			if tc.width == 640 {
				tt.Scroll(ui.Point{X: 500, Y: 250}, 0, 2000)
				settled(tt)
			}
			titleName := "Evening Song"
			row := trackRowBody(t, tt, titleName)
			wantH := max(trackRowMinHeight, 2*trackRowPadY+trackRowLineGap+trackRowTitleSize*tc.scale*trackRowTitleLead+trackRowSubSize*tc.scale*trackRowSubLead)
			assertNear(t, "row height", row.Bounds.H, wantH, 0.7)
			title := mustAccess(t, tt, ui.RoleText, titleName)
			duration := mustAccess(t, tt, ui.RoleText, "3:20")
			assertNear(t, "duration slot", duration.Bounds.W, trackRowDurationW*tc.scale, 0.8)
			assertNear(t, "duration right", duration.Bounds.X+duration.Bounds.W, row.Bounds.X+row.Bounds.W-trackRowPadX, 1.5)
			wantTitleX := row.Bounds.X + trackRowPadX + trackRowIndexWidth*tc.scale + trackRowGap
			if tc.cover {
				wantTitleX += trackRowCover + trackRowGap
			}
			assertNear(t, "title x", title.Bounds.X, wantTitleX, 1.5)
			artist := accessInRect(t, tt, ui.RoleLink, "Northbound Ensemble", row.Bounds)
			if title.Bounds.Y+title.Bounds.H > artist.Bounds.Y+1 {
				t.Fatalf("title overlaps subtitle: title=%+v artist=%+v", title.Bounds, artist.Bounds)
			}
			album, hasAlbum := tt.AccessByRole(ui.RoleLink, "Album One")
			if hasAlbum != tc.album {
				t.Fatalf("album column present=%t want %t: %+v", hasAlbum, tc.album, album)
			}
			innerW := row.Bounds.W - 2*trackRowPadX
			children := 4 // number, title, heart, duration
			fixed := trackRowIndexWidth*tc.scale + trackRowHeart + trackRowDurationW*tc.scale
			if tc.cover {
				children++
				fixed += trackRowCover
			}
			if tc.album {
				children++ // album shares the remaining flex with the title
			}
			gaps := float32(children-1) * trackRowGap
			remaining := innerW - fixed - gaps
			titleWantW := remaining
			if tc.album {
				titleWantW = remaining * 3 / 5
			}
			assertNear(t, "title width", title.Bounds.W, titleWantW, 2)
			if tc.album {
				assertNear(t, "album column x", album.Bounds.X, title.Bounds.X+title.Bounds.W+trackRowGap, 1.5)
			}
			like := mustAccess(t, tt, ui.RoleButton, "Like "+titleName)
			wantHeartCenter := duration.Bounds.X - trackRowGap - trackRowHeart/2
			assertNear(t, "heart center", like.Bounds.X+like.Bounds.W/2, wantHeartCenter, 2)
			if title.Bounds.Y < row.Bounds.Y || title.Bounds.Y+title.Bounds.H > row.Bounds.Y+row.Bounds.H ||
				artist.Bounds.Y+artist.Bounds.H > row.Bounds.Y+row.Bounds.H {
				t.Fatalf("row text outside bounds: title=%+v artist=%+v row=%+v", title.Bounds, artist.Bounds, row.Bounds)
			}
		})
	}
}

func pageName(p pageKind) string {
	switch p {
	case pageAlbum:
		return "album"
	case pageArtist:
		return "artist"
	case pageSearch:
		return "search"
	case pageLiked:
		return "liked"
	default:
		return "playlist"
	}
}

func TestArcTrackRowLongTextAndScrollableBounds(t *testing.T) {
	a, tracks := trackRowsFixtureApp(pagePlaylist)
	long := "在雨停后的站台听见远处的列车NoSpacesABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	tracks[0].Name = long
	tracks[0].Artists[0].Name = long + " · 北行乐团"
	tracks[0].Album.Name = long + " · 专辑"
	tracks[0].Album.ImageURL = "cover://long"
	tracks[0].Duration = 60000000
	a.playlists["pl"].Tracks = tracks
	tt := newTester(t, a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	row := trackRowBody(t, tt, long)
	title := mustAccess(t, tt, ui.RoleText, long)
	dur := mustAccess(t, tt, ui.RoleText, "1000:00")
	if title.Bounds.Y < row.Bounds.Y || title.Bounds.Y+title.Bounds.H > row.Bounds.Y+row.Bounds.H || title.Bounds.X+title.Bounds.W > row.Bounds.X+row.Bounds.W {
		t.Fatalf("long title outside row: title=%+v row=%+v", title.Bounds, row.Bounds)
	}
	assertNear(t, "long duration slot", dur.Bounds.W, trackRowDurationW*2, 0.8)
	if dur.Bounds.X+dur.Bounds.W > row.Bounds.X+row.Bounds.W {
		t.Fatalf("long duration outside row: %+v row=%+v", dur.Bounds, row.Bounds)
	}
}

func TestArcTrackRowSkeletonUsesSharedMetrics(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		a := newTestApp()
		a.pal = paletteFor(ui.LightTheme())
		view := func() {
			theme := ui.LightTheme()
			applyTheme(theme, a.pal)
			ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.bg)).Children(func() {
				ui.Column().Key("probe").Style(style.Padding(24), style.Width(style.Fill)).Children(func() {
					ui.DynamicOn(func() float32 { return ui.Current().Preferences().TextScale }, func(_ float32) {
						s := a.pageShimmer()
						for i := 0; i < 3; i++ {
							a.trackSkeletonRow(s, i, true, pagePlaylist)
						}
						ui.Column().Children(func() {
							ui.DynamicOn(func() episodeRowMetrics { return episodeRowMetricsFor(ui.Current()) }, func(k episodeRowMetrics) {
								for i := 0; i < 2; i++ {
									a.episodeSkeletonRow(s, i, k)
								}
							})
						})
					})
				})
			})
		}
		tt := newTester(t, view, 1180, 900)
		tt.SetPreferences(ui.Preferences{TextScale: scale, ReduceMotion: true})
		settled(tt)
		wantTrackH := max(trackRowMinHeight, 2*trackRowPadY+trackRowLineGap+trackRowTitleSize*scale*trackRowTitleLead+trackRowSubSize*scale*trackRowSubLead)
		titleColX := int(24 + trackRowPadX + trackRowIndexWidth*scale + trackRowGap + trackRowCover + trackRowGap)
		titleX := titleColX + 8
		bottom := 24 + int(3*wantTrackH) + 2
		trackRuns := scanSkeletonRuns(tt.Image(), titleX, 24, bottom, a.pal.bg)
		if len(trackRuns) != 6 {
			t.Fatalf("scale=%g: want 6 track skeleton runs, got %+v", scale, trackRuns)
		}
		if pitch := float32(trackRuns[2].top - trackRuns[0].top); math.Abs(float64(pitch-wantTrackH)) > 1.5 {
			t.Fatalf("scale=%g track skeleton pitch=%g want=%g runs=%+v", scale, pitch, wantTrackH, trackRuns)
		}
		first := trackRuns[0]
		wantTitleInk := trackRowTitleSize * scale * 0.78
		if h := float32(first.bottom - first.top + 1); math.Abs(float64(h-wantTitleInk)) > 1.5 {
			t.Fatalf("scale=%g title skeleton bar height=%g want=%g runs=%+v", scale, h, wantTitleInk, trackRuns)
		}
		if math.Abs(float64(first.left-titleColX)) > 2 {
			t.Fatalf("scale=%g title skeleton left=%d want=%d", scale, first.left, titleColX)
		}
		wantEpisodeH := max(episodeRowMinHeight, 2*trackRowPadY+trackRowLineGap+episodeRowTitleSize*scale*episodeRowTitleLead+episodeRowSubSize*scale*episodeRowSubLead)
		epColX := int(24 + trackRowPadX + episodeRowCover + trackRowGap)
		epX := epColX + 8
		epTop := 24 + 3*int(math.Ceil(float64(wantTrackH)))
		epRuns := scanSkeletonRuns(tt.Image(), epX, epTop, epTop+2*int(math.Ceil(float64(wantEpisodeH)))+2, a.pal.bg)
		if len(epRuns) != 4 {
			t.Fatalf("scale=%g: want 4 episode skeleton runs, got %+v", scale, epRuns)
		}
		if pitch := float32(epRuns[2].top - epRuns[0].top); math.Abs(float64(pitch-wantEpisodeH)) > 1.5 {
			t.Fatalf("scale=%g episode skeleton pitch=%g want=%g runs=%+v", scale, pitch, wantEpisodeH, epRuns)
		}
		if math.Abs(float64(epRuns[0].left-epColX)) > 2 {
			t.Fatalf("scale=%g episode title skeleton left=%d want=%d", scale, epRuns[0].left, epColX)
		}
		if h := float32(epRuns[0].bottom - epRuns[0].top + 1); math.Abs(float64(h-episodeRowTitleSize*scale*0.78)) > 1.5 {
			t.Fatalf("scale=%g episode title skeleton height=%g runs=%+v", scale, h, epRuns)
		}
	}
}

type skeletonRun struct{ top, bottom, left int }

func scanSkeletonRuns(img *image.RGBA, x, top, bottom int, bg style.Color) []skeletonRun {
	var runs []skeletonRun
	in := false
	for y := top; y < bottom; y++ {
		p := img.RGBAAt(x, y)
		on := int(absDiff(p.R, bg.R))+int(absDiff(p.G, bg.G))+int(absDiff(p.B, bg.B)) > 8
		if on && !in {
			runs = append(runs, skeletonRun{top: y, bottom: y, left: x})
			in = true
		} else if on && in {
			runs[len(runs)-1].bottom = y
		} else if !on && in {
			in = false
		}
	}
	for i := range runs {
		y := (runs[i].top + runs[i].bottom) / 2
		left := x
		for xx := x - 1; xx >= 0; xx-- {
			q := img.RGBAAt(xx, y)
			if int(absDiff(q.R, bg.R))+int(absDiff(q.G, bg.G))+int(absDiff(q.B, bg.B)) <= 8 {
				break
			}
			left = xx
		}
		runs[i].left = left
	}
	return runs
}

func TestArcTrackRowsIdleFrames(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		a, _ := trackRowsFixtureApp(pagePlaylist)
		tt := newTester(t, a.view, 1180, 780)
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
		settled(tt)
		title := mustAccess(t, tt, ui.RoleText, "Evening Song")
		tt.MoveTo(title.Bounds.Center())
		settled(tt)
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Fatalf("hovering a static row requested animation frames reduce=%t", reduce)
		}
		if err := tt.Focus("Evening Song"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Fatalf("focusing a static row requested animation frames reduce=%t", reduce)
		}
	}
}

func TestArcEpisodeSkeletonClipsPlayerBarAndStaysIdle(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	a.shows["show"] = &showData{page: paged{loading: true}}
	a.route = route{page: pageShow, src: "fake", id: "show"}
	view := func() {
		theme := ui.LightTheme()
		applyTheme(theme, a.pal)
		ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.bg)).Children(func() {
			a.episodeSkeleton(a.pageShimmer())
		})
	}
	tt := newTester(t, view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	img := tt.Image()
	// listSurface 为底部播放栏预留 84 DIP，骨架的裁切边界不能越过该区域。
	start := 580 - playerBarHeight
	for y := start; y < 580; y++ {
		for x := 0; x < 880; x++ {
			p := img.RGBAAt(x, y)
			if p.R != a.pal.bg.R || p.G != a.pal.bg.G || p.B != a.pal.bg.B {
				t.Fatalf("episode skeleton crossed the player reserve at (%d,%d): got=%v want=%v", x, y, p, a.pal.bg)
			}
		}
	}
	tt.Advance(time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Fatal("reduced-motion episode skeleton requested frames")
	}
}

func TestArcEpisodeRowGeometryAndTextScale(t *testing.T) {
	for _, width := range []float32{880, 1180} {
		for _, scale := range []float32{1, 1.5, 2} {
			t.Run(fmt.Sprintf("%g-s%g", width, scale), func(t *testing.T) {
				a := newTestApp()
				show := &music.Show{ID: "show", Name: "Night Harbor", Publisher: "Host"}
				a.shows["show"] = &showData{
					show: show,
					episodes: []music.Track{
						{ID: "ep-1", Name: "在雨停后的站台听见远处的列车 · Distant Trains After the Rain", ShowID: "show", Duration: 600000, Published: "2026-10-01"},
						{ID: "ep-2", Name: "Episode Two", ShowID: "show", Duration: 700000},
					},
					page: paged{loaded: true},
				}
				a.route = route{page: pageShow, src: "fake", id: "show"}
				tt := newTester(t, a.view, width, 780)
				tt.SetPreferences(ui.Preferences{TextScale: scale})
				settled(tt)
				row := trackRowBody(t, tt, "Episode Two")
				wantH := max(episodeRowMinHeight, 2*trackRowPadY+trackRowLineGap+episodeRowTitleSize*scale*episodeRowTitleLead+episodeRowSubSize*scale*episodeRowSubLead)
				assertNear(t, "episode height", row.Bounds.H, wantH, 0.8)
				title := mustAccess(t, tt, ui.RoleText, "Episode Two")
				assertNear(t, "episode title x", title.Bounds.X, row.Bounds.X+trackRowPadX+episodeRowCover+trackRowGap, 1.5)
				inner := row.Bounds.W - 2*trackRowPadX
				wantTitleW := inner - episodeRowCover - episodePlaySlot - trackRowDurationW*scale - 3*trackRowGap
				assertNear(t, "episode title width", title.Bounds.W, wantTitleW, 2)
				duration := mustAccess(t, tt, ui.RoleText, "11:40")
				assertNear(t, "episode duration width", duration.Bounds.W, trackRowDurationW*scale, 0.8)
				assertNear(t, "episode duration right", duration.Bounds.X+duration.Bounds.W, row.Bounds.X+row.Bounds.W-trackRowPadX, 1.5)
				first := trackRowBody(t, tt, "在雨停后的站台听见远处的列车 · Distant Trains After the Rain")
				firstTitle := mustAccess(t, tt, ui.RoleText, "在雨停后的站台听见远处的列车 · Distant Trains After the Rain")
				published := mustAccess(t, tt, ui.RoleText, "2026-10-01")
				if firstTitle.Bounds.Y+firstTitle.Bounds.H > published.Bounds.Y+1 || published.Bounds.Y+published.Bounds.H > first.Bounds.Y+first.Bounds.H {
					t.Fatalf("episode title/date overlap or overflow: title=%+v date=%+v row=%+v", firstTitle.Bounds, published.Bounds, first.Bounds)
				}
			})
		}
	}
}
