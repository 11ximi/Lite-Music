package app

import (
	"fmt"
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/egoist/mygo/ui"
)

func playerBarFrameApp(t *testing.T, state string) *app {
	t.Helper()
	a := shellTestApp(t)
	tr := music.Track{ID: "bar-track", Source: "fake", Name: "傍晚沿着海岸线慢慢走回家 · Evening Walk Along the Coast", Artists: []music.Artist{{ID: "bar-artist", Name: "The Northbound Ensemble · 北行乐团"}}, Album: music.Album{ID: "bar-album", Name: "Polar Night", ImageURL: a.playlists["10"].Tracks[0].Album.ImageURL}, Duration: 120_000_000}
	a.pl.Cue([]music.Track{tr, song("next", "Next Track")})
	a.pl.SetLyrics(nil)
	a.pl.Hold(60_000 * time.Second)
	switch state {
	case "paused":
		a.pl.Fail("")
	case "empty":
		// A fresh player has no current track or queue.
		empty := newTestApp()
		a.pl = empty.pl
	case "buffering":
		a.pl.Buffer()
	case "error":
		a.pl.Fail("Couldn't play this song: the remote service did not answer · 当前音源暂时不可用")
	case "no-spaces":
		tr.Name = "NoSpacesABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
		a.pl.Cue([]music.Track{tr})
		a.pl.Fail("")
	case "podcast":
		tr.ShowID = "show"
		tr.Name = "在雨停后的站台听见远处的列车 · Episode One"
		a.pl.Cue([]music.Track{tr})
		a.pl.Fail("")
	case "read-only":
		without(a, "like", "isLiked")
	case "liked":
		a.liked = map[string]bool{tr.ID: true}
	case "desktop-on":
		a.settings.DesktopLyrics = true
	}
	return a
}

func saveBarFrame(t *testing.T, dir, name string, tt *ui.Tester) {
	t.Helper()
	img := tt.Image()
	saveFrame(t, dir, name+".png", img)
	panel, _ := tt.Find("Music Library")
	r := image.Rect(int(panel.X), int(panel.Y+panel.H-playerBarReserve), int(panel.X+panel.W), int(panel.Y+panel.H))
	if bar, ok := tt.AccessByRole(ui.RoleRegion, T("Playback")); ok {
		r = image.Rect(
			int(bar.Bounds.X)-16, int(bar.Bounds.Y)-16,
			int(bar.Bounds.X+bar.Bounds.W)+16, int(bar.Bounds.Y+bar.Bounds.H)+16,
		).Intersect(img.Bounds())
	}
	if r.Empty() {
		r = image.Rect(int(panel.X), int(panel.Y+panel.H-playerBarReserve), int(panel.X+panel.W), int(panel.Y+panel.H))
	}
	crop := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(crop, crop.Bounds(), img, r.Min, draw.Src)
	saveFrame(t, dir, name+"-bar.png", crop)
}

func TestArcPlayerBarFrames(t *testing.T) {
	dir := framesDir(t)
	shellWindowsControls(t)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, width := range []float32{880, 1180} {
			height := float32(580)
			if width == 1180 {
				height = 780
			}
			for _, scale := range []float32{1, 1.25, 1.5, 2} {
				a := playerBarFrameApp(t, "playing")
				tt := newTesterWith(t, a.view, width, height, ui.TesterOptions{Dark: dark})
				tt.SetPreferences(ui.Preferences{TextScale: scale})
				settled(tt)
				saveBarFrame(t, dir, fmt.Sprintf("player-%g-s%g-%s", width, scale, theme), tt)
			}
		}
		for _, state := range []string{"paused", "empty", "buffering", "error", "no-spaces", "podcast", "read-only", "liked", "desktop-on"} {
			for _, scale := range []float32{1, 2} {
				a := playerBarFrameApp(t, state)
				tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
				tt.SetPreferences(ui.Preferences{TextScale: scale})
				settled(tt)
				saveBarFrame(t, dir, fmt.Sprintf("player-%s-s%g-%s", state, scale, theme), tt)
			}
		}
		for _, focus := range []string{"Progress", "Mute", "Shuffle", "Open Now Playing"} {
			a := playerBarFrameApp(t, "paused")
			a.pl.ToggleShuffle()
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			tt.SetPreferences(ui.Preferences{TextScale: 2})
			settled(tt)
			if focus == "Shuffle" {
				// Both the detail header and the bar have Shuffle. Enter from
				// the bar's independent Like button to target the bar by keyboard.
				if err := tt.Focus("Like"); err != nil {
					t.Fatal(err)
				}
				tt.Key(0, ui.KeyTab)
				panel, _ := tt.Find("Music Library")
				barTop := panel.Y + panel.H - playerBarHeight
				if bar, ok := tt.AccessByRole(ui.RoleRegion, T("Playback")); ok {
					barTop = bar.Bounds.Y
				}
				found := false
				for _, n := range tt.AccessAll() {
					if n.Name == "Shuffle" && n.Focused && n.Bounds.Y >= barTop {
						found = true
					}
				}
				if !found {
					t.Fatal("Tab from bar Like did not focus bar Shuffle")
				}
			} else if err := tt.Focus(focus); err != nil {
				t.Fatal(err)
			}
			settled(tt)
			if focus == "Mute" {
				tt.Key(0, ui.KeyTab)
				settled(tt)
			}
			saveBarFrame(t, dir, fmt.Sprintf("player-focus-%s-%s", focus, theme), tt)
		}
		for _, mode := range []string{"zero", "end", "hover", "held", "high-contrast", "wallpaper"} {
			a := playerBarFrameApp(t, "paused")
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			settled(tt)
			progress, _ := tt.Find("Progress")
			switch mode {
			case "zero", "end":
				tt.Focus("Progress")
				key := ui.KeyHome
				if mode == "end" {
					key = ui.KeyEnd
				}
				tt.Key(0, key)
			case "hover":
				tt.MoveTo(progress.Center())
			case "held":
				tt.Press(progress.Center(), 0)
			case "high-contrast":
				tt.SetPreferences(ui.Preferences{HighContrast: true})
			case "wallpaper":
				a.wallpaper.bmp = ui.NewBitmap(stripes())
				a.settings.Wallpaper = "preview.jpg"
				a.modelChanged()
			}
			settled(tt)
			saveBarFrame(t, dir, "player-"+mode+"-"+theme, tt)
		}
		for _, state := range []string{"on", "off", "paused", "reduced"} {
			a := playerBarFrameApp(t, "playing")
			a.settings.Smoke = state != "off"
			if state == "paused" {
				a.pl.Fail("")
			}
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			tt.SetPreferences(ui.Preferences{ReduceMotion: state == "reduced"})
			settled(tt)
			for i := range 4 {
				tt.Advance(40 * time.Millisecond)
				saveBarFrame(t, dir, fmt.Sprintf("player-smoke-%s-%d-%s", state, i, theme), tt)
			}
		}
	}
}
