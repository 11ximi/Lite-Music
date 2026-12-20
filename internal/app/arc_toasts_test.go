package app

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func arcToastTester(t *testing.T, scene string, w, h int, dark bool, scale float32, prefs ui.Preferences) (*app, *ui.Tester) {
	t.Helper()
	a, tt, _ := arcToastTesterWithContext(t, scene, w, h, dark, scale, prefs)
	return a, tt
}

func arcToastTesterWithContext(t *testing.T, scene string, w, h int, dark bool, scale float32, prefs ui.Preferences) (*app, *ui.Tester, *ui.Context) {
	t.Helper()
	a := newTestApp()
	settings := strings.HasPrefix(scene, "settings-")
	if scene == "nowplaying-error" {
		a.pl.Cue(framesTracks(a))
		a.pl.Hold(10 * 1000 * 1000 * 1000)
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
	}
	if scene == "main-wallpaper" {
		a.wallpaper.bmp = ui.NewBitmap(coverImage(style.RGB(15, 90, 160), style.RGB(230, 130, 70)))
		a.settings.Wallpaper = "preview.jpg"
	}
	if scene == "main-glass" {
		a.settings.WindowMaterial = "glass"
		a.settings.MaterialOpacity = 0.65
	}
	var ctx *ui.Context
	var view func()
	if settings {
		a.settingsPage = "shortcuts"
		view = func() { ctx = ui.Current(); a.settingsView() }
	} else {
		view = func() { ctx = ui.Current(); a.view() }
	}
	tt := newTesterWith(t, view, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	if scene == "main-glass" {
		tt.SetVibrancy(true)
	}
	if scale > 0 {
		prefs.TextScale = scale
	}
	if prefs != (ui.Preferences{}) {
		tt.SetPreferences(prefs)
	}
	settled(tt)
	return a, tt, ctx
}

func arcToastStatus(t *testing.T, tt *ui.Tester, title string) ui.Rect {
	t.Helper()
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleStatus && n.Name == title && n.Bounds.W > 0 && n.Bounds.H > 0 {
			return n.Bounds
		}
	}
	t.Fatalf("no visible status %q among %q", title, tt.Texts())
	return ui.Rect{}
}

func arcToastFlush(tt *ui.Tester) {
	tt.Frame()
	tt.Frame()
}

func TestArcToastThemeGeometryAndScale(t *testing.T) {
	type scene struct {
		name     string
		settings bool
		err      bool
		msg      string
	}
	longErr := "Couldn't load this page: a long error message stays above the player and inside its content panel"
	noSpace := "Source error: " + strings.Repeat("OfflineWithoutSpacesABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", 3)
	scenes := []scene{
		{"main-info", false, false, T("Added to the playlist")},
		{"main-error", false, true, longErr},
		{"main-nospace", false, true, noSpace},
		{"settings-info", true, false, T("Recording stopped because another window took focus")},
		{"settings-error", true, true, "Use Ctrl, Alt or Command with a key, or use a function key"},
		{"settings-nospace", true, true, noSpace},
	}
	for _, sc := range scenes {
		sizes := [][2]int{{1180, 780}, {880, 580}, {640, 420}}
		if sc.settings {
			sizes = [][2]int{{780, 640}, {640, 420}}
		}
		for _, size := range sizes {
			for _, dark := range []bool{false, true} {
				for _, scale := range []float32{0, 2} {
					name := fmt.Sprintf("%s/%dx%d/%s/%v", sc.name, size[0], size[1], map[bool]string{true: "dark", false: "light"}[dark], scale)
					t.Run(name, func(t *testing.T) {
						a, tt, ctx := arcToastTesterWithContext(t, sc.name, size[0], size[1], dark, scale, ui.Preferences{})
						if sc.settings {
							a.showSettingsToast(sc.msg, sc.err)
						} else {
							a.showToast(sc.msg, sc.err)
						}
						settled(tt)

						root := arcToastStatus(t, tt, sc.msg)
						left, right, bottom, maxWidth := mainContentLeft(), float32(shellInset), playerBarHeightOf(ctx)+playerBarFloatBottom+shellInset+shellBorder+14, float32(420)
						if sc.settings {
							left, right, bottom, maxWidth = shellInset+settingsSidebarWidthFor(float32(size[0]), scale)+shellGap, shellInset, shellInset+16, 380
						}
						w := float32(size[0])
						limit := max(float32(0), min(maxWidth, w-left-right-32))
						if root.W > limit+0.5 {
							t.Fatalf("toast width %.1f exceeds safe limit %.1f: %+v", root.W, limit, root)
						}
						if root.X < left-0.5 || root.X+root.W > w-right+0.5 {
							t.Fatalf("toast outside horizontal anchors: %+v in %dx%d", root, size[0], size[1])
						}
						if center, want := root.X+root.W/2, (left+w-right)/2; math.Abs(float64(center-want)) > 1 {
							t.Fatalf("toast not centered: center %.1f want %.1f rect %+v", center, want, root)
						}
						if root.Y < 7.5 || root.Y+root.H > float32(size[1])-bottom+0.5 {
							t.Fatalf("toast outside vertical anchors: %+v bottom anchor %.1f", root, bottom)
						}
						if root.Y+root.H < float32(size[1])-bottom-1.5 {
							t.Fatalf("toast not anchored to the bottom: %+v bottom anchor %.1f", root, bottom)
						}
						text := arcTextBounds(t, tt, sc.msg)
						if text.X < root.X-0.5 || text.X+text.W > root.X+root.W+0.5 ||
							text.Y < root.Y-0.5 || text.Y+text.H > root.Y+root.H+0.5 {
							t.Fatalf("text outside toast: text=%+v toast=%+v", text, root)
						}
						if text.H < 14 || root.H < 30 {
							t.Fatalf("toast collapsed: root=%+v text=%+v", root, text)
						}

						p := paletteFor(&ui.Theme{Dark: dark})
						fill, border := p.raised, p.controlBorder
						if sc.err {
							if p.dark {
								fill = fill.MixOklab(p.accent, 0.08)
							} else {
								fill = fill.MixOklab(p.accent, 0.05)
							}
							border = p.accent
						}
						if c := arcContrast(p.text, fill); c < 4.5 {
							t.Fatalf("toast text contrast %.2f < 4.5", c)
						}
						// A toast taller than its viewport scrolls inside it;
						// its layout corners are clipped, so sample only when
						// the full panel shows.
						if root.H < float32(size[1])-bottom-8-0.5 {
							img := tt.Image()
							px := int(math.Round(float64(root.X + root.W/2)))
							py := int(math.Round(float64(root.Y + 4)))
							r, g, b := pixelAt(img, px, py)
							if d := colorDistance(style.RGB(r, g, b), fill); d > 2 {
								t.Fatalf("toast fill (%d,%d,%d) distance %.1f from %v", r, g, b, d, fill)
							}
							best := 1e9
							for y := int(math.Round(float64(root.Y))) - 1; y <= int(math.Round(float64(root.Y)))+2; y++ {
								r, g, b := pixelAt(img, px, y)
								best = min(best, colorDistance(style.RGB(r, g, b), border))
							}
							if best > 24 {
								t.Fatalf("toast border distance %.1f from %v", best, border)
							}
						}
					})
				}
			}
		}
	}
}

func TestArcToastScaleAndLivePreferences(t *testing.T) {
	longErr := "Couldn't load this page: a long error message stays above the player and inside its content panel"
	small, smallTT := arcToastTester(t, "main-error", 880, 580, false, 0, ui.Preferences{})
	small.showToast(longErr, true)
	settled(smallTT)
	rootSmall := arcToastStatus(t, smallTT, longErr)
	textSmall := arcTextBounds(t, smallTT, longErr)

	a, tt := arcToastTester(t, "main-error", 880, 580, false, 0, ui.Preferences{})
	a.showToast(longErr, true)
	arcToastFlush(tt)
	if !tt.HasText(longErr) {
		t.Fatalf("toast missing after show: %q", tt.Texts())
	}
	beforeText := arcTextBounds(t, tt, longErr)
	beforeRoot := arcToastStatus(t, tt, longErr)
	tt.Advance(2 * time.Second)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{TextScale: 2, HighContrast: true})
	tt.Frame()
	tt.Frame()
	afterText := arcTextBounds(t, tt, longErr)
	afterRoot := arcToastStatus(t, tt, longErr)
	if afterText.H-beforeText.H < 8 || afterRoot.H-beforeRoot.H < 12 {
		t.Fatalf("live text scale did not grow the toast: text %.1f->%.1f root %.1f->%.1f", beforeText.H, afterText.H, beforeRoot.H, afterRoot.H)
	}
	if textSmall.H < 14 || rootSmall.H < 30 {
		t.Fatalf("baseline toast collapsed: %+v / %+v", rootSmall, textSmall)
	}
	darkP := paletteFor(&ui.Theme{Dark: true})
	darkFill := darkP.raised.MixOklab(darkP.accent, 0.08)
	img := tt.Image()
	r, g, b := pixelAt(img, int(math.Round(float64(afterRoot.X+afterRoot.W/2))), int(math.Round(float64(afterRoot.Y+4))))
	if d := colorDistance(style.RGB(r, g, b), darkFill); d > 2 {
		t.Fatalf("toast did not follow dark theme: (%d,%d,%d) distance %.1f", r, g, b, d)
	}
	// The preference changes did not restart the toast timer.
	tt.Advance(1500 * time.Millisecond)
	if !tt.HasText(longErr) {
		t.Fatal("toast disappeared before its remaining time after a live preference change")
	}
	tt.Advance(time.Second)
	if tt.HasText(longErr) {
		t.Fatal("toast stayed after its original time")
	}

	// Repeating the same message shows it anew without stacking.
	a2, tt2 := arcToastTester(t, "main-info", 880, 580, false, 0, ui.Preferences{})
	a2.showToast("Saved to the library", false)
	arcToastFlush(tt2)
	if !tt2.HasText("Saved to the library") {
		t.Fatal("info toast missing")
	}
	tt2.Advance(3 * time.Second)
	a2.showToast("Saved to the library", false)
	arcToastFlush(tt2)
	tt2.Advance(3 * time.Second)
	if !tt2.HasText("Saved to the library") {
		t.Fatal("repeated toast did not restart its time")
	}
	tt2.Advance(2 * time.Second)
	if tt2.HasText("Saved to the library") {
		t.Fatal("repeated toast outlived its second time")
	}

	// Settings toasts use the same message ID rule: repeated messages
	// restart their time without stacking.
	a3, tt3 := arcToastTester(t, "settings-info", 780, 640, false, 0, ui.Preferences{})
	a3.showSettingsToast("Settings saved", false)
	arcToastFlush(tt3)
	if !tt3.HasText("Settings saved") {
		t.Fatal("settings toast missing")
	}
	tt3.Advance(3 * time.Second)
	a3.showSettingsToast("Settings saved", false)
	arcToastFlush(tt3)
	tt3.Advance(3 * time.Second)
	if !tt3.HasText("Settings saved") {
		t.Fatal("repeated settings toast did not restart its time")
	}
	tt3.Advance(2 * time.Second)
	if tt3.HasText("Settings saved") {
		t.Fatal("repeated settings toast outlived its second time")
	}
}

func TestArcToastMultiHoverAndScroll(t *testing.T) {
	a, tt := arcToastTester(t, "main-multi", 640, 420, false, 2, ui.Preferences{})
	msgs := []string{"Added to the playlist", "Couldn't refresh this page: offline", "Playlist deleted"}
	for _, msg := range msgs {
		a.showToast(msg, msg != "Added to the playlist" && msg != "Playlist deleted")
		arcToastFlush(tt)
	}
	rects := make([]ui.Rect, len(msgs))
	for i, msg := range msgs {
		rects[i] = arcToastStatus(t, tt, msg)
		if rects[i].X < 0 || rects[i].X+rects[i].W > 640.5 || rects[i].Y < 7.5 || rects[i].Y+rects[i].H > 420.5 {
			t.Fatalf("toast %q outside window: %+v", msg, rects[i])
		}
	}
	for i := 1; i < len(rects); i++ {
		if rects[i].Y < rects[i-1].Y+rects[i-1].H+7 {
			t.Fatalf("toasts overlap or out of order: %+v then %+v", rects[i-1], rects[i])
		}
	}
	// The newest three show; an older one waits hidden.
	a.showToast("Fourth notification", false)
	arcToastFlush(tt)
	if tt.HasText(msgs[0]) {
		t.Fatalf("oldest toast still shown: %q", tt.Texts())
	}
	for _, msg := range append(msgs[1:], "Fourth notification") {
		arcToastStatus(t, tt, msg)
	}
	// Pointing at one pauses the whole group; leaving lets them expire.
	newest := arcToastStatus(t, tt, "Fourth notification")
	tt.MoveTo(ui.Point{X: newest.X + newest.W/2, Y: newest.Y + newest.H/2})
	tt.Advance(10 * time.Second)
	if !tt.HasText("Fourth notification") {
		t.Fatal("toast expired while hovered")
	}
	tt.MoveTo(ui.Point{X: 12, Y: 12})
	tt.Advance(5 * time.Second)
	if tt.HasText("Fourth notification") {
		t.Fatal("toast stayed after pointer left")
	}

	// Three long errors at minimum size stay inside the window, can be
	// scrolled in place, and never push outside the max height.
	aLong, ttLong := arcToastTester(t, "main-error", 640, 420, true, 2, ui.Preferences{})
	longErr := "Couldn't load this page: a long error message stays above the player and inside its content panel"
	for i := range 3 {
		aLong.showToast(fmt.Sprintf("%d %s", i, longErr), true)
		arcToastFlush(ttLong)
	}
	latest := arcToastStatus(t, ttLong, "2 "+longErr)
	if latest.Y < 7.5 || latest.Y+latest.H > 420.5 || latest.X < 0 || latest.X+latest.W > 640.5 {
		t.Fatalf("latest long toast outside window: %+v", latest)
	}
	point := ui.Point{X: latest.X + latest.W/2, Y: latest.Y + latest.H/2}
	if !ttLong.SurfaceScrollsAt(point, -120) {
		t.Fatal("overflowing toast stack does not scroll in place")
	}
	ttLong.Scroll(point, 0, -400)
	ttLong.Frame()
	oldest := arcToastStatus(t, ttLong, "0 "+longErr)
	if oldest.Y < 7.5 || oldest.Y+oldest.H > 420.5 {
		t.Fatalf("scrolling up did not reveal the older toast cleanly: %+v", oldest)
	}

	// Settings toasts stack the newest three the same way.
	aSet, ttSet := arcToastTester(t, "settings-multi", 640, 420, true, 2, ui.Preferences{})
	setMsgs := []string{
		T("Recording stopped because another window took focus"),
		T("Couldn't check for updates."),
		T("Added to the playlist"),
	}
	for i, msg := range setMsgs {
		aSet.showSettingsToast(msg, i == 1)
		arcToastFlush(ttSet)
	}
	for i, msg := range setMsgs {
		r := arcToastStatus(t, ttSet, msg)
		if r.X < 0 || r.X+r.W > 640.5 || r.Y < 7.5 || r.Y+r.H > 420.5 {
			t.Fatalf("settings toast %q outside window: %+v", msg, r)
		}
		if i > 0 {
			prev := arcToastStatus(t, ttSet, setMsgs[i-1])
			if r.Y < prev.Y+prev.H+7 {
				t.Fatalf("settings toasts overlap: %+v then %+v", prev, r)
			}
		}
	}
}

func TestArcToastFocusAndBadgeColors(t *testing.T) {
	// High-contrast text stays readable on both toast surfaces.
	for _, dark := range []bool{false, true} {
		p := paletteFor(&ui.Theme{Dark: dark})
		p.muted = p.text
		fill := p.raised
		if dark {
			fill = fill.MixOklab(p.accent, 0.08)
		} else {
			fill = fill.MixOklab(p.accent, 0.05)
		}
		if c := arcContrast(p.text, fill); c < 4.5 {
			t.Fatalf("high-contrast dark=%t text contrast %.2f < 4.5", dark, c)
		}
		if c := arcContrast(p.accent, p.raised); c < 3 {
			t.Fatalf("dark=%t accent border contrast %.2f < 3", dark, c)
		}
	}
}

func arcToastActionTester(t *testing.T, w, h int, dark bool, scale float32, action string, timeout time.Duration, onAction func()) (*ui.Tester, *ui.Context) {
	t.Helper()
	var ctx *ui.Context
	view := func() {
		c := ui.Current()
		ctx = c
		base := *ui.Untrack(func() *ui.Theme { return c.Theme() })
		p := paletteFor(&base)
		applyTheme(&base, p)
		th := ui.NewSignal(&base)
		ui.Themed(th).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.paper())).Children(func() {
			ui.Button("Other").Key("other").OnClick(func() {})
			appToastViewport(func() palette { c.Theme(); return p },
				func() float32 { return 0 }, func() float32 { return 0 }, func() float32 { return 16 }, 420, nil)
		})
	}
	tt := newTesterWith(t, view, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	if scale > 0 {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
	}
	settled(tt)
	ctx.AddToast(ui.Toast{ID: "playlist-deleted", Title: "Playlist deleted", Action: action, OnAction: onAction, Timeout: timeout})
	arcToastFlush(tt)
	return tt, ctx
}

func TestArcToastActionKeyboardTimerAndLayout(t *testing.T) {
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeySpace} {
		fired := 0
		tt, _ := arcToastActionTester(t, 880, 580, false, 0, "Undo", 0, func() { fired++ })
		if err := tt.Focus("Undo"); err != nil {
			t.Fatalf("focus action: %v", err)
		}
		if key == ui.KeyEnter {
			btn, ok := tt.AccessByRole(ui.RoleButton, "Undo")
			if !ok {
				t.Fatal("action button missing")
			}
			p := paletteFor(&ui.Theme{})
			img := tt.Image()
			best := 1e9
			midY := int(math.Round(float64(btn.Bounds.Y + btn.Bounds.H/2)))
			for x := int(math.Round(float64(btn.Bounds.X))) - 7; x <= int(math.Round(float64(btn.Bounds.X)))-1; x++ {
				r, g, b := pixelAt(img, x, midY)
				best = min(best, colorDistance(style.RGB(r, g, b), p.focus))
			}
			if best > 28 {
				t.Fatalf("action focus ring is not themed: best distance %.1f from focus %v", best, p.focus)
			}
		}
		tt.Key(0, key)
		if fired != 1 || tt.HasText("Playlist deleted") {
			t.Fatalf("key %v: fired=%d texts=%q", key, fired, tt.Texts())
		}
		tt.Key(0, key)
		if fired != 1 {
			t.Fatalf("key %v fired action again: %d", key, fired)
		}
		tt.Close()
	}
	// Click and Escape.
	fired := 0
	tt, _ := arcToastActionTester(t, 880, 580, false, 0, "Undo", 0, func() { fired++ })
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	if fired != 1 || tt.HasText("Playlist deleted") {
		t.Fatalf("click: fired=%d texts=%q", fired, tt.Texts())
	}
	tt.Close()

	fired = 0
	tt, _ = arcToastActionTester(t, 880, 580, false, 0, "Undo", 0, func() { fired++ })
	if err := tt.Focus("Undo"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	if fired != 0 || tt.HasText("Playlist deleted") {
		t.Fatalf("escape: fired=%d texts=%q", fired, tt.Texts())
	}
	tt.Close()

	// Focus pauses the timer; leaving the toast resumes it.
	fired = 0
	tt, _ = arcToastActionTester(t, 880, 580, false, 0, "Undo", 4*time.Second, func() { fired++ })
	if err := tt.Focus("Undo"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(5 * time.Second)
	if !tt.HasText("Playlist deleted") {
		t.Fatal("focused toast expired")
	}
	if err := tt.Focus("Other"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(5 * time.Second)
	if tt.HasText("Playlist deleted") || fired != 0 {
		t.Fatalf("blurred toast stayed or fired: fired=%d texts=%q", fired, tt.Texts())
	}
	tt.Close()

	// A long label wraps inside the action hit area and stays themed.
	for _, dark := range []bool{false, true} {
		fired = 0
		tt, _ := arcToastActionTester(t, 640, 420, dark, 2, "Undo Change With A Very Long Label", 0, func() { fired++ })
		root := arcToastStatus(t, tt, "Playlist deleted")
		btn, ok := tt.AccessByRole(ui.RoleButton, "Undo Change With A Very Long Label")
		if !ok {
			t.Fatalf("dark=%t action button missing", dark)
		}
		if btn.Bounds.X < root.X-0.5 || btn.Bounds.X+btn.Bounds.W > root.X+root.W+0.5 ||
			btn.Bounds.Y < root.Y-0.5 || btn.Bounds.Y+btn.Bounds.H > root.Y+root.H+0.5 {
			t.Fatalf("dark=%t action outside toast: btn=%+v toast=%+v", dark, btn.Bounds, root)
		}
		if text, ok := tt.Find("Undo Change With A Very Long Label"); ok && text.W < btn.Bounds.W-1 {
			if text.X < btn.Bounds.X-0.5 || text.X+text.W > btn.Bounds.X+btn.Bounds.W+0.5 ||
				text.Y < btn.Bounds.Y-0.5 || text.Y+text.H > btn.Bounds.Y+btn.Bounds.H+0.5 {
				t.Fatalf("dark=%t action text clipped: text=%+v btn=%+v", dark, text, btn.Bounds)
			}
		}
		if btn.Bounds.W > 420*0.4+1 {
			t.Fatalf("dark=%t action wider than 40%% limit: btn %.1f", dark, btn.Bounds.W)
		}
		if root.H < 60 {
			t.Fatalf("dark=%t wrapped action did not grow toast: %+v", dark, root)
		}
		if err := tt.Click("Undo Change With A Very Long Label"); err != nil || fired != 1 {
			t.Fatalf("dark=%t action click: fired=%d err=%v", dark, fired, err)
		}
		tt.Close()
	}
}

func TestArcToastNowPlayingClearance(t *testing.T) {
	longErr := "Couldn't load this page: a long error message stays above the player and inside its content panel"
	for _, pane := range []int{paneLyrics, paneStage, paneWall} {
		for _, size := range [][2]int{{1180, 780}, {880, 580}, {640, 420}} {
			for _, scale := range []float32{0, 2} {
				a, tt := arcToastTester(t, "nowplaying-error", size[0], size[1], false, scale, ui.Preferences{})
				a.npPane = pane
				a.modelChanged()
				a.showToast(longErr, true)
				settled(tt)
				root := arcToastStatus(t, tt, longErr)
				if root.Y < 7.5 || root.X < 0 || root.X+root.W > float32(size[0])+0.5 || root.Y+root.H > float32(size[1])+0.5 {
					t.Fatalf("pane %v %dx%d scale %v: toast outside window: %+v", pane, size[0], size[1], scale, root)
				}
				for _, n := range tt.AccessAll() {
					if n.Bounds.W <= 0 || n.Bounds.H <= 0 || n.Name == "" {
						continue
					}
					if n.Role != ui.RoleButton && n.Role != ui.RoleSlider {
						continue
					}
					// Like/More sit in the track info row, not in the
					// bottom controls the playback anchor keeps clear.
					if n.Name == T("Like") || n.Name == T("More") {
						continue
					}
					if n.Bounds.Y+n.Bounds.H < 0 || n.Bounds.Y > float32(size[1]) {
						continue
					}
					ow := min(root.X+root.W, n.Bounds.X+n.Bounds.W) - max(root.X, n.Bounds.X)
					oh := min(root.Y+root.H, n.Bounds.Y+n.Bounds.H) - max(root.Y, n.Bounds.Y)
					if ow > 0.5 && oh > 0.5 {
						t.Fatalf("pane %v %dx%d scale %v: toast %+v overlaps control %q %+v", pane, size[0], size[1], scale, root, n.Name, n.Bounds)
					}
				}
			}
		}
	}
}
func TestArcToastSettingsBottomClearance(t *testing.T) {
	arcSettingsAvailable(t)
	const shortcutErr = "Use Ctrl, Alt or Command with a key, or use a function key"
	for _, size := range [][2]int{{780, 640}, {640, 420}} {
		for _, dark := range []bool{false, true} {
			for _, scale := range []float32{0, 2} {
				a := settingsFrameApp("general")
				tt := newTesterWith(t, a.settingsView, float32(size[0]), float32(size[1]), ui.TesterOptions{Dark: dark})
				if scale > 0 {
					tt.SetPreferences(ui.Preferences{TextScale: scale})
				}
				settled(tt)
				point := ui.Point{X: float32(size[0]) * 0.72, Y: float32(size[1]) * 0.45}
				tt.Scroll(point, 0, 100000)
				settled(tt)
				a.showSettingsToast(shortcutErr, true)
				settled(tt)
				tt.Scroll(point, 0, 100000)
				settled(tt)
				toast := arcToastStatus(t, tt, shortcutErr)
				status := func() string {
					a.watchUpdate()
					text, _, _, _ := a.updateStatus()
					return text
				}()
				last := arcSettingsText(t, tt, status)
				if gap := toast.Y - (last.Y + last.H); gap < 12 {
					t.Fatalf("%dx%d %s scale %v: last card bottom padding/border covered by toast (gap %.1f): last=%+v toast=%+v", size[0], size[1], map[bool]string{true: "dark", false: "light"}[dark], scale, gap, last, toast)
				}
				if last.Y+last.H > float32(size[1])-shellInset {
					t.Fatalf("last card outside panel: %+v", last)
				}
				tt.Close()
			}
		}
	}
}

func TestArcToastIdleAndReducedMotion(t *testing.T) {
	for _, tc := range []struct {
		scene string
		w, h  int
		dark  bool
		prefs ui.Preferences
		msg   string
		err   bool
	}{
		{"main-info", 880, 580, false, ui.Preferences{}, T("Added to the playlist"), false},
		{"main-info", 640, 420, true, ui.Preferences{}, T("Added to the playlist"), false},
		{"settings-info", 780, 640, false, ui.Preferences{}, T("Recording stopped because another window took focus"), false},
		{"main-wallpaper", 880, 580, false, ui.Preferences{}, "Couldn't refresh this page: offline", true},
		{"main-glass", 880, 580, true, ui.Preferences{}, "Couldn't refresh this page: offline", true},
		{"main-reduced", 880, 580, false, ui.Preferences{ReduceMotion: true}, "Couldn't refresh this page: offline", true},
	} {
		settings := strings.HasPrefix(tc.scene, "settings-")
		a, tt := arcToastTester(t, tc.scene, tc.w, tc.h, tc.dark, 0, tc.prefs)
		if settings {
			a.showSettingsToast(tc.msg, tc.err)
		} else {
			a.showToast(tc.msg, tc.err)
		}
		settled(tt)
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
		if !tt.HasText(tc.msg) {
			t.Fatalf("%s: toast missing", tc.scene)
		}
		if tt.FrameRequested() {
			t.Fatalf("%s: visible toast requested frames while idle", tc.scene)
		}
		tt.Advance(5 * time.Second)
		tt.Frame()
		if tt.HasText(tc.msg) {
			t.Fatalf("%s: toast did not expire", tc.scene)
		}
		if tt.FrameRequested() {
			t.Fatalf("%s: closed toast requested an animation frame", tc.scene)
		}
	}
}

func TestArcToastWallpaperGlassOpaque(t *testing.T) {
	longErr := "Couldn't load this page: a long error message stays above the player and inside its content panel"
	for _, scene := range []string{"main-wallpaper", "main-glass"} {
		for _, dark := range []bool{false, true} {
			a, tt := arcToastTester(t, scene, 880, 580, dark, 0, ui.Preferences{})
			a.showToast(longErr, true)
			settled(tt)
			root := arcToastStatus(t, tt, longErr)
			p := a.pal
			fill := p.raised
			if p.dark {
				fill = fill.MixOklab(p.accent, 0.08)
			} else {
				fill = fill.MixOklab(p.accent, 0.05)
			}
			if c := arcContrast(p.text, fill); c < 4.5 {
				t.Fatalf("%s dark=%t contrast %.2f < 4.5", scene, dark, c)
			}
			img := tt.Image()
			px := int(math.Round(float64(root.X + root.W/2)))
			py := int(math.Round(float64(root.Y + 4)))
			r, g, b := pixelAt(img, px, py)
			if d := colorDistance(style.RGB(r, g, b), fill); d > 2 {
				t.Fatalf("%s dark=%t toast is not opaque raised: (%d,%d,%d) vs %v", scene, dark, r, g, b, fill)
			}
		}
	}
}
