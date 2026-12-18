package app

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 浅深主题的有效文字和焦点在实际承载表面上保持可读，而非只检查单个颜色值。
func TestArcPaletteContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := paletteFor(&ui.Theme{Dark: dark})
		for _, bg := range []style.Color{p.bg, p.sidebar, p.raised, p.surface, p.hover, p.press, p.selected} {
			for _, fg := range []style.Color{p.text, p.muted, p.faint, p.accent} {
				if ratio := arcContrast(fg, bg); ratio < 4.5 {
					t.Errorf("dark=%t foreground=%v background=%v contrast=%.2f, want >=4.5", dark, fg, bg, ratio)
				}
			}
			if ratio := arcContrast(p.focus, bg); ratio < 3 {
				t.Errorf("dark=%t focus contrast=%.2f, want >=3", dark, ratio)
			}
		}
		theme := ui.LightTheme()
		applyTheme(theme, p)
		for _, bg := range []style.Color{theme.Accent, theme.AccentHover, theme.AccentPressed} {
			if ratio := arcContrast(theme.AccentText, bg); ratio < 4.5 {
				t.Errorf("dark=%t primary button contrast=%.2f, want >=4.5", dark, ratio)
			}
		}
		for _, bg := range []style.Color{p.bg, p.surface, p.raised} {
			if ratio := arcContrast(p.controlBorder, bg); ratio < 3 {
				t.Errorf("dark=%t control border contrast=%.2f, want >=3", dark, ratio)
			}
		}
	}
}

func arcContrast(foreground, background style.Color) float64 {
	luminance := func(c style.Color) float64 {
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
	}
	a, b := luminance(foreground.Over(background)), luminance(background)
	return (math.Max(a, b) + 0.05) / (math.Min(a, b) + 0.05)
}

// 主题变化和高对比度更新共享表面，但不改写用户保存的外观、材质或字号偏好。
func TestArcThemeFollowsPreferences(t *testing.T) {
	a := newTestApp()
	a.settings.MaterialOpacity = 0.65
	a.settings.DesktopLyricsSize = 40
	want := a.settings
	tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: false})
	settled(tt)
	light := a.pal
	tt.SetDark(true)
	settled(tt)
	if !a.pal.dark || a.pal.bg == light.bg {
		t.Fatal("theme did not update its content surface")
	}
	tt.SetPreferences(ui.Preferences{HighContrast: true})
	settled(tt)
	if a.pal.muted != a.pal.text || a.pal.hairline != a.pal.controlBorder {
		t.Fatal("high contrast did not strengthen secondary text and borders")
	}
	if !reflect.DeepEqual(a.settings, want) {
		t.Fatal("theme update rewrote user settings")
	}
}

// 最小窗口仍显示所有播放入口，音量按钮在键盘操作后继续执行原有静音行为。
func TestArcMinimumPlayerControls(t *testing.T) {
	old := desktopLyricsAvailable
	desktopLyricsAvailable = func() bool { return true }
	t.Cleanup(func() { desktopLyricsAvailable = old })
	a := newTestApp()
	a.volume = 0.5
	a.pl.Cue(framesTracks(a))
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	for _, label := range []string{"Play/Pause", "Next", "Previous", "Mute", "Desktop Lyrics", "Lyrics", "Queue"} {
		r, ok := tt.Find(label)
		if !ok || r.W <= 0 || r.X < sidebarWidth || r.X+r.W > 881 || r.Y+r.H > 581 {
			t.Errorf("playback control %q outside minimum viewport: %+v, found=%t", label, r, ok)
		}
	}
	tt.Focus("Mute")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.volume != 0 {
		t.Fatal("keyboard activation did not mute")
	}
}

// 壁纸错误更新预留文字槽位，不能推动下方滑杆或让用户失去当前控件。
func TestArcWallpaperFeedbackStaysInPlace(t *testing.T) {
	a := newTestApp()
	a.settingsPage = "general"
	tt := newTester(t, a.settingsView, 780, 640)
	settled(tt)
	before, ok := tt.Find("Adjust Wallpaper Visibility")
	if !ok {
		t.Fatal("wallpaper control not found")
	}
	a.wallpaper.err = "Couldn't load the wallpaper: unsupported image format"
	a.modelChanged()
	tt.Frame()
	after, ok := tt.Find("Adjust Wallpaper Visibility")
	if !ok || before != after || !tt.HasText(a.wallpaper.err) {
		t.Fatalf("wallpaper failure moved the next control: before=%+v after=%+v, found=%t", before, after, ok)
	}
}

// 对照图固定数据、视口和材质设置，便于比较改造前后的实际界面。
func TestArcThemeFrames(t *testing.T) {
	dir := framesDir(t)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, size := range [][2]int{{1180, 780}, {880, 580}} {
			a := newTestApp()
			a.account = &music.Account{ID: "1", Name: "Alex"}
			tracks := framesTracks(a)
			tracks[2].Name = "A Long Way North · 在漫长的夜晚听一首歌"
			a.mine = []music.Playlist{{ID: "10", Name: "Evening Walks", ImageURL: "cover:0", Mine: true}}
			a.playlists["10"] = &music.Playlist{
				ID: "10", Name: "Evening Walks", Owner: "Alex", Description: "For the long way home.",
				ImageURL: "cover:0", Mine: true, Tracks: tracks,
			}
			a.route = route{page: pagePlaylist, src: "fake", id: "10"}
			a.pl.Cue(tracks)
			tt := newTesterWith(t, a.view, float32(size[0]), float32(size[1]), ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("arc-playlist-%dx%d-%s.png", size[0], size[1], theme), tt.Image())
		}
		for _, size := range [][2]int{{780, 640}, {640, 420}} {
			a := newTestApp()
			a.settingsPage = "general"
			tt := newTesterWith(t, a.settingsView, float32(size[0]), float32(size[1]), ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("arc-settings-%dx%d-%s.png", size[0], size[1], theme), tt.Image())
		}
		a := localApp(t)
		tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "arc-empty-880x580-"+theme+".png", tt.Image())

		a = newTestApp()
		a.homeErr = "Couldn't load this page: offline"
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		if !tt.HasText("offline") {
			t.Fatal("error state is not visible")
		}
		saveFrame(t, dir, "arc-error-880x580-"+theme+".png", tt.Image())

		a = newTestApp()
		a.account = &music.Account{ID: "1", Name: "Alex"}
		a.recent = framesTracks(a)
		a.mine = []music.Playlist{{ID: "10", Name: "Evening Walks", ImageURL: "cover:0", Mine: true}}
		tt = newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "arc-home-1180x780-"+theme+".png", tt.Image())

		a = newTestApp()
		a.loadingPl["10"] = true
		a.route = route{page: pagePlaylist, src: "fake", id: "10"}
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "arc-loading-880x580-"+theme+".png", tt.Image())

		a = newTestApp()
		a.settingsPage = "general"
		tt = newTesterWith(t, a.settingsView, 640, 420, ui.TesterOptions{Dark: dark})
		settled(tt)
		saveFrame(t, dir, "arc-wallpaper-before-640x420-"+theme+".png", tt.Image())
		a.wallpaper.err = "Couldn't load the wallpaper: unsupported image format"
		a.modelChanged()
		tt.Frame()
		saveFrame(t, dir, "arc-wallpaper-error-640x420-"+theme+".png", tt.Image())

		a = newTestApp()
		tt = newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		tt.Focus("Home")
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		saveFrame(t, dir, "arc-keyboard-focus-880x580-"+theme+".png", tt.Image())
	}
}
