package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/netease"
	"github.com/YisuCoder/Lite-Music/internal/qqmusic"
)

func arcSettingsPages() []struct{ id, title string } {
	return []struct{ id, title string }{
		{"general", T("General")},
		{"appearance", T("Appearance")},
		{"desktop-lyrics", T("Desktop Lyrics")},
		{"sources", T("Music Sources")},
		{"shortcuts", T("Keyboard Shortcuts")},
		{"playback", T("Playback")},
		{"cache", T("Cache")},
		{"podcasts", T("Podcasts")},
		{"experiments", T("Experiments")},
	}
}

func arcSettingsAvailable(t *testing.T) {
	t.Helper()
	oldDesktop := desktopLyricsAvailable
	desktopLyricsAvailable = func() bool { return true }
	t.Cleanup(func() { desktopLyricsAvailable = oldDesktop })
	oldCaptions := captionsAvailable
	captionsAvailable = func() bool { return true }
	t.Cleanup(func() { captionsAvailable = oldCaptions })
}

func arcSettingsText(t *testing.T, tt *ui.Tester, text string) ui.Rect {
	t.Helper()
	b, ok := tt.Find(text)
	if !ok {
		t.Fatalf("text %q not found among %q", text, tt.Texts())
	}
	return b
}

func arcSettingsButton(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("button %q not found", name)
	}
	return info.Bounds
}

func arcSettingsRealSources(t *testing.T) *app {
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

// Every settings page keeps its heading inside the paper panel and avoids
// horizontal overflow at both sizes, both themes and all four text scales.
func TestArcSettingsGeometryAndIdle(t *testing.T) {
	arcSettingsAvailable(t)
	for _, page := range arcSettingsPages() {
		for _, size := range [][2]int{{780, 640}, {640, 420}} {
			for _, dark := range []bool{false, true} {
				for _, scale := range []float32{0, 1.25, 1.5, 2} {
					a := settingsFrameApp(page.id)
					tt := newTesterWith(t, a.settingsView, float32(size[0]), float32(size[1]), ui.TesterOptions{Dark: dark})
					if scale > 0 {
						tt.SetPreferences(ui.Preferences{TextScale: scale})
					}
					settled(tt)
					tt.Advance(time.Second)
					tt.Frame()
					if tt.FrameRequested() {
						t.Fatalf("%s %dx%d scale %v: idle settings view requested frames", page.id, size[0], size[1], scale)
					}
					heading, ok := tt.AccessByRole(ui.RoleHeading, page.title)
					if !ok {
						t.Fatalf("%s %dx%d scale %v: heading %q missing; texts=%q", page.id, size[0], size[1], scale, page.title, tt.Texts())
					}
					sidebarRight := settingsSidebarWidthFor(float32(size[0]))
					if heading.Bounds.W <= 0 || heading.Bounds.X < sidebarRight-0.5 || heading.Bounds.X+heading.Bounds.W > float32(size[0])+0.5 {
						t.Fatalf("%s %dx%d scale %v: heading outside panel: %+v", page.id, size[0], size[1], scale, heading.Bounds)
					}
					if nav, ok := tt.AccessByRole(ui.RoleNavigation, T("Settings")); !ok || nav.Bounds.X < -0.5 || nav.Bounds.X+nav.Bounds.W > sidebarRight+0.5 {
						t.Fatalf("%s %dx%d scale %v: navigation outside sidebar: %+v", page.id, size[0], size[1], scale, nav.Bounds)
					}
					for _, node := range tt.AccessAll() {
						b := node.Bounds
						if b.W <= 0 || b.H <= 0 {
							continue
						}
						if b.X < -0.5 || b.X+b.W > float32(size[0])+0.5 || b.Y+b.H > float32(size[1])+0.5 {
							t.Fatalf("%s %dx%d scale %v: %q (%v) overflows window: %+v", page.id, size[0], size[1], scale, node.Name, node.Role, b)
						}
					}
					tt.Close()
				}
			}
		}
	}
}

// Responsive settings rows stack below their labels when the row cannot keep
// both columns, and controls scale with the system text preference.
func TestArcSettingsResponsiveRowsAndTextScale(t *testing.T) {
	arcSettingsAvailable(t)
	rowPage := func(w, h int, scale float32, page string) (*app, *ui.Tester) {
		a := settingsFrameApp(page)
		a.settingsPage = page
		a.settings.path = filepath.Join(t.TempDir(), "settings.json")
		tt := newTesterWith(t, a.settingsView, float32(w), float32(h), ui.TesterOptions{Dark: false})
		if scale > 0 {
			tt.SetPreferences(ui.Preferences{TextScale: scale})
		}
		settled(tt)
		return a, tt
	}
	row := func(w, h int, scale float32) (*app, *ui.Tester) {
		return rowPage(w, h, scale, "general")
	}
	inspect := func(tt *ui.Tester) (label, selectBox ui.Rect, trigger ui.AccessInfo, ok bool) {
		label, ok = tt.Find(T("Language"))
		if !ok {
			return label, selectBox, trigger, false
		}
		trigger, ok = tt.AccessByRole(ui.RolePopUpButton, T("Language"))
		return label, trigger.Bounds, trigger, ok
	}
	_, wide := row(780, 640, 0)
	label, trigger, _, ok := inspect(wide)
	if !ok {
		t.Fatal("language select missing")
	}
	if !(label.X < trigger.X && label.Y < trigger.Y+trigger.H && trigger.Y < label.Y+label.H) {
		t.Fatalf("780@100%% language row is not two columns: label=%+v trigger=%+v", label, trigger)
	}
	_, narrow := row(640, 420, 0)
	label, trigger, _, ok = inspect(narrow)
	if !ok {
		t.Fatal("language select missing at minimum size")
	}
	if trigger.Y < label.Y+label.H || trigger.X > label.X+label.W {
		t.Fatalf("640@100%% language control stayed beside label: label=%+v trigger=%+v", label, trigger)
	}
	if trigger.W < 300 {
		t.Fatalf("stacked minimum select did not take the row width: %+v", trigger)
	}
	_, scaled := row(780, 640, 1.25)
	label, trigger, _, ok = inspect(scaled)
	if !ok {
		t.Fatal("language select missing at 125%")
	}
	if trigger.Y < label.Y+label.H {
		t.Fatalf("780@125%% long choices did not stack under label: label=%+v trigger=%+v", label, trigger)
	}

	_, base := row(780, 640, 0)
	_, bigger := row(780, 640, 2)
	baseHeading, _ := base.AccessByRole(ui.RoleHeading, T("General"))
	bigHeading, _ := bigger.AccessByRole(ui.RoleHeading, T("General"))
	if bigHeading.Bounds.H < baseHeading.Bounds.H*1.5 {
		t.Fatalf("heading did not scale: %v -> %v", baseHeading.Bounds.H, bigHeading.Bounds.H)
	}
	baseLabel, _ := base.AccessByRole(ui.RoleText, T("Language"))
	bigLabel, _ := bigger.AccessByRole(ui.RoleText, T("Language"))
	if bigLabel.Bounds.H < baseLabel.Bounds.H*1.5 {
		t.Fatalf("row label did not scale: %v -> %v", baseLabel.Bounds.H, bigLabel.Bounds.H)
	}
	baseTrigger, _ := base.AccessByRole(ui.RolePopUpButton, T("Language"))
	bigTrigger, _ := bigger.AccessByRole(ui.RolePopUpButton, T("Language"))
	// Control chrome keeps fixed padding, so compare the text-driven growth
	// instead of requiring an exact multiple after font metric rounding.
	if bigTrigger.Bounds.H-baseTrigger.Bounds.H < 10 {
		t.Fatalf("select control did not grow with text: %v -> %v", baseTrigger.Bounds.H, bigTrigger.Bounds.H)
	}
	_, appearanceBase := rowPage(780, 640, 0, "appearance")
	_, appearanceBig := rowPage(780, 640, 2, "appearance")
	baseAppearance, ok := appearanceBase.AccessByRole(ui.RoleRadio, T("System"))
	if !ok {
		t.Fatal("appearance segment missing")
	}
	bigAppearance, ok := appearanceBig.AccessByRole(ui.RoleRadio, T("System"))
	if !ok {
		t.Fatal("appearance segment missing at 200%")
	}
	if bigAppearance.Bounds.H-baseAppearance.Bounds.H < 8 {
		t.Fatalf("appearance segment did not scale with text: %v -> %v", baseAppearance.Bounds.H, bigAppearance.Bounds.H)
	}
	if _, ok := appearanceBase.AccessByRole(ui.RoleRadio, T("Dark")); !ok {
		t.Fatal("Dark appearance segment missing")
	}
	_, tight := rowPage(640, 420, 2, "appearance")
	for _, label := range []string{T("System"), T("Light"), T("Dark")} {
		info, ok := tight.AccessByRole(ui.RoleRadio, label)
		if !ok {
			t.Fatalf("appearance option %q missing at 640x420@200%%", label)
		}
		need := measureTextWidth(label, 26) + 24
		if info.Bounds.W+0.5 < need {
			t.Fatalf("appearance option %q truncated at 640x420@200%%: width=%.1f need=%.1f", label, info.Bounds.W, need)
		}
	}

	// Button controls stay natural width when stacked, so they wrap as whole
	// buttons rather than stretching across the paper.
	_, min := row(640, 420, 0)
	tt := min
	scroll := func(name string) {
		t.Helper()
		for range 3 {
			tt.Scroll(ui.Point{X: 480, Y: 300}, 0, 400)
			settled(tt)
		}
	}
	scroll(T("Wallpaper"))
	choose := arcSettingsButton(t, tt, T("Choose Wallpaper"))
	if choose.W >= 300 {
		t.Fatalf("stacked action button stretched across the row: %+v", choose)
	}

	// A toggle row keeps its switch beside the text while 140×S remains.
	playback := settingsFrameApp("playback")
	playback.settingsPage = "playback"
	toggleTT := newTesterWith(t, playback.settingsView, 640, 420, ui.TesterOptions{Dark: false})
	settled(toggleTT)
	for range 3 {
		toggleTT.Scroll(ui.Point{X: 360, Y: 260}, 0, 300)
		settled(toggleTT)
	}
	switchInfo, ok := toggleTT.AccessByRole(ui.RoleSwitch, T("Top Comments in Quiet Parts"))
	if !ok {
		t.Fatal("comment toggle missing")
	}
	toggleLabel, ok := toggleTT.AccessByRole(ui.RoleText, T("Top Comments in Quiet Parts"))
	if !ok {
		t.Fatal("comment toggle label missing")
	}
	if !(switchInfo.Bounds.X > toggleLabel.Bounds.X && switchInfo.Bounds.Y < toggleLabel.Bounds.Y+toggleLabel.Bounds.H && toggleLabel.Bounds.Y < switchInfo.Bounds.Y+switchInfo.Bounds.H) {
		t.Fatalf("640@100%% toggle wrapped despite retaining 140 DIP text: label=%+v switch=%+v", toggleLabel.Bounds, switchInfo.Bounds)
	}
}

// Wallpaper and update changes reserve stable slots at the minimum window.
func TestArcSettingsFeedbackAndUpdateStability(t *testing.T) {
	arcSettingsAvailable(t)
	a := settingsFrameApp("general")
	a.settingsPage = "general"
	a.settings.Wallpaper = "wallpaper.jpg"
	tt := newTesterWith(t, a.settingsView, 640, 420, ui.TesterOptions{Dark: false})
	settled(tt)
	tt.Scroll(ui.Point{X: 480, Y: 300}, 0, 400)
	settled(tt)
	before := arcSettingsButton(t, tt, T("Choose Wallpaper"))
	a.wallpaper.err = "Couldn't load wallpaper: unsupported image format"
	a.modelChanged()
	settled(tt)
	after := arcSettingsButton(t, tt, T("Choose Wallpaper"))
	if before != after {
		t.Fatalf("wallpaper error moved actions: before=%+v after=%+v", before, after)
	}
	if !tt.HasText(a.wallpaper.err) {
		t.Fatal("wallpaper error not shown")
	}

	upd := settingsFrameApp("general")
	upd.settingsPage = "general"
	upd.upd.downloading, upd.upd.progress, upd.upd.version = true, 0.42, "0.4.0"
	ut := newTesterWith(t, upd.settingsView, 640, 420, ui.TesterOptions{Dark: true})
	ut.SetPreferences(ui.Preferences{TextScale: 2})
	settled(ut)
	for range 2 {
		ut.Scroll(ui.Point{X: 320, Y: 220}, 0, 10000)
		settled(ut)
	}
	// Move from downloading to an error and ensure Retry occupies the same
	// reserved action slot and no fixed 92 DIP width remains.
	beforeStatus := arcSettingsText(t, ut, "Downloading version 0.4.0…")
	upd.upd.downloading, upd.upd.err = false, "Couldn't check for updates."
	upd.bumpUpdate()
	settled(ut)
	retry := arcSettingsButton(t, ut, T("Retry"))
	if retry.W <= 0 || retry.X+retry.W > 632 {
		t.Fatalf("retry button outside minimum panel: %+v", retry)
	}
	afterStatus := arcSettingsText(t, ut, "Couldn't check for updates.")
	if afterStatus.Y != beforeStatus.Y {
		t.Fatalf("update status moved: %v -> %v", beforeStatus.Y, afterStatus.Y)
	}
	if !strings.Contains(strings.Join(ut.Texts(), "|"), "Couldn't check for updates.") {
		t.Fatal("update error missing")
	}
}

// Shortcut feedback stays inside its two-line slot, names the affected action,
// and the Retry reserve prevents layout shifts on registration failure.
func TestArcSettingsShortcutFeedbackAndRetrySlot(t *testing.T) {
	arcSettingsAvailable(t)
	fakeGlobalShortcuts(t)
	a := newTestApp()
	a.settingsPage = "shortcuts"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{Dark: false})
	settled(tt)
	playRow := arcSettingsButton(t, tt, Tf("Change shortcut for %s", T("Play/Pause")))
	if err := tt.Click(Tf("Change shortcut for %s", T("Shuffle"))); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !tt.HasExactText(Tf("%s: %s", T("Shuffle"), T("Esc cancels · Backspace clears"))) {
		t.Fatalf("recording hint missing action name: %q", tt.Texts())
	}
	if got := arcSettingsButton(t, tt, Tf("Change shortcut for %s", T("Play/Pause"))); got != playRow {
		t.Fatalf("recording hint moved rows: %+v -> %+v", playRow, got)
	}
	tt.Key(0, ui.KeyA)
	settled(tt)
	if !tt.HasExactText(Tf("%s: %s", T("Shuffle"), T("Use a modifier combination or a function key"))) {
		t.Fatalf("shortcut error feedback missing concise reason: %q", tt.Texts())
	}
	if got := arcSettingsButton(t, tt, Tf("Change shortcut for %s", T("Play/Pause"))); got != playRow {
		t.Fatalf("shortcut error moved rows: %+v -> %+v", playRow, got)
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)

	// Healthy global actions reserve the Retry slot so failure changes no
	// button bounds, even at the minimum window and 200% text.
	healthy := newTestApp()
	healthy.settingsPage = "shortcuts"
	healthy.settings.GlobalShortcuts = map[string]keyBinding{"play": {"P", ui.Ctrl | ui.Alt}}
	healthy.applyGlobalShortcuts()
	healthy.settingsShortcutSeen = true
	healthy.settingsShortcutTab = 1
	ht := newTesterWith(t, healthy.settingsView, 640, 420, ui.TesterOptions{Dark: true})
	ht.SetPreferences(ui.Preferences{TextScale: 2})
	settled(ht)
	clearBefore := arcSettingsButton(t, ht, T("Remove all global shortcuts"))
	rowBefore := arcSettingsButton(t, ht, Tf("Change global shortcut for %s", T("Play/Pause")))
	if _, ok := ht.AccessByRole(ui.RoleButton, T("Retry global shortcuts")); ok {
		t.Fatal("healthy global shortcuts show Retry")
	}

	oldRegister, oldUnregister := registerGlobalShortcut, unregisterGlobalShortcut
	registerGlobalShortcut = func(string, func()) error { return errors.New("Hot key is already registered.") }
	unregisterGlobalShortcut = func(string) {}
	t.Cleanup(func() { registerGlobalShortcut, unregisterGlobalShortcut = oldRegister, oldUnregister })

	failed := newTestApp()
	failed.settingsPage = "shortcuts"
	failed.settings.GlobalShortcuts = map[string]keyBinding{"play": {"P", ui.Ctrl | ui.Alt}}
	failed.applyGlobalShortcuts()
	failed.settingsShortcutSeen = true
	failed.settingsShortcutTab = 1
	ft := newTesterWith(t, failed.settingsView, 640, 420, ui.TesterOptions{Dark: true})
	ft.SetPreferences(ui.Preferences{TextScale: 2})
	settled(ft)
	retry := arcSettingsButton(t, ft, T("Retry global shortcuts"))
	if retry.W <= 0 || retry.Y+retry.H > 420 {
		t.Fatalf("Retry global shortcuts not visible in the minimum window: %+v", retry)
	}
	errText := Tf("%s: %s", T("Play/Pause"), T("Shortcut is in use"))
	rect := arcSettingsText(t, ft, errText)
	if rect.W <= 0 || rect.Y+rect.H > 420 {
		t.Fatalf("shortcut error not visible in the minimum window: %+v", rect)
	}
	if row := arcSettingsButton(t, ft, Tf("Change global shortcut for %s", T("Play/Pause"))); row.Y+row.H > 420 {
		t.Fatalf("first editable shortcut row not fully visible at 640x420@200%%: %+v", row)
	}
	if got := arcSettingsButton(t, ft, T("Remove all global shortcuts")); got != clearBefore {
		t.Fatalf("Retry appearance shifted Clear All: %+v -> %+v", clearBefore, got)
	}
	if got := arcSettingsButton(t, ft, Tf("Change global shortcut for %s", T("Play/Pause"))); got != rowBefore {
		t.Fatalf("Retry appearance shifted shortcut rows: %+v -> %+v", rowBefore, got)
	}

	// Multiple failures include the count and follow the focused failing row.
	multi := newTestApp()
	multi.settingsPage = "shortcuts"
	multi.settings.GlobalShortcuts = map[string]keyBinding{
		"play": {"P", ui.Ctrl | ui.Alt},
		"next": {"N", ui.Ctrl | ui.Alt},
	}
	multi.applyGlobalShortcuts()
	multi.settingsShortcutSeen = true
	multi.settingsShortcutTab = 1
	mt := newTesterWith(t, multi.settingsView, 780, 640, ui.TesterOptions{Dark: false})
	settled(mt)
	both := Tf("%d shortcuts failed: %s", 2, Tf("%s: %s", T("Play/Pause"), T("Shortcut is in use")))
	if !mt.HasExactText(both) {
		t.Fatalf("multiple failures missing count/current reason: %q", mt.Texts())
	}
	if err := mt.Focus(Tf("Change global shortcut for %s", T("Next"))); err != nil {
		t.Fatal(err)
	}
	settled(mt)
	nextReason := Tf("%d shortcuts failed: %s", 2, Tf("%s: %s", T("Next"), T("Shortcut is in use")))
	if !mt.HasExactText(nextReason) {
		t.Fatalf("focusing another failed row did not show its reason: %q", mt.Texts())
	}
}

// Desktop lyrics settings use the shared segmented and hex controls, preserve
// the previous valid color on invalid input, and keep the error slot stable.
func TestArcSettingsDesktopLyricsControlsAndHex(t *testing.T) {
	arcSettingsAvailable(t)
	a := settingsFrameApp("desktop-lyrics")
	a.settings.DesktopLyricsColor = "custom"
	a.settings.DesktopLyricsCustomColor = "#86afca"
	a.settings.DesktopLyricsSingle = true
	a.settings.DesktopLyricsAppearance = "dark"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{Dark: false})
	settled(tt)

	lines, ok := tt.AccessByRole(ui.RoleRadio, T("Two Lines"))
	if !ok {
		t.Fatal("two-line segment missing")
	}
	tt.ClickAt(ui.Point{X: lines.Bounds.X + lines.Bounds.W/2, Y: lines.Bounds.Y + lines.Bounds.H/2})
	settled(tt)
	if a.settings.DesktopLyricsSingle {
		t.Fatal("Two Lines segment did not update the setting")
	}
	light, ok := tt.AccessByRole(ui.RoleRadio, T("Light"))
	if !ok {
		t.Fatal("Light appearance segment missing")
	}
	tt.ClickAt(ui.Point{X: light.Bounds.X + light.Bounds.W/2, Y: light.Bounds.Y + light.Bounds.H/2})
	settled(tt)
	if a.settings.DesktopLyricsAppearance != "light" {
		t.Fatalf("Light segment set appearance %q", a.settings.DesktopLyricsAppearance)
	}

	anchor := arcSettingsText(t, tt, T("Always on Top"))
	settingsClickTextField(t, tt, T("Custom Lyrics Color"), 780, 640)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12AbEf")
	settled(tt)
	if a.settings.DesktopLyricsCustomColor != "#12abef" {
		t.Fatalf("valid hex not normalized/saved: %q", a.settings.DesktopLyricsCustomColor)
	}
	if tt.HasExactText(T("Enter #rrggbb")) {
		t.Fatal("valid hex kept the error")
	}
	if !tt.Focused(T("Custom Lyrics Color")) {
		t.Fatal("valid hex saved while typing lost input focus")
	}

	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#notrgb")
	settled(tt)
	if a.settings.DesktopLyricsCustomColor != "#12abef" {
		t.Fatalf("invalid complete hex overwrote the color: %q", a.settings.DesktopLyricsCustomColor)
	}
	if !tt.HasExactText(T("Enter #rrggbb")) {
		t.Fatal("invalid hex did not show the fixed error slot")
	}
	if got := arcSettingsText(t, tt, T("Always on Top")); got != anchor {
		t.Fatalf("hex error moved controls: %+v -> %+v", anchor, got)
	}

	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12")
	settled(tt)
	if a.settings.DesktopLyricsCustomColor != "#12abef" {
		t.Fatalf("incomplete draft overwrote the color: %q", a.settings.DesktopLyricsCustomColor)
	}
	if tt.HasExactText(T("Enter #rrggbb")) {
		t.Fatal("short draft reported an error before blur/submit")
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if !tt.HasExactText(T("Enter #rrggbb")) {
		t.Fatal("Enter on an incomplete hex did not report the error")
	}
	if got := arcSettingsText(t, tt, T("Always on Top")); got != anchor {
		t.Fatalf("submitted incomplete hex moved controls: %+v -> %+v", anchor, got)
	}

	// Leaving the field with an incomplete draft validates it in place.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12")
	settled(tt)
	if err := tt.Focus(T("Choose Lyrics Color")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !tt.HasExactText(T("Enter #rrggbb")) {
		t.Fatal("blurring an incomplete hex did not report the error")
	}
	if a.settings.DesktopLyricsCustomColor != "#12abef" {
		t.Fatalf("blur overwrote the last valid color: %q", a.settings.DesktopLyricsCustomColor)
	}

	// The color well opens and returns the focus on Escape.
	if err := tt.Focus(T("Choose Lyrics Color")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if !tt.Focused(T("Choose Lyrics Color")) {
		t.Fatal("ColorWell did not return focus after Escape")
	}

	// Fix the input, then verify the saved file is not corrupted by stale drafts.
	settingsClickTextField(t, tt, T("Custom Lyrics Color"), 780, 640)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#86AFCA")
	settled(tt)
	if a.settings.DesktopLyricsCustomColor != "#86afca" || tt.HasExactText(T("Enter #rrggbb")) {
		t.Fatalf("final valid hex did not clear the error: %q", a.settings.DesktopLyricsCustomColor)
	}
	data, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "#86afca") {
		t.Fatalf("saved settings missing normalized color: %s", data)
	}
}

// Real built-in sources keep their actions and single theme tile, wrap at the
// minimum window, and do not change user preferences when the theme changes.
func TestArcSettingsSourcesAndPreferences(t *testing.T) {
	arcSettingsAvailable(t)
	a := arcSettingsRealSources(t)
	tt := newTesterWith(t, a.settingsView, 640, 420, ui.TesterOptions{Dark: false})
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	for _, name := range []string{T("Rescan"), T("Add Folder…")} {
		b := arcSettingsButton(t, tt, name)
		if b.W <= 0 || b.X < settingsSidebarCompactWidth || b.X+b.W > 640 || b.W >= 320 {
			t.Fatalf("%s button clipped or stretched at 640@200%%: %+v", name, b)
		}
	}
	localTitle := arcSettingsText(t, tt, T("Local Files"))
	rescan := arcSettingsButton(t, tt, T("Rescan"))
	if rescan.Y < localTitle.Y+localTitle.H {
		t.Fatalf("minimum source actions stayed beside title: title=%+v rescan=%+v", localTitle, rescan)
	}

	// The source tile uses the theme surface with an accent icon, not a
	// baked-in gradient.
	plain := newTestApp()
	plain.settingsPage = "sources"
	pt := newTesterWith(t, plain.settingsView, 780, 640, ui.TesterOptions{Dark: false})
	settled(pt)
	nameBox := arcSettingsText(t, pt, "fake")
	img := pt.Image()
	x := int(nameBox.X) - 14 - sourceTileSize + 5
	y := int(nameBox.Y + nameBox.H/2)
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		t.Fatalf("source tile sample outside image: %d,%d from %+v", x, y, nameBox)
	}
	got := img.RGBAAt(x, y)
	want := paletteFor(&ui.Theme{Dark: false}).surface
	if got.R != want.R || got.G != want.G || got.B != want.B {
		t.Fatalf("source tile no longer uses theme surface: got %v want %v", got, want)
	}

	// Settings chrome follows theme/material/high-contrast without rewriting
	// any user preference.
	saved := settingsFrameApp("general")
	saved.settings.WindowMaterial = "glass"
	saved.settings.MaterialOpacity = 0.65
	saved.settings.WallpaperOpacity = 0.25
	saved.settings.DesktopLyricsSize = 40
	wantSaved := saved.settings
	st := newTesterWith(t, saved.settingsView, 780, 640, ui.TesterOptions{Dark: false})
	st.SetVibrancy(true)
	settled(st)
	st.SetDark(true)
	st.SetPreferences(ui.Preferences{TextScale: 1.5, HighContrast: true})
	st.SetVibrancy(false)
	settled(st)
	if !reflect.DeepEqual(saved.settings, wantSaved) {
		t.Fatalf("settings chrome rewrote preferences: %+v -> %+v", wantSaved, saved.settings)
	}
}

// The header and shortcut toolbar stay fixed while only the content scrolls.
func TestArcSettingsHeaderAndShortcutToolbarStayFixed(t *testing.T) {
	arcSettingsAvailable(t)
	a := settingsFrameApp("shortcuts")
	a.settingsPage = "shortcuts"
	tt := newTesterWith(t, a.settingsView, 640, 420, ui.TesterOptions{Dark: true})
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	title, ok := tt.AccessByRole(ui.RoleHeading, T("Keyboard Shortcuts"))
	if !ok {
		t.Fatal("shortcut page heading missing")
	}
	tabs := arcSettingsButton(t, tt, T("Global Shortcuts"))
	row := arcSettingsButton(t, tt, Tf("Change shortcut for %s", T("Play/Pause")))
	tt.Scroll(ui.Point{X: 450, Y: 320}, 0, 600)
	settled(tt)
	afterTitle, _ := tt.AccessByRole(ui.RoleHeading, T("Keyboard Shortcuts"))
	afterTabs := arcSettingsButton(t, tt, T("Global Shortcuts"))
	afterRow := arcSettingsButton(t, tt, Tf("Change shortcut for %s", T("Play/Pause")))
	if afterTitle.Bounds != title.Bounds {
		t.Fatalf("heading scrolled: %+v -> %+v", title.Bounds, afterTitle.Bounds)
	}
	if afterTabs != tabs {
		t.Fatalf("shortcut tabs scrolled: %+v -> %+v", tabs, afterTabs)
	}
	if afterRow.Y >= row.Y {
		t.Fatalf("shortcut content did not scroll: row %+v -> %+v", row, afterRow)
	}
	if tt.FrameRequested() {
		t.Fatal("scrolled settings view requested idle frames")
	}
}
