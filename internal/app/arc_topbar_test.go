package app

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/music"
)

func arcTopbarText(t *testing.T, tt *ui.Tester, name string, panel ui.Rect) ui.Rect {
	t.Helper()
	best := ui.Rect{}
	found := false
	limit := panel.Y + mainHeaderHeight(ui.TitleBar{})
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleText || info.Name != name || info.Bounds.W <= 0 || info.Bounds.H <= 0 || info.Bounds.Y > limit {
			continue
		}
		if !found || info.Bounds.Y < best.Y {
			best, found = info.Bounds, true
		}
	}
	if !found {
		t.Fatalf("topbar text %q missing: texts=%q", name, tt.Texts())
	}
	return best
}

func TestArcMainTitleBarGeometryAndHistory(t *testing.T) {
	for _, size := range [][2]float32{{1180, 780}, {880, 580}} {
		a := shellTestApp(t)
		tt := newTesterWith(t, a.view, size[0], size[1], ui.TesterOptions{})
		settled(tt)

		panel, ok := tt.Find("Music Library")
		if !ok {
			t.Fatal("main content panel missing")
		}
		source, title := a.mainPageTitle()
		arcTopbarText(t, tt, source, panel)
		titleRect := arcTopbarText(t, tt, title, panel)
		for _, label := range []string{T("Back"), T("Forward")} {
			info, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok || info.Bounds.W < 27.5 || info.Bounds.H < 27.5 {
				t.Fatalf("fixed titlebar button %q missing or collapsed: %+v ok=%t", label, info.Bounds, ok)
			}
			if info.Bounds.Y+info.Bounds.H > panel.Y+mainHeaderHeight(ui.TitleBar{})+1 {
				t.Fatalf("titlebar button outside header: %q=%+v panel=%+v", label, info.Bounds, panel)
			}
		}
		if titleRect.Y+titleRect.H > panel.Y+mainHeaderHeight(ui.TitleBar{})+1 {
			t.Fatalf("page title outside header: %+v panel=%+v", titleRect, panel)
		}
		if titleRect.Y < panel.Y-0.5 || titleRect.X < panel.X-0.5 || titleRect.X+titleRect.W > panel.X+panel.W+0.5 {
			t.Fatalf("page title outside content panel: %+v panel=%+v", titleRect, panel)
		}
		firstX := titleRect.X

		if err := tt.Click(T("Back")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if a.route.page != pageHome {
			t.Fatalf("back did not navigate to home: %+v", a.route)
		}
		homeTitle := a.builtinTitle("home")
		homeRect := arcTopbarText(t, tt, homeTitle, panel)
		if math.Abs(float64(homeRect.X-firstX)) > 1 {
			t.Fatalf("title moved when history changed: before %.1f after %+v", firstX, homeRect)
		}
		if err := tt.Click(T("Forward")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if a.route.page != pagePlaylist {
			t.Fatalf("forward did not restore playlist: %+v", a.route)
		}
		restored := arcTopbarText(t, tt, title, panel)
		if math.Abs(float64(restored.X-firstX)) > 1 {
			t.Fatalf("restored title moved: %+v", restored)
		}
	}
}

func TestArcMainTitleBarPageContextsAndTruncation(t *testing.T) {
	a := shellTestApp(t)
	long := "A deliberately long playlist title that must stay on one titlebar line without pushing the page"
	a.playlists["10"].Name = long
	for _, scene := range []struct {
		name  string
		route route
		want  string
	}{
		{"playlist", route{page: pagePlaylist, src: "fake", id: "10"}, long},
		{"search", route{page: pageSearch, src: "fake", query: "夜晚的长搜索查询"}, "Search · 夜晚的长搜索查询"},
		{"home", route{page: pageHome, src: "fake"}, a.builtinTitle("home")},
	} {
		t.Run(scene.name, func(t *testing.T) {
			a.route = scene.route
			a.query = scene.route.query
			a.history = nil
			a.forward = nil
			a.modelChanged()
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: scene.name == "search"})
			if scene.name == "playlist" {
				tt.SetPreferences(ui.Preferences{TextScale: 2})
			}
			settled(tt)
			panel, ok := tt.Find("Music Library")
			if !ok {
				t.Fatal("main content panel missing")
			}
			r := arcTopbarText(t, tt, scene.want, panel)
			if r.H > 40 {
				t.Fatalf("context wrapped to multiple lines: %+v", r)
			}
			if r.X+r.W > 880-16+0.5 {
				t.Fatalf("context entered right safe area: %+v", r)
			}
		})
	}
}

func TestArcMainTitleBarSafeAreaAndDrag(t *testing.T) {
	a := shellTestApp(t)
	tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{})
	for _, bar := range []ui.TitleBar{
		{},
		{Height: 42, Bottom: 42, Right: 144},
		{Height: 28, Bottom: 52, Left: 96},
		{Height: 28, Bottom: 52, Left: 96, Right: 144},
	} {
		tt.SetTitleBar(bar)
		settled(tt)
		panel, ok := tt.Find("Music Library")
		if !ok {
			t.Fatal("main content panel missing")
		}
		source, title := a.mainPageTitle()
		for _, label := range []string{source, title} {
			r := arcTopbarText(t, tt, label, panel)
			if !ok || r.W <= 0 || r.H <= 0 {
				t.Fatalf("bar=%+v context %q missing: %+v", bar, label, r)
			}
			if bar.Left > 0 && r.X < bar.Left-0.5 || bar.Right > 0 && r.X+r.W > 880-bar.Right+0.5 {
				t.Fatalf("bar=%+v context %q intersects system buttons: %+v", bar, label, r)
			}
		}
		for _, label := range []string{T("Back"), T("Forward"), T("Notifications"), T("Settings")} {
			info, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatalf("bar=%+v button %q missing", bar, label)
			}
			r := info.Bounds
			if bar.Left > 0 && r.X < bar.Left-0.5 || bar.Right > 0 && r.X+r.W > 880-bar.Right+0.5 {
				t.Fatalf("bar=%+v context %q intersects system buttons: %+v", bar, label, r)
			}
			if r.Y+r.H > panel.Y+mainHeaderHeight(bar)+1 {
				t.Fatalf("bar=%+v button %q outside header: %+v panel=%+v", bar, label, r, panel)
			}
		}
		titleRect := arcTopbarText(t, tt, title, panel)
		if tt.DragRegionAt(titleRect.Center()) {
			t.Fatalf("bar=%+v page title became a drag region", bar)
		}
		if bar.Right == 0 {
			before := tt.WindowDrags()
			dragPoint := ui.Point{X: panel.X + panel.W - 8, Y: 20}
			canDrag := tt.DragRegionAt(dragPoint)
			tt.Press(dragPoint, 0)
			tt.Release(dragPoint)
			if tt.WindowDrags() != before+1 {
				t.Fatalf("bar=%+v empty header did not drag window: point=%+v region=%t", bar, dragPoint, canDrag)
			}
		}
		if bar.Right > 0 {
			// The truncated page title must not grow its hit box over the empty
			// header band between the text and the system window buttons.
			dragPoint := ui.Point{X: titleRect.X + titleRect.W + 24, Y: titleRect.Y + titleRect.H/2}
			contextRight := panel.X + panel.W - (bar.Right + 8)
			if dragPoint.X >= contextRight-8 {
				t.Fatalf("bar=%+v title left no empty drag band: title=%+v point=%+v right=%v", bar, titleRect, dragPoint, contextRight)
			}
			before := tt.WindowDrags()
			canDrag := tt.DragRegionAt(dragPoint)
			tt.Press(dragPoint, 0)
			tt.Release(dragPoint)
			if !canDrag || tt.WindowDrags() != before+1 {
				t.Fatalf("bar=%+v blank header beside title did not drag window: point=%+v region=%t title=%+v", bar, dragPoint, canDrag, titleRect)
			}
		}
	}
}

func TestArcMainTitleBarFrames(t *testing.T) {
	dir := framesDir(t)
	for _, sample := range []struct {
		name string
		w, h float32
		dark bool
		bar  ui.TitleBar
		edit func(*app)
	}{
		{"home-light", 1180, 780, false, ui.TitleBar{}, func(a *app) {
			a.route = route{page: pageHome, src: "fake"}
			a.library.recent = append([]music.Track(nil), a.playlists["10"].Tracks[:2]...)
			a.library.started = true
		}},
		{"playlist-dark", 1180, 780, true, ui.TitleBar{Height: 42, Bottom: 42, Right: 144}, func(a *app) {
			a.route = route{page: pagePlaylist, src: "fake", id: "10"}
			a.history = []historyEntry{{route: route{page: pageHome, src: "fake"}}}
		}},
		{"search-long", 880, 580, false, ui.TitleBar{Height: 28, Bottom: 52, Left: 96, Right: 144}, func(a *app) {
			a.route = route{page: pageSearch, src: "fake", query: "a long search query for the titlebar"}
			a.query = a.route.query
		}},
		{"minimum-dark", 640, 420, true, ui.TitleBar{}, func(a *app) {
			a.route = route{page: pageHome, src: "fake"}
			a.library.recent = append([]music.Track(nil), a.playlists["10"].Tracks[:1]...)
			a.library.started = true
		}},
	} {
		a := shellTestApp(t)
		if sample.edit != nil {
			sample.edit(a)
		}
		tt := newTesterWith(t, a.view, sample.w, sample.h, ui.TesterOptions{Dark: sample.dark})
		tt.SetTitleBar(sample.bar)
		settled(tt)
		name := fmt.Sprintf("arc-topbar-%s-%dx%d.png", sample.name, int(sample.w), int(sample.h))
		saveFrame(t, dir, name, tt.Image())
	}
}

// 设置 MM_FRAMES 后导出带 Windows 三枚窗口按钮安全区的顶栏底图，供示意图标注。
func TestTitlebarSystemButtonsFrames(t *testing.T) {
	dir := framesDir(t)
	oldLang := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(oldLang)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := sidebarShowcaseApp()
		a.settings.Language = i18n.Chinese
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		tt.SetTitleBar(ui.TitleBar{Height: buttonsHeight, Bottom: buttonsHeight, Right: 138})
		settled(tt)
		bell, bellOK := tt.AccessByRole(ui.RoleButton, T("Notifications"))
		gear, gearOK := tt.AccessByRole(ui.RoleButton, T("Settings"))
		if !bellOK || !gearOK || gear.Bounds.X+gear.Bounds.W > 1180-138 {
			t.Fatalf("titlebar actions entered system buttons: bell=%+v gear=%+v", bell.Bounds, gear.Bounds)
		}
		saveFrame(t, dir, "titlebar-safearea-"+theme+".png", tt.Image())
	}
}

func TestArcMainTitleBarLiveThemeContrast(t *testing.T) {
	a := shellTestApp(t)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	tt.SetDark(true)
	settled(tt)
	panel, ok := tt.Find("Music Library")
	if !ok {
		t.Fatal("content panel missing")
	}
	_, title := a.mainPageTitle()
	r := arcTopbarText(t, tt, title, panel)
	img := tt.Image()
	brightest := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			c := img.RGBAAt(x, y)
			brightest = max(brightest, int(c.R), int(c.G), int(c.B))
		}
	}
	if brightest < 160 {
		t.Fatalf("dark topbar title stayed dim after live theme change: brightest=%d bounds=%+v", brightest, r)
	}
}
