package app

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/i18n"
)

func TestArcSettingsSaveFailureIsSurfacedAndCleared(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	if err := a.settings.save(); err != nil {
		t.Fatal(err)
	}
	old := renameSettings
	t.Cleanup(func() { renameSettings = old })
	renameSettings = func(string, string) error { return errors.New("disk full") }

	a.settingsPage = "appearance"
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{})
	settled(tt)
	if err := tt.Click("Accent #5e8bff"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settings.AccentColor != "#5e8bff" {
		t.Fatalf("accent change was not applied: %q", a.settings.AccentColor)
	}
	if a.settingsSaveErr != "disk full" {
		t.Fatalf("save error not retained: %q", a.settingsSaveErr)
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, T("Couldn't save settings")); !ok {
		t.Fatalf("footer did not show the save error: %q", tt.Texts())
	}
	if !tt.HasText(Tf("Couldn't save settings: %s", "disk full")) {
		t.Fatalf("save failure toast missing: %q", tt.Texts())
	}

	renameSettings = old
	if err := tt.Click("Accent #8b7cff"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settingsSaveErr != "" {
		t.Fatalf("successful save did not clear the error: %q", a.settingsSaveErr)
	}
	if tt.HasText("All changes saved") {
		t.Fatalf("healthy footer should stay quiet: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, T("Couldn't save settings")); ok {
		t.Fatal("save error footer remained after a successful save")
	}
}

func TestArcInterfaceFontValidationAndStack(t *testing.T) {
	for _, bad := range []string{"Bad,Font", "Bad;Font", `Bad"Font`, "Bad\nFont", strings.Repeat("x", 65)} {
		if validInterfaceFont(bad) {
			t.Errorf("invalid font accepted: %q", bad)
		}
		if got := interfaceFontStack(bad); got != "" {
			t.Errorf("invalid font entered the theme stack: %q -> %q", bad, got)
		}
	}
	good := "Test Interface Font"
	if !validInterfaceFont(good) {
		t.Fatalf("valid font rejected: %q", good)
	}
	if got := interfaceFontStack(good); got != good+", "+uiFallbackFont {
		t.Fatalf("font stack = %q", got)
	}
	if got := interfaceFontStackFor("linux", "  "); got != "" {
		t.Fatalf("empty Linux font stack = %q", got)
	}
	if got := interfaceFontStackFor("windows", "  "); got != uiFallbackFont {
		t.Fatalf("empty Windows font stack = %q", got)
	}
	if !strings.HasPrefix(uiFallbackFont, "MiSans,") {
		t.Fatalf("Windows default font stack should start with MiSans: %q", uiFallbackFont)
	}

	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage = "appearance"
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{})
	settled(tt)
	field, ok := tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
	if !ok {
		t.Fatal("interface font field missing")
	}
	tt.ClickAt(field.Bounds.Center())
	tt.Type("Bad,Font")
	settled(tt)
	if err := tt.Click(T("Apply") + " " + T("Interface Font")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settings.InterfaceFont != "" {
		t.Fatalf("invalid font was saved: %q", a.settings.InterfaceFont)
	}
	if !tt.HasText("Invalid font name") {
		t.Fatalf("invalid font error missing: %q", tt.Texts())
	}

	field, _ = tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
	tt.ClickAt(field.Bounds.Center())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(good)
	settled(tt)
	if err := tt.Click(T("Apply") + " " + T("Interface Font")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.settings.InterfaceFont != good {
		t.Fatalf("valid font was not saved: %q", a.settings.InterfaceFont)
	}
	// 旧错误 Toast 会让位给下一次提示；指针离开视口后等它过期，再确认错误已清空。
	tt.MoveTo(ui.Point{X: 20, Y: 20})
	tt.Advance(10 * time.Second)
	tt.Frame()
	if tt.HasText("Invalid font name") {
		t.Fatalf("font error stayed after a valid apply: %q", tt.Texts())
	}
}

func TestArcSettingsMotionSettlesWithAndWithoutReduceMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		a := newTestApp()
		a.settings.path = filepath.Join(t.TempDir(), "settings.json")
		a.settingsPage = "general"
		tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{Dark: reduced})
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
		settled(tt)
		if err := tt.Click("Appearance"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if a.settingsPage != "appearance" {
			t.Fatalf("appearance navigation failed: %q", a.settingsPage)
		}
		if _, ok := tt.AccessByRole(ui.RoleHeading, T("Appearance")); !ok {
			t.Fatalf("appearance heading missing: %q", tt.Texts())
		}
		if tt.FrameRequested() {
			t.Fatal("page transition left an idle frame request")
		}

		if err := tt.Click("Playback"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if err := tt.Click(T("Even Out Loudness")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if !a.settings.Normalize {
			t.Fatal("normalize switch did not toggle")
		}
		if tt.FrameRequested() {
			t.Fatal("switch spring left an idle frame request")
		}
	}
}

func TestArcInterfaceFontDropdownFiltersAndChooses(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.fontChoicesLoaded = true
	a.fontChoices = []string{"Arial", "Inter", "Segoe UI", "Source Sans"}
	a.settingsPage = "appearance"
	tt := newTesterWith(t, a.settingsView, 780, 640, ui.TesterOptions{})
	settled(tt)
	field, ok := tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
	if !ok {
		t.Fatal("interface font combobox missing")
	}
	tt.ClickAt(field.Bounds.Center())
	settled(tt)
	for _, name := range []string{"Arial", "Inter", "Segoe UI", "Source Sans"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("font suggestion %q missing: %q", name, tt.Texts())
		}
	}
	tt.Type("int")
	settled(tt)
	if !tt.HasText("Inter") || tt.HasText("Arial") || tt.HasText("Segoe UI") {
		t.Fatalf("font filter mismatch: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	apply, ok := tt.AccessByRole(ui.RoleButton, T("Apply")+" "+T("Interface Font"))
	if !ok {
		t.Fatal("interface font apply missing")
	}
	tt.ClickAt(apply.Bounds.Center())
	settled(tt)
	if a.settings.InterfaceFont != "Inter" {
		t.Fatalf("chosen font not saved: %q", a.settings.InterfaceFont)
	}
	reset, ok := tt.AccessByRole(ui.RoleButton, T("Restore Defaults")+" "+T("Interface Font"))
	if !ok || reset.Bounds.W <= 0 {
		t.Fatal("font reset button missing after apply")
	}
}

func TestArcInterfaceFontDropdownScrollsWithinWindow(t *testing.T) {
	oldLang := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(oldLang)
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage = "appearance"
	a.settings.InterfaceFont = "0xProto Nerd Font"
	a.fontChoicesLoaded = true
	for i := range 40 {
		a.fontChoices = append(a.fontChoices, fmt.Sprintf("Font %02d", i))
	}
	a.fontChoices = append(a.fontChoices, a.settings.InterfaceFont)
	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{})
	settled(tt)
	a.openSettings()
	settled(tt)
	field, ok := tt.AccessByRole(ui.RoleComboBox, T("Interface Font"))
	if !ok {
		t.Fatal("interface font combobox missing")
	}
	if field.Bounds.W < 180 {
		t.Fatalf("font input is squeezed: %+v", field.Bounds)
	}
	modal, ok := tt.AccessByRole(ui.RoleDialog, T("Settings"))
	if !ok {
		t.Fatal("settings modal missing")
	}
	tt.ClickAt(field.Bounds.Center())
	settled(tt)
	list, ok := tt.AccessByRole(ui.RoleList, "")
	if !ok {
		t.Fatal("font option list missing")
	}
	if list.Bounds.H > 240.5 || list.Bounds.Y < modal.Bounds.Y ||
		list.Bounds.Y+list.Bounds.H > modal.Bounds.Y+modal.Bounds.H ||
		list.Bounds.X < modal.Bounds.X || list.Bounds.X+list.Bounds.W > modal.Bounds.X+modal.Bounds.W {
		t.Fatalf("font list is not bounded inside modal: list=%+v modal=%+v field=%+v", list.Bounds, modal.Bounds, field.Bounds)
	}
	if last, ok := tt.AccessByRole(ui.RoleListItem, "Font 39"); ok && last.Bounds.H > 0 {
		t.Fatalf("off-screen font option was shown before scrolling: %+v", last.Bounds)
	}
	tt.Scroll(ui.Point{X: list.Bounds.X + list.Bounds.W/2, Y: list.Bounds.Y + list.Bounds.H/2}, 0, 10000)
	settled(tt)
	last, ok := tt.AccessByRole(ui.RoleListItem, "Font 39")
	if !ok || last.Bounds.H <= 0 || last.Bounds.Y < list.Bounds.Y ||
		last.Bounds.Y+last.Bounds.H > list.Bounds.Y+list.Bounds.H {
		t.Fatalf("scrolled font option is not visible: %+v list=%+v", last.Bounds, list.Bounds)
	}
	if err := tt.Click("Font 39"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	apply, ok := tt.AccessByRole(ui.RoleButton, T("Apply")+" "+T("Interface Font"))
	if !ok || apply.Bounds.W <= 0 || apply.Bounds.X+apply.Bounds.W > modal.Bounds.X+modal.Bounds.W {
		t.Fatalf("apply button not fully visible: %+v modal=%+v", apply.Bounds, modal.Bounds)
	}
	reset, ok := tt.AccessByRole(ui.RoleButton, T("Restore Defaults")+" "+T("Interface Font"))
	if !ok || reset.Bounds.W <= 0 || reset.Bounds.X+reset.Bounds.W > modal.Bounds.X+modal.Bounds.W {
		t.Fatalf("restore defaults button not fully visible: %+v modal=%+v", reset.Bounds, modal.Bounds)
	}
	tt.ClickAt(apply.Bounds.Center())
	settled(tt)
	if a.settings.InterfaceFont != "Font 39" {
		t.Fatalf("scrolled font was not applied: %q", a.settings.InterfaceFont)
	}
	reset, ok = tt.AccessByRole(ui.RoleButton, T("Restore Defaults")+" "+T("Interface Font"))
	if !ok || reset.Bounds.W <= 0 {
		t.Fatalf("restore defaults button missing after apply: %+v ok=%v", reset.Bounds, ok)
	}
	tt.ClickAt(reset.Bounds.Center())
	settled(tt)
	if a.settings.InterfaceFont != "" {
		t.Fatalf("font was not reset: %q", a.settings.InterfaceFont)
	}
}

func TestSettingsSlidersUseRealSteps(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.Wallpaper = "wallpaper.jpg"
	a.settings.WallpaperOpacity = 0.2
	a.settingsQuery = "Wallpaper Visibility"
	tt := newTester(t, a.settingsView, 900, 700)
	settled(tt)
	if err := tt.Click("Adjust Wallpaper Visibility"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	before := a.settings.WallpaperOpacity
	tt.Key(0, ui.KeyRight)
	settled(tt)
	if math.Abs(a.settings.WallpaperOpacity-(before+0.05)) > 1e-6 {
		t.Fatalf("wallpaper step = %v, want %v", a.settings.WallpaperOpacity, before+0.05)
	}

	oldLyrics := desktopLyricsAvailable
	desktopLyricsAvailable = func() bool { return true }
	t.Cleanup(func() { desktopLyricsAvailable = oldLyrics })
	l := newTestApp()
	l.settings.path = filepath.Join(t.TempDir(), "settings.json")
	l.settingsPage = "desktop-lyrics"
	l.settingsQuery = "Font Size"
	lt := newTester(t, l.settingsView, 900, 700)
	settled(lt)
	slider, ok := lt.AccessByRole(ui.RoleSlider, T("Desktop Lyrics Font Size"))
	if !ok {
		t.Fatalf("desktop lyrics font size slider missing: %q", lt.Texts())
	}
	lt.ClickAt(slider.Bounds.Center())
	settled(lt)
	beforeSize := l.settings.DesktopLyricsSize
	lt.Key(0, ui.KeyRight)
	settled(lt)
	if l.settings.DesktopLyricsSize != beforeSize+1 {
		t.Fatalf("desktop lyrics font size step = %v, want %v", l.settings.DesktopLyricsSize, beforeSize+1)
	}
}

func TestArcSettingsSelectPopupScrollsLongOptions(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage = "cache"
	a.settings.CacheMB = 512
	tt := newTester(t, a.view, 640, 420)
	settled(tt)
	a.openSettings()
	settled(tt)
	trigger, ok := tt.AccessByRole(ui.RolePopUpButton, T("Song Cache"))
	if !ok {
		t.Fatalf("song cache select missing: %q", tt.Texts())
	}
	tt.ClickAt(trigger.Bounds.Center())
	settled(tt)
	list, ok := tt.AccessByRole(ui.RoleList, T("Song Cache"))
	if !ok {
		t.Fatalf("song cache option list missing: %q", tt.Texts())
	}
	if list.Bounds.H > 280.5 || list.Bounds.H <= 0 {
		t.Fatalf("select list height = %v", list.Bounds.H)
	}
	last, ok := tt.AccessByRole(ui.RoleListItem, T("10 GB"))
	if !ok {
		t.Fatalf("10 GB option missing: %q", tt.Texts())
	}
	if last.Bounds.H <= 0 {
		tt.Scroll(ui.Point{X: list.Bounds.X + list.Bounds.W/2, Y: list.Bounds.Y + list.Bounds.H/2}, 0, 10000)
		settled(tt)
		last, ok = tt.AccessByRole(ui.RoleListItem, T("10 GB"))
	}
	if !ok || last.Bounds.H <= 0 {
		t.Fatalf("10 GB option unreachable: %+v ok=%v list=%+v", last.Bounds, ok, list.Bounds)
	}
	tt.ClickAt(last.Bounds.Center())
	settled(tt)
	if a.settings.CacheMB != 10240 {
		t.Fatalf("cache limit not updated: %d", a.settings.CacheMB)
	}
}

func TestCloseDialogLongErrorKeepsActionsVisible(t *testing.T) {
	a := newTestApp()
	a.closing.open = true
	a.closing.err = "Windows 拒绝关闭窗口：" + strings.Repeat("C:\\very\\long\\path\\with\\details ", 10)
	tt := newTester(t, a.view, 640, 420)
	settled(tt)
	for _, name := range []string{T("Cancel"), T("Minimize to Tray"), T("Quit")} {
		info, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || info.Bounds.W <= 0 || info.Bounds.Y < 0 || info.Bounds.Y+info.Bounds.H > 420 {
			t.Fatalf("dialog action %q off screen: %+v ok=%v", name, info.Bounds, ok)
		}
	}
}
