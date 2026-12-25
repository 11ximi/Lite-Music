package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func arcLargestBounds(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	best, found := ui.Rect{}, false
	area := func(r ui.Rect) float32 { return r.W * r.H }
	for _, n := range tt.AccessAll() {
		if n.Name != name || n.Bounds.W <= 0 || n.Bounds.H <= 0 {
			continue
		}
		if !found || area(n.Bounds) > area(best) {
			best, found = n.Bounds, true
		}
	}
	if !found {
		t.Fatalf("no visible element named %q", name)
	}
	return best
}

func arcTextBounds(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	best, found := ui.Rect{}, false
	area := func(r ui.Rect) float32 { return r.W * r.H }
	for _, n := range tt.AccessAll() {
		if n.Role != ui.RoleText || n.Name != name || n.Bounds.W <= 0 || n.Bounds.H <= 0 {
			continue
		}
		if !found || area(n.Bounds) > area(best) {
			best, found = n.Bounds, true
		}
	}
	if !found {
		t.Fatalf("no visible text named %q", name)
	}
	return best
}

func arcMenuPanel(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleMenu && n.Name == name && n.Bounds.W > 0 && n.Bounds.H > 0 {
			return n.Bounds
		}
	}
	t.Fatalf("no menu named %q", name)
	return ui.Rect{}
}

// 直接比对主题色前切到不透明材质，避免把玻璃与背后内容的合成色当成面板底色。
func opaqueMenuTester(t *testing.T, scene string, w, h int, dark bool, scale float32) *ui.Tester {
	t.Helper()
	a := menuFrameApp(scene)
	a.settings.WindowMaterial = "opaque"
	return mountMenuFrame(t, a, scene, w, h, dark, scale)
}

func TestArcPopoverSurfaceContrastAndPixels(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := paletteFor(&ui.Theme{Dark: dark})
		if got := arcContrast(p.text, p.raised); got < 4.5 {
			t.Errorf("dark=%t text on raised %.2f < 4.5", dark, got)
		}
		if got := arcContrast(p.muted, p.raised); got < 4.5 {
			t.Errorf("dark=%t muted on raised %.2f < 4.5", dark, got)
		}
		if got := arcContrast(p.controlBorder, p.raised); got < 3 {
			t.Errorf("dark=%t controlBorder on raised %.2f < 3", dark, got)
		}
		for _, scene := range []string{"source", "notifications", "search-history", "search-suggest"} {
			for _, size := range [][2]int{{900, 600}, {640, 420}} {
				for _, scale := range []float32{1, 2} {
					tt := opaqueMenuTester(t, scene, size[0], size[1], dark, scale)
					name := map[string]string{
						"source":         T("Music Source"),
						"notifications":  T("Notifications"),
						"search-history": T("Recent Searches"),
						"search-suggest": T("Suggestions"),
					}[scene]
					panel := arcLargestBounds(t, tt, name)
					if panel.X < 7.5 || panel.Y < 7.5 || panel.X+panel.W > float32(size[0])-7.5 || panel.Y+panel.H > float32(size[1])-7.5 {
						t.Fatalf("%s %dx%d@%v outside margin: %+v", scene, size[0], size[1], scale, panel)
					}
					if scene == "source" || scene == "search-history" || scene == "search-suggest" {
						if panel.W > sidebarWidth+60+1 {
							t.Fatalf("%s too wide: %+v", scene, panel)
						}
					}
					img := tt.Image()
					insideX := int(math.Round(float64(panel.X + panel.W/2)))
					insideY := int(math.Round(float64(panel.Y + 3)))
					r, g, b := pixelAt(img, insideX, insideY)
					if colorDistance(style.RGB(r, g, b), p.raised) > 1.5 {
						t.Fatalf("%s panel not raised: (%d,%d,%d) want %v", scene, r, g, b, p.raised)
					}
					top := int(math.Round(float64(panel.Y)))
					best := 1e9
					for y := top - 1; y <= top+2; y++ {
						r, g, b := pixelAt(img, insideX, y)
						best = min(best, colorDistance(style.RGB(r, g, b), p.controlBorder))
					}
					if best > 20 {
						t.Fatalf("%s border color missing: distance %.1f", scene, best)
					}
					cr, cg, cb := pixelAt(img, int(math.Round(float64(panel.X+1))), int(math.Round(float64(panel.Y+1))))
					if colorDistance(style.RGB(cr, cg, cb), p.raised) < 3 {
						t.Fatalf("%s corner is square: (%d,%d,%d)", scene, cr, cg, cb)
					}
				}
			}
		}
	}
}

func TestArcPopoverRowsScaleAndUpdateTheme(t *testing.T) {
	// Row height follows the 30 DIP minimum scaled once, and label text grows.
	sourceBase, base := menuFrameTester(t, "source", 900, 600, false, 1)
	_, big := menuFrameTester(t, "source", 900, 600, false, 2)
	_ = sourceBase
	baseRow := arcLargestBounds(t, base, "Online Music")
	bigRow := arcLargestBounds(t, big, "Online Music")
	if baseRow.H < 27.5 || bigRow.H < 55.5 {
		t.Fatalf("source row heights wrong: %.1f / %.1f", baseRow.H, bigRow.H)
	}
	baseText := arcTextBounds(t, base, "Online Music")
	bigText := arcTextBounds(t, big, "Online Music")
	if bigText.H-baseText.H < 8 || bigText.W <= baseText.W {
		t.Fatalf("source label did not scale: %+v -> %+v", baseText, bigText)
	}
	_, noticeBase := menuFrameTester(t, "notifications", 900, 600, false, 1)
	_, noticeBig := menuFrameTester(t, "notifications", 900, 600, false, 2)
	if h := arcLargestBounds(t, noticeBase, T("Update Ready")).H; h < 47.5 {
		t.Fatalf("notification row at 100%% too short: %.1f", h)
	}
	if h := arcLargestBounds(t, noticeBig, T("Update Ready")).H; h < 95.5 {
		t.Fatalf("notification row at 200%% too short: %.1f", h)
	}
	// An open popover follows dark/light theme changes in place.
	tt := opaqueMenuTester(t, "notifications", 900, 600, false, 1)
	light := paletteFor(&ui.Theme{})
	dark := paletteFor(&ui.Theme{Dark: true})
	panel := arcLargestBounds(t, tt, T("Notifications"))
	img := tt.Image()
	r, g, b := pixelAt(img, int(panel.X+panel.W/2), int(panel.Y+3))
	if colorDistance(style.RGB(r, g, b), light.raised) > 1.5 {
		t.Fatalf("light panel not raised: %v", style.RGB(r, g, b))
	}
	tt.SetDark(true)
	settled(tt)
	panel = arcLargestBounds(t, tt, T("Notifications"))
	img = tt.Image()
	r, g, b = pixelAt(img, int(panel.X+panel.W/2), int(panel.Y+3))
	if colorDistance(style.RGB(r, g, b), dark.raised) > 1.5 {
		t.Fatalf("open panel did not follow dark theme: (%d,%d,%d) want %v", r, g, b, dark.raised)
	}
}

func TestArcSearchHistoryAndSuggestionPopup(t *testing.T) {
	// At the default window the ten history rows, clear row and ten
	// suggestions all fit without scrolling at 100%.
	for _, dark := range []bool{false, true} {
		_, normal := menuFrameTester(t, "search-history", 900, 600, dark, 0)
		panel := arcLargestBounds(t, normal, T("Recent Searches"))
		clear := arcLargestBounds(t, normal, T("Clear Recent Searches"))
		if panel.H >= 399 {
			t.Fatalf("history popup was clamped instead of fitting naturally: %+v", panel)
		}
		if clear.Y+clear.H > panel.Y+panel.H+0.5 {
			t.Fatalf("clear row is outside history popup at 900x600: clear=%+v panel=%+v", clear, panel)
		}
		_, sug := menuFrameTester(t, "search-suggest", 900, 600, dark, 0)
		spanel := arcLargestBounds(t, sug, T("Suggestions"))
		last := arcLargestBounds(t, sug, menuFrameLongSuggestion(9))
		if spanel.H >= 399 || last.Y+last.H > spanel.Y+spanel.H+0.5 {
			t.Fatalf("suggestions did not fit naturally at 900x600: panel=%+v last=%+v", spanel, last)
		}
	}
	// History is capped at ten rows, scrolls at the minimum window and 200%,
	// and the clear row becomes visible at the end.
	_, tt := menuFrameTester(t, "search-history", 640, 420, false, 2)
	if _, ok := tt.Find(menuFrameLongSuggestion(10)); ok {
		t.Fatal("history showed an eleventh row")
	}
	if _, ok := tt.Find(menuFrameLongSuggestion(9)); !ok {
		t.Fatal("history did not show ten rows")
	}
	panel := arcLargestBounds(t, tt, T("Recent Searches"))
	if panel.Y+panel.H > 420-7.5 {
		t.Fatalf("history popup overflowed window: %+v", panel)
	}
	if row := arcLargestBounds(t, tt, menuFrameLongSuggestion(0)); row.H < 55.5 {
		t.Fatalf("history row at 200%% too short: %+v", row)
	}
	clearVisible := func() ui.Rect {
		for _, n := range tt.AccessAll() {
			if n.Name == T("Clear Recent Searches") && n.Bounds.W > 0 && n.Bounds.H > 0 {
				return n.Bounds
			}
		}
		return ui.Rect{}
	}
	if r := clearVisible(); r.W > 0 {
		t.Fatalf("clear row should be below the fold initially: %+v", r)
	}
	if !tt.Focused(T("Search")) {
		t.Fatal("search field lost focus")
	}
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	clearAfter := clearVisible()
	if clearAfter.W <= 0 || clearAfter.Y+clearAfter.H > panel.Y+panel.H+0.5 {
		t.Fatalf("PageDown did not scroll history to the clear row: %+v panel=%+v", clearAfter, panel)
	}
	tt.Key(0, ui.KeyPageUp)
	tt.Frame()
	top := arcLargestBounds(t, tt, T("Recent Searches"))
	if top.Y >= panel.Y+10 {
		t.Fatalf("PageUp did not return to top: header=%+v panel=%+v", top, panel)
	}

	// Home/End remain caret keys while the popup is open; typed text is kept.
	a := newTestApp()
	test := newTester(t, a.view, 900, 600)
	test.Frame()
	if err := test.Click(T("Search")); err != nil {
		t.Fatal(err)
	}
	test.Type("abc")
	test.Frame()
	if !test.HasText(Tf("Search for “%s”", "abc")) {
		t.Fatalf("suggestion query row missing: %q", test.Texts())
	}
	test.Key(0, ui.KeyHome)
	test.Type("X")
	test.Key(0, ui.KeyEnd)
	test.Type("Y")
	test.Frame()
	if got := a.querySignal().Peek(); got != "XabcY" {
		t.Fatalf("Home/End were swallowed or typing failed: %q", got)
	}

	// Ten long suggestions scroll to the bottom, leaving the last one visible.
	_, long := menuFrameTester(t, "search-suggest", 640, 420, false, 2)
	last := menuFrameLongSuggestion(9)
	visibleLast := func() (ui.Rect, bool) {
		for _, n := range long.AccessAll() {
			if n.Name == last && n.Bounds.W > 0 && n.Bounds.H > 0 {
				return n.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
	panel = arcLargestBounds(t, long, T("Suggestions"))
	if before, ok := visibleLast(); ok {
		t.Fatalf("last suggestion should start off-screen: %+v panel=%+v", before, panel)
	}
	long.Key(0, ui.KeyPageDown)
	long.Frame()
	after, ok := visibleLast()
	if !ok || after.Y+after.H > panel.Y+panel.H+0.5 || after.H <= 0 {
		t.Fatalf("PageDown did not reveal last suggestion: %+v ok=%v panel=%+v", after, ok, panel)
	}

	// Loading or failing suggestions keeps the query row without adding a
	// spinner or banner.
	failed := newTestApp()
	failedCh := posts(failed)
	asked := make(chan string, 1)
	fake(failed).suggest = func(q string) ([]string, error) {
		asked <- q
		return nil, errFake
	}
	ft := newTester(t, failed.view, 900, 600)
	ft.Frame()
	if err := ft.Click(T("Search")); err != nil {
		t.Fatal(err)
	}
	ft.Type("雨停")
	ft.Frame()
	if !ft.HasText(Tf("Search for “%s”", "雨停")) {
		t.Fatal("loading suggestions removed the query row")
	}
	wait(t, asked, "suggestions")
	runPost(t, failedCh)
	settled(ft)
	if !ft.HasText(Tf("Search for “%s”", "雨停")) || ft.HasText(T("No settings found")) {
		t.Fatalf("failed suggestions left blank or banner: %q", ft.Texts())
	}
}

var errFake = &fakeMenuError{}

type fakeMenuError struct{}

func (*fakeMenuError) Error() string { return "offline" }

func TestArcNativeMenuThemeAndKeyboard(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := paletteFor(&ui.Theme{Dark: dark})
		for _, scale := range []float32{1, 2} {
			for _, size := range [][2]int{{900, 600}, {640, 420}} {
				_, tt := menuFrameTester(t, "playlist-menu", size[0], size[1], dark, scale)
				panel := arcMenuPanel(t, tt, "More")
				if panel.X < 4 || panel.Y < 4 || panel.X+panel.W > float32(size[0])-3.5 || panel.Y+panel.H > float32(size[1])-3.5 {
					t.Fatalf("native menu outside window at %dx%d@%.0f: %+v", size[0], size[1], scale, panel)
				}
				img := tt.Image()
				r, g, b := pixelAt(img, int(panel.X+panel.W/2), int(panel.Y+3))
				if colorDistance(style.RGB(r, g, b), p.raised) > 1.5 {
					t.Fatalf("native menu panel not raised: %v", style.RGB(r, g, b))
				}
				row := arcLargestBounds(t, tt, T("Rename…"))
				if row.H < 28*scale-0.5 {
					t.Fatalf("native menu row at scale %.0f too short: %.1f", scale, row.H)
				}
			}
		}
	}
	// Every native menu path shares the raised panel and row metrics.
	for _, scene := range []string{"song-menu", "playlist-menu", "stage-menu", "queue-menu", "clear-menu"} {
		_, tt := menuFrameTester(t, scene, 900, 600, false, 1)
		p := paletteFor(&ui.Theme{})
		var panel ui.Rect
		for _, n := range tt.AccessAll() {
			if n.Role == ui.RoleMenu && n.Bounds.W > 0 && n.Bounds.H > 0 {
				panel = n.Bounds
				break
			}
		}
		if panel.W == 0 {
			t.Fatalf("%s has no visible menu", scene)
		}
		img := tt.Image()
		r, g, b := pixelAt(img, int(panel.X+panel.W/2), int(panel.Y+3))
		if colorDistance(style.RGB(r, g, b), p.raised) > 1.5 {
			t.Fatalf("%s native menu panel not raised: %v", scene, style.RGB(r, g, b))
		}
	}
	// Song context menu keeps its action labels and keyboard focus; Escape
	// closes it and gives focus back to the opener.
	_, tt := menuFrameTester(t, "song-menu-highlight", 900, 600, false, 1)
	if !tt.Focused("Play Next") {
		t.Fatal("Down did not highlight the first native menu item")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find("Play Next"); ok {
		t.Fatal("Escape did not close the song context menu")
	}
	// Playlist More opens by keyboard and returns focus on Escape.
	a := editTestApp()
	mt := newTester(t, a.view, 900, 600)
	mt.Frame()
	mt.SetSystemMenus(false)
	if err := mt.Focus("More"); err != nil {
		t.Fatal(err)
	}
	mt.Key(0, ui.KeyEnter)
	mt.Frame()
	if _, ok := mt.Find(T("Rename…")); !ok {
		t.Fatal("More menu did not open from the keyboard")
	}
	mt.Key(0, ui.KeyEscape)
	mt.Frame()
	if !mt.Focused("More") {
		t.Fatal("Escape did not return focus to More")
	}
}

func TestArcPopoverFocusAndIdle(t *testing.T) {
	// Source switching keeps keyboard highlight, closes on Escape and returns focus.
	a := menuFrameApp("source")
	tt := newTester(t, a.view, 900, 600)
	tt.Frame()
	if err := tt.Click(T("Music Source")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("fake") {
		t.Fatal("source popup did not focus the current source")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if !tt.Focused("Online Music") || a.library.id != "fake" {
		t.Fatal("Down changed selection instead of highlight")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.Focused(T("Music Source")) || a.library.id != "fake" {
		t.Fatal("Escape did not close source popup and return focus")
	}

	// Notification panel opens from the bell, clears unread, and Escape returns
	// focus to the bell.
	a = menuFrameApp("notifications")
	at := newTester(t, a.view, 900, 600)
	at.Frame()
	if err := at.Click(T("Notifications")); err != nil {
		t.Fatal(err)
	}
	at.Frame()
	if a.unreadNotices() != 0 || !at.HasText(Tf("Downloaded %s", "Northern Lights")) {
		t.Fatalf("notification panel missing rows or unread badge: unread=%d", a.unreadNotices())
	}
	at.Key(0, ui.KeyTab)
	at.Frame()
	if at.Focused(T("Notifications")) {
		t.Fatal("Tab did not enter the notification panel")
	}
	at.Key(0, ui.KeyEscape)
	at.Frame()
	if !at.Focused(T("Notifications")) || at.HasText(Tf("Downloaded %s", "Northern Lights")) {
		var focused []string
		for _, n := range at.AccessAll() {
			if n.Focused {
				focused = append(focused, n.Name)
			}
		}
		t.Fatalf("Escape did not close notifications and return focus to the bell: focused=%v panelOpen=%t", focused, at.HasText(Tf("Downloaded %s", "Northern Lights")))
	}
	// Search popup closes with Escape while the input keeps focus.
	a = menuFrameApp("search-history")
	st := newTester(t, a.view, 900, 600)
	st.Frame()
	if err := st.Click(T("Search")); err != nil {
		t.Fatal(err)
	}
	st.Frame()
	st.Key(0, ui.KeyEscape)
	st.Frame()
	if _, ok := st.Find(T("Recent Searches")); ok || !st.Focused(T("Search")) {
		t.Fatal("Escape did not close search popup and keep input focus")
	}

	// Open popovers and native menus request no frames while idle.
	for _, scene := range []string{"source", "notifications", "search-history", "search-suggest", "song-menu", "playlist-menu", "stage-menu"} {
		_, idle := menuFrameTester(t, scene, 900, 600, false, 1)
		settled(idle)
		if idle.FrameRequested() {
			t.Fatalf("%s requested frames while idle", scene)
		}
	}
}
