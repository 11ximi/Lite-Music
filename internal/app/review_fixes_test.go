package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/netease"
	"github.com/YisuCoder/Lite-Music/internal/theme"
)

func TestReviewSettingsSwitchVisualState(t *testing.T) {
	a := newTestApp()
	a.settingsQuery = "Even Out Loudness"
	tt := newTester(t, a.settingsView, 780, 640)
	settled(tt)
	sw, ok := tt.AccessByRole(ui.RoleSwitch, T("Even Out Loudness"))
	if !ok {
		t.Fatal("normalize switch missing")
	}
	before := tt.Image()
	tt.ClickAt(sw.Bounds.Center())
	settled(tt)
	if !a.settings.Normalize {
		t.Fatal("switch did not update setting")
	}
	if changedPixels(before, tt.Image(), sw.Bounds) < 20 {
		t.Fatal("switch knob/track did not refresh visually")
	}
}

func TestReviewSettingsToastViewportRestoredAfterModal(t *testing.T) {
	a := newTestApp()
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	a.openSettings()
	settled(tt)
	dialog, ok := tt.AccessByRole(ui.RoleDialog, T("Settings"))
	if !ok {
		t.Fatal("settings dialog missing")
	}
	a.showSettingsToast("inside settings", false)
	settled(tt)
	inside := arcToastStatus(t, tt, "inside settings")
	if inside.X < dialog.Bounds.X-0.5 || inside.X+inside.W > dialog.Bounds.X+dialog.Bounds.W+0.5 {
		t.Fatalf("settings toast escaped dialog: toast=%+v dialog=%+v", inside, dialog.Bounds)
	}
	a.closeSettings()
	settled(tt)
	a.showToast("back on main", false)
	settled(tt)
	after := arcToastStatus(t, tt, "back on main")
	if after.Y <= inside.Y+20 || after.X < mainContentLeft()-0.5 {
		t.Fatalf("main toast kept settings anchors after closing modal: inside=%+v after=%+v", inside, after)
	}
}

func TestReviewWallTileClickAfterScroll(t *testing.T) {
	a, tt := wallApp(t, 300, 250)
	r := find(t, tt, "歌251")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if a.pl.Current() == nil || a.pl.Current().Name != "歌251" {
		t.Fatalf("clicked scrolled-away tile did not play: %+v", a.pl.Current())
	}
}

func TestReviewDialogScrollDoesNotEatSpace(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	checked := ui.NewSignal(false)
	open := ui.NewSignal(true)
	tt := newTester(t, func() {
		th := ui.LightTheme()
		applyTheme(th, a.pal)
		c := ui.Current()
		ui.Themed(th).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.DialogBase(open, func(backdrop, panel ui.Element) {
				panel.Key("probe").Label("Probe Dialog")
				a.dialogShell(c, a.pal, panel, 360, "probe-body", func() {
					ui.Box().Style(style.Height(800))
					ui.Checkbox(checked, "Agree").Key("agree")
				}, nil, func() {
					ui.ButtonBase().Key("ok").Label("OK").Style(style.Width(80), style.Height(40)).OnClick(func() {})
				})
			})
		})
	}, 480, 320)
	settled(tt)
	if err := tt.Focus("Agree"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !checked.Peek() {
		t.Fatal("space was swallowed by the scrollable dialog instead of toggling checkbox")
	}
}

func TestReviewPlayerBarResizeKeepsControlsVisible(t *testing.T) {
	a := newTestApp()
	a.volume = 0.5
	a.pl.Cue(framesTracks(a))
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	tt.Resize(880, 580)
	settled(tt)
	bar, ok := tt.AccessByRole(ui.RoleRegion, T("Playback"))
	if !ok || bar.Bounds.W > 880 || bar.Bounds.X < 0 {
		t.Fatalf("player bar outside resized window: %+v ok=%t", bar.Bounds, ok)
	}
	for _, label := range []string{T("Mute"), T("Queue"), T("Lyrics")} {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || info.Bounds.W <= 0 || info.Bounds.X < bar.Bounds.X-0.5 || info.Bounds.X+info.Bounds.W > bar.Bounds.X+bar.Bounds.W+0.5 {
			t.Fatalf("control %q clipped after shrinking: %+v bar=%+v ok=%t", label, info.Bounds, bar.Bounds, ok)
		}
	}
}

func TestReviewAsyncCoverRefreshes(t *testing.T) {
	a := newTestApp()
	a.pal = paletteFor(ui.LightTheme())
	tt := newTester(t, func() {
		th := ui.LightTheme()
		applyTheme(th, a.pal)
		ui.Themed(th).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.pal.bg)).Children(func() {
			ui.Box().Style(style.Padding(10)).Children(func() {
				a.cover("cover:async", 96, 38, 6)
			})
		})
	}, 100, 100)
	settled(tt)
	before := tt.Image()
	giveCover(a, "cover:async", coverImage(style.RGB(210, 50, 50), style.RGB(50, 210, 70)))
	settled(tt)
	if changedPixels(before, tt.Image(), ui.Rect{X: 0, Y: 0, W: 100, H: 100}) < 200 {
		t.Fatal("async-loaded cover never replaced its placeholder")
	}
}

func TestReviewThemePresetSemantics(t *testing.T) {
	base := paletteFor(&ui.Theme{Dark: false})
	nord := themePalette(base, "nord")
	nordTheme, _ := theme.Lookup("nord")
	if nord.danger != style.Hex(nordTheme.Danger) || nord.selected != style.Hex(nordTheme.Selection) {
		t.Fatalf("preset danger/selection overwritten: danger=%v selected=%v", nord.danger, nord.selected)
	}
	if unknown := themePalette(base, "not-a-theme"); unknown != base {
		t.Fatalf("unknown preset changed palette: %+v", unknown)
	}
	opaque := themePalette(base, "opaque-glass-light")
	if !opaque.opaque || opaque.contentPaper().A != 255 {
		t.Fatalf("opaque preset not opaque: %+v alpha=%d", opaque, opaque.contentPaper().A)
	}
	a := newTestApp()
	a.settings.ThemePreset = "opaque-glass"
	a.applyWindowMaterial()
	if a.material != "opaque" {
		t.Fatalf("opaque theme material = %q", a.material)
	}
}

func TestReviewSettingsLoadProtectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsAt(corrupt)
	if s.blocked == "" || s.save() == nil {
		t.Fatalf("corrupt settings were not protected: %+v", s)
	}
	if b, _ := os.ReadFile(corrupt); string(b) != "{broken" {
		t.Fatalf("corrupt settings overwritten: %q", b)
	}
	future := filepath.Join(dir, "future.json")
	if err := os.WriteFile(future, []byte(`{"version":99,"volume":0.4}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := loadSettingsAt(future)
	if f.blocked == "" || f.save() == nil {
		t.Fatalf("future settings were not protected: %+v", f)
	}
	if b, _ := os.ReadFile(future); string(b) != `{"version":99,"volume":0.4}` {
		t.Fatalf("future settings overwritten: %q", b)
	}
	// 空白路径保存仍是无害的测试模式。
	plain := defaultSettings()
	if err := plain.save(); err != nil {
		t.Fatalf("plain save failed: %v", err)
	}
}

func TestReviewSidebarCollapseStateReactive(t *testing.T) {
	a := newTestApp()
	a.mine = []music.Playlist{{ID: "m1", Name: "Mine", Mine: true}}
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	info, ok := tt.AccessByRole(ui.RoleDisclosure, T("My Playlists"))
	if !ok || !info.Expanded {
		t.Fatalf("playlist disclosure not expanded: %+v ok=%t", info, ok)
	}
	tt.ClickAt(info.Bounds.Center())
	settled(tt)
	info, ok = tt.AccessByRole(ui.RoleDisclosure, T("My Playlists"))
	if !ok || info.Expanded {
		t.Fatalf("playlist disclosure did not collapse: %+v ok=%t", info, ok)
	}
}

func TestReviewShortcutRecordingEscKeepsSettingsOpen(t *testing.T) {
	a := newTestApp()
	a.settingsPage = "shortcuts"
	a.openSettings()
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	if err := tt.Click(Tf("Change shortcut for %s", T("Shuffle"))); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if err := tt.Focus(T("Search Settings")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if !a.settingsOpen || a.shortcutRecording() {
		t.Fatalf("Esc while recording closed settings or left recording: open=%t editing=%q global=%q", a.settingsOpen, a.shortcutEditing, a.globalShortcutEditing)
	}
}

func TestReviewNetEaseRefreshButtonReloadsHome(t *testing.T) {
	a := newTestApp()
	a.library.id = netease.ID
	a.route = route{page: pageHome, src: netease.ID}
	a.library.home = &music.Browse{Sections: []music.Section{{Title: T("Recommended Playlists"), Playlists: []music.Playlist{{ID: "p1", Name: "Mix"}}}}}
	called := make(chan struct{}, 1)
	fake(a).home = func() (*music.Browse, error) {
		select {
		case called <- struct{}{}:
		default:
		}
		return a.library.home, nil
	}
	ch := posts(a)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	if err := tt.Click(T("Refresh Recommended Playlists")); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool {
		select {
		case <-called:
			return true
		default:
			return false
		}
	})
}

func TestReviewStageFinalWaitZero(t *testing.T) {
	lines := []lyrics.Line{{At: 0, End: time.Second, Text: "one", Words: []lyrics.Word{{Text: "one", Start: 0, End: time.Second}}}}
	if anim, wait := stageNextFrame(lines, 0, 10*time.Second, 0); anim || wait != 0 {
		t.Fatalf("finished lyric kept polling: anim=%t wait=%s", anim, wait)
	}
}

func TestReviewHistoryStaysBounded(t *testing.T) {
	a := newTestApp()
	for i := 0; i < maxHistory+10; i++ {
		a.open(route{page: pageSection, id: string(rune('a' + i%20)), query: string(rune('a' + i%20))})
	}
	if len(a.history) > maxHistory {
		t.Fatalf("history grew to %d past cap %d", len(a.history), maxHistory)
	}
}

func TestReviewDesktopLyricsColorPanelHidesWhenInactive(t *testing.T) {
	a := arcDesktopApp("dark", 26, false)
	a.settings.DesktopLyricsColor = "custom"
	tt := newTester(t, a.desktopLyricsView, 900, 220)
	settled(tt)
	arcDesktopHover(tt)
	if err := tt.Click("Text Color"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !a.desktop.colors {
		t.Fatal("color panel did not open")
	}
	tt.SetWindowActive(false)
	settled(tt)
	if a.desktop.colors {
		t.Fatal("color panel stayed open after desktop lyrics became inactive")
	}
}

func TestReviewPlayerBarMinimumWindowCompact(t *testing.T) {
	a := newTestApp()
	a.volume = 0.5
	a.pl.Cue(framesTracks(a))
	tt := newTester(t, a.view, 640, 420)
	settled(tt)
	bar, ok := tt.AccessByRole(ui.RoleRegion, T("Playback"))
	if !ok {
		t.Fatal("player bar missing at minimum window")
	}
	for _, label := range []string{T("Previous"), T("Play/Pause"), T("Next")} {
		info, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok || info.Bounds.W <= 0 || info.Bounds.X+info.Bounds.W > bar.Bounds.X+bar.Bounds.W+0.5 {
			t.Fatalf("compact transport %q outside bar: %+v bar=%+v ok=%t", label, info.Bounds, bar.Bounds, ok)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, T("Queue")); ok {
		t.Fatal("right tool group should hide at 640 wide instead of overlapping transport")
	}
}
