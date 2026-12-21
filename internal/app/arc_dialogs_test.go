package app

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func dialogTester(t *testing.T, scene string, w, h int, dark bool, scale float32) (*app, *ui.Tester) {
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
	return a, tt
}

func TestArcDialogGeometryAndTextScale(t *testing.T) {
	type scene struct {
		name     string
		scene    string
		title    string
		actions  []string
		width    float32
		settings bool
	}
	scenes := []scene{
		{"close", "close", T("Close the Main Window?"), []string{T("Cancel"), T("Minimize to Tray"), T("Quit")}, 420, false},
		{"new playlist", "name-new", T("New Playlist"), []string{T("Cancel"), T("Create")}, 360, false},
		{"delete playlist", "delete-long", T("Delete Playlist"), []string{T("Cancel"), T("Delete")}, 360, false},
		{"sign in", "signin-idle", Tf("Sign in to %s", "fake"), []string{T("Cancel"), T("Sign In")}, 360, false},
		{"sign in QR", "signin-qr", Tf("Sign in to %s", "fake"), []string{T("Cancel")}, 360, false},
		{"settings sign in", "settings-signin", Tf("Sign in to %s", "fake"), []string{T("Cancel"), T("Sign In")}, 360, true},
	}
	for _, sc := range scenes {
		for _, size := range [][2]int{{900, 600}, {640, 420}} {
			if sc.settings && size[0] == 900 {
				size = [2]int{780, 640}
			}
			for _, dark := range []bool{false, true} {
				for _, scale := range []float32{1, 2} {
					name := fmt.Sprintf("%s/%dx%d/%s/%v", sc.name, size[0], size[1], map[bool]string{true: "dark", false: "light"}[dark], scale)
					t.Run(name, func(t *testing.T) {
						_, tt := dialogTester(t, sc.scene, size[0], size[1], dark, scale)
						panel, ok := tt.AccessByRole(ui.RoleDialog, sc.title)
						if !ok {
							t.Fatalf("dialog %q missing", sc.title)
						}
						wantW := min(sc.width, float32(size[0])-32)
						if math.Abs(float64(panel.Bounds.W-wantW)) > 1 {
							t.Fatalf("panel width %.1f, want %.1f", panel.Bounds.W, wantW)
						}
						if panel.Bounds.X < 15.5 || panel.Bounds.X+panel.Bounds.W > float32(size[0])-15.5 ||
							panel.Bounds.Y < 15.5 || panel.Bounds.Y+panel.Bounds.H > float32(size[1])-15.5 {
							t.Fatalf("panel outside safe margin: %+v in %dx%d", panel.Bounds, size[0], size[1])
						}
						if panel.Bounds.H > float32(size[1])-32+0.5 {
							t.Fatalf("panel taller than viewport margin: %+v", panel.Bounds)
						}
						heading, ok := tt.AccessByRole(ui.RoleHeading, sc.title)
						if !ok {
							t.Fatalf("heading %q missing", sc.title)
						}
						if heading.Bounds.W <= 0 || heading.Bounds.X < panel.Bounds.X-0.5 ||
							heading.Bounds.X+heading.Bounds.W > panel.Bounds.X+panel.Bounds.W+0.5 {
							t.Fatalf("heading clipped: heading=%+v panel=%+v", heading.Bounds, panel.Bounds)
						}
						rects := make([]ui.Rect, 0, len(sc.actions))
						for _, label := range sc.actions {
							btn, ok := tt.AccessByRole(ui.RoleButton, label)
							if !ok {
								t.Fatalf("action %q missing", label)
							}
							if btn.Bounds.H < uiControlHeight-0.5 || btn.Bounds.W <= 0 {
								t.Fatalf("action %q collapsed: %+v", label, btn.Bounds)
							}
							if btn.Bounds.X < panel.Bounds.X-0.5 || btn.Bounds.Y < panel.Bounds.Y-0.5 ||
								btn.Bounds.X+btn.Bounds.W > panel.Bounds.X+panel.Bounds.W+0.5 ||
								btn.Bounds.Y+btn.Bounds.H > panel.Bounds.Y+panel.Bounds.H+0.5 {
								t.Fatalf("action %q outside panel: btn=%+v panel=%+v", label, btn.Bounds, panel.Bounds)
							}
							if btn.Bounds.Y+btn.Bounds.H > float32(size[1])-15.5 {
								t.Fatalf("action %q below viewport: %+v", label, btn.Bounds)
							}
							for _, prev := range rects {
								overlapW := min(prev.X+prev.W, btn.Bounds.X+btn.Bounds.W) - max(prev.X, btn.Bounds.X)
								overlapH := min(prev.Y+prev.H, btn.Bounds.Y+btn.Bounds.H) - max(prev.Y, btn.Bounds.Y)
								if overlapW > 0.5 && overlapH > 0.5 {
									t.Fatalf("actions overlap: %+v and %+v", prev, btn.Bounds)
								}
							}
							rects = append(rects, btn.Bounds)
						}
						if sc.name == "sign in QR" {
							qr, ok := tt.AccessByRole(ui.RoleImage, T("Sign-in QR Code"))
							if !ok || math.Abs(float64(qr.Bounds.W-208)) > 0.5 {
								t.Fatalf("QR is not fixed 208 wide: %+v ok=%v", qr.Bounds, ok)
							}
							if qr.Bounds.X < panel.Bounds.X-0.5 || qr.Bounds.X+qr.Bounds.W > panel.Bounds.X+panel.Bounds.W+0.5 {
								t.Fatalf("QR clipped horizontally: qr=%+v panel=%+v", qr.Bounds, panel.Bounds)
							}
						}
					})
				}
			}
		}
	}

	// Text controls grow once with TextScale instead of keeping fixed heights.
	_, base := dialogTester(t, "close", 900, 600, false, 1)
	_, big := dialogTester(t, "close", 900, 600, false, 2)
	for _, tc := range []struct {
		name  string
		role  ui.AccessRole
		label string
		delta float32
	}{
		{"title", ui.RoleHeading, T("Close the Main Window?"), 10},
		{"body", ui.RoleText, T("Quit the app, or keep playing in the tray."), 8},
		{"checkbox", ui.RoleCheckBox, T("Remember My Choice"), 8},
		{"secondary action", ui.RoleButton, T("Cancel"), 10},
		{"primary action", ui.RoleButton, T("Quit"), 10},
	} {
		a, _ := base.AccessByRole(tc.role, tc.label)
		b, _ := big.AccessByRole(tc.role, tc.label)
		if b.Bounds.H-a.Bounds.H < tc.delta {
			t.Fatalf("%s did not grow with TextScale: %.1f -> %.1f", tc.name, a.Bounds.H, b.Bounds.H)
		}
	}

	_, base = dialogTester(t, "name-long", 900, 600, false, 1)
	_, big = dialogTester(t, "name-long", 900, 600, false, 2)
	bi, _ := base.AccessByRole(ui.RoleTextField, T("Playlist Name"))
	bb, _ := big.AccessByRole(ui.RoleTextField, T("Playlist Name"))
	if bb.Bounds.H-bi.Bounds.H < 8 {
		t.Fatalf("text input did not grow with TextScale: %.1f -> %.1f", bi.Bounds.H, bb.Bounds.H)
	}
	_, base = dialogTester(t, "signin-error", 900, 600, false, 1)
	_, big = dialogTester(t, "signin-error", 900, 600, false, 2)
	be, _ := base.AccessByRole(ui.RoleText, dialogFrameSignInError())
	bx, _ := big.AccessByRole(ui.RoleText, dialogFrameSignInError())
	if bx.Bounds.H-be.Bounds.H < 8 {
		t.Fatalf("sign-in error did not grow with TextScale: %.1f -> %.1f", be.Bounds.H, bx.Bounds.H)
	}
}

func pixelAt(img image.Image, x, y int) (uint8, uint8, uint8) {
	r, g, b, _ := img.At(x, y).RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}

func colorDistance(a, b style.Color) float64 {
	dr, dg, db := float64(a.R)-float64(b.R), float64(a.G)-float64(b.G), float64(a.B)-float64(b.B)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func TestArcDialogSurfacePixels(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(map[bool]string{false: "light", true: "dark"}[dark], func(t *testing.T) {
			a := newTestApp()
			a.settings.WindowMaterial = "opaque"
			p := paletteFor(&ui.Theme{Dark: dark})
			a.requestMainClose()
			view := func() {
				a.closeMainDialog(p)
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Box().Style(style.Width(style.Percent(50)), style.Height(style.Fill), style.Background(style.Hex("#ffffff")))
					ui.Box().Style(style.Width(style.Percent(50)), style.Height(style.Fill), style.Background(style.Hex("#000000")))
				})
			}
			tt := newTesterWith(t, view, 900, 600, ui.TesterOptions{Dark: dark})
			tt.Frame()
			panel, ok := tt.AccessByRole(ui.RoleDialog, T("Close the Main Window?"))
			if !ok {
				t.Fatal("close dialog missing")
			}
			img := tt.Image()
			alpha := float64(0.35)
			if dark {
				alpha = 0.50
			}
			wantLight := uint8(math.Round(255 * (1 - alpha)))
			for _, sample := range []struct{ x, want int }{{448, int(wantLight)}, {452, 0}} {
				r, g, b := pixelAt(img, sample.x, 8)
				if absInt(int(r)-sample.want) > 2 || absInt(int(g)-sample.want) > 2 || absInt(int(b)-sample.want) > 2 {
					t.Fatalf("scrim at x=%d: got (%d,%d,%d), want %d", sample.x, r, g, b, sample.want)
				}
			}
			raised := style.RGBA(p.raised.R, p.raised.G, p.raised.B, 255)
			insideX := int(math.Round(float64(panel.Bounds.X + panel.Bounds.W/2)))
			insideY := int(math.Round(float64(panel.Bounds.Y + panel.Bounds.H - 8)))
			r, g, b := pixelAt(img, insideX, insideY)
			if absInt(int(r)-int(raised.R)) > 1 || absInt(int(g)-int(raised.G)) > 1 || absInt(int(b)-int(raised.B)) > 1 {
				t.Fatalf("panel interior is not raised: got (%d,%d,%d), want (%d,%d,%d)", r, g, b, raised.R, raised.G, raised.B)
			}
			top := int(math.Round(float64(panel.Bounds.Y)))
			border := style.RGBA(p.controlBorder.R, p.controlBorder.G, p.controlBorder.B, 255)
			best := 1e9
			for y := top - 1; y <= top+2; y++ {
				r, g, b := pixelAt(img, insideX, y)
				best = min(best, colorDistance(style.RGB(r, g, b), border))
			}
			if best > 20 {
				t.Fatalf("panel border color not found near top edge: nearest distance %.1f", best)
			}
			cornerX := int(math.Round(float64(panel.Bounds.X + 1)))
			cornerY := int(math.Round(float64(panel.Bounds.Y + 1)))
			cr, cg, cb := pixelAt(img, cornerX, cornerY)
			if colorDistance(style.RGB(cr, cg, cb), raised) < 30 {
				t.Fatalf("panel corner is square instead of rounded: pixel (%d,%d,%d)", cr, cg, cb)
			}
		})
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestArcDialogScrollKeepsActionsFixed(t *testing.T) {
	a, tt := dialogTester(t, "signin-qr", 640, 420, false, 2)
	panel, _ := tt.AccessByRole(ui.RoleDialog, Tf("Sign in to %s", "fake"))
	cancel, _ := tt.AccessByRole(ui.RoleButton, T("Cancel"))
	qr, ok := tt.AccessByRole(ui.RoleImage, T("Sign-in QR Code"))
	if !ok {
		t.Fatal("QR missing")
	}
	if !tt.Focused(T("Cancel")) {
		t.Fatal("Cancel is not initially focused")
	}
	if qr.Bounds.H >= 207 {
		t.Fatalf("QR should be clipped at the top of the scrolled body: %+v", qr.Bounds)
	}
	if cancel.Bounds.Y+cancel.Bounds.H > panel.Bounds.Y+panel.Bounds.H+0.5 {
		t.Fatalf("Cancel is outside the panel: %+v", cancel.Bounds)
	}
	beforeCancel := cancel.Bounds
	topQR := qr.Bounds
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	qr, _ = tt.AccessByRole(ui.RoleImage, T("Sign-in QR Code"))
	cancel, _ = tt.AccessByRole(ui.RoleButton, T("Cancel"))
	if qr.Bounds.Y >= topQR.Y {
		t.Fatalf("PageDown did not scroll the body: QR %.1f -> %.1f", topQR.Y, qr.Bounds.Y)
	}
	if cancel.Bounds != beforeCancel {
		t.Fatalf("actions moved while scrolling: %+v -> %+v", beforeCancel, cancel.Bounds)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	qr, _ = tt.AccessByRole(ui.RoleImage, T("Sign-in QR Code"))
	if qr.Bounds.H < 207 {
		t.Fatalf("QR not fully visible after End: %+v", qr.Bounds)
	}
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	qr, _ = tt.AccessByRole(ui.RoleImage, T("Sign-in QR Code"))
	if qr.Bounds.Y != topQR.Y {
		t.Fatalf("Home did not return to the top: %.1f -> %.1f", topQR.Y, qr.Bounds.Y)
	}
	// Wheel scrolling over the body also moves the content without moving actions.
	body, ok := tt.AccessByRole(ui.RoleScroll, "")
	if !ok {
		t.Fatal("dialog body scroll missing")
	}
	tt.Scroll(ui.Point{X: body.Bounds.X + body.Bounds.W/2, Y: body.Bounds.Y + body.Bounds.H/2}, 0, 120)
	settled(tt)
	qr, _ = tt.AccessByRole(ui.RoleImage, T("Sign-in QR Code"))
	cancel, _ = tt.AccessByRole(ui.RoleButton, T("Cancel"))
	if qr.Bounds.Y >= topQR.Y {
		t.Fatalf("wheel did not scroll the body: QR %.1f -> %.1f", topQR.Y, qr.Bounds.Y)
	}
	if cancel.Bounds != beforeCancel {
		t.Fatalf("actions moved on wheel: %+v -> %+v", beforeCancel, cancel.Bounds)
	}
	_ = a

	// A long unbreakable playlist name wraps and scrolls inside the body
	// while Cancel and Delete stay fixed.
	long := strings.Repeat("在雨停后的站台听见远处的列车NoSpacesABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", 3)
	da := editTestApp()
	da.mine[1].Name = long
	da.confirmDelete(&da.mine[1])
	dtt := newTesterWith(t, da.view, 640, 420, ui.TesterOptions{Dark: true})
	dtt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(dtt)
	dpanel, _ := dtt.AccessByRole(ui.RoleDialog, T("Delete Playlist"))
	dcancel, _ := dtt.AccessByRole(ui.RoleButton, T("Cancel"))
	ddelete, _ := dtt.AccessByRole(ui.RoleButton, T("Delete"))
	msg := Tf("Delete the playlist “%s”? This can't be undone.", long)
	text, ok := dtt.AccessByRole(ui.RoleText, msg)
	if !ok {
		t.Fatal("full long delete message is missing")
	}
	if text.Bounds.X < dpanel.Bounds.X-0.5 || text.Bounds.X+text.Bounds.W > dpanel.Bounds.X+dpanel.Bounds.W+0.5 {
		t.Fatalf("long delete message overflows horizontally: text=%+v panel=%+v", text.Bounds, dpanel.Bounds)
	}
	if !dtt.Focused(T("Cancel")) {
		t.Fatal("delete Cancel is not initially focused")
	}
	dtt.Key(0, ui.KeyEnd)
	dtt.Frame()
	dcancel2, _ := dtt.AccessByRole(ui.RoleButton, T("Cancel"))
	ddelete2, _ := dtt.AccessByRole(ui.RoleButton, T("Delete"))
	if dcancel2.Bounds != dcancel.Bounds || ddelete2.Bounds != ddelete.Bounds {
		t.Fatalf("delete actions moved while scrolling: cancel %+v -> %+v, delete %+v -> %+v", dcancel.Bounds, dcancel2.Bounds, ddelete.Bounds, ddelete2.Bounds)
	}
}

func dialogTriggerView(a *app, p palette, label string, open func(), dialog func(palette)) func() {
	return func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(12), style.Align(style.Start), style.Justify(style.Start)).Children(func() {
			b := ui.ButtonBase().Key("dialog-trigger").Label(label).Style(
				style.Padding(8, 12), style.MinHeight(36), style.Radius(8),
			)
			b.Children(func() { ui.Text(label) })
			b.OnClick(open)
		})
		dialog(p)
	}
}

func TestArcRenameFocusReturn(t *testing.T) {
	a := editTestApp()
	a.route = route{page: pageHome, src: "fake"}
	a.homeLoading = true
	tt := newTester(t, a.view, 900, 600)
	tt.Frame()
	if err := tt.Focus("睡前"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("睡前"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Rename…"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Frame()
	input, ok := tt.AccessByRole(ui.RoleTextField, T("Playlist Name"))
	if !ok || !input.Focused {
		t.Fatalf("rename input is not focused: %+v ok=%v", input, ok)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.naming.open || !tt.Focused("睡前") {
		t.Fatalf("rename Escape lost sidebar focus: open=%v", a.naming.open)
	}
}

func TestArcSignInTriggerFocusReturn(t *testing.T) {
	t.Run("main", func(t *testing.T) {
		a := newTestApp()
		tt := newTester(t, a.view, 900, 600)
		settled(tt)
		if err := tt.Click(Tf("Sign in to %s", "fake")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !a.signIn.open || !tt.Focused(T("Cancel")) {
			t.Fatalf("sign-in did not open with Cancel focused: open=%v", a.signIn.open)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.signIn.open || !tt.Focused(Tf("Sign in to %s", "fake")) {
			t.Fatalf("sign-in did not return focus to the account action: open=%v", a.signIn.open)
		}
	})
	t.Run("settings", func(t *testing.T) {
		a := newTestApp()
		a.settingsPage = "sources"
		tt := newTester(t, a.settingsView, 780, 640)
		settled(tt)
		if err := tt.Click(T("Sign In")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !a.signIn.open || !a.signIn.inSettings || !tt.Focused(T("Cancel")) {
			t.Fatalf("settings sign-in did not open with Cancel focused: %+v", a.signIn)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if a.signIn.open || !tt.Focused(T("Sign In")) {
			t.Fatalf("settings sign-in did not return focus to the source action: open=%v", a.signIn.open)
		}
	})
}

func TestArcCloseFocusAndRemember(t *testing.T) {
	a := newTestApp()
	quit, hide := 0, 0
	oldQuit, oldHide := quitApplication, hideMainToTray
	defer func() { quitApplication, hideMainToTray = oldQuit, oldHide }()
	quitApplication = func() { quit++ }
	hideMainToTray = func(*app) bool { hide++; return true }
	p := paletteFor(&ui.Theme{})
	tt := newTester(t, dialogTriggerView(a, p, "Open Close", func() { a.requestMainClose() }, func(p palette) {
		a.closeMainDialog(p)
	}), 900, 600)
	tt.Frame()
	if err := tt.Focus("Open Close"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.closing.open {
		t.Fatal("close dialog did not open")
	}
	if !tt.Focused(T("Cancel")) {
		t.Fatal("close dialog did not focus Cancel on open")
	}
	// Enter on the safe initial action cancels without quitting or hiding.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.closing.open || quit != 0 || hide != 0 {
		t.Fatalf("Enter on Cancel changed close state: %+v quit=%d hide=%d", a.closing, quit, hide)
	}
	if !tt.Focused("Open Close") {
		t.Fatal("focus did not return to the opener")
	}
	// Tab stays inside the modal and reaches every action and checkbox.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	seen := map[string]bool{T("Cancel"): true}
	for range 4 {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		found := ""
		for _, label := range []string{T("Remember My Choice"), T("Cancel"), T("Minimize to Tray"), T("Quit"), "Open Close"} {
			if tt.Focused(label) {
				found = label
				break
			}
		}
		if found == "" || found == "Open Close" {
			t.Fatalf("focus left the modal: found=%q", found)
		}
		seen[found] = true
	}
	for _, label := range []string{T("Remember My Choice"), T("Cancel"), T("Minimize to Tray"), T("Quit")} {
		if !seen[label] {
			t.Fatalf("Tab cycle did not reach %q: %v", label, seen)
		}
	}
	// Escape clears the current Remember choice and returns focus.
	if err := tt.Focus(T("Remember My Choice")); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !a.closing.remember {
		t.Fatal("Remember My Choice did not toggle")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.closing.open || a.closing.remember || a.settings.CloseAction != "" || quit != 0 || hide != 0 {
		t.Fatalf("Escape did not cancel cleanly: %+v settings=%q quit=%d hide=%d", a.closing, a.settings.CloseAction, quit, hide)
	}
	if !tt.Focused("Open Close") {
		t.Fatal("Escape did not return focus to the opener")
	}
}

func TestArcDeleteFocusAndEnter(t *testing.T) {
	openDelete := func(t *testing.T) (*app, *ui.Tester, chan string) {
		t.Helper()
		a := editTestApp()
		ids := make(chan string, 2)
		fake(a).remove = func(id string) error { ids <- id; return nil }
		a.route = route{page: pageHome, src: "fake"}
		a.homeLoading = true
		a.open(route{page: pagePlaylist, src: "fake", id: "10"})
		tt := newTester(t, a.view, 900, 600)
		tt.Frame()
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Delete Playlist…"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		return a, tt, ids
	}
	a, tt, ids := openDelete(t)
	if !tt.Focused(T("Cancel")) {
		t.Fatal("delete dialog did not focus Cancel on open")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.deleting.open || a.editable("10") == nil {
		t.Fatal("Enter on Cancel deleted the playlist")
	}
	select {
	case id := <-ids:
		t.Fatalf("deleted %q before confirmation", id)
	default:
	}
	if !tt.Focused("More") {
		var focused []string
		for _, n := range tt.AccessAll() {
			if n.Focused {
				focused = append(focused, fmt.Sprintf("%v:%q", n.Role, n.Name))
			}
		}
		t.Fatalf("Cancel did not return focus to More; focused=%v", focused)
	}

	a, tt, ids = openDelete(t)
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused(T("Delete")) {
		t.Fatal("Tab from Cancel did not reach Delete")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := wait(t, ids, "deleting"); got != "10" {
		t.Fatalf("deleted %q, want 10", got)
	}
	if a.deleting.open || a.editable("10") != nil {
		t.Fatalf("playlist not removed: %+v", a.deleting)
	}

	a, tt, ids = openDelete(t)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.deleting.open || a.editable("10") == nil {
		t.Fatal("Escape deleted the playlist")
	}
	select {
	case id := <-ids:
		t.Fatalf("Escape deleted %q", id)
	default:
	}
	if !tt.Focused("More") {
		t.Fatal("Escape did not return focus to More")
	}
}

func TestArcNameDialogKeyboardAndBusy(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	a := editTestApp()
	ch := posts(a)
	started := make(chan struct{}, 2)
	fake(a).create = func(name string) (*music.Playlist, error) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		return &music.Playlist{ID: "12", Name: name}, nil
	}
	a.route = route{page: pageHome, src: "fake"}
	tt := newTester(t, a.view, 900, 600)
	tt.Frame()
	if err := tt.Click("New Playlist"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	input, ok := tt.AccessByRole(ui.RoleTextField, T("Playlist Name"))
	if !ok || !input.Focused {
		t.Fatalf("name input is not focused on open: %+v ok=%v", input, ok)
	}
	create, ok := tt.AccessByRole(ui.RoleButton, T("Create"))
	if !ok || !create.Disabled || create.Focusable {
		t.Fatalf("empty Create should be disabled and unfocusable: %+v", create)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if calls.Load() != 0 || !a.naming.open {
		t.Fatal("empty Enter created a playlist")
	}
	tt.Type("Weekend")
	tt.Frame()
	create, _ = tt.AccessByRole(ui.RoleButton, T("Create"))
	if create.Disabled {
		t.Fatal("Create stayed disabled with a name")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Enter did not submit the playlist")
	}
	if calls.Load() != 1 {
		t.Fatalf("Enter did not submit once: %d", calls.Load())
	}
	if !tt.HasText(T("Creating…")) {
		t.Fatalf("busy label missing: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Click(T("Creating…"))
	tt.Frame()
	if calls.Load() != 1 {
		t.Fatalf("busy dialog submitted twice: %d", calls.Load())
	}
	close(release)
	runPost(t, ch)
	settled(tt)
	if a.naming.open || a.editable("12") == nil {
		t.Fatalf("created playlist did not finish: %+v", a.mine)
	}

	// Escape closes an empty dialog and returns focus to its sidebar trigger.
	a = editTestApp()
	a.route = route{page: pageHome, src: "fake"}
	tt = newTester(t, a.view, 900, 600)
	tt.Frame()
	if err := tt.Click("New Playlist"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.naming.open || !tt.Focused("New Playlist") {
		t.Fatalf("Escape did not close name dialog and return focus: open=%v", a.naming.open)
	}
}

func TestArcSignInFocusTimingAndError(t *testing.T) {
	a := newTestApp()
	p := paletteFor(&ui.Theme{})
	ch := posts(a)
	release := make(chan struct{})
	called := make(chan struct{}, 1)
	var calls atomic.Int32
	fake(a).signIn = func() (*music.Account, error) {
		calls.Add(1)
		called <- struct{}{}
		<-release
		return nil, errors.New("the code expired")
	}
	tt := newTester(t, dialogTriggerView(a, p, "Open Sign In", func() { a.promptSignIn(a.library) }, func(p palette) {
		a.signInDialog(p)
	}), 900, 600)
	tt.Frame()
	if err := tt.Focus("Open Sign In"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.signIn.open || !tt.Focused(T("Cancel")) {
		t.Fatal("sign-in did not focus Cancel on open")
	}
	// Enter on the initial safe action cancels without starting sign-in.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.signIn.open || calls.Load() != 0 {
		t.Fatalf("Enter on Cancel started sign-in: open=%v calls=%d", a.signIn.open, calls.Load())
	}
	if !tt.Focused("Open Sign In") {
		t.Fatal("sign-in cancel did not return focus to the opener")
	}
	// Reopen, Tab to Sign In and start waiting.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused(T("Sign In")) {
		t.Fatal("Tab did not reach Sign In")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("Sign In was not requested")
	}
	if calls.Load() != 1 {
		t.Fatalf("Sign In requested %d times", calls.Load())
	}
	cancelBefore, _ := tt.AccessByRole(ui.RoleButton, T("Cancel"))
	if !tt.Focused(T("Cancel")) {
		t.Fatal("focus was not kept in the dialog after starting wait")
	}
	// Before 250ms the help copy stays; after it the waiting copy replaces it
	// without moving Cancel.
	if tt.HasText(T("Waiting for you to finish signing in…")) {
		t.Fatal("waiting copy flashed before signInSettle")
	}
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	if tt.HasText(T("Waiting for you to finish signing in…")) {
		t.Fatal("waiting copy appeared before signInSettle")
	}
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(T("Waiting for you to finish signing in…")) {
		t.Fatalf("waiting copy missing after settle: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, T("Sign In")); ok {
		t.Fatal("Sign In is still accessible while waiting")
	}
	cancelAfter, _ := tt.AccessByRole(ui.RoleButton, T("Cancel"))
	if math.Abs(float64(cancelAfter.Bounds.X-cancelBefore.Bounds.X)) > 0.25 ||
		math.Abs(float64(cancelAfter.Bounds.Y-cancelBefore.Bounds.Y)) > 0.25 ||
		math.Abs(float64(cancelAfter.Bounds.W-cancelBefore.Bounds.W)) > 0.25 {
		t.Fatalf("Cancel shifted when Sign In collapsed: %+v -> %+v", cancelBefore.Bounds, cancelAfter.Bounds)
	}
	if !tt.Focused(T("Cancel")) {
		t.Fatal("focus left the dialog while waiting")
	}
	// A failure returns to the error state in accent color without grabbing focus.
	close(release)
	runPost(t, ch)
	settled(tt)
	if a.signIn.waiting || a.signIn.err == "" || !tt.HasText(a.signIn.err) {
		t.Fatalf("error state missing: %+v %q", a.signIn, tt.Texts())
	}
	if !tt.Focused(T("Cancel")) {
		t.Fatal("error return moved focus")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, T("Sign In")); !ok {
		t.Fatal("Sign In did not come back after error")
	}
	// Escape closes the dialog and returns focus to the opener; the Cancel
	// path is separately covered by the existing sign-in page handling.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.signIn.open || !tt.Focused("Open Sign In") {
		t.Fatalf("Escape did not close sign-in and return focus: open=%v", a.signIn.open)
	}
}

func TestArcSignInErrorMessageAccent(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(map[bool]string{false: "light", true: "dark"}[dark], func(t *testing.T) {
			_, tt := dialogTester(t, "signin-error", 900, 600, dark, 1)
			p := paletteFor(&ui.Theme{Dark: dark})
			msg := dialogFrameSignInError()
			txt, ok := tt.AccessByRole(ui.RoleText, msg)
			if !ok || txt.Bounds.W <= 0 {
				t.Fatal("error text missing")
			}
			img := tt.Image()
			minAccent, minMuted := 1e9, 1e9
			fill := style.RGB(p.raised.R, p.raised.G, p.raised.B)
			x0, y0 := int(math.Floor(float64(txt.Bounds.X))), int(math.Floor(float64(txt.Bounds.Y)))
			x1, y1 := int(math.Ceil(float64(txt.Bounds.X+txt.Bounds.W))), int(math.Ceil(float64(txt.Bounds.Y+txt.Bounds.H)))
			for y := max(0, y0); y < min(600, y1); y++ {
				for x := max(0, x0); x < min(900, x1); x++ {
					r, g, b := pixelAt(img, x, y)
					c := style.RGB(r, g, b)
					if colorDistance(c, fill) < 35 {
						continue
					}
					minAccent = min(minAccent, colorDistance(c, p.accent))
					minMuted = min(minMuted, colorDistance(c, p.muted))
				}
			}
			if minAccent > 30 || minAccent >= minMuted-8 {
				t.Fatalf("error text is not accent: min accent %.1f muted %.1f", minAccent, minMuted)
			}
		})
	}
}

func TestArcDialogTrayFailureFeedback(t *testing.T) {
	a := newTestApp()
	oldHide := hideMainToTray
	defer func() { hideMainToTray = oldHide }()
	hideMainToTray = func(*app) bool { return false }
	tt := newTesterWith(t, a.view, 640, 420, ui.TesterOptions{Dark: true})
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	a.requestMainClose()
	a.closing.remember = true
	a.dialogsChanged()
	settled(tt)
	if err := tt.Click(T("Minimize to Tray")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	msg := T("The tray is unavailable. The window will stay open.")
	if !a.closing.open || !a.closing.remember || a.closing.err != msg || a.settings.CloseAction != "" {
		t.Fatalf("tray failure changed close state: %+v settings=%q", a.closing, a.settings.CloseAction)
	}
	if !tt.HasText(msg) {
		t.Fatalf("tray failure message is not shown: %q", tt.Texts())
	}
	panel, _ := tt.AccessByRole(ui.RoleDialog, T("Close the Main Window?"))
	errInfo, ok := tt.AccessByRole(ui.RoleText, msg)
	if !ok || errInfo.Bounds.X < panel.Bounds.X-0.5 || errInfo.Bounds.X+errInfo.Bounds.W > panel.Bounds.X+panel.Bounds.W+0.5 {
		t.Fatalf("inline tray error is clipped: %+v panel=%+v", errInfo.Bounds, panel.Bounds)
	}
	if err := tt.Click(T("Cancel")); err != nil {
		t.Fatalf("Cancel is not clickable after tray failure: %v", err)
	}
	tt.Frame()
	if a.closing.open {
		t.Fatal("Cancel did not close after tray failure")
	}
}

func TestArcDialogsIdle(t *testing.T) {
	for _, scene := range []string{"close", "name-new", "delete-long", "signin-idle", "signin-error", "settings-signin-error"} {
		t.Run(scene, func(t *testing.T) {
			_, tt := dialogTester(t, scene, 900, 600, false, 1)
			settled(tt)
			if tt.FrameRequested() {
				t.Fatal("modal requested a frame while idle")
			}
		})
	}
	// A settled sign-in wait is also idle after the settle timer fired.
	_, tt := dialogTester(t, "signin-waiting", 900, 600, false, 1)
	settled(tt)
	if tt.FrameRequested() {
		t.Fatal("settled sign-in wait requested a frame")
	}
}
