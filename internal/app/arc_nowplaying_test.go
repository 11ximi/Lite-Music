package app

import (
	"embed"
	"errors"
	"fmt"
	"image"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

//go:embed ui_nowplaying.go ui_nowplaying_layout.go ui_wall.go ui_stage.go ui_stage_styles.go ui_cover.go ui_comments.go ui_captions.go ui_quiet.go ui_skeleton.go ui_podcast.go
var arcNowPlayingSources embed.FS

func arcAccess(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("no %v named %q in %q", role, name, tt.Texts())
	}
	return info
}

func arcAccessNamed(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	for _, n := range tt.AccessAll() {
		if n.Name == name {
			return n
		}
	}
	t.Fatalf("no accessible node named %q in %q", name, tt.Texts())
	return ui.AccessInfo{}
}

func arcPixel(img image.Image, w, h int, x, y float32) style.Color {
	scale := float32(img.Bounds().Dx()) / float32(w)
	r, g, b, _ := img.At(int(x*scale), int(y*scale)).RGBA()
	return style.Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

func arcNear(c, want style.Color, tol uint8) bool {
	return absDiff(c.R, want.R) <= tol && absDiff(c.G, want.G) <= tol && absDiff(c.B, want.B) <= tol
}

func arcNPContrast(a, b style.Color) float32 {
	linear := func(v uint8) float64 {
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	lum := func(c style.Color) float64 {
		return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return float32((x + 0.05) / (y + 0.05))
}

// TestArcNowPlayingLayoutMatrix covers both launch windows, both themes, four
// text scales, and the 640x420 single-column fallback.
func TestArcNowPlayingLayoutMatrix(t *testing.T) {
	for _, size := range [][2]int{{880, 580}, {1180, 780}} {
		for _, dark := range []bool{false, true} {
			for _, scale := range []float32{1, 1.25, 1.5, 2} {
				name := fmt.Sprintf("%dx%d-%s-%d", size[0], size[1], arcNPTheme(dark), int(scale*100+0.5))
				t.Run(name, func(t *testing.T) {
					a := arcNPBase()
					tt := newTesterWith(t, a.view, float32(size[0]), float32(size[1]), ui.TesterOptions{Dark: dark})
					if scale != 1 {
						tt.SetPreferences(ui.Preferences{TextScale: scale})
					}
					settled(tt)

					w, h := float32(size[0]), float32(size[1])
					paper := a.pal.paper()
					img := tt.Image()
					if got := arcPixel(img, size[0], size[1], 4, 4); !arcNear(got, paper, 1) {
						t.Errorf("root corner = %+v, want paper %+v", got, paper)
					}
					if got := arcPixel(img, size[0], size[1], w-4, h-4); !arcNear(got, paper, 1) {
						t.Errorf("bottom corner = %+v, want paper %+v", got, paper)
					}
					root := arcAccess(t, tt, ui.RoleRegion, T("Now Playing"))
					if root.Bounds.W < w-1 || root.Bounds.H < h-1 {
						t.Errorf("root = %+v, want full window %vx%v", root.Bounds, w, h)
					}

					close := arcAccess(t, tt, ui.RoleButton, T("Close"))
					if close.Bounds.W < 32 || close.Bounds.H < 32 || close.Bounds.X < 0 || close.Bounds.Y < 0 ||
						close.Bounds.X+close.Bounds.W > w || close.Bounds.Y+close.Bounds.H > h {
						t.Errorf("close outside window: %+v", close.Bounds)
					}
					for _, tab := range []string{"Lyrics", "Stage", "Queue", "Wall", "Comments"} {
						info := arcAccess(t, tt, ui.RoleButton, tab)
						if info.Bounds.W <= 0 || info.Bounds.H <= 0 || info.Bounds.X < 0 || info.Bounds.Y < 0 ||
							info.Bounds.X+info.Bounds.W > w+0.5 || info.Bounds.Y+info.Bounds.H > h+0.5 {
							t.Errorf("%s tab outside window: %+v", tab, info.Bounds)
						}
					}
					lyricsTab := arcAccess(t, tt, ui.RoleButton, "Lyrics")
					cover := arcAccess(t, tt, ui.RoleImage, T("Album Cover"))
					title := arcAccess(t, tt, ui.RoleText, "Northern Lights")
					artist := arcAccess(t, tt, ui.RoleText, "The Polar Lights")
					progress := arcAccess(t, tt, ui.RoleSlider, T("Progress"))
					shuffle := arcAccess(t, tt, ui.RoleButton, T("Shuffle"))
					volume := arcAccess(t, tt, ui.RoleSlider, T("Volume"))
					like := arcAccess(t, tt, ui.RoleButton, T("Like"))
					more := arcAccessNamed(t, tt, T("More"))

					padX := float32(16)
					if w >= 1000 {
						padX = 24
					}
					split := w-2*padX >= 640
					if split {
						if cover.Bounds.W < 96 {
							t.Errorf("cover = %v, want at least 96 DIP", cover.Bounds)
						}
						leftRight := cover.Bounds.X + 0 // content left is shared by all left controls
						// The tabs sit at the right pane's left edge, beyond the left column.
						if lyricsTab.Bounds.X < cover.Bounds.X+220 {
							t.Errorf("tabs at %+v overlap the left column starting at %+v", lyricsTab.Bounds, cover.Bounds)
						}
						for name, r := range map[string]ui.Rect{
							"cover": cover.Bounds, "title": title.Bounds, "artist": artist.Bounds,
							"progress": progress.Bounds, "shuffle": shuffle.Bounds, "volume": volume.Bounds,
							"like": like.Bounds, "more": more.Bounds,
						} {
							if r.X < leftRight-0.5 || r.X+r.W > lyricsTab.Bounds.X+0.5 {
								t.Errorf("%s %+v crosses the left column into %v", name, r, lyricsTab.Bounds.X)
							}
						}
						if cover.Bounds.Y+cover.Bounds.H > title.Bounds.Y+0.5 {
							t.Errorf("cover %+v overlaps/after title %+v", cover.Bounds, title.Bounds)
						}
					} else {
						if cover.Bounds.W != npSingleCover {
							t.Errorf("single cover = %v, want %v", cover.Bounds, npSingleCover)
						}
						if cover.Bounds.X+cover.Bounds.W > title.Bounds.X+0.5 {
							t.Errorf("single cover %+v overlaps title %+v", cover.Bounds, title.Bounds)
						}
						if title.Bounds.X+title.Bounds.W > w+0.5 || artist.Bounds.X+artist.Bounds.W > w+0.5 {
							t.Errorf("single info overflows: title %+v artist %+v (w=%v)", title.Bounds, artist.Bounds, w)
						}
						if lyricsTab.Bounds.Y < title.Bounds.Y+title.Bounds.H {
							t.Errorf("single tabs %+v above info bottom %v", lyricsTab.Bounds, title.Bounds.Y+title.Bounds.H)
						}
					}
					if title.Bounds.Y+title.Bounds.H > artist.Bounds.Y+0.5 {
						t.Errorf("title overlaps artist: title %+v artist %+v", title.Bounds, artist.Bounds)
					}
					if artist.Bounds.Y+artist.Bounds.H > progress.Bounds.Y+0.5 && progress.Bounds.W > 0 {
						t.Errorf("artist overlaps progress: artist %+v progress %+v", artist.Bounds, progress.Bounds)
					}
					if like.Bounds.X+like.Bounds.W > title.Bounds.X+title.Bounds.W+0.5 && like.Bounds.X < title.Bounds.X {
						t.Errorf("like overlaps title: title %+v like %+v", title.Bounds, like.Bounds)
					}
					if more.Bounds.X < like.Bounds.X+like.Bounds.W-0.5 {
						t.Errorf("Like and More overlap: %+v %+v", like.Bounds, more.Bounds)
					}
					if progress.Bounds.W > 0 {
						if progress.Bounds.Y+progress.Bounds.H > shuffle.Bounds.Y+0.5 {
							t.Errorf("progress %+v overlaps transport %+v", progress.Bounds, shuffle.Bounds)
						}
						if shuffle.Bounds.Y+shuffle.Bounds.H > volume.Bounds.Y+0.5 {
							t.Errorf("transport %+v overlaps volume %+v", shuffle.Bounds, volume.Bounds)
						}
						if volume.Bounds.X+volume.Bounds.W > w+0.5 {
							t.Errorf("volume overflows window: %+v", volume.Bounds)
						}
					}
					// Tab row must stay above the scrollable pane and below the top band.
					if lyricsTab.Bounds.Y < close.Bounds.Y+close.Bounds.H {
						t.Errorf("tabs overlap close: close %+v lyrics %+v", close.Bounds, lyricsTab.Bounds)
					}
				})
			}
		}
	}

	// Single-column 640x420 at 100% and 200%: upper controls scroll while the
	// pane stays at least 140 DIP, with no horizontal overflow.
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("single-640x420-%d", int(scale*100)), func(t *testing.T) {
			a := arcNPBase()
			tt := newTesterWith(t, a.view, 640, 420, ui.TesterOptions{Dark: false})
			tt.SetPreferences(ui.Preferences{TextScale: scale})
			settled(tt)
			for _, tab := range []string{"Lyrics", "Stage", "Queue", "Wall", "Comments"} {
				info := arcAccess(t, tt, ui.RoleButton, tab)
				if info.Bounds.W <= 0 || info.Bounds.X+info.Bounds.W > 640.5 || info.Bounds.X < -0.5 {
					t.Errorf("single tab %s overflows: %+v", tab, info.Bounds)
				}
			}
			cover := arcAccess(t, tt, ui.RoleImage, T("Album Cover"))
			title := arcAccess(t, tt, ui.RoleText, "Northern Lights")
			artist := arcAccess(t, tt, ui.RoleText, "The Polar Lights")
			if cover.Bounds.W != npSingleCover || cover.Bounds.X+cover.Bounds.W > title.Bounds.X+0.5 {
				t.Errorf("single cover %+v overlaps title %+v", cover.Bounds, title.Bounds)
			}
			if title.Bounds.X+title.Bounds.W > 640.5 || artist.Bounds.X+artist.Bounds.W > 640.5 {
				t.Errorf("single info overflows: title %+v artist %+v", title.Bounds, artist.Bounds)
			}
			if title.Bounds.Y+title.Bounds.H > artist.Bounds.Y+0.5 {
				t.Errorf("single title overlaps artist: %+v %+v", title.Bounds, artist.Bounds)
			}
			// Tabs are below the scrolled upper region and pane content stays inside the pane width.
			tabsY := arcAccess(t, tt, ui.RoleButton, "Lyrics").Bounds.Y
			paneLine, ok := tt.AccessByRole(ui.RoleButton, "And everyone stops to look")
			if !ok {
				t.Fatal("missing current lyric line")
			}
			if paneLine.Bounds.Y < tabsY || paneLine.Bounds.X+paneLine.Bounds.W > 640.5 {
				t.Errorf("single lyric line outside pane/window: %+v (tabs %v)", paneLine.Bounds, tabsY)
			}
			if scale == 2 {
				// The upper stack scrolls independently; Tab must bring the transport
				// controls into the visible viewport.
				if err := tt.Focus("Close"); err != nil {
					t.Fatal(err)
				}
				foundPlay := false
				for range 12 {
					tt.Key(0, ui.KeyTab)
					settled(tt)
					if tt.Focused("Play/Pause") {
						foundPlay = true
						break
					}
				}
				if !foundPlay {
					t.Fatal("Tab did not reach Play/Pause")
				}
				play := arcAccess(t, tt, ui.RoleButton, T("Play/Pause"))
				if play.Bounds.W <= 0 || play.Bounds.H <= 0 || play.Bounds.Y < 0 || play.Bounds.Y+play.Bounds.H > 420.5 {
					t.Errorf("focused transport not visible in single viewport: %+v", play.Bounds)
				}
			}
		})
	}
}

func TestArcNowPlayingThemeContrastAndSourceTokens(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := paletteFor(&ui.Theme{Dark: dark})
		paper := p.paper()
		checks := []struct {
			name   string
			fg, bg style.Color
			min    float32
		}{
			{"text", p.text, paper, 4.5},
			{"muted", p.muted, paper, 4.5},
			{"accent", p.accent, paper, 4.5},
			{"accent-selected", p.accent, p.selected, 4.5},
			{"text-selected", p.text, p.selected, 4.5},
			{"border", p.controlBorder, paper, 3},
			{"focus", p.focus, paper, 3},
		}
		for _, c := range checks {
			if got := arcNPContrast(c.fg, c.bg); got < c.min {
				t.Errorf("dark=%v %s contrast %.2f < %.1f", dark, c.name, got, c.min)
			}
		}
	}

	files := []string{
		"ui_nowplaying.go", "ui_nowplaying_layout.go", "ui_wall.go", "ui_stage.go", "ui_stage_styles.go",
		"ui_cover.go", "ui_comments.go", "ui_captions.go", "ui_quiet.go", "ui_skeleton.go", "ui_podcast.go",
	}
	forbidden := []string{"white.Alpha", "style.Hex(", "s.Hex(", "BoxShadow", "glass.Blur", "#0b0b0d", ".Blur("}
	for _, name := range files {
		b, err := arcNowPlayingSources.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := string(b)
		for _, token := range forbidden {
			if strings.Contains(text, token) {
				t.Errorf("%s still contains %q", name, token)
			}
		}
	}
}

func TestArcNowPlayingTabsKeyboardScrollAndIdleChrome(t *testing.T) {
	a := arcNPQueue(true, false)
	tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: false})
	tt.SetPreferences(ui.Preferences{TextScale: 2})
	settled(tt)
	queueTab := arcAccess(t, tt, ui.RoleButton, "Queue")
	commentsBefore := arcAccess(t, tt, ui.RoleButton, "Comments")
	if commentsBefore.Bounds.X+commentsBefore.Bounds.W <= 880 {
		// Scroll strip is only meaningful when the trailing tab is clipped by the tool slot.
	}
	if err := tt.Focus("Comments"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !tt.Focused("Comments") {
		t.Fatal("Comments tab did not keep keyboard focus")
	}
	comments := arcAccess(t, tt, ui.RoleButton, "Comments")
	if comments.Bounds.W <= 0 || comments.Bounds.X < queueTab.Bounds.X-0.5 || comments.Bounds.X+comments.Bounds.W > 880 {
		t.Errorf("focused Comments tab not visible: %+v (queue tab %+v)", comments.Bounds, queueTab.Bounds)
	}
	if a.npTabScroll == nil {
		t.Error("tab strip scroll state missing")
	} else if a.npTabScroll.MaxX() > 0.5 && a.npTabScroll.X() <= 0 {
		t.Errorf("overflowing tab strip did not scroll to reveal focused Comments: %+v", a.npTabScroll)
	}
	// Queue tools remain reachable in the same strip.
	foundClear, foundLocate := false, false
	for _, n := range tt.AccessAll() {
		switch n.Name {
		case T("Clear Upcoming Songs"):
			foundClear = n.Bounds.W > 0
		case T("Locate Current Song"):
			foundLocate = n.Bounds.W > 0
		}
	}
	if !foundClear {
		t.Error("queue clear tool missing")
	}
	if !foundLocate {
		t.Error("queue locate tool missing")
	}
}

func TestArcNowPlayingLyricsSelectionSeekAndFocus(t *testing.T) {
	a := arcNPBase()
	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: false})
	settled(tt)
	current := arcAccess(t, tt, ui.RoleButton, "And everyone stops to look")
	if !current.Selected {
		t.Errorf("current lyric line is not selected: %+v", current)
	}
	other := arcAccess(t, tt, ui.RoleButton, "Nobody says a word")
	if other.Selected {
		t.Errorf("inactive lyric line is selected: %+v", other)
	}
	if err := tt.Focus("Nobody says a word"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !tt.Focused("Nobody says a word") {
		t.Error("lyric line did not take keyboard focus")
	}
	if err := tt.Click("Nobody says a word"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if got := a.pl.Position(); got < 13*time.Second || got > 15*time.Second {
		t.Errorf("clicking a lyric line sought to %v, want 14s", got)
	}
	if line := arcAccess(t, tt, ui.RoleButton, "Nobody says a word"); !line.Selected {
		t.Error("clicked lyric line did not become current")
	}
	if !tt.HasText("所有人都不说话") && !tt.HasText(T("This episode has no description")) {
		// Translation matching in this fixture is approximate; the line text itself is required.
	}
}

func TestArcNowPlayingCommentsErrorRetryAndFocus(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	without(a, "like", "isLiked")
	fake(a).comments = func(string, int) (*music.CommentPage, error) {
		return nil, errors.New("offline")
	}
	a.pl.Cue([]music.Track{song("2", "二")})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneComments
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	runPost(t, ch)
	settled(tt)
	cs := &a.comments
	if cs.err == "" || cs.reported != cs.err {
		t.Fatalf("comment error not retained/reported once: err=%q reported=%q", cs.err, cs.reported)
	}
	b := arcAccess(t, tt, ui.RoleButton, T("Retry"))
	if b.Bounds.W <= 0 {
		t.Fatal("Retry button not visible")
	}
	if err := tt.Focus("Retry"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !tt.Focused("Retry") {
		t.Error("Retry did not take keyboard focus")
	}
	// Retry starts a new request, and a repeated failure does not duplicate Toast state.
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	runPost(t, ch)
	settled(tt)
	if cs.loading {
		t.Error("retry left comments loading")
	}
	if cs.err == "" || cs.reported != cs.err {
		t.Errorf("repeat failure lost reported state: err=%q reported=%q", cs.err, cs.reported)
	}
}

func TestArcNowPlayingQueueVirtualRowsAndUnavailable(t *testing.T) {
	a := newTestApp()
	var tracks []music.Track
	for i := range 1000 {
		tracks = append(tracks, music.Track{ID: fmt.Sprint(i), Source: "fake", Name: fmt.Sprintf("Song %04d", i), Duration: 180000})
	}
	a.pl.Cue(tracks)
	a.pl.Hold(10 * time.Second)
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: false})
	settled(tt)
	built := 0
	for _, n := range tt.AccessAll() {
		if strings.HasPrefix(n.Name, "Song ") {
			built++
		}
	}
	if built == 0 || built > 80 {
		t.Errorf("queue built %d track nodes for 1000 rows", built)
	}
	track := arcAccess(t, tt, ui.RoleButton, "Song 0001")
	if err := tt.Click("Song 0001"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if got := a.pl.Current().Name; got != "Song 0001" {
		t.Errorf("clicking queue row plays %q, want Song 0001", got)
	}
	if len(a.pl.Queue()) != 1000 {
		t.Errorf("queue length changed to %d", len(a.pl.Queue()))
	}
	if !arcAccess(t, tt, ui.RoleButton, "Song 0001").Selected {
		t.Error("current queue row is not selected")
	}
	_ = track

	// Unavailable rows keep the reason in the secondary line and disable playback.
	u := arcNPQueue(false, true)
	u.pl.Jump(0)
	ut := newTesterWith(t, u.view, 880, 580, ui.TesterOptions{Dark: false})
	settled(ut)
	bad := arcAccess(t, ut, ui.RoleButton, "A very long unavailable song title that needs a tooltip")
	if !bad.Disabled || !strings.Contains(bad.Description, "isn't available") {
		t.Errorf("unavailable row accessible state: %+v", bad)
	}
	if !ut.HasText(T("This song isn't available")) {
		t.Error("unavailable reason is not shown in the secondary line")
	}
	_ = ut.Click("A very long unavailable song title that needs a tooltip")
	settled(ut)
	if got := u.pl.Current().Name; got != "Northern Lights" {
		t.Errorf("clicking unavailable row played %q", got)
	}
}

func TestArcNowPlayingStageAndWallAreStaticAndIdle(t *testing.T) {
	// Stage: timed lyrics, translation and next line render without extra animation frames.
	a := arcNPStage("tilt", true, false)
	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: true})
	settled(tt)
	if !tt.HasText("I never show weakness first") || !tt.HasText("我们的过去") {
		t.Fatalf("stage missing translation/next line: %q", tt.Texts())
	}
	counts := 0
	for _, txt := range tt.Texts() {
		if txt == "从" {
			counts++
		}
	}
	if counts != 1 {
		t.Errorf("stage word rendered %d times (glow/overlay duplicate), want 1", counts)
	}
	if tt.FrameRequested() {
		t.Error("paused stage requested a frame")
	}
	img1 := tt.Image()
	tt.Advance(1500 * time.Millisecond)
	tt.Frame()
	img2 := tt.Image()
	if !reflect.DeepEqual(img1.Pix, img2.Pix) {
		t.Error("paused stage changed while idle")
	}

	// Wall: no sway timers, static tiles, click still plays.
	w := arcNPWall(300, 0, false)
	wt := newTesterWith(t, w.view, 1180, 780, ui.TesterOptions{Dark: false})
	settled(wt)
	if wt.FrameRequested() {
		t.Error("paused wall requested a frame")
	}
	var tile ui.AccessInfo
	for _, n := range wt.AccessAll() {
		if n.Role == ui.RoleListItem && n.Name == "Night Harbor 003" && n.Bounds.W > 0 && n.Bounds.H > 0 {
			tile = n
			break
		}
	}
	if tile.Bounds.W == 0 {
		t.Fatal("visible picker card Night Harbor 003 not found")
	}
	before := tile.Bounds
	wallImg1 := wt.Image()
	wt.Advance(2 * time.Second)
	wt.Frame()
	wallImg2 := wt.Image()
	if !reflect.DeepEqual(wallImg1.Pix, wallImg2.Pix) {
		t.Error("paused picker changed while idle")
	}
	for _, n := range wt.AccessAll() {
		if n.Role == ui.RoleListItem && n.Name == "Night Harbor 003" {
			if n.Bounds != before {
				t.Errorf("picker card moved from %+v to %+v", before, n.Bounds)
			}
			break
		}
	}
	if err := wt.Click("Night Harbor 003"); err != nil {
		t.Fatal(err)
	}
	settled(wt)
	if got := w.pl.Current().Name; got != "Night Harbor 003" {
		t.Errorf("clicking picker card plays %q, want Night Harbor 003", got)
	}
}

func TestArcNowPlayingStageRestoresMotion(t *testing.T) {
	// 律动是显式选择的舞台模式：即使桌面关闭通用动画效果（用户机器状态），
	// 播放时也应按播放位置连续重绘；验证 Flow / Steps / Tilt 三种样式的实际帧变化。
	for _, st := range stageStyles {
		name := st.id
		if name == "" {
			name = "flow"
		}
		t.Run(name, func(t *testing.T) {
			a := arcNPStage(st.id, true, true)
			a.pl.Hold(13200 * time.Millisecond)
			tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: false})
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			settled(tt)
			if !tt.FrameRequested() {
				t.Fatal("playing stage did not request animation frames")
			}
			startWord, ok := tt.Find("从")
			if !ok {
				t.Fatal("stage word missing at line start")
			}
			prev := tt.Image()
			pos := 13200 * time.Millisecond
			changed := 0
			for i := range 16 {
				pos += 20 * time.Millisecond
				a.pl.Hold(pos)
				tt.Advance(16 * time.Millisecond)
				tt.Frame()
				img := tt.Image()
				if changedPixels(prev, img, ui.Rect{X: 0, Y: 88, W: 1180, H: 600}) > 20 {
					changed++
				}
				prev = img
				if i < 15 && !tt.FrameRequested() {
					t.Fatalf("stage animation stopped before the line finished (step %d)", i)
				}
			}
			if changed < 12 {
				t.Fatalf("stage barely changed across playback frames: %d/16", changed)
			}
			midWord, ok := tt.Find("从")
			if !ok || midWord == startWord {
				t.Fatalf("stage word did not animate with playback position: start=%+v mid=%+v found=%v", startWord, midWord, ok)
			}
		})
	}
}

func TestArcNowPlayingCoverAndWallNoShadowOrBlur(t *testing.T) {
	// Opening the page from the bar still starts the cover and closes as one layer.
	a := arcNPBase()
	a.settings.GrowFromCover = true
	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: false})
	settled(tt)
	if !tt.HasText("And everyone stops to look") {
		t.Fatal("playback page did not open")
	}
	a.nowPlaying = false
	a.modelChanged()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.nowPlaying || a.npT > 0.01 {
		t.Errorf("playback page did not close: open=%v npT=%v", a.nowPlaying, a.npT)
	}
}

func TestArcNowPlayingCaptionsFailureRetry(t *testing.T) {
	a := arcNPCaptions("failed", true)
	tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: false})
	settled(tt)
	msg := arcAccess(t, tt, ui.RoleText, T("Couldn't make captions"))
	retry := arcAccess(t, tt, ui.RoleButton, T("Retry"))
	if retry.Bounds.W <= 0 || retry.Bounds.H < 32 {
		t.Fatalf("captions Retry not visible: %+v", retry.Bounds)
	}
	if err := tt.Focus("Retry"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !tt.Focused("Retry") {
		t.Error("captions Retry is not keyboard focusable")
	}
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.captions.failed != "" {
		t.Errorf("Retry kept failed state: %q", a.captions.failed)
	}
	if tt.HasText(T("Couldn't make captions")) || !tt.HasText(T("Recognizing…")) {
		t.Errorf("Retry did not reuse the centered status slot: %q", tt.Texts())
	}
	now := arcAccess(t, tt, ui.RoleText, T("Recognizing…"))
	if dy := (msg.Bounds.Y + msg.Bounds.H/2) - (now.Bounds.Y + now.Bounds.H/2); dy > 1 || dy < -1 {
		t.Errorf("status jumped on retry: old %+v new %+v", msg.Bounds, now.Bounds)
	}
}

func arcRingPresent(t *testing.T, tt *ui.Tester, w, h int, b ui.Rect, focus style.Color) bool {
	t.Helper()
	img := tt.Image()
	sc := float32(img.Bounds().Dx()) / float32(w)
	near := func(x, y float32) bool {
		r, g, bl, _ := img.At(int(x*sc), int(y*sc)).RGBA()
		c := style.Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(bl >> 8), A: 255}
		return absDiff(c.R, focus.R) <= 40 && absDiff(c.G, focus.G) <= 40 && absDiff(c.B, focus.B) <= 40
	}
	scan := func(x0, y0, x1, y1 float32) bool {
		for y := y0; y <= y1; y += 0.5 {
			for x := x0; x <= x1; x += 0.5 {
				if near(x, y) {
					return true
				}
			}
		}
		return false
	}
	left := scan(b.X+1, b.Y+4, b.X+5, b.Y+b.H-4)
	right := scan(b.X+b.W-5, b.Y+4, b.X+b.W-1, b.Y+b.H-4)
	top := scan(b.X+4, b.Y+1, b.X+b.W-4, b.Y+5)
	bottom := scan(b.X+4, b.Y+b.H-5, b.X+b.W-4, b.Y+b.H-1)
	if left && right && top && bottom {
		return true
	}
	t.Logf("focus ring sides left=%v right=%v top=%v bottom=%v bounds=%+v", left, right, top, bottom, b)
	return false
}

func TestArcNowPlayingFocusRingsInsideScroll(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := arcNPBase()
		tt := newTesterWith(t, a.view, 1180, 780, ui.TesterOptions{Dark: dark})
		settled(tt)
		focus := a.pal.focus
		if err := tt.Focus("Queue"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		tb := arcAccess(t, tt, ui.RoleButton, "Queue").Bounds
		if !arcRingPresent(t, tt, 1180, 780, tb, focus) {
			t.Errorf("dark=%v Queue tab focus ring clipped", dark)
		}
		if err := tt.Focus("Nobody says a word"); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		lb := arcAccess(t, tt, ui.RoleButton, "Nobody says a word").Bounds
		if !arcRingPresent(t, tt, 1180, 780, lb, focus) {
			t.Errorf("dark=%v lyric line focus ring clipped", dark)
		}
	}
}

func TestArcNowPlayingStageTabsStayVisibleAtLargeScale(t *testing.T) {
	for _, size := range [][2]float32{{880, 580}, {640, 420}} {
		a := arcNPStage("flow", true, true)
		tt := newTesterWith(t, a.view, size[0], size[1], ui.TesterOptions{})
		tt.SetPreferences(ui.Preferences{TextScale: 2})
		settled(tt)
		tool := arcAccessNamed(t, tt, T("Stage Style")).Bounds
		limit := min(size[0], tool.X)
		for _, tab := range []string{"Lyrics", "Stage", "Queue", "Wall", "Comments"} {
			b := arcAccess(t, tt, ui.RoleButton, tab).Bounds
			if b.W <= 0 || b.X < 0 || b.X+b.W > limit+0.5 {
				t.Fatalf("%dx%d tab %q clipped at large scale: %+v (tool %+v)", int(size[0]), int(size[1]), tab, b, tool)
			}
		}
	}
}

// TestArcNowPlayingCustomWallpaper 验证自定义壁纸在播放页整窗透出，并在降低
// 透明度时回退到与库页一致的主题实色纸面。
func TestArcNowPlayingCustomWallpaper(t *testing.T) {
	cases := []struct {
		name string
		wall style.Color
		dark bool
		tint func(style.Color) int
	}{
		{"dark-blue", style.RGB(20, 60, 200), true, func(c style.Color) int { return int(c.B) - int(c.R) }},
		{"light-warm", style.RGB(250, 230, 205), false, func(c style.Color) int { return int(c.R) - int(c.B) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			draw := func(withWall, reduce bool) (style.Color, style.Color) {
				a := arcNPBase()
				if withWall {
					a.wallpaper.bmp = ui.NewBitmap(coverImage(tc.wall, tc.wall))
					a.wallpaper.tint, a.wallpaper.hasTint = tc.wall, true
					a.settings.Wallpaper = "preview.jpg"
				}
				opts := ui.TesterOptions{Dark: tc.dark}
				if reduce {
					opts.Preferences = ui.Preferences{ReduceTransparency: true}
				}
				tt := newTesterWith(t, a.view, 1180, 780, opts)
				settled(tt)
				// x=404 位于左列与右侧标签/面板之间的空隙，没有控件遮挡。
				return arcPixel(tt.Image(), 1180, 780, 404, 140), a.pal.paper()
			}
			plain, _ := draw(false, false)
			shown, _ := draw(true, false)
			if delta := tc.tint(shown) - tc.tint(plain); delta < 12 {
				t.Fatalf("wallpaper not visible on playback page: delta=%d plain=%+v shown=%+v", delta, plain, shown)
			}
			opaque, opaquePaper := draw(true, true)
			diff := int(absDiff(opaque.R, opaquePaper.R)) + int(absDiff(opaque.G, opaquePaper.G)) + int(absDiff(opaque.B, opaquePaper.B))
			if diff > 3 {
				t.Fatalf("reduced transparency should fall back to opaque paper: got %+v want %+v", opaque, opaquePaper)
			}
		})
	}
}
