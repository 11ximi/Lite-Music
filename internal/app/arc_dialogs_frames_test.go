package app

import (
	"fmt"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func dialogFrameLongPlaylistName() string {
	return "Late Night Commute — Rain on Platform 9, Winter Trains and Quiet Stations"
}

func dialogFrameLongNoSpaceName() string {
	return strings.Repeat("在雨停后的站台听见远处的列车NoSpacesABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", 2)
}

func dialogFrameSignInError() string {
	return "Paste your session's cookie in Settings > Music Sources > Example, which says how to find it"
}

func dialogFrameApp(scene string) (*app, bool) {
	settings := strings.HasPrefix(scene, "settings-")
	var a *app
	if settings {
		a = newTestApp()
		a.settingsPage = "sources"
		a.promptSettingsSignIn(a.library)
	} else {
		a = newTestApp()
		if strings.HasPrefix(scene, "signin-") {
			a.promptSignIn(a.library)
		}
	}
	switch scene {
	case "signin-idle", "settings-signin":
	case "signin-waiting":
		a.signIn.waiting = true
	case "signin-error", "settings-signin-error":
		a.signIn.err = dialogFrameSignInError()
	case "signin-qr", "settings-signin-qr":
		a.signIn.waiting = true
		a.signInPrompted(music.SignInPrompt{
			QR:   "https://example.com/scan?k=test",
			Text: "Scan this QR code with the music app to sign in",
		})
	case "close":
		a.requestMainClose()
	case "close-remember":
		a.requestMainClose()
		a.closing.remember = true
	case "close-tray-error":
		a.requestMainClose()
		a.closing.remember = true
	case "name-new":
		a = editTestApp()
		a.newPlaylist(nil)
	case "name-typed":
		a = editTestApp()
		a.naming = nameDialog{open: true, name: "Weekend"}
	case "name-long":
		a = editTestApp()
		a.mine[1].Name = dialogFrameLongPlaylistName()
		a.startRename(&a.mine[1])
	case "name-busy":
		a = editTestApp()
		a.naming = nameDialog{open: true, name: "Weekend", busy: true}
	case "delete-normal":
		a = editTestApp()
		a.confirmDelete(&a.mine[1])
	case "delete-long":
		a = editTestApp()
		a.mine[1].Name = dialogFrameLongPlaylistName()
		a.confirmDelete(&a.mine[1])
	case "delete-nospace":
		a = editTestApp()
		a.mine[1].Name = dialogFrameLongNoSpaceName()
		a.confirmDelete(&a.mine[1])
	default:
		panic("unknown dialog scene: " + scene)
	}
	return a, settings
}

func dialogFrameTester(t *testing.T, scene string, w, h int, dark bool, scale float32) (*app, *ui.Tester) {
	t.Helper()
	a, settings := dialogFrameApp(scene)
	view := a.view
	if settings {
		view = a.settingsView
	}
	tt := newTesterWith(t, view, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	if scale > 0 {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
	}
	settled(tt)
	if scene == "close-tray-error" {
		if err := tt.Click(T("Minimize to Tray")); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	}
	return a, tt
}

func dialogFrameSuffix(scale float32) string {
	return settingsScaleSuffix(scale)
}

func TestArcDialogsFrames(t *testing.T) {
	dir := framesDir(t)
	oldHide := hideMainToTray
	hideMainToTray = func(*app) bool { return false }
	defer func() { hideMainToTray = oldHide }()
	scenes := []string{
		"signin-idle", "signin-waiting", "signin-error", "signin-qr",
		"close", "close-remember", "close-tray-error",
		"name-new", "name-typed", "name-long", "name-busy",
		"delete-normal", "delete-long", "delete-nospace",
		"settings-signin", "settings-signin-error", "settings-signin-qr",
	}
	for _, scene := range scenes {
		sizes := [][2]int{{900, 600}, {640, 420}}
		if strings.HasPrefix(scene, "settings-") {
			sizes = [][2]int{{780, 640}, {640, 420}}
		}
		for _, size := range sizes {
			for _, dark := range []bool{false, true} {
				for _, scale := range []float32{0, 2} {
					_, tt := dialogFrameTester(t, scene, size[0], size[1], dark, scale)
					theme := "light"
					if dark {
						theme = "dark"
					}
					name := fmt.Sprintf("arc-dialog-%s-%dx%d-%s-%s.png", scene, size[0], size[1], theme, dialogFrameSuffix(scale))
					saveFrame(t, dir, name, tt.Image())
				}
			}
		}
	}

	saveExtra := func(name string, tt *ui.Tester) {
		saveFrame(t, dir, name, tt.Image())
	}

	// 150% sample catches text rounding without duplicating the whole matrix.
	for _, sample := range []struct {
		scene string
		w, h  int
		dark  bool
	}{
		{"signin-qr", 640, 420, false},
		{"delete-nospace", 640, 420, true},
		{"name-long", 900, 600, false},
		{"settings-signin-qr", 640, 420, true},
		{"close", 640, 420, true},
	} {
		_, tt := dialogFrameTester(t, sample.scene, sample.w, sample.h, sample.dark, 1.5)
		theme := "light"
		if sample.dark {
			theme = "dark"
		}
		saveExtra(fmt.Sprintf("arc-dialog-%s-%dx%d-%s-150.png", sample.scene, sample.w, sample.h, theme), tt)
	}

	// Scrolled-to-bottom frames for the bodies that overflow at min size 200%.
	for _, sample := range []struct {
		scene string
		w, h  int
		dark  bool
	}{
		{"signin-qr", 640, 420, false},
		{"signin-qr", 640, 420, true},
		{"delete-long", 640, 420, false},
		{"delete-nospace", 640, 420, false},
		{"delete-nospace", 640, 420, true},
		{"settings-signin-qr", 640, 420, false},
		{"settings-signin-qr", 640, 420, true},
	} {
		_, tt := dialogFrameTester(t, sample.scene, sample.w, sample.h, sample.dark, 2)
		tt.Key(0, ui.KeyEnd)
		tt.Frame()
		theme := "light"
		if sample.dark {
			theme = "dark"
		}
		saveExtra(fmt.Sprintf("arc-dialog-%s-%dx%d-%s-200-bottom.png", sample.scene, sample.w, sample.h, theme), tt)
	}

	// Early waiting frame keeps the pre-settle help copy and action layout.
	for _, sample := range []struct {
		scene string
		w, h  int
		dark  bool
		scale float32
	}{
		{"signin-idle", 900, 600, false, 0},
		{"signin-idle", 900, 600, true, 0},
		{"signin-idle", 640, 420, false, 2},
	} {
		a := newTestApp()
		a.promptSignIn(a.library)
		a.signIn.waiting = true
		tt := newTesterWith(t, a.view, float32(sample.w), float32(sample.h), ui.TesterOptions{Dark: sample.dark})
		if sample.scale > 0 {
			tt.SetPreferences(ui.Preferences{TextScale: sample.scale})
		}
		tt.Frame()
		if tt.HasText(T("Waiting for you to finish signing in…")) {
			t.Fatal("early waiting frame already passed signInSettle")
		}
		theme := "light"
		if sample.dark {
			theme = "dark"
		}
		saveExtra(fmt.Sprintf("arc-dialog-signin-waiting-early-%dx%d-%s-%s.png", sample.w, sample.h, theme, dialogFrameSuffix(sample.scale)), tt)
	}

	// Focus targets: Remember checkbox, Delete confirmation and reset input.
	for _, dark := range []bool{false, true} {
		_, tt := dialogFrameTester(t, "close-remember", 900, 600, dark, 0)
		if err := tt.Focus(T("Remember My Choice")); err != nil {
			t.Fatal(err)
		}
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveExtra(fmt.Sprintf("arc-dialog-close-remember-focus-900x600-%s-100.png", theme), tt)

		_, tt = dialogFrameTester(t, "delete-normal", 900, 600, dark, 0)
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if !tt.Focused(T("Delete")) {
			t.Fatalf("delete confirm did not take focus: %v", tt.Focused(T("Delete")))
		}
		saveExtra(fmt.Sprintf("arc-dialog-delete-confirm-focus-900x600-%s-100.png", theme), tt)
	}

	// Wallpaper and translucent glass backgrounds must stay behind the opaque
	// dialog and its plain scrim.
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := newTestApp()
		a.wallpaper.bmp = ui.NewBitmap(coverImage(s.RGB(15, 90, 160), s.RGB(230, 130, 70)))
		a.settings.Wallpaper = "preview.jpg"
		a.requestMainClose()
		tt := newTesterWith(t, a.view, 900, 600, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveExtra(fmt.Sprintf("arc-dialog-close-wallpaper-900x600-%s-100.png", theme), tt)

		a = newTestApp()
		a.settings.WindowMaterial = "glass"
		a.settings.MaterialOpacity = 0.65
		a.requestMainClose()
		tt = newTesterWith(t, a.view, 900, 600, ui.TesterOptions{Dark: dark})
		tt.SetVibrancy(true)
		tt.SetPreferences(ui.Preferences{})
		settled(tt)
		saveExtra(fmt.Sprintf("arc-dialog-close-glass-900x600-%s-100.png", theme), tt)
	}
}
