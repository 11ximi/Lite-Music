package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

func menuFrameLongAccount() string {
	return "Alexandra Listener With A Deliberately Long Account Name"
}

func menuFrameLongSuggestion(i int) string {
	return fmt.Sprintf("在雨停后的站台听见远处的列车 · Distant Trains After the Rain %02d", i)
}

func menuFrameApp(scene string) *app {
	switch scene {
	case "source", "source-focus":
		a := newTestApp()
		for _, name := range []string{"Online Music", "Another Music Source With A Long Name · 另一个音源"} {
			src := newFakeSource("other-" + name[:1])
			src.info.Name = name
			addFake(a, src)
		}
		return a
	case "notifications", "notifications-empty", "notifications-wallpaper", "notifications-glass":
		a := newTestApp()
		if scene != "notifications-empty" {
			now := time.Now()
			a.notices = []appNotice{
				{ID: "n1", Kind: noticeDownload, Title: Tf("Downloaded %s", "Northern Lights"), Body: "The Polar Lights", At: now.Add(-time.Minute)},
				{ID: "n2", Kind: noticeCaptions, Err: true, Title: T("Couldn't make captions"), Body: "晚间电台 · Episode 12", At: now.Add(-5 * time.Minute)},
				{ID: "n3", Kind: noticeUpdate, Title: T("Update Ready"), Body: Tf("Lite Music %s is installed. It starts when Lite Music restarts.", "0.6.6"), At: now.Add(-2 * time.Hour)},
			}
			a.noticeRev = 1
		}
		if scene == "notifications-wallpaper" {
			a.wallpaper.bmp = ui.NewBitmap(coverImage(style.RGB(15, 90, 160), style.RGB(230, 130, 70)))
			a.settings.Wallpaper = "preview.jpg"
		}
		if scene == "notifications-glass" {
			a.settings.WindowMaterial = "glass"
			a.settings.MaterialOpacity = 0.65
		}
		return a
	case "search-history", "search-suggest", "search-query":
		a := newTestApp()
		for i := range 12 {
			a.settings.SearchHistory = append(a.settings.SearchHistory, menuFrameLongSuggestion(i))
		}
		return a
	case "song-menu", "song-menu-highlight", "playlist-menu", "sidebar-menu":
		a := editTestApp()
		a.account = &music.Account{ID: "1", Name: "小明"}
		if scene == "sidebar-menu" {
			a.route = route{page: pageHome, src: "fake"}
			a.homeLoading = true
		}
		return a
	case "queue-menu", "clear-menu":
		a := newTestApp()
		a.pl.Cue(framesTracks(a))
		a.pl.Hold(10 * 1000 * 1000 * 1000)
		a.pl.SetLyrics(nil)
		a.nowPlaying, a.npPane = true, paneQueue
		return a
	case "stage-menu":
		a := newTestApp()
		a.pl.Cue(framesTracks(a))
		a.pl.Hold(10 * 1000 * 1000 * 1000)
		a.pl.SetLyrics(nil)
		a.nowPlaying, a.npPane = true, paneStage
		return a
	default:
		panic("unknown menu scene: " + scene)
	}
}

func menuFrameTester(t *testing.T, scene string, w, h int, dark bool, scale float32) (*app, *ui.Tester) {
	t.Helper()
	a := menuFrameApp(scene)
	return a, mountMenuFrame(t, a, scene, w, h, dark, scale)
}

func mountMenuFrame(t *testing.T, a *app, scene string, w, h int, dark bool, scale float32) *ui.Tester {
	t.Helper()
	var ch chan func()
	var asked chan string
	if scene == "search-suggest" {
		ch = posts(a)
		asked = make(chan string, 4)
		fake(a).suggest = func(q string) ([]string, error) {
			asked <- q
			var items []string
			for i := range 10 {
				items = append(items, menuFrameLongSuggestion(i))
			}
			return items, nil
		}
	}
	tt := newTesterWith(t, a.view, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	tt.SetSystemMenus(false)
	if scene == "notifications-glass" {
		tt.SetVibrancy(true)
	}
	if scale > 0 {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
	}
	settled(tt)
	switch scene {
	case "source", "source-focus":
		if err := tt.Click(T("Music Source")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if scene == "source-focus" {
			tt.Key(0, ui.KeyDown)
			tt.Frame()
		}
	case "notifications", "notifications-empty", "notifications-wallpaper", "notifications-glass":
		if err := tt.Click(T("Notifications")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	case "search-history":
		if err := tt.Click(T("Search")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	case "search-query":
		if err := tt.Click(T("Search")); err != nil {
			t.Fatal(err)
		}
		tt.Type("雨停")
		tt.Frame()
	case "search-suggest":
		if err := tt.Click(T("Search")); err != nil {
			t.Fatal(err)
		}
		tt.Type("雨停")
		tt.Frame()
		wait(t, asked, "suggestions")
		runPost(t, ch)
		settled(tt)
	case "song-menu", "song-menu-highlight":
		// Bring the track row into the visible list area at 640×420@200%.
		tt.Scroll(ui.Point{X: float32(w) * 0.65, Y: float32(h) * 0.5}, 0, 500)
		settled(tt)
		if err := tt.RightClick("宝船"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if scene == "song-menu-highlight" {
			tt.Key(0, ui.KeyDown)
			tt.Frame()
		}
	case "playlist-menu":
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	case "sidebar-menu":
		tt.Scroll(ui.Point{X: 110, Y: float32(h) * 0.45}, 0, 200)
		settled(tt)
		if err := tt.Focus("睡前"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if err := tt.RightClick("睡前"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	case "queue-menu":
		if err := tt.Click(Tf("Queue Actions: %s", "Northern Lights")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	case "clear-menu":
		if err := tt.Click(T("Clear Upcoming Songs")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	case "stage-menu":
		if err := tt.Click(T("Stage Style")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	}
	return tt
}

func TestArcMenusFrames(t *testing.T) {
	dir := framesDir(t)
	scenes := []string{
		"source", "notifications", "search-history", "search-suggest", "search-query",
		"song-menu", "playlist-menu", "sidebar-menu", "queue-menu", "clear-menu", "stage-menu",
	}
	for _, scene := range scenes {
		for _, size := range [][2]int{{900, 600}, {640, 420}} {
			for _, dark := range []bool{false, true} {
				for _, scale := range []float32{0, 2} {
					_, tt := menuFrameTester(t, scene, size[0], size[1], dark, scale)
					theme := "light"
					if dark {
						theme = "dark"
					}
					name := fmt.Sprintf("arc-menu-%s-%dx%d-%s-%s.png", scene, size[0], size[1], theme, settingsScaleSuffix(scale))
					saveFrame(t, dir, name, tt.Image())
				}
			}
		}
	}
	// 150% rounding samples.
	for _, sample := range []struct {
		scene string
		w, h  int
		dark  bool
	}{
		{"source", 900, 600, false},
		{"notifications", 900, 600, true},
		{"search-history", 640, 420, false},
		{"search-suggest", 640, 420, true},
		{"song-menu", 900, 600, false},
		{"stage-menu", 640, 420, true},
	} {
		_, tt := menuFrameTester(t, sample.scene, sample.w, sample.h, sample.dark, 1.5)
		theme := "light"
		if sample.dark {
			theme = "dark"
		}
		saveFrame(t, dir, fmt.Sprintf("arc-menu-%s-%dx%d-%s-150.png", sample.scene, sample.w, sample.h, theme), tt.Image())
	}
	// Long lists scrolled to the end with PageDown from the search input.
	for _, scene := range []string{"search-history", "search-suggest"} {
		for _, dark := range []bool{false, true} {
			_, tt := menuFrameTester(t, scene, 640, 420, dark, 2)
			tt.Key(0, ui.KeyPageDown)
			tt.Frame()
			theme := "light"
			if dark {
				theme = "dark"
			}
			saveFrame(t, dir, fmt.Sprintf("arc-menu-%s-640x420-%s-200-bottom.png", scene, theme), tt.Image())
		}
	}
	// Explicit keyboard highlight and focus rows.
	for _, sample := range []struct {
		scene string
		w, h  int
		dark  bool
		scale float32
	}{
		{"source-focus", 900, 600, false, 0},
		{"source-focus", 900, 600, true, 0},
		{"source-focus", 640, 420, true, 2},
		{"notifications-empty", 900, 600, false, 0},
		{"notifications-empty", 900, 600, true, 0},
		{"notifications-empty", 640, 420, true, 2},
		{"song-menu-highlight", 900, 600, false, 0},
		{"song-menu-highlight", 900, 600, true, 0},
		{"song-menu-highlight", 640, 420, true, 2},
	} {
		_, tt := menuFrameTester(t, sample.scene, sample.w, sample.h, sample.dark, sample.scale)
		theme := "light"
		if sample.dark {
			theme = "dark"
		}
		saveFrame(t, dir, fmt.Sprintf("arc-menu-%s-%dx%d-%s-%s.png", sample.scene, sample.w, sample.h, theme, settingsScaleSuffix(sample.scale)), tt.Image())
	}
	// Wallpaper and glass backgrounds stay behind opaque popovers.
	for _, scene := range []string{"notifications-wallpaper", "notifications-glass"} {
		for _, dark := range []bool{false, true} {
			_, tt := menuFrameTester(t, scene, 900, 600, dark, 0)
			theme := "light"
			if dark {
				theme = "dark"
			}
			saveFrame(t, dir, fmt.Sprintf("arc-menu-%s-900x600-%s-100.png", scene, theme), tt.Image())
		}
	}
}
