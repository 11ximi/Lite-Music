package app

import (
	"fmt"
	"image"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/qqmusic"
)

const (
	navLongLabel    = "A very long navigation label that must ellipsize · 很长很长的导航标题"
	navLongAccount  = "Alexandra Long Listener Name · 很长的账户名称"
	navLongPlaylist = "Evening Walks with a very long playlist name · 很长的歌单名称"
	navLongSaved    = "Saved Playlist with a very long title · 很长的收藏歌单名称"
)

func navTracks(n int) []music.Track {
	tracks := make([]music.Track, n)
	for i := range tracks {
		tracks[i] = song(fmt.Sprintf("nav-%d", i+1), fmt.Sprintf("Track %d", i+1), "The Polar Lights")
	}
	return tracks
}

func seedNavPlaylist(a *app, id, name string, n int) *music.Playlist {
	pl := &music.Playlist{ID: id, Name: name, Owner: "Alex", Tracks: navTracks(n)}
	a.library.playlists[id] = pl
	if a.library.plAt == nil {
		a.library.plAt = map[string]time.Time{}
	}
	a.library.plAt[id] = time.Now()
	return pl
}

func navigationTestApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: navLongAccount}
	other := newFakeSource("other")
	other.info.Name = "Another Music Source With A Long Name · 另一个音源"
	addFake(a, other)
	fake(a).info.Navigation = []music.NavItem{
		{Builtin: "home", Icon: "home"},
		{Title: navLongLabel, Page: "long", Icon: "chart"},
		{Builtin: "liked", Icon: "heart"},
	}
	seedNavPlaylist(a, "10", navLongPlaylist, 8)
	seedNavPlaylist(a, "11", "Fixed Liked Mix", 3)
	a.mine = []music.Playlist{
		{ID: "10", Name: navLongPlaylist, Mine: true, ImageURL: "cover:0"},
		{ID: "11", Name: "Fixed Liked Mix", Mine: true, Fixed: true},
	}
	a.saved = []music.Playlist{{ID: "20", Name: navLongSaved, Saved: true}}
	a.pl.Cue(a.playlists["10"].Tracks)
	return a
}

func nearScroll(got, want float32) bool {
	return math.Abs(float64(got-want)) <= 1.5
}

// 多音源切换器占满侧栏内宽，确认或取消后焦点回到触发器，选择当前源不改历史和滚动。
func TestArcNavSourceSwitcherGeometryAndFocus(t *testing.T) {
	a := navigationTestApp(t)
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	trigger, ok := tt.Find("Music Source")
	if !ok {
		t.Fatal("source switcher missing")
	}
	if math.Abs(float64(trigger.W-(sidebarWidth-24))) > 1 || math.Abs(float64(trigger.H-30)) > 0.5 {
		t.Fatalf("source switcher geometry: %+v, want width %d height 30", trigger, sidebarWidth-24)
	}
	base := tt.Image()
	if err := tt.Focus("Music Source"); err != nil {
		t.Fatal(err)
	}
	if changedPixels(base, tt.Image(), trigger) < 20 {
		t.Fatal("source switcher focus ring not visible")
	}
	scroll := ensureScroll(&a.pageScroll)
	scroll.ScrollTo(0, 40)
	settled(tt)
	beforeY, beforeHistory := a.pageScroll.Y(), len(a.history)

	if err := tt.Click("Music Source"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("fake") {
		t.Fatal("opening the switcher did not focus the chosen source")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, open := tt.Find("other"); open || a.library.id != "fake" || !tt.Focused("Music Source") {
		t.Fatalf("cancelling changed the source or lost focus: active=%q focused=%t", a.library.id, tt.Focused("Music Source"))
	}
	if len(a.history) != beforeHistory || !nearScroll(a.pageScroll.Y(), beforeY) {
		t.Fatal("cancelling the switcher changed history or scroll")
	}

	if err := tt.Click("Music Source"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("fake"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.history) != beforeHistory || !nearScroll(a.pageScroll.Y(), beforeY) || !tt.Focused("Music Source") {
		t.Fatal("choosing the current source changed history or scroll, or lost focus")
	}

	if err := tt.Click("Music Source"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.library.id != "other" || a.settings.Source != "other" || !tt.Focused("Music Source") {
		t.Fatalf("confirming a source did not switch or return focus: active=%q focused=%t", a.library.id, tt.Focused("Music Source"))
	}
	if a.route != (route{page: pageHome, src: "other"}) || len(a.history) != beforeHistory+1 {
		t.Fatalf("source switch context: route=%+v history=%d", a.route, len(a.history))
	}
}

// 导航、歌单、账号与折叠按钮都有可见键盘焦点；Tab 只移动焦点，Enter 才执行。
func TestArcNavKeyboardFocusAndDisclosure(t *testing.T) {
	a := navigationTestApp(t)
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	if _, ok := tt.AccessByRole(ui.RoleNavigation, T("Navigation")); !ok {
		t.Fatal("sidebar is not exposed as navigation")
	}
	base := tt.Image()
	if err := tt.Focus("Home"); err != nil {
		t.Fatal(err)
	}
	info, ok := tt.AccessNamed("Home")
	if !ok || !info.Selected || !info.Focused {
		t.Fatalf("selected and focused navigation state: %+v found=%t", info, ok)
	}
	home, _ := tt.Find("Home")
	if changed := changedPixels(base, tt.Image(), home); changed < 20 {
		t.Fatalf("selected row focus ring not visible: %d pixels changed", changed)
	}
	routeBefore := a.route
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if a.route != routeBefore || tt.Focused("Home") {
		t.Fatal("Tab navigated or left focus on the same control")
	}

	tt.Focus("Home")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.route != (route{page: pageHome, src: "fake"}) {
		t.Fatalf("Enter on navigation opened %+v", a.route)
	}

	tt.Focus("My Playlists")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.mineCollapsed || !tt.Focused("My Playlists") {
		t.Fatalf("collapsing My Playlists lost keyboard focus: collapsed=%t focused=%t", a.mineCollapsed, tt.Focused("My Playlists"))
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.mineCollapsed || !tt.Focused("My Playlists") {
		t.Fatal("expanding My Playlists lost keyboard focus")
	}

	newRect, ok := tt.Find("New Playlist")
	if !ok || newRect.W <= 0 {
		t.Fatal("New Playlist button missing")
	}
	beforeNew := tt.Image()
	if err := tt.Focus("New Playlist"); err != nil {
		t.Fatal(err)
	}
	if changedPixels(beforeNew, tt.Image(), newRect) < 20 {
		t.Fatal("New Playlist focus ring not visible")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.naming.open {
		t.Fatal("keyboard activation did not open the playlist dialog")
	}
	a.naming.open = false
	a.modelChanged()
	settled(tt)

	if err := tt.Focus(navLongPlaylist); err != nil {
		t.Fatal(err)
	}
	if info, ok := tt.AccessNamed(navLongPlaylist); !ok || info.Name != navLongPlaylist {
		t.Fatalf("playlist lacks full accessible name: %+v found=%t", info, ok)
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if a.route != (route{page: pagePlaylist, src: "fake", id: "10"}) {
		t.Fatalf("keyboard Enter on playlist opened %+v", a.route)
	}
	if info, ok := tt.AccessNamed(navLongPlaylist); !ok || !info.Selected {
		t.Fatalf("selected playlist row did not expose Selected: %+v found=%t", info, ok)
	}
	if err := tt.Focus("Home"); err != nil {
		t.Fatal(err)
	}
	unfocused := tt.Image()
	if err := tt.Focus(navLongPlaylist); err != nil {
		t.Fatal(err)
	}
	selectedPlaylist, _ := tt.Find(navLongPlaylist)
	if changedPixels(unfocused, tt.Image(), selectedPlaylist) < 20 {
		t.Fatal("selected playlist focus ring not visible")
	}

	unfocused = tt.Image()
	if err := tt.Focus(navLongAccount); err != nil {
		t.Fatal(err)
	}
	acct, _ := tt.Find(navLongAccount)
	if changedPixels(unfocused, tt.Image(), acct) < 20 {
		t.Fatal("account row focus ring not visible")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.accountOpen || !tt.Focused("Settings…") {
		t.Fatal("keyboard did not open the account menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.accountOpen {
		t.Fatal("Escape did not close the account menu")
	}
}

func changedPixels(a, b image.Image, area ui.Rect) int {
	changed := 0
	x0, y0 := max(0, int(area.X)-6), max(0, int(area.Y)-6)
	x1, y1 := min(a.Bounds().Dx(), int(area.X+area.W)+6), min(a.Bounds().Dy(), int(area.Y+area.H)+6)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if a.At(x, y) != b.At(x, y) {
				changed++
			}
		}
	}
	return changed
}

// 长名称单行省略且保留完整 Tooltip/无障碍描述，控件不超出侧栏。
func TestArcNavLongLabelsStayInsideSidebar(t *testing.T) {
	a := navigationTestApp(t)
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	for _, name := range []string{navLongLabel, navLongPlaylist, navLongSaved, navLongAccount} {
		r, ok := tt.Find(name)
		if !ok || r.W <= 0 || r.X < 0 || r.X+r.W > sidebarWidth+1 || r.H > 40 {
			t.Errorf("long label %q overflowed sidebar: %+v found=%t", name, r, ok)
		}
		info, ok := tt.AccessNamed(name)
		if !ok || info.Name != name {
			t.Errorf("long label %q lacks full accessible name: %+v found=%t", name, info, ok)
		}
	}
}

// 同一页面多次访问保留各自滚动位置，后退/前进恢复；新导航从顶部开始并清空前进历史。
func TestArcNavHistoryScrollAndNewNavigation(t *testing.T) {
	a := newTestApp()
	seedNavPlaylist(a, "A", "Long A", 90)
	seedNavPlaylist(a, "B", "Long B", 90)
	a.pl.Cue(navTracks(2))
	routeA := route{page: pagePlaylist, src: "fake", id: "A"}
	routeB := route{page: pagePlaylist, src: "fake", id: "B"}
	tt := newTester(t, a.view, 880, 580)
	point := ui.Point{X: 650, Y: 350}

	a.open(routeA)
	settled(tt)
	tt.Scroll(point, 0, 420)
	settled(tt)
	yA := a.trackListScroll.Y()
	if yA < 150 {
		t.Fatalf("first visit did not scroll: %v", yA)
	}
	a.open(routeB)
	settled(tt)
	if y := a.trackListScroll.Y(); !nearScroll(y, 0) {
		t.Fatalf("new navigation did not start at top: %v", y)
	}
	tt.Scroll(point, 0, 210)
	settled(tt)
	yB := a.trackListScroll.Y()
	if yB < 100 || nearScroll(yA, yB) {
		t.Fatalf("second page scroll setup failed: A=%v B=%v", yA, yB)
	}
	a.open(routeA) // 同一路由的新访问，不复用上一次位置。
	settled(tt)
	if y := a.trackListScroll.Y(); !nearScroll(y, 0) {
		t.Fatalf("second visit to the same route did not start at top: %v", y)
	}
	tt.Scroll(point, 0, 90)
	settled(tt)
	yA2 := a.trackListScroll.Y()
	if nearScroll(yA2, yA) {
		t.Fatalf("independent visits share one scroll position: %v", yA2)
	}

	a.back()
	settled(tt)
	if a.route != routeB || !nearScroll(a.trackListScroll.Y(), yB) {
		t.Fatalf("back to B: route=%+v y=%v want %v", a.route, a.trackListScroll.Y(), yB)
	}
	a.back()
	settled(tt)
	if a.route != routeA || !nearScroll(a.trackListScroll.Y(), yA) {
		t.Fatalf("back to first A: route=%+v y=%v want %v", a.route, a.trackListScroll.Y(), yA)
	}
	a.goForward()
	settled(tt)
	if a.route != routeB || !nearScroll(a.trackListScroll.Y(), yB) {
		t.Fatalf("forward to B: route=%+v y=%v want %v", a.route, a.trackListScroll.Y(), yB)
	}
	a.goForward()
	settled(tt)
	if a.route != routeA || !nearScroll(a.trackListScroll.Y(), yA2) {
		t.Fatalf("forward to second A: route=%+v y=%v want %v", a.route, a.trackListScroll.Y(), yA2)
	}
	// 关闭播放页优先于后退，底层页面与历史保持不动。
	routeNow, yNow := a.route, a.trackListScroll.Y()
	histN, fwdN := len(a.history), len(a.forward)
	a.nowPlaying = true
	a.modelChanged()
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	settled(tt)
	if a.nowPlaying || a.route != routeNow || !nearScroll(a.trackListScroll.Y(), yNow) || len(a.history) != histN || len(a.forward) != fwdN {
		t.Fatal("closing Now Playing changed route, scroll or history")
	}
	a.back()
	settled(tt)
	a.open(routeA)
	settled(tt)
	if len(a.forward) != 0 || !nearScroll(a.trackListScroll.Y(), 0) {
		t.Fatalf("new navigation after back kept forward or old scroll: forward=%d y=%v", len(a.forward), a.trackListScroll.Y())
	}
}

// 异步加载期间保留历史位置，内容就绪后恢复并夹到有效范围；迟到响应不影响新页面。
func TestArcNavHistoryRestoreWaitsForContent(t *testing.T) {
	setup := func(t *testing.T, name string) (*app, route, route, *ui.Tester, float32) {
		t.Helper()
		a := newTestApp()
		a.library.started = true
		a.library.accountAsked = true
		seedNavPlaylist(a, name, "A", 90)
		seedNavPlaylist(a, "B", "B", 90)
		routeA := route{page: pagePlaylist, src: "fake", id: name}
		routeB := route{page: pagePlaylist, src: "fake", id: "B"}
		tt := newTester(t, a.view, 880, 580)
		settled(tt)
		a.open(routeA)
		settled(tt)
		tt.Scroll(ui.Point{X: 650, Y: 350}, 0, 900)
		settled(tt)
		yA := a.trackListScroll.Y()
		if yA < 200 {
			t.Fatalf("scroll setup failed: %v", yA)
		}
		a.open(routeB)
		settled(tt)
		return a, routeA, routeB, tt, yA
	}
	t.Run("waits for content", func(t *testing.T) {
		a, routeA, _, tt, yA := setup(t, "A1")
		pl := a.playlists["A1"]
		delete(a.playlists, "A1")
		a.loadingPl["A1"] = true
		a.back()
		tt.Frame()
		if !nearScroll(a.trackListScroll.Y(), yA) || a.route != routeA {
			t.Fatalf("history state lost during async load: route=%+v y=%v want %v", a.route, a.trackListScroll.Y(), yA)
		}
		a.playlists["A1"] = pl
		delete(a.loadingPl, "A1")
		a.modelChanged()
		settled(tt)
		if !nearScroll(a.trackListScroll.Y(), yA) {
			t.Fatalf("async content did not restore scroll: y=%v max=%v want %v", a.trackListScroll.Y(), a.trackListScroll.MaxY(), yA)
		}
	})
	t.Run("clamps shortened content", func(t *testing.T) {
		a, routeA, _, tt, yA := setup(t, "A2")
		a.playlists["A2"] = &music.Playlist{ID: "A2", Name: "Short", Tracks: navTracks(2)}
		a.back()
		settled(tt)
		shortMax := a.trackListScroll.MaxY()
		if a.route != routeA || a.trackListScroll.Y() > shortMax+0.5 || yA < 200 {
			t.Fatalf("shortened list restore not clamped: route=%+v y=%v max=%v old=%v", a.route, a.trackListScroll.Y(), shortMax, yA)
		}
	})
	t.Run("late content leaves new page alone", func(t *testing.T) {
		a, _, routeB, tt, _ := setup(t, "A3")
		pl := a.playlists["A3"]
		delete(a.playlists, "A3")
		a.loadingPl["A3"] = true
		a.back()
		tt.Frame()
		a.open(routeB)
		settled(tt)
		tt.Scroll(ui.Point{X: 650, Y: 350}, 0, 260)
		settled(tt)
		yB := a.trackListScroll.Y()
		a.playlists["A3"] = pl
		delete(a.loadingPl, "A3")
		a.modelChanged()
		settled(tt)
		if a.route != routeB || !nearScroll(a.trackListScroll.Y(), yB) {
			t.Fatalf("late content changed another page's scroll: route=%+v y=%v want %v", a.route, a.trackListScroll.Y(), yB)
		}
	})
}

// 切源保留库数据、只读能力、播放与队列；只读源不暴露创建/收藏写入入口且不调用写接口。
func TestArcNavSourceContextAndReadOnlyCapabilities(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	seedNavPlaylist(a, "10", "Evening Walks", 90)
	for i := range 18 {
		id := fmt.Sprintf("m%d", i)
		a.mine = append(a.mine, music.Playlist{ID: id, Name: fmt.Sprintf("My list %d", i), Mine: true})
	}
	a.mine = append(a.mine, music.Playlist{ID: "fixed", Name: "Fixed Mix", Mine: true, Fixed: true})
	a.saved = []music.Playlist{{ID: "s1", Name: "Saved list", Saved: true}}
	a.library.plAt["10"] = time.Now()
	a.library.accountAsked = true
	a.pl.Cue(navTracks(20))
	queueBefore := append([]music.Track(nil), a.pl.Queue()...)
	trackBefore := *a.pl.Current()

	reader := newFakeSource("reader")
	reader.info.Name = "Reader"
	for _, name := range []string{"signIn", "signOut", "account", "createPlaylist", "renamePlaylist", "deletePlaylist", "like", "saveAlbum", "addToPlaylist", "removeFromPlaylist", "movePlaylistTrack"} {
		delete(reader.caps, name)
	}
	writes := 0
	reader.like = func(string, bool) error { writes++; return nil }
	reader.create = func(string) (*music.Playlist, error) { writes++; return nil, nil }
	reader.rename = func(string, string) error { writes++; return nil }
	reader.remove = func(string) error { writes++; return nil }
	reader.addTo = func(string, []string) error { writes++; return nil }
	reader.removeFrom = func(string, []string) error { writes++; return nil }
	reader.move = func(string, int, int) error { writes++; return nil }
	reader.saveAlbum = func(string, bool) error { writes++; return nil }
	reader.info.Navigation = []music.NavItem{{Builtin: "home"}, {Builtin: "liked"}}
	readerLib := addFake(a, reader)
	readerLib.started = true
	readerLib.accountAsked = true
	readerLib.mine = []music.Playlist{{ID: "R1", Name: "Reader playlist", Mine: true}}
	readerTracks := navTracks(4)
	readerLib.playlists["R1"] = &music.Playlist{ID: "R1", Name: "Reader playlist", Mine: true, Tracks: readerTracks}

	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	routeA := route{page: pagePlaylist, src: "fake", id: "10"}
	a.open(routeA)
	settled(tt)
	tt.Scroll(ui.Point{X: 650, Y: 350}, 0, 620)
	settled(tt)
	pageY := a.trackListScroll.Y()
	if pageY < 200 {
		t.Fatalf("playlist did not scroll: %v", pageY)
	}
	tt.Scroll(ui.Point{X: 110, Y: 320}, 0, 200)
	settled(tt)
	navY := a.navScroll.Y()
	if navY < 50 {
		t.Fatalf("sidebar did not scroll: %v", navY)
	}
	// 同源切页保留侧栏位置，后退恢复页面及侧栏位置。
	a.open(route{page: pageLiked, src: "fake"})
	settled(tt)
	if !nearScroll(a.navScroll.Y(), navY) {
		t.Fatalf("same-source navigation reset sidebar scroll: %v want %v", a.navScroll.Y(), navY)
	}
	a.back()
	settled(tt)
	if a.route != routeA || !nearScroll(a.trackListScroll.Y(), pageY) || !nearScroll(a.navScroll.Y(), navY) {
		t.Fatalf("same-source back context: route=%+v page=%v/%v nav=%v/%v", a.route, a.trackListScroll.Y(), pageY, a.navScroll.Y(), navY)
	}

	chooseSource(t, tt, "Reader")
	settled(tt)
	if a.library != readerLib || a.route != (route{page: pageHome, src: "reader"}) {
		t.Fatalf("switch to reader: active=%q route=%+v", a.library.id, a.route)
	}
	if !nearScroll(a.navScroll.Y(), 0) {
		t.Fatalf("changing source did not reset sidebar scroll: %v", a.navScroll.Y())
	}
	if len(a.pl.Queue()) != len(queueBefore) || !reflect.DeepEqual(*a.pl.Current(), trackBefore) {
		t.Fatal("switching source changed playback or queue")
	}
	if _, ok := tt.Find("New Playlist"); ok {
		t.Fatal("read-only source exposes playlist creation")
	}
	if !tt.HasText("Reader playlist") {
		t.Fatal("read-only source cannot read its playlists")
	}
	if a.can("createPlaylist") || a.can("like") || a.can("saveAlbum") || a.library.canLike(&readerTracks[0]) {
		t.Fatal("read-only source acquired write capability")
	}
	a.newPlaylist(nil)
	if a.naming.open {
		t.Fatal("newPlaylist was not guarded by capability")
	}
	// 打开其歌单并尝试歌曲菜单，不应出现或调用写入入口。
	if err := tt.Click("Reader playlist"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.route != (route{page: pagePlaylist, src: "reader", id: "R1"}) {
		t.Fatalf("reader playlist did not open: %+v", a.route)
	}
	if err := tt.RightClick("Track 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Add to Playlist"); err == nil {
		t.Fatal("read-only source offered Add to Playlist")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if writes != 0 {
		t.Fatalf("read-only source write APIs called %d times", writes)
	}

	a.back()
	settled(tt)
	a.back()
	settled(tt)
	if a.library.id != "fake" || a.route != routeA {
		t.Fatalf("cross-source back did not restore source page: active=%q route=%+v", a.library.id, a.route)
	}
	if !nearScroll(a.trackListScroll.Y(), pageY) || !nearScroll(a.navScroll.Y(), 0) {
		t.Fatalf("cross-source back scroll: page=%v want %v nav=%v want 0", a.trackListScroll.Y(), pageY, a.navScroll.Y())
	}
	if a.account == nil || a.account.Name != "Alex" || len(a.mine) != 19 || len(a.saved) != 1 || a.editable("fixed") != nil {
		t.Fatal("switching sources changed saved data or fixed playlist permission")
	}
}

// QQ 音乐只读“喜欢”能力在侧栏顺序与切源后保持，不出现创建歌单或写入喜欢入口。
func TestArcNavQQSourceCapabilities(t *testing.T) {
	a := newTestApp()
	src := qqmusic.New(t.TempDir(), nil)
	defer src.Close()
	lib := addFake(a, src)
	lib.started = true
	lib.accountAsked = true
	tt := newTester(t, a.view, 880, 580)
	settled(tt)

	a.switchSource(lib.id)
	settled(tt)
	var labels []string
	for _, item := range a.sidebarItems() {
		labels = append(labels, item.label)
	}
	want := "Home,Liked Songs,Charts,New Releases,Playlists"
	if got := strings.Join(labels, ","); got != want {
		t.Fatalf("QQ sidebar order changed: %q want %q", got, want)
	}
	if a.can("like") || a.library.canLike(&music.Track{}) || a.can("createPlaylist") || a.can("saveAlbum") {
		t.Fatal("QQ side acquired write capabilities")
	}
	if _, ok := tt.Find("New Playlist"); ok {
		t.Fatal("QQ exposed playlist creation")
	}
	if !tt.HasText("Liked Songs") || !tt.HasText("New Releases") {
		t.Fatal("QQ navigation entries are incomplete")
	}
}

// 固定场景截图：宽/窄窗浅深主题、单/多音源、长文本、折叠、账号与键盘焦点。
func TestArcNavigationFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, size := range [][2]float32{{1180, 780}, {880, 580}} {
			a := navigationTestApp(t)
			a.route = route{page: pageHome, src: "fake"}
			tt := newTesterWith(t, a.view, size[0], size[1], ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("nav-%dx%d-%s.png", int(size[0]), int(size[1]), theme), tt.Image())
		}
		a := navigationTestApp(t)
		tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		if err := tt.Click("Music Source"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		saveFrame(t, dir, "nav-source-menu-880x580-"+theme+".png", tt.Image())
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		tt.Focus("Music Source")
		saveFrame(t, dir, "nav-focus-source-880x580-"+theme+".png", tt.Image())

		tt.Focus("Home")
		saveFrame(t, dir, "nav-focus-selected-880x580-"+theme+".png", tt.Image())
		tt.Focus(navLongPlaylist)
		saveFrame(t, dir, "nav-focus-playlist-880x580-"+theme+".png", tt.Image())
		tt.Focus(navLongAccount)
		saveFrame(t, dir, "nav-focus-account-880x580-"+theme+".png", tt.Image())

		a = navigationTestApp(t)
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Focus("New Playlist")
		saveFrame(t, dir, "nav-focus-new-playlist-880x580-"+theme+".png", tt.Image())

		a = navigationTestApp(t)
		a.route = route{page: pagePlaylist, src: "fake", id: "10"}
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "nav-selected-playlist-880x580-"+theme+".png", tt.Image())
		tt.Focus(navLongPlaylist)
		saveFrame(t, dir, "nav-focus-selected-playlist-880x580-"+theme+".png", tt.Image())

		a = navigationTestApp(t)
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Focus("My Playlists")
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		saveFrame(t, dir, "nav-collapsed-880x580-"+theme+".png", tt.Image())

		a = newTestApp()
		a.account = &music.Account{ID: "1", Name: "Alex"}
		a.mine = []music.Playlist{{ID: "10", Name: "Evening Walks", Mine: true}}
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "nav-single-source-880x580-"+theme+".png", tt.Image())
	}
	// 账号未登录状态用于检查底部账号区布局。
	a := navigationTestApp(t)
	a.account = nil
	a.library.accountAsked = true
	tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: false})
	settled(tt)
	if !tt.HasText(i18n.T("Sign in to fake")) {
		t.Fatal("signed-out account row is missing")
	}
	saveFrame(t, dir, "nav-signed-out-880x580-light.png", tt.Image())
}
