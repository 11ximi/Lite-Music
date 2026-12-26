package app

import (
	"fmt"
	"image"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/11ximi/lite-music/internal/music"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func accessInRectOK(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string, bounds ui.Rect) (ui.Rect, bool) {
	t.Helper()
	for _, n := range tt.AccessAll() {
		if n.Role == role && n.Name == name && n.Bounds.W > 0 && n.Bounds.H > 0 &&
			n.Bounds.X >= bounds.X && n.Bounds.Y >= bounds.Y && n.Bounds.X <= bounds.X+bounds.W && n.Bounds.Y <= bounds.Y+bounds.H {
			return n.Bounds, true
		}
	}
	return ui.Rect{}, false
}

func TestArcPlayerBarGeometryAndScale(t *testing.T) {
	shellWindowsControls(t)
	for _, w := range []float32{880, 1180} {
		for i, s := range []float32{1, 1.25, 1.5, 2} {
			t.Run(fmt.Sprintf("%g-s%g", w, s), func(t *testing.T) {
				a := playerBarFrameApp(t, "paused")
				h := float32(580)
				if w == 1180 {
					h = 780
				}
				tt := newTester(t, a.view, w, h)
				tt.SetPreferences(ui.Preferences{TextScale: s})
				settled(tt)
				bar := mustAccess(t, tt, ui.RoleRegion, T("Playback")).Bounds
				assertNear(t, "bar height", bar.H, []float32{72, 76, 84, 104}[i], .1)
				panel, _ := tt.Find("Music Library")
				assertNear(t, "bar left", bar.X, panel.X+shellBorder+playerBarFloatX, .5)
				assertNear(t, "bar width", bar.W, panel.W-2*shellBorder-2*playerBarFloatX, .5)
				assertNear(t, "bar bottom", bar.Y+bar.H, panel.Y+panel.H-shellBorder-playerBarFloatBottom, .5)
				img := tt.Image()
				cx := int(math.Round(float64(bar.X + bar.W/2)))
				r, g, b := pixelAt(img, cx, int(math.Round(float64(bar.Y+3))))
				if d := colorDistance(style.RGB(r, g, b), a.pal.raised); d > 2 {
					t.Fatalf("floating bar surface (%d,%d,%d) distance %.1f from raised %v", r, g, b, d, a.pal.raised)
				}
				cr, cg, cb := pixelAt(img, int(math.Round(float64(bar.X))), int(math.Round(float64(bar.Y))))
				if colorDistance(style.RGB(cr, cg, cb), a.pal.raised) < 3 {
					t.Fatalf("floating bar corner is square, expected rounded reveal: (%d,%d,%d)", cr, cg, cb)
				}
				best := 1e9
				for y := int(math.Round(float64(bar.Y))) - 1; y <= int(math.Round(float64(bar.Y)))+2; y++ {
					r, g, b := pixelAt(img, cx, y)
					best = min(best, colorDistance(style.RGB(r, g, b), a.pal.hairline))
				}
				if best > 20 {
					t.Fatalf("floating bar border missing: distance %.1f", best)
				}
				prior := []ui.Rect{}
				for _, label := range []string{"Shuffle", "Previous", "Play/Pause", "Next", "Repeat", "Desktop Lyrics", "Lyrics", "Queue", "Mute"} {
					r := accessInRect(t, tt, ui.RoleButton, label, bar).Bounds
					target := float32(28)
					if label == "Play/Pause" {
						target = 32
					}
					assertNear(t, label+" width", r.W, target, .1)
					assertNear(t, label+" height", r.H, target, .1)
					if r.X < bar.X || r.X+r.W > bar.X+bar.W || r.Y < bar.Y || r.Y+r.H > bar.Y+bar.H {
						t.Fatalf("%s outside bar: %+v %+v", label, r, bar)
					}
					for _, other := range prior {
						if r.X < other.X+other.W-.1 && r.X+r.W > other.X+.1 {
							t.Fatalf("button overlap: %s %+v %+v", label, r, other)
						}
					}
					prior = append(prior, r)
				}
				progress := mustAccess(t, tt, ui.RoleSlider, T("Progress")).Bounds
				if progress.W < 80 || progress.H < 28 {
					t.Fatalf("progress too small: %+v", progress)
				}
				for _, label := range []string{"1000:00", "2000:00"} {
					clock, ok := accessInRectOK(t, tt, ui.RoleText, label, bar)
					if !ok {
						continue
					}
					assertNear(t, "clock width", clock.W, 52*s, .2)
					if clock.H > float32(math.Ceil(float64(15*s)))+1 {
						t.Fatalf("clock wraps: %+v", clock)
					}
					if clock.Y < bar.Y || clock.Y+clock.H > bar.Y+bar.H {
						t.Fatalf("clock outside bar %+v", clock)
					}
				}
				tools := mustAccess(t, tt, ui.RoleButton, "Desktop Lyrics").Bounds
				info := mustAccess(t, tt, ui.RoleButton, "Open Now Playing").Bounds
				if info.X+48 > tools.X {
					t.Fatal("track cover collides with controls")
				}
				// Tool slot remains visible after high-contrast and theme changes without resetting the queue.
				q := append([]music.Track(nil), a.pl.Queue()...)
				pos := a.pl.Position()
				tt.SetDark(true)
				settled(tt)
				if !reflect.DeepEqual(q, a.pl.Queue()) || a.pl.Position() != pos {
					t.Fatal("theme/scale reset playback")
				}
			})
		}
	}
}

func TestArcPlayerBarIndependentInfoLikeAndEmpty(t *testing.T) {
	a := playerBarFrameApp(t, "paused")
	without(a, "isLiked")
	calls := make(chan bool, 2)
	fake(a).like = func(_ string, on bool) error { calls <- on; return nil }
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	row := mustAccess(t, tt, ui.RoleRegion, T("Playback")).Bounds
	var artist ui.AccessInfo
	found := false
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleLink && n.Name == "The Northbound Ensemble · 北行乐团" && n.Bounds.Y >= row.Y {
			artist = n
			found = true
		}
	}
	if !found {
		t.Fatal("artist link hidden from accessibility")
	}
	q := append([]music.Track(nil), a.pl.Queue()...)
	tt.Focus("Like")
	tt.Key(0, ui.KeySpace)
	if !wait(t, calls, "bar like") {
		t.Fatal("Like did not run")
	}
	settled(tt)
	if a.nowPlaying || !reflect.DeepEqual(q, a.pl.Queue()) {
		t.Fatal("Like propagated to info or replaced queue")
	}
	// The text retains its original navigation without opening the playback page.
	tt.ClickAt(artist.Bounds.Center())
	settled(tt)
	if a.route.page != pageArtist || a.nowPlaying || !reflect.DeepEqual(q, a.pl.Queue()) {
		t.Fatalf("artist click changed playback: %+v", a.route)
	}
	empty := playerBarFrameApp(t, "empty")
	et := newTester(t, empty.view, 880, 580)
	settled(et)
	for _, label := range []string{"Play/Pause", "Previous", "Next", "Lyrics", "Queue"} {
		if !mustAccess(t, et, ui.RoleButton, label).Disabled {
			t.Fatalf("empty bar enabled %s", label)
		}
	}
	if !mustAccess(t, et, ui.RoleSlider, "Progress").Disabled {
		t.Fatal("empty progress enabled")
	}
	if _, ok := et.AccessByRole(ui.RoleButton, "Open Now Playing"); ok {
		t.Fatal("empty info remains actionable")
	}
	readonly := playerBarFrameApp(t, "read-only")
	rt := newTester(t, readonly.view, 880, 580)
	settled(rt)
	if _, ok := rt.AccessByRole(ui.RoleButton, "Like"); ok {
		t.Fatal("read-only bar exposes Like")
	}
}

func TestArcPlayerBarVolumeKeyboardAndHoverBridge(t *testing.T) {
	a := playerBarFrameApp(t, "paused")
	tt := newTester(t, a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	tt.Focus("Mute")
	settled(tt)
	if !a.volumeOpen || !tt.Focused("Mute") {
		t.Fatal("keyboard did not show volume without moving focus")
	}
	tt.Key(0, ui.KeyTab)
	settled(tt)
	if !tt.Focused("Volume") {
		t.Fatal("Tab cannot reach volume slider")
	}
	var popup ui.AccessInfo
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RolePopup {
			popup = n
			break
		}
	}
	if popup.Bounds.W < 104 || popup.Bounds.X < 8 || popup.Bounds.X+popup.Bounds.W > 872 {
		t.Fatalf("scaled popup bounds %+v", popup.Bounds)
	}
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	tt.Advance(20 * time.Millisecond)
	tt.Frame()
	if !a.volumeOpen {
		t.Fatal("pointer leaving dismissed keyboard volume")
	}
	tt.Key(0, ui.KeyHome)
	if a.volume != 0 {
		t.Fatal("Home did not mute")
	}
	tt.Key(0, ui.KeyEnd)
	if a.volume != 1 {
		t.Fatal("End did not set max volume")
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if a.volumeOpen || !tt.Focused("Mute") {
		t.Fatal("Esc failed to close/restore volume focus")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.volumeOpen {
		t.Fatal("Esc focus immediately reopened popup")
	}
	// A genuine new focus cycle can reopen the popup after Esc suppression.
	tt.Focus("Progress")
	tt.Focus("Mute")
	settled(tt)
	if !a.volumeOpen {
		t.Fatal("new volume focus cycle stayed suppressed after Esc")
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if a.volumeOpen || !tt.Focused("Mute") {
		t.Fatal("second Esc cycle failed")
	}
	// Fresh hover opening must keep the previously focused progress slider.
	b := playerBarFrameApp(t, "paused")
	bt := newTester(t, b.view, 880, 580)
	settled(bt)
	bt.Focus("Progress")
	mute := mustAccess(t, bt, ui.RoleButton, "Mute").Bounds
	bt.MoveTo(mute.Center())
	bt.Frame()
	if !b.volumeOpen || !bt.Focused("Progress") {
		t.Fatal("hover popup stole focus")
	}
	bt.MoveTo(ui.Point{X: mute.Center().X, Y: mute.Y - 4})
	bt.Advance(20 * time.Millisecond)
	bt.Frame()
	if !b.volumeOpen {
		t.Fatal("volume closed while crossing its eight DIP gap")
	}
	bt.MoveTo(ui.Point{X: 5, Y: 5})
	bt.Advance(20 * time.Millisecond)
	bt.Frame()
	if b.volumeOpen {
		t.Fatal("unfocused hover popup did not close")
	}
}

// Activity follows the actual pane, including a podcast's About pane.
func TestArcPlayerBarActivePane(t *testing.T) {
	for _, podcast := range []bool{false, true} {
		a := newTestApp()
		a.pal = paletteFor(ui.LightTheme())
		a.nowPlaying = true
		tr := song("active", "Active")
		if podcast {
			tr.ShowID = "show"
		}
		a.pl.Cue([]music.Track{tr})
		tt := newTester(t, func() { ui.Box().Style(style.Width(300), style.Height(200)).Children(a.barTools) }, 300, 200)
		label := "Lyrics"
		if podcast {
			label = "About This Episode"
		}
		pane := paneLyrics
		if podcast {
			pane = paneShow
		}
		for _, current := range []int{pane, paneQueue, paneComments} {
			a.npPane = current
			a.modelChanged()
			settled(tt)
			lyr := mustAccess(t, tt, ui.RoleButton, label)
			queue := mustAccess(t, tt, ui.RoleButton, "Queue")
			if lyr.Selected != (current == pane) || queue.Selected != (current == paneQueue) {
				t.Fatalf("podcast=%t pane=%d lyrics selected=%t queue=%t", podcast, current, lyr.Selected, queue.Selected)
			}
		}
	}
}

func TestArcPlayerBarProgressFocusSeekAndSmoke(t *testing.T) {
	a := playerBarFrameApp(t, "paused")
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	progress := mustAccess(t, tt, ui.RoleSlider, "Progress").Bounds
	before := tt.Image()
	tt.Focus("Progress")
	settled(tt)
	if changedPixels(before, tt.Image(), progress) < 30 {
		t.Fatal("Progress has no visible keyboard focus/thumb")
	}
	pos := a.pl.Position()
	tt.Key(0, ui.KeyRight)
	if a.pl.Position() <= pos {
		t.Fatal("keyboard seek stopped working")
	}
	tt.Key(0, ui.KeyHome)
	if a.pl.Position() != 0 {
		t.Fatal("Home did not seek to start")
	}
	tt.Press(progress.Center(), 0)
	tt.MoveTo(ui.Point{X: progress.X + progress.W*.7, Y: progress.Y - 35})
	tt.Frame()
	if a.pl.Position() != 0 {
		t.Fatal("drag committed before release")
	}
	tt.Release(ui.Point{X: progress.X + progress.W*.7, Y: progress.Y - 35})
	tt.Frame()
	if a.pl.Position() <= 0 {
		t.Fatal("drag outside did not commit on release")
	}
	for _, reduced := range []bool{false, true} {
		b := playerBarFrameApp(t, "paused")
		b.settings.Smoke = true
		bt := newTester(t, b.view, 880, 580)
		bt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
		settled(bt)
		bt.Advance(time.Second)
		bt.Frame()
		bt.Advance(time.Second)
		if bt.FrameRequested() {
			t.Fatalf("paused smoke still schedules frames reduce=%t", reduced)
		}
		if !b.settings.Smoke {
			t.Fatal("system preference overwrote Smoke")
		}
	}
	// 系统关闭动画时，用户明确开启的底部烟雾仍应在播放时显示。
	var frames [2]*image.RGBA
	for i, smoke := range []bool{false, true} {
		a := playerBarFrameApp(t, "playing")
		a.settings.Smoke = smoke
		tt := newTester(t, a.view, 880, 580)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		settled(tt)
		tt.Advance(2 * time.Second)
		tt.Frame()
		frames[i] = tt.Image()
	}
	if changedPixels(frames[0], frames[1], ui.Rect{X: 0, Y: 0, W: float32(frames[0].Bounds().Dx()), H: float32(frames[0].Bounds().Dy())}) < 20 {
		t.Fatal("enabled progress smoke invisible while playing with system animations off")
	}
}
