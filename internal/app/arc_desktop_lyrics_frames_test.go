package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/egoist/mygo/ui"
)

const arcDesktopLong = "你不该 Roll the dice 不该 save my soul 让所有声音都留在这里"

func arcDesktopApp(appearance string, size float64, single bool) *app {
	a := newTestApp()
	a.settings.DesktopLyricsAppearance = appearance
	a.settings.DesktopLyricsSize = size
	a.settings.DesktopLyricsSingle = single
	a.settings.DesktopLyricsColor = "theme"
	a.pl.Cue([]music.Track{song("7", "Harbor Lights", "Northbound")})
	a.pl.SetLyrics(lyrics.Build("[00:10.00]"+arcDesktopLong+"\n[00:20.00]等你\n[00:30.00]The morning light is here", ""))
	a.pl.Seek(22 * time.Second)
	return a
}

func arcDesktopHover(tt *ui.Tester) { tt.MoveTo(ui.Point{X: 450, Y: 100}); settled(tt) }

// Composite the transparent desktop window on fixed backdrops. The clear
// tester canvas alone cannot establish readability against real wallpaper.
func arcDesktopSave(t *testing.T, dir, name string, tt *ui.Tester, bg string) {
	t.Helper()
	shot := tt.Image()
	b := shot.Bounds()
	out := image.NewRGBA(b)
	base := color.RGBA{18, 18, 20, 255}
	if bg == "white" {
		base = color.RGBA{255, 255, 255, 255}
	}
	draw.Draw(out, b, image.NewUniform(base), image.Point{}, draw.Src)
	if bg == "contrast" {
		for x := 0; x < b.Dx(); x += 80 {
			c := color.RGBA{245, 245, 245, 255}
			if (x/80)%2 == 1 {
				c = color.RGBA{20, 50, 80, 255}
			}
			draw.Draw(out, image.Rect(x, 0, x+80, b.Dy()), image.NewUniform(c), image.Point{}, draw.Src)
		}
	}
	draw.Draw(out, b, shot, b.Min, draw.Over)
	saveFrame(t, dir, name+"-"+bg+".png", out)
}

func TestArcDesktopLyricsFrames(t *testing.T) {
	dir := framesDir(t)
	for _, appearance := range []string{"light", "dark"} {
		for _, single := range []bool{true, false} {
			for _, size := range []float64{14, 26, 48} {
				a := arcDesktopApp(appearance, size, single)
				tt := newTester(t, a.desktopLyricsView, 900, 220)
				settled(tt)
				if !tt.HasExactText("等你") {
					t.Fatal("short scene not at intended time")
				}
				name := fmt.Sprintf("desktop-%s-single%t-size%.0f", appearance, single, size)
				arcDesktopSave(t, dir, name+"-short", tt, "contrast")
				a.pl.Seek(12 * time.Second)
				a.playChanged()
				settled(tt)
				if !tt.HasExactText(arcDesktopLong) {
					t.Fatal("long scene not at intended time")
				}
				arcDesktopSave(t, dir, name+"-long", tt, "contrast")
			}
		}
		for _, scene := range []string{"toolbar", "menu", "colors", "custom", "invalid", "swatch-focus", "input-focus", "lock-notice", "karaoke", "idle"} {
			a := arcDesktopApp(appearance, 26, false)
			if scene == "lock-notice" {
				a.settings.DesktopLyricsLocked = true
				a.desktop.notice = "Desktop lyrics locked. Press Ctrl+Alt+Shift+L or use the tray menu to unlock."
			}
			if scene == "karaoke" {
				a.settings.DesktopLyricsMode = "karaoke"
				a.pl.Seek(10500 * time.Millisecond)
			}
			tt := newTester(t, a.desktopLyricsView, 900, 220)
			settled(tt)
			if scene != "lock-notice" && scene != "karaoke" && scene != "idle" {
				arcDesktopHover(tt)
			}
			switch scene {
			case "menu":
				tt.Click("Lyrics Scroll Mode")
				settled(tt)
			case "colors", "custom", "invalid", "swatch-focus", "input-focus":
				tt.Click("Text Color")
				settled(tt)
				if scene == "custom" || scene == "invalid" || scene == "input-focus" {
					tt.Click("Custom Color")
					settled(tt)
				}
				if scene == "invalid" {
					tt.Focus("Custom Lyrics Color")
					tt.Key(ui.Cmd, ui.KeyA)
					tt.Type("#notrgb")
					tt.Key(0, ui.KeyEnter)
					settled(tt)
				}
				if scene == "swatch-focus" {
					tt.Focus("Mint")
					settled(tt)
				}
				if scene == "input-focus" {
					tt.Focus("Custom Lyrics Color")
					settled(tt)
				}
			}
			for _, bg := range []string{"black", "white", "contrast"} {
				arcDesktopSave(t, dir, "desktop-"+appearance+"-"+scene, tt, bg)
			}
		}
	}
}
