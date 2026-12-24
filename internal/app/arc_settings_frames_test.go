package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/netease"
	"github.com/11ximi/lite-music/internal/qqmusic"
)

func settingsFrameApp(page string) *app {
	a := newTestApp()
	a.settingsPage = page
	if page == "desktop-lyrics" {
		a.settings.DesktopLyricsColor = "custom"
		a.settings.DesktopLyricsCustomColor = "#86afca"
	}
	return a
}

func settingsFrameName(page string, w, h int, dark bool, scale float32) string {
	theme := "light"
	if dark {
		theme = "dark"
	}
	scaleName := "100"
	if scale > 0 {
		scaleName = fmt.Sprintf("%.0f", scale*100)
	}
	label := "base"
	if page == "" {
		label = "scene"
	} else {
		label = page
	}
	return fmt.Sprintf("arc-settings-%s-%dx%d-%s-%s.png", label, w, h, theme, scaleName)
}

func settingsClickTextField(t *testing.T, tt *ui.Tester, name string, w, h int) {
	t.Helper()
	for range 40 {
		info, ok := tt.AccessByRole(ui.RoleTextField, name)
		if ok && info.Bounds.W > 0 && info.Bounds.H > 0 &&
			info.Bounds.Y+info.Bounds.H+90 <= float32(h) {
			tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
			tt.Frame()
			return
		}
		tt.Scroll(ui.Point{X: float32(w) / 2, Y: float32(h) / 2}, 0, 80)
		settled(tt)
	}
	t.Fatalf("text field %q could not be brought into view", name)
}

func settingsFrameTester(t *testing.T, a *app, w, h int, dark bool, scale float32) *ui.Tester {
	t.Helper()
	tt := newTesterWith(t, a.settingsView, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	if scale > 0 {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
	}
	settled(tt)
	return tt
}

func TestArcSettingsFrames(t *testing.T) {
	dir := framesDir(t)
	oldDesktop := desktopLyricsAvailable
	desktopLyricsAvailable = func() bool { return true }
	defer func() { desktopLyricsAvailable = oldDesktop }()
	oldAutoStart := autoStartSupported
	autoStartSupported = true
	defer func() { autoStartSupported = oldAutoStart }()
	oldCaptions := captionsAvailable
	captionsAvailable = func() bool { return true }
	defer func() { captionsAvailable = oldCaptions }()

	pages := []string{"general", "appearance", "desktop-lyrics", "sources", "shortcuts", "playback", "cache", "podcasts", "experiments"}
	sizes := [][2]int{{780, 640}, {640, 420}}
	scales := []float32{0, 1.25, 1.5, 2}
	for _, page := range pages {
		for _, size := range sizes {
			for _, dark := range []bool{false, true} {
				for _, scale := range scales {
					a := settingsFrameApp(page)
					tt := settingsFrameTester(t, a, size[0], size[1], dark, scale)
					saveFrame(t, dir, settingsFrameName(page, size[0], size[1], dark, scale), tt.Image())
				}
			}
		}
	}

	// Search results and no-results at both the default and minimum window.
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settingsPage = "general"
		a.settingsQuery = "loudness"
		tt := settingsFrameTester(t, a, 780, 640, dark, 0)
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveFrame(t, dir, "arc-settings-search-"+theme+"-780x640.png", tt.Image())

		a = newTestApp()
		a.settingsPage = "general"
		a.settingsQuery = "zzzz"
		tt = settingsFrameTester(t, a, 780, 640, dark, 0)
		saveFrame(t, dir, "arc-settings-search-empty-"+theme+"-780x640.png", tt.Image())
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settingsPage = "shortcuts"
		a.settingsQuery = "Shuffle"
		tt := settingsFrameTester(t, a, 780, 640, dark, 0)
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveFrame(t, dir, "arc-settings-search-groups-"+theme+"-780x640.png", tt.Image())
	}
	a := newTestApp()
	a.settingsPage = "shortcuts"
	a.settingsQuery = "Shuffle"
	tt := settingsFrameTester(t, a, 640, 420, false, 2)
	saveFrame(t, dir, "arc-settings-search-groups-640x420-light-200.png", tt.Image())

	// Desktop lyrics custom hex validation and keyboard focus.
	for _, scene := range []struct {
		name  string
		dark  bool
		w, h  int
		scale float32
	}{
		{"custom-error", false, 780, 640, 0},
		{"custom-error", true, 780, 640, 0},
		{"custom-error", false, 640, 420, 2},
		{"custom-focus", true, 780, 640, 0},
	} {
		a := settingsFrameApp("desktop-lyrics")
		a.settings.path = filepath.Join(t.TempDir(), "settings.json")
		tt := settingsFrameTester(t, a, scene.w, scene.h, scene.dark, scene.scale)
		tt.Focus("Custom Lyrics Color")
		settingsClickTextField(t, tt, T("Custom Lyrics Color"), scene.w, scene.h)
		if scene.name == "custom-error" {
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("#notrgb")
			tt.Key(0, ui.KeyEnter)
		}
		settled(tt)
		theme := "light"
		if scene.dark {
			theme = "dark"
		}
		name := fmt.Sprintf("arc-settings-%s-%dx%d-%s-%s.png", scene.name, scene.w, scene.h, theme, settingsScaleSuffix(scene.scale))
		saveFrame(t, dir, name, tt.Image())
	}

	// Shortcut recording hint, inline error and occupied global hotkeys.
	record := newTestApp()
	record.settingsPage = "shortcuts"
	tt = settingsFrameTester(t, record, 780, 640, false, 0)
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	saveFrame(t, dir, "arc-settings-shortcut-recording-780x640-light.png", tt.Image())

	badRecord := newTestApp()
	badRecord.settingsPage = "shortcuts"
	tt = settingsFrameTester(t, badRecord, 780, 640, true, 0)
	if err := tt.Click("Change shortcut for Shuffle"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyA)
	settled(tt)
	saveFrame(t, dir, "arc-settings-shortcut-error-780x640-dark.png", tt.Image())

	saveRegister, saveUnregister := registerGlobalShortcut, unregisterGlobalShortcut
	registerGlobalShortcut = func(string, func()) error { return errors.New("Hot key is already registered.") }
	unregisterGlobalShortcut = func(string) {}
	t.Cleanup(func() {
		registerGlobalShortcut, unregisterGlobalShortcut = saveRegister, saveUnregister
	})
	occupied := newTestApp()
	occupied.settingsPage = "shortcuts"
	occupied.settings.GlobalShortcuts = map[string]keyBinding{"play": {"P", ui.Ctrl | ui.Alt}}
	occupied.applyGlobalShortcuts()
	occupied.settingsShortcutSeen = true
	occupied.settingsShortcutTab = 1
	tt = settingsFrameTester(t, occupied, 780, 640, true, 0)
	saveFrame(t, dir, "arc-settings-shortcut-global-error-780x640-dark.png", tt.Image())

	occupiedMin := newTestApp()
	occupiedMin.settingsPage = "shortcuts"
	occupiedMin.settings.GlobalShortcuts = map[string]keyBinding{"play": {"P", ui.Ctrl | ui.Alt}}
	occupiedMin.applyGlobalShortcuts()
	occupiedMin.settingsShortcutSeen = true
	occupiedMin.settingsShortcutTab = 1
	tt = settingsFrameTester(t, occupiedMin, 640, 420, true, 2)
	saveFrame(t, dir, "arc-settings-shortcut-global-error-640x420-dark-200.png", tt.Image())

	// Real sources: local folders with both actions, a long signed-in account
	// and an accountless QQ Music card.
	realSources := func(t *testing.T) *app {
		t.Helper()
		a := localApp(t)
		root := t.TempDir()
		first := filepath.Join(root, "Music", "Albums - Long Collection Folder")
		second := filepath.Join(root, "Music", "Live Recordings", "2026")
		if err := os.MkdirAll(first, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(second, 0o755); err != nil {
			t.Fatal(err)
		}
		a.local.AddFolders(first, second)
		for a.local.Scanning() {
			runtime.Gosched()
		}
		ne := netease.New(t.TempDir())
		t.Cleanup(func() { _ = ne.Close() })
		lib := addFake(a, ne)
		lib.account = &music.Account{ID: "1", Name: "Listener with a deliberately long account display name"}
		qq := qqmusic.New(t.TempDir(), nil)
		t.Cleanup(func() { _ = qq.Close() })
		addFake(a, qq)
		a.settingsPage = "sources"
		a.modelChanged()
		return a
	}
	for _, scene := range []struct {
		name  string
		w, h  int
		dark  bool
		scale float32
	}{
		{"real", 780, 900, false, 0},
		{"real", 780, 900, true, 0},
		{"real", 640, 420, false, 2},
		{"real", 640, 420, true, 2},
	} {
		a := realSources(t)
		tt := settingsFrameTester(t, a, scene.w, scene.h, scene.dark, scene.scale)
		theme := "light"
		if scene.dark {
			theme = "dark"
		}
		saveFrame(t, dir, fmt.Sprintf("arc-settings-sources-%s-%dx%d-%s-%s.png", scene.name, scene.w, scene.h, theme, settingsScaleSuffix(scene.scale)), tt.Image())
	}

	// Material, reduced transparency and high contrast stay on user preferences.
	for _, scene := range []struct {
		name string
		dark bool
		pref ui.Preferences
	}{
		{"glass", false, ui.Preferences{}},
		{"glass", true, ui.Preferences{}},
		{"high-contrast", false, ui.Preferences{HighContrast: true}},
		{"high-contrast", true, ui.Preferences{HighContrast: true}},
		{"reduced-transparency", true, ui.Preferences{ReduceTransparency: true}},
	} {
		a := newTestApp()
		a.settingsPage = "general"
		a.settings.WindowMaterial = "glass"
		a.settings.MaterialOpacity = 0.65
		tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{Dark: scene.dark})
		tt.SetVibrancy(scene.name == "glass")
		tt.SetPreferences(scene.pref)
		settled(tt)
		theme := "light"
		if scene.dark {
			theme = "dark"
		}
		saveFrame(t, dir, fmt.Sprintf("arc-settings-%s-%s-780x640.png", scene.name, theme), tt.Image())
	}

	// Update states at the default and minimum window with 200% text.
	mygo.App.SetVersion("0.3.1")
	t.Cleanup(func() { mygo.App.SetVersion("") })
	for _, scene := range []struct {
		name  string
		state updateState
		w, h  int
		dark  bool
		scale float32
	}{
		{"checking", updateState{checking: true}, 780, 640, false, 0},
		{"uptodate", updateState{upToDate: true}, 780, 640, true, 0},
		{"available", updateState{available: true, version: "0.4.0"}, 780, 640, false, 0},
		{"downloading", updateState{downloading: true, progress: 0.42, version: "0.4.0"}, 780, 640, false, 0},
		{"downloading", updateState{downloading: true, progress: 0.42, version: "0.4.0"}, 780, 640, true, 0},
		{"ready", updateState{ready: true, version: "0.4.0"}, 780, 640, false, 0},
		{"ready", updateState{ready: true, version: "0.4.0"}, 780, 640, true, 0},
		{"ready", updateState{ready: true, version: "0.4.0"}, 640, 420, false, 2},
		{"error", updateState{err: "Couldn't check for updates."}, 640, 420, true, 2},
	} {
		a := newTestApp()
		a.settingsPage = "general"
		a.upd = scene.state
		tt := settingsFrameTester(t, a, scene.w, scene.h, scene.dark, scene.scale)
		tt.Scroll(ui.Point{X: float32(scene.w) / 2, Y: float32(scene.h) / 2}, 0, 10000)
		settled(tt)
		tt.Scroll(ui.Point{X: float32(scene.w) / 2, Y: float32(scene.h) / 2}, 0, 10000)
		settled(tt)
		theme := "light"
		if scene.dark {
			theme = "dark"
		}
		saveFrame(t, dir, fmt.Sprintf("arc-settings-update-%s-%dx%d-%s-%s.png", scene.name, scene.w, scene.h, theme, settingsScaleSuffix(scene.scale)), tt.Image())
	}

	// Keyboard focus on the sidebar search field.
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settingsPage = "general"
		tt := settingsFrameTester(t, a, 780, 640, dark, 0)
		tt.Focus("Search Settings")
		settled(tt)
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveFrame(t, dir, "arc-settings-search-focus-"+theme+"-780x640.png", tt.Image())
	}
}

func settingsScaleSuffix(scale float32) string {
	if scale <= 0 {
		return "100"
	}
	return fmt.Sprintf("%.0f", scale*100)
}

func TestArcSettingsSaveErrorFrames(t *testing.T) {
	dir := framesDir(t)
	old := renameSettings
	t.Cleanup(func() { renameSettings = old })
	renameSettings = func(string, string) error { return errors.New("disk full") }
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings.path = filepath.Join(t.TempDir(), "settings.json")
		a.settingsPage = "appearance"
		tt := settingsFrameTester(t, a, 780, 640, dark, 0)
		if err := tt.Click("Accent #5e8bff"); err != nil {
			t.Fatal(err)
		}
		tt.MoveTo(ui.Point{X: 300, Y: 400})
		settled(tt)
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveFrame(t, dir, "arc-settings-save-error-780x640-"+theme+".png", tt.Image())
	}
}

func TestArcSettingsFontDropdownFrames(t *testing.T) {
	dir := framesDir(t)
	oldLang := i18n.Language()
	defer i18n.SetLanguage(oldLang)
	for _, lang := range []string{i18n.English, i18n.Chinese} {
		i18n.SetLanguage(lang)
		for _, dark := range []bool{false, true} {
			a := newTestApp()
			a.settingsPage = "appearance"
			a.settings.InterfaceFont = "0xProto Nerd Font"
			a.fontChoicesLoaded = true
			a.fontChoices = []string{
				"0xProto Nerd Font", "Arial", "Bahnschrift", "Calibri", "Cambria",
				"Cascadia Code", "Inter", "Noto Sans", "Segoe UI", "Source Sans",
			}
			a.openSettings()
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
			settled(tt)
			field, ok := tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
			if !ok {
				t.Fatal("interface font combobox missing")
			}
			tt.ClickAt(field.Bounds.Center())
			settled(tt)
			theme := "light"
			if dark {
				theme = "dark"
			}
			saveFrame(t, dir, "arc-settings-modal-font-dropdown-"+lang+"-"+theme+".png", tt.Image())
		}
	}
}
