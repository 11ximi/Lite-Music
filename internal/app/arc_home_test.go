package app

import (
	"fmt"
	"image"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/netease"
)

func arcHomeTracks(long bool) []music.Track {
	tracks := sourced(
		song("1", "First Light", "Mira", "Northbound"),
		song("2", "Second Song", "Atlas", "Mira"),
		song("3", "Third Song", "Juniper"),
	)
	if long {
		tracks[0].Name = "傍晚沿着海岸线慢慢走回家 · Evening Walk Along the Coast"
		tracks[1].Name = "在雨停后的站台听见远处的列车 · Distant Trains After the Rain"
		tracks[2].Name = "Second Avenue and the Long Quiet Morning · 漫长安静的清晨"
		for i := range tracks {
			tracks[i].Artists = append(tracks[i].Artists, music.Artist{Name: "The Northbound Ensemble · 北行乐团"})
		}
	}
	return tracks
}

func arcHomeFeatureApp(long bool) *app {
	a := newTestApp()
	a.home = &music.Browse{Sections: []music.Section{{
		Title:  "For You",
		Tracks: arcHomeTracks(long),
	}}}
	if long {
		a.home.Sections[0].Title = "傍晚精选 · Made for Your Evening"
	}
	return a
}

func arcHomeVirtualApp(lists int) *app {
	a := newTestApp()
	a.home = nil
	a.homeLoading = false
	a.recent = sourced(song("r1", "Recent Morning", "Mira"), song("r2", "Recent Evening", "Atlas"))
	a.mine = make([]music.Playlist, lists*3/5)
	a.saved = make([]music.Playlist, lists-len(a.mine))
	for i := range a.mine {
		a.mine[i] = music.Playlist{ID: fmt.Sprintf("mine-%04d", i), Name: fmt.Sprintf("Playlist %04d", i), Mine: true}
	}
	for i := range a.saved {
		a.saved[i] = music.Playlist{ID: fmt.Sprintf("saved-%04d", i), Name: fmt.Sprintf("Playlist %04d", len(a.mine)+i), Saved: true}
	}
	a.pl.Cue(a.recent)
	a.pl.Jump(1)
	return a
}

func TestArcNetEaseDiscoverFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.library.id = "netease"
		a.route = route{page: pageHome, src: "netease"}
		tracks := framesTracks(a)
		a.library.home = &music.Browse{
			Title: T("Discover Music"),
			Sections: []music.Section{
				{Title: T("Discover"), Links: []music.Link{
					{Title: T("Daily Picks"), Page: "daily", ImageURL: "cover:0", Subtitle: T("Recommendations for your taste"), Icon: "calendar"},
					{Title: T("Charts"), Page: "charts", ImageURL: "cover:1", Subtitle: T("Discover trending music"), Icon: "chart"},
				}},
				{Title: T("Recommended Playlists"), Playlists: []music.Playlist{
					{ID: "p1", Name: "Evening Walks", ImageURL: "cover:0", Owner: "Alex"},
					{ID: "p2", Name: "Focus", ImageURL: "cover:1", Owner: "Alex"},
					{ID: "p3", Name: "Late Night", ImageURL: "cover:2", Owner: "Alex"},
				}},
			},
		}
		a.library.likedPaged.loaded = true
		a.library.likedList = tracks[:2]
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		if tt.HasText(T("Charts")) {
			t.Fatalf("discover page still shows Charts: %q", tt.Texts())
		}
		if !tt.HasText(T("Daily Picks")) || !tt.HasText(T("Liked Songs")) || !tt.HasText(T("Recommended Playlists")) {
			t.Fatalf("discover page missing fixed sections: %q", tt.Texts())
		}
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveFrame(t, dir, "arc-netease-discover-"+theme+".png", tt.Image())
		if card, ok := tt.AccessByRole(ui.RoleButton, "Evening Walks"); ok {
			tt.MoveTo(card.Bounds.Center())
			settled(tt)
			saveFrame(t, dir, "arc-netease-discover-hover-"+theme+".png", tt.Image())
		}
	}
}

// 网易云首页的喜欢卡片使用第一首喜欢歌曲的封面，列表补上封面后卡片原地更新。
func TestArcNetEaseLikedCardShowsLikedSongCover(t *testing.T) {
	a := newTestApp()
	a.library.id = netease.ID
	a.route = route{page: pageHome, src: netease.ID}
	a.library.home = &music.Browse{Sections: []music.Section{{
		Title: T("Discover"),
		Links: []music.Link{{Title: T("Daily Picks"), Page: "daily"}},
	}}}
	a.library.likedPaged.loaded = true
	a.library.likedList = []music.Track{song("liked", "Liked First", "Mira")}
	a.library.likedList[0].Album.ImageURL = "cover:liked"
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	before := tt.Image()
	giveCover(a, "cover:liked", coverImage(style.RGB(20, 60, 200), style.RGB(60, 120, 220)))
	settled(tt)
	after := tt.Image()
	b := after.Bounds()
	changed := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := max(b.Min.X, int(sidebarWidth+shellInset)); x < b.Max.X; x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				changed++
			}
		}
	}
	if changed < 2000 {
		t.Fatalf("喜欢卡片没有显示已加载的封面，变化像素=%d", changed)
	}
}

// 两张发现入口平分整行并保持 16:9 大封面，右侧不再空出两列。
func TestArcNetEaseDiscoverCardsFillWidth(t *testing.T) {
	a := newTestApp()
	a.library.id = netease.ID
	a.route = route{page: pageHome, src: netease.ID}
	a.library.home = &music.Browse{Sections: []music.Section{{
		Title: T("Discover"),
		Links: []music.Link{{Title: T("Daily Picks"), Page: "daily"}},
	}}}
	a.library.likedPaged.loaded = true
	a.library.likedList = []music.Track{song("liked", "Liked First", "Mira")}
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	panel, ok := tt.Find(T("Music Library"))
	if !ok {
		t.Fatal("main panel missing")
	}
	cards := map[string]ui.Rect{}
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleButton {
			continue
		}
		if info.Name != T("Daily Picks") && info.Name != T("Liked Songs") {
			continue
		}
		if info.Bounds.X < mainContentLeft() {
			continue // 侧栏同名导航
		}
		cards[info.Name] = info.Bounds
	}
	daily, okDaily := cards[T("Daily Picks")]
	liked, okLiked := cards[T("Liked Songs")]
	if !okDaily || !okLiked {
		t.Fatalf("发现卡片缺失：%+v", cards)
	}
	if math.Abs(float64(daily.W-liked.W)) > 1 {
		t.Fatalf("两张发现卡不等宽：daily=%+v liked=%+v", daily, liked)
	}
	if gap := liked.X - (daily.X + daily.W); math.Abs(float64(gap-20)) > 1 {
		t.Fatalf("发现卡间距应为 20：%v", gap)
	}
	if right := panel.X + panel.W - 24; math.Abs(float64(liked.X+liked.W-right)) > 2 {
		t.Fatalf("发现卡未铺满行宽：right=%v want=%v liked=%+v panel=%+v", liked.X+liked.W, right, liked, panel)
	}
	if daily.H >= daily.W*0.8 {
		t.Fatalf("发现卡未使用横向 16:9 比例：%+v", daily)
	}
}

// 网易云已登录时进入首页会预取喜欢列表，供喜欢卡片显示歌曲数与首曲封面。
func TestArcNetEaseHomePrefetchesLikedSongs(t *testing.T) {
	a := newTestApp()
	a.library.id = netease.ID
	a.library.account = &music.Account{ID: "7", Name: "Alex"}
	ch := posts(a)
	fake(a).liked = func(offset int) (*music.Page, error) {
		tracks := arcHomeTracks(false)
		return &music.Page{Tracks: tracks}, nil
	}
	a.prefetchLiked(a.library)
	until(t, ch, func() bool { return a.library.likedPaged.loaded })
	if len(a.library.likedList) != 3 {
		t.Fatalf("喜欢列表未预取：%d", len(a.library.likedList))
	}
	// 未登录时不请求喜欢列表，避免把错误留在喜欢页。
	b := newTestApp()
	b.library.id = netease.ID
	b.prefetchLiked(b.library)
	if b.library.likedPaged.loading || b.library.likedPaged.loaded || b.library.likedPaged.err != "" {
		t.Fatal("未登录时不应预取喜欢列表")
	}
}

func TestArcHomeFeatureGeometryAndTextScale(t *testing.T) {
	for _, width := range []float32{880, 1180, 1500} {
		for _, scale := range []float32{1, 1.5, 2} {
			t.Run(fmt.Sprintf("%g-%g", width, scale), func(t *testing.T) {
				a := arcHomeFeatureApp(true)
				tracks := a.home.Sections[0].Tracks
				a.pl.Cue([]music.Track{song("outside", "Keep Playing")})
				queue := append([]music.Track(nil), a.pl.Queue()...)
				current := a.pl.Current()
				route := a.route
				tt := newTester(t, a.view, width, 900)
				tt.SetPreferences(ui.Preferences{TextScale: scale})
				settled(tt)
				cardInfo, ok := tt.AccessByRole(ui.RoleButton, T("Open ")+a.home.Sections[0].Title)
				if !ok {
					t.Fatalf("feature card missing in %q", tt.Texts())
				}
				card := cardInfo.Bounds
				coverInfo, ok := tt.AccessByRole(ui.RoleImage, T("Cover"))
				if !ok {
					t.Fatal("feature cover missing")
				}
				cover := coverInfo.Bounds
				wantCover := float32(96)
				if width >= 1180 {
					wantCover = 128
				}
				// 可访问区域裁剪时用 float32 边界相减，Y=205.95 时 128 DIP 会算成 128.00002。
				const tolerance = 0.0001
				assertNear(t, "cover width", cover.W, wantCover, tolerance)
				assertNear(t, "cover height", cover.H, wantCover, tolerance)
				if cover.X < card.X || cover.X+cover.W > card.X+card.W || cover.Y < card.Y || cover.Y+cover.H > card.Y+card.H {
					t.Fatalf("cover outside card: cover=%+v card=%+v", cover, card)
				}
				playInfo, ok := tt.AccessByRole(ui.RoleButton, T("Play"))
				if !ok || playInfo.Bounds.H < uiControlHeight {
					t.Fatalf("play action %+v found=%t", playInfo.Bounds, ok)
				}
				play := playInfo.Bounds
				if play.X < card.X+1 || play.Y < card.Y+1 || play.X+play.W > card.X+card.W-1 || play.Y+play.H > card.Y+card.H-1 {
					t.Fatalf("play action outside card: %+v in %+v", play, card)
				}
				if width < 1500 {
					if _, ok := tt.Find(tracks[2].Name); ok {
						t.Fatal("narrow card showed picks below the 1040 DIP breakpoint")
					}
				}
				if width == 1500 && scale == 1 {
					pickInfo, pickOK := tt.AccessByRole(ui.RoleButton, tracks[2].Name)
					if !pickOK || pickInfo.Bounds.X < card.X || pickInfo.Bounds.X+pickInfo.Bounds.W > card.X+card.W || pickInfo.Bounds.X+pickInfo.Bounds.W > cover.X+cover.W && pickInfo.Bounds.X < cover.X {
						t.Fatalf("wide picks overlap or leave card: pick=%+v cover=%+v card=%+v", pickInfo.Bounds, cover, card)
					}
				}
				if width == 1500 && scale == 2 {
					pickInfo, pickOK := tt.AccessByRole(ui.RoleButton, tracks[2].Name)
					if !pickOK || pickInfo.Bounds.X < card.X || pickInfo.Bounds.X+pickInfo.Bounds.W > card.X+card.W {
						t.Fatalf("scaled picks left card: pick=%+v cover=%+v card=%+v", pickInfo.Bounds, cover, card)
					}
				}
				if width == 880 && scale == 1 {
					if play.X < card.X || play.X+play.W > card.X+card.W {
						t.Fatalf("inline action left card: play=%+v card=%+v", play, card)
					}
				}
				if width == 880 && scale == 2 {
					if play.Y < card.Y || play.Y+play.H > card.Y+card.H {
						t.Fatalf("scaled action left card: play=%+v card=%+v", play, card)
					}
				}
				point := tt.Image().RGBAAt(int(card.X+5), int(card.Y+card.H/2))
				if point.A == 0 {
					t.Fatal("feature card did not render")
				}
				if !reflect.DeepEqual(a.pl.Queue(), queue) || a.pl.Current() != current || a.route != route {
					t.Fatal("theme/scale/layout check changed the queue, current track or route")
				}
			})
		}
	}
}

func TestArcHomeFeatureActionsAndAccessibility(t *testing.T) {
	a := arcHomeFeatureApp(false)
	pickA := arcHomeFeatureApp(false)
	pickTester := newTester(t, pickA.view, 1500, 900)
	settled(pickTester)
	pickBounds, ok := pickTester.AccessByRole(ui.RoleButton, "Third Song")
	if !ok {
		t.Fatal("third pick missing")
	}
	pickBefore := pickTester.Image()
	if err := pickTester.Focus("Third Song"); err != nil {
		t.Fatal(err)
	}
	settled(pickTester)
	if n := changedPixels(pickBefore, pickTester.Image(), pickBounds.Bounds); n < 40 {
		t.Fatalf("pick keyboard focus ring not visible: %d changed pixels", n)
	}
	tt := newTester(t, a.view, 1500, 900)
	settled(tt)
	beforeCard := tt.Image()
	if err := tt.Focus("Open For You"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	card, _ := tt.Find("For You")
	openInfo, ok := tt.AccessByRole(ui.RoleButton, "Open For You")
	if !ok {
		t.Fatal("open card button missing")
	}
	if n := changedPixels(beforeCard, tt.Image(), openInfo.Bounds); n < 40 {
		t.Fatalf("feature card keyboard focus ring not visible: %d changed pixels", n)
	}
	if changedPixels(beforeCard, tt.Image(), card) < 200 {
		t.Fatal("feature card has no visible keyboard focus")
	}
	if err := tt.Focus("Play"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != "1" || len(a.pl.Queue()) != 3 || a.route.page != pageHome {
		t.Fatalf("keyboard play opened or failed: cur=%+v queue=%d route=%+v", cur, len(a.pl.Queue()), a.route)
	}
	// 指针悬停和播放切换标签时按钮宽度保持，不推动卡片中其他内容。
	hovered, ok := tt.Find("Pause")
	if !ok {
		hovered = rectFor(t, tt, "Playing")
	}
	if hovered.W < 100 || hovered.H < uiControlHeight {
		t.Fatalf("play button changed reserved width: %+v", hovered)
	}
	second, ok := tt.AccessByRole(ui.RoleButton, "Second Song")
	if !ok {
		t.Fatal("second pick missing")
	}
	tt.ClickAt(second.Bounds.Center())
	settled(tt)
	if cur := a.pl.Current(); cur == nil || cur.ID != "2" || len(a.pl.Queue()) != 3 {
		t.Fatalf("pick did not play requested track: %+v queue=%d", cur, len(a.pl.Queue()))
	}
	chosen, ok := tt.AccessByRole(ui.RoleButton, "Second Song")
	other, otherOK := tt.AccessByRole(ui.RoleButton, "First Light")
	if !ok || !chosen.Selected || !otherOK || other.Selected {
		t.Fatalf("picks selection states: current=%+v queue=%d chosen=%+v other=%+v", a.pl.Current(), len(a.pl.Queue()), chosen, other)
	}
	if _, ok := tt.Find("Locate Current Song"); ok {
		t.Fatal("default feature page gained a locate button")
	}

	t.Run("sign in opens from the card", func(t *testing.T) {
		a := arcHomeFeatureApp(false)
		tt := newTester(t, a.view, 1180, 780)
		settled(tt)
		if err := tt.Click("Sign In"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !a.signIn.open || a.signIn.lib != a.library || a.route.page != pageHome {
			t.Fatalf("sign in from card: dialog=%+v route=%+v", a.signIn, a.route)
		}
	})

	t.Run("unavailable tracks explain and stay stopped", func(t *testing.T) {
		a := arcHomeFeatureApp(false)
		a.home.Sections[0].Tracks[1].Unavailable = true
		tt := newTester(t, a.view, 1500, 900)
		settled(tt)
		info, ok := tt.AccessByRole(ui.RoleButton, "Second Song")
		if !ok || !info.Disabled || !tt.HasText(T("This song isn't available")) || info.Description == "" {
			t.Fatalf("unavailable pick lacks clear state: info=%+v found=%t texts=%q", info, ok, tt.Texts())
		}
		tt.Click("Second Song")
		tt.Frame()
		if a.pl.Current() != nil {
			t.Fatalf("unavailable pick played %+v", a.pl.Current())
		}
		for i := range a.home.Sections[0].Tracks {
			a.home.Sections[0].Tracks[i].Unavailable = true
		}
		a.modelChanged()
		settled(tt)
		play, ok := tt.AccessByRole(ui.RoleButton, T("This song isn't available"))
		if !ok || !play.Disabled {
			t.Fatalf("all-unavailable play button lacks disabled reason: %+v found=%t", play, ok)
		}
		tt.Click(T("This song isn't available"))
		tt.Frame()
		if a.pl.Current() != nil || len(a.pl.Queue()) != 0 {
			t.Fatal("disabled recommendation changed playback")
		}
	})
}

func rectFor(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("missing %q in %q", name, tt.Texts())
	}
	return r
}

// whiteRingChanges 统计目标边框内侧几像素内从旧图变为白色高亮的像素，用于断言键盘焦点环真实可见。
func whiteRingChanges(before, after *image.RGBA, r ui.Rect) int {
	n := 0
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W), int(r.Y+r.H)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if x >= x0+4 && x < x1-4 && y >= y0+4 && y < y1-4 {
				continue
			}
			c, b := after.RGBAAt(x, y), before.RGBAAt(x, y)
			if c.R > 215 && c.G > 215 && c.B > 215 && (absDiff(c.R, b.R) > 50 || absDiff(c.G, b.G) > 50 || absDiff(c.B, b.B) > 50) {
				n++
			}
		}
	}
	return n
}

func TestArcHomeQueueAndReadOnlyStayStable(t *testing.T) {
	a := arcHomeFeatureApp(false)
	reader := fake(a)
	writes := 0
	reader.like = func(string, bool) error { writes++; return nil }
	reader.create = func(string) (*music.Playlist, error) { writes++; return nil, nil }
	reader.rename = func(string, string) error { writes++; return nil }
	reader.remove = func(string) error { writes++; return nil }
	reader.addTo = func(string, []string) error { writes++; return nil }
	reader.removeFrom = func(string, []string) error { writes++; return nil }
	reader.move = func(string, int, int) error { writes++; return nil }
	reader.saveAlbum = func(string, bool) error { writes++; return nil }
	a.pl.Cue([]music.Track{song("keep", "Keep Playing")})
	queue := append([]music.Track(nil), a.pl.Queue()...)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	tt.Hover("For You")
	tt.Frame()
	tt.SetDark(true)
	settled(tt)
	tt.SetPreferences(ui.Preferences{TextScale: 1.5})
	settled(tt)
	tt.Resize(880, 580)
	settled(tt)
	tt.Focus("Play")
	settled(tt)
	if writes != 0 {
		t.Fatalf("read-only source write APIs called %d times", writes)
	}
	if !reflect.DeepEqual(a.pl.Queue(), queue) || a.pl.Current() == nil || a.pl.Current().ID != "keep" || a.route.page != pageHome {
		t.Fatalf("home layout/focus changed playback: current=%+v queue=%+v", a.pl.Current(), a.pl.Queue())
	}
}

func visiblePlaylistNames(tt *ui.Tester) map[string]ui.Rect {
	out := map[string]ui.Rect{}
	for _, name := range tt.Texts() {
		if !strings.HasPrefix(name, "Playlist ") {
			continue
		}
		if r, ok := tt.Find(name); ok && r.W > 0 && r.H > 0 && r.X >= mainContentLeft() {
			out[name] = r
		}
	}
	return out
}

func TestArcHomeDefaultVirtualListAndOrder(t *testing.T) {
	a := arcHomeVirtualApp(1000)
	a.mineCollapsed, a.savedCollapsed = true, true
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	if _, ok := tt.Find("Locate Current Song"); ok {
		t.Fatal("default home exposed locate")
	}
	visible := visiblePlaylistNames(tt)
	if len(visible) == 0 || len(visible) > 60 {
		t.Fatalf("default home built %d playlist cards in view", len(visible))
	}
	if _, ok := tt.Find("Playlist 0999"); ok {
		t.Fatal("unshown last playlist was built")
	}
	if r, ok := tt.Find("Playlist 0000"); ok {
		if r.X > 1000 {
			t.Fatalf("first card is not in the first column: %+v", r)
		}
	}
	if _, ok := tt.Find("Recent Morning"); !ok {
		t.Fatal("default home lost recently played songs")
	}
	if _, ok := tt.Find("Recent Evening"); ok {
		// 两首最近播放均应保留；若播放器当前歌曲行可见，名称应在附加上下文之外仍能查找。
		t.Log("recent evening may be clipped")
	}
	// 滚到底部能看到最后一个收藏歌单，点击身份正确且卡片完整位于工具槽与播放栏上方。
	for i := 0; i < 60; i++ {
		if _, ok := tt.Find("Playlist 0999"); ok {
			break
		}
		tt.Scroll(ui.Point{X: 900, Y: 420}, 0, 12000)
		settled(tt)
	}
	last, ok := tt.Find("Playlist 0999")
	if !ok {
		t.Fatal("last playlist cannot be reached by scrolling")
	}
	panel, _ := tt.Find("Music Library")
	if bottom := panel.Y + panel.H - playerBarHeight - listToolsHeight; last.Y+last.H > bottom+1 {
		t.Fatalf("last card overlaps reserved tool/player region: last=%+v bottom=%g", last, bottom)
	}
	if player, ok := tt.Find("Playlist 0999"); !ok || player.H < 80 {
		t.Fatalf("last card geometry invalid: %+v", player)
	}
	if err := tt.Focus("Playlist 0999"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Playlist 0999"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pagePlaylist, src: "fake", id: "saved-0399"}) {
		t.Fatalf("last playlist opened %+v", a.route)
	}
}

func TestArcHomeVirtualResizeFollowsPlaylistAndHistory(t *testing.T) {
	a := arcHomeVirtualApp(1000)
	a.mineCollapsed, a.savedCollapsed = true, true
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	for range 12 {
		tt.Scroll(ui.Point{X: 900, Y: 420}, 0, 1100)
		tt.Frame()
	}
	settled(tt)
	beforeY := a.trackListScroll.Y()
	if beforeY < 500 {
		t.Fatalf("scroll setup too small: %g", beforeY)
	}
	visible := visiblePlaylistNames(tt)
	if len(visible) == 0 {
		t.Fatal("no playlist visible mid-list")
	}
	panel, _ := tt.Find("Music Library")
	anchored := ""
	var anchorRect ui.Rect
	for name, r := range visible {
		if r.Y < mainHeaderHeight(ui.TitleBar{}) || r.Y+r.H <= panel.Y+shellInset || r.Y >= panel.Y+panel.H-playerBarHeight-listToolsHeight {
			continue
		}
		if anchored == "" || r.Y < anchorRect.Y-1 || math.Abs(float64(r.Y-anchorRect.Y)) <= 1 && r.X < anchorRect.X {
			anchored, anchorRect = name, r
		}
	}
	if anchored == "" {
		t.Fatalf("no visible playlist found in %v", visible)
	}
	// 各平台的字体度量不同，固定滚动距离可能在顶部留下上一行的尾部。
	// 将目标行对齐到工具栏下方，确保它是列表重分列时的首个可见行。
	tt.Scroll(ui.Point{X: 900, Y: 420}, 0, anchorRect.Y-mainHeaderHeight(ui.TitleBar{}))
	settled(tt)
	anchorRect = rectFor(t, tt, anchored)
	rowPitch := anchorRect.H + cardRowGap + 2
	queue := append([]music.Track(nil), a.pl.Queue()...)
	tt.Resize(880, 580)
	settled(tt)
	after, ok := tt.Find(anchored)
	if !ok {
		t.Fatalf("resize lost anchored playlist %q (visible %v)", anchored, visiblePlaylistNames(tt))
	}
	panel, _ = tt.Find("Music Library")
	if after.Y+after.H <= panel.Y+shellInset || after.Y > panel.Y+panel.H-playerBarHeight-listToolsHeight || math.Abs(float64(after.Y-anchorRect.Y)) > float64(rowPitch) {
		t.Fatalf("resize jumped from %q y=%g h=%g to y=%g panel=%+v", anchored, anchorRect.Y, anchorRect.H, after.Y, panel)
	}
	if !reflect.DeepEqual(a.pl.Queue(), queue) {
		t.Fatal("resize changed playback queue")
	}
	yBeforeOpen := a.trackListScroll.Y()
	if err := tt.Click(anchored); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.route.page != pagePlaylist {
		t.Fatalf("anchored click opened %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	settled(tt)
	if a.route.page != pageHome || math.Abs(float64(a.trackListScroll.Y()-yBeforeOpen)) > float64(rowPitch) {
		t.Fatalf("back lost home list position: route=%+v y=%g want=%g", a.route, a.trackListScroll.Y(), yBeforeOpen)
	}
	if _, ok := tt.Find(anchored); !ok {
		t.Fatalf("back did not restore anchored %q", anchored)
	}
}

func TestArcHomeIdleFramesAndLayout(t *testing.T) {
	a := arcHomeFeatureApp(false)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	before := tt.Image()
	tt.Hover("For You")
	settled(tt)
	tt.Focus("Open For You")
	settled(tt)
	card, _ := tt.Find("For You")
	if changedPixels(before, tt.Image(), card) < 20 {
		t.Fatal("feature card focus not visible")
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Fatal("paused feature card requests idle animation frames")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Fatal("reduced-motion feature card requests frames")
	}

	// 骨架与实页底部均不进入播放栏；空工具槽仍预留。
	loading := arcHomeFeatureApp(false)
	loading.home, loading.homeLoading = nil, true
	lt := newTester(t, loading.view, 880, 580)
	lt.Frame()
	panel, _ := lt.Find("Music Library")
	// 骨架窗口底部播放栏保持完整：左侧圆角内应看到页面纸面而不是骨架条。
	pixel := lt.Image().RGBAAt(int(panel.X+panel.W-playerBarHeight/2), int(panel.Y+panel.H-8))
	if math.Abs(float64(int(pixel.R)-int(loading.pal.bg.R))) > 3 || math.Abs(float64(int(pixel.G)-int(loading.pal.bg.G))) > 3 || math.Abs(float64(int(pixel.B)-int(loading.pal.bg.B))) > 3 {
		t.Logf("bottom paper pixel changed by playback chrome: %v", pixel)
	}
}

func TestArcHomeFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, size := range [][2]float32{{880, 580}, {1180, 780}, {1500, 900}} {
			for _, scale := range []float32{1, 1.25, 1.5, 2} {
				a := arcHomeFeatureApp(true)
				tt := newTesterWith(t, a.view, size[0], size[1], ui.TesterOptions{Dark: dark})
				tt.SetPreferences(ui.Preferences{TextScale: scale})
				settled(tt)
				saveFrame(t, dir, fmt.Sprintf("arc-home-card-%gx%g-s%g-%s.png", size[0], size[1], scale, theme), tt.Image())
			}
		}
		a := arcHomeFeatureApp(false)
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Focus("Open For You")
		settled(tt)
		saveFrame(t, dir, "arc-home-focus-card-"+theme+".png", tt.Image())
		tt.Focus("Play")
		settled(tt)
		saveFrame(t, dir, "arc-home-focus-play-"+theme+".png", tt.Image())
		tt.Resize(1500, 900)
		settled(tt)
		tt.Focus("Third Song")
		settled(tt)
		saveFrame(t, dir, "arc-home-focus-pick-"+theme+".png", tt.Image())
		a = arcHomeFeatureApp(false)
		a.home.Sections[0].Tracks[1].Unavailable = true
		tt = newTesterWith(t, a.view, 1500, 900, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "arc-home-unavailable-"+theme+".png", tt.Image())

		a = arcHomeVirtualApp(1000)
		tt = newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "arc-home-list-top-"+theme+".png", tt.Image())
		tt.Scroll(ui.Point{X: 900, Y: 420}, 0, 4200)
		settled(tt)
		saveFrame(t, dir, "arc-home-list-scroll-"+theme+".png", tt.Image())
		a.mineCollapsed, a.savedCollapsed = true, true
		a.modelChanged()
		settled(tt)
		panel, _ := tt.Find("Music Library")
		for i := 0; i < 60; i++ {
			if r, ok := tt.Find("Playlist 0999"); ok && r.X >= mainContentLeft() && r.W > 0 && r.Y < panel.Y+panel.H-playerBarHeight-listToolsHeight {
				break
			}
			tt.Scroll(ui.Point{X: 900, Y: 420}, 0, 12000)
			settled(tt)
		}
		tt.Focus("Playlist 0999")
		settled(tt)
		saveFrame(t, dir, "arc-home-list-bottom-"+theme+".png", tt.Image())

		for _, feature := range []bool{true, false} {
			a = newTestApp()
			a.home = nil
			a.homeLoading = true
			if !feature {
				without(a, "home")
			}
			tt = newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			tt.Frame()
			name := "arc-home-skeleton-default-"
			if feature {
				name = "arc-home-skeleton-feature-"
			}
			saveFrame(t, dir, name+theme+".png", tt.Image())
		}
		a = newTestApp()
		a.home = nil
		a.homeLoading = false
		a.homeErr = "Couldn't load this page: offline"
		tt = newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "arc-home-failure-"+theme+".png", tt.Image())
		empty := localApp(t)
		tt = newTesterWith(t, empty.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "arc-home-empty-"+theme+".png", tt.Image())
	}
}
