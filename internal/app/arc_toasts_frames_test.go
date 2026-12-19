package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func toastFrameNoSpace() string {
	return "Source error: " + strings.Repeat("OfflineWithoutSpacesABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", 3)
}

func toastFrameMessages(scene string) []struct {
	msg string
	err bool
} {
	const shortcutErr = "Use Ctrl, Alt or Command with a key, or use a function key"
	const longErr = "Couldn't load this page: a long error message stays above the player and inside its content panel"
	switch scene {
	case "main-info":
		return []struct {
			msg string
			err bool
		}{{T("Added to the playlist"), false}}
	case "main-error", "nowplaying-error", "nowplaying-stage-error", "nowplaying-wall-error", "main-wallpaper", "main-glass", "main-contrast", "main-reduced":
		return []struct {
			msg string
			err bool
		}{{longErr, true}}
	case "main-nospace":
		return []struct {
			msg string
			err bool
		}{{toastFrameNoSpace(), true}}
	case "main-multi":
		return []struct {
			msg string
			err bool
		}{
			{T("Added to the playlist"), false},
			{"Couldn't refresh this page: offline", true},
			{T("Playlist deleted"), false},
		}
	case "settings-info":
		return []struct {
			msg string
			err bool
		}{{T("Recording stopped because another window took focus"), false}}
	case "settings-error":
		return []struct {
			msg string
			err bool
		}{{shortcutErr, true}}
	case "settings-nospace":
		return []struct {
			msg string
			err bool
		}{{toastFrameNoSpace(), true}}
	case "settings-multi":
		return []struct {
			msg string
			err bool
		}{
			{T("Recording stopped because another window took focus"), false},
			{T("Couldn't check for updates."), true},
			{T("Added to the playlist"), false},
		}
	case "settings-contrast":
		return []struct {
			msg string
			err bool
		}{{shortcutErr, true}}
	default:
		panic("unknown toast scene: " + scene)
	}
}

func toastSceneTester(t *testing.T, scene string, w, h int, dark bool, scale float32, prefs ui.Preferences) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	settings := strings.HasPrefix(scene, "settings-")
	if scene == "main-wallpaper" {
		a.wallpaper.bmp = ui.NewBitmap(coverImage(style.RGB(15, 90, 160), style.RGB(230, 130, 70)))
		a.settings.Wallpaper = "preview.jpg"
	}
	if scene == "main-glass" {
		a.settings.WindowMaterial = "glass"
		a.settings.MaterialOpacity = 0.65
	}
	if scene == "nowplaying-error" || scene == "nowplaying-stage-error" || scene == "nowplaying-wall-error" {
		a.pl.Cue(framesTracks(a))
		a.pl.Hold(10 * 1000 * 1000 * 1000)
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
		if scene == "nowplaying-stage-error" {
			a.npPane = paneStage
		}
		if scene == "nowplaying-wall-error" {
			a.npPane = paneWall
		}
	}
	view := a.view
	if settings {
		a.settingsPage = "shortcuts"
		view = a.settingsView
	}
	tt := newTesterWith(t, view, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	if scene == "main-glass" {
		tt.SetVibrancy(true)
	}
	if scene == "main-contrast" || scene == "settings-contrast" {
		prefs.HighContrast = true
	}
	if scene == "main-reduced" {
		prefs.ReduceMotion = true
	}
	if scale > 0 {
		prefs.TextScale = scale
	}
	if prefs != (ui.Preferences{}) {
		tt.SetPreferences(prefs)
	}
	settled(tt)
	return a, tt
}

func TestArcToastFrames(t *testing.T) {
	dir := framesDir(t)
	scenes := []string{
		"main-info", "main-error", "main-nospace", "main-multi",
		"nowplaying-error", "nowplaying-stage-error", "nowplaying-wall-error",
		"main-wallpaper", "main-glass", "main-contrast", "main-reduced",
		"settings-info", "settings-error", "settings-nospace", "settings-multi", "settings-contrast",
	}
	for _, scene := range scenes {
		settings := strings.HasPrefix(scene, "settings-")
		sizes := [][2]int{{1180, 780}, {880, 580}, {640, 420}}
		if settings {
			sizes = [][2]int{{780, 640}, {640, 420}}
		}
		for _, size := range sizes {
			for _, dark := range []bool{false, true} {
				for _, scale := range []float32{0, 2} {
					if scene == "main-reduced" {
						keep := (size[0] == 880 && !dark && scale == 0) || (size[0] == 640 && dark && scale == 2)
						if !keep {
							continue
						}
					}
					a, tt := toastSceneTester(t, scene, size[0], size[1], dark, scale, ui.Preferences{})
					for _, m := range toastFrameMessages(scene) {
						if settings {
							a.showSettingsToast(m.msg, m.err)
						} else {
							a.showToast(m.msg, m.err)
						}
						settled(tt)
					}
					theme := "light"
					if dark {
						theme = "dark"
					}
					name := fmt.Sprintf("arc-toast-%s-%dx%d-%s-%s.png", scene, size[0], size[1], theme, settingsScaleSuffix(scale))
					saveFrame(t, dir, name, tt.Image())
				}
			}
		}
	}

	// 150% samples across main, settings, wallpaper, glass and multi-toast.
	for _, sample := range []struct {
		scene string
		w, h  int
		dark  bool
	}{
		{"main-error", 1180, 780, false},
		{"main-error", 640, 420, true},
		{"main-multi", 880, 580, false},
		{"main-multi", 640, 420, true},
		{"main-wallpaper", 880, 580, false},
		{"main-glass", 640, 420, true},
		{"settings-error", 780, 640, true},
		{"settings-multi", 640, 420, false},
	} {
		a, tt := toastSceneTester(t, sample.scene, sample.w, sample.h, sample.dark, 1.5, ui.Preferences{})
		settings := strings.HasPrefix(sample.scene, "settings-")
		for _, m := range toastFrameMessages(sample.scene) {
			if settings {
				a.showSettingsToast(m.msg, m.err)
			} else {
				a.showToast(m.msg, m.err)
			}
			settled(tt)
		}
		theme := "light"
		if sample.dark {
			theme = "dark"
		}
		saveFrame(t, dir, fmt.Sprintf("arc-toast-%s-%dx%d-%s-150.png", sample.scene, sample.w, sample.h, theme), tt.Image())
	}

	// 设置页滚动到底的错误提示：最后一张卡片留在 Toast 上方。
	for _, dark := range []bool{false, true} {
		a := settingsFrameApp("general")
		tt := newTesterWith(t, a.settingsView, 640, 420, ui.TesterOptions{Dark: dark})
		tt.SetPreferences(ui.Preferences{TextScale: 2})
		settled(tt)
		point := ui.Point{X: 460, Y: 190}
		tt.Scroll(point, 0, 100000)
		settled(tt)
		a.showSettingsToast("Use Ctrl, Alt or Command with a key, or use a function key", true)
		settled(tt)
		tt.Scroll(point, 0, 100000)
		settled(tt)
		theme := "light"
		if dark {
			theme = "dark"
		}
		saveFrame(t, dir, "arc-toast-settings-error-scrolled-640x420-"+theme+"-200.png", tt.Image())
	}
}
