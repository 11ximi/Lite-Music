package app

import (
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func shellTestApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	a.volume = 0.5
	a.account = &music.Account{ID: "1", Name: "Alex"}
	other := newFakeSource("other")
	other.info.Name = "Other Music"
	addFake(a, other)
	tracks := framesTracks(a)
	tracks[0].Name = "A long listening session · 夜晚的音乐与长音频"
	tracks[0].Duration = 60_000_000
	a.playlists["10"] = &music.Playlist{ID: "10", Name: "Evening Walks", Owner: "Alex", ImageURL: "cover:0", Tracks: tracks}
	a.route = route{page: pagePlaylist, src: "fake", id: "10"}
	a.history = []historyEntry{{route: route{page: pageHome, src: "fake"}}}
	a.pl.Cue(append([]music.Track(nil), tracks...))
	a.pl.Hold(5 * time.Minute)
	return a
}

func shellWindowsControls(t *testing.T) {
	t.Helper()
	old := desktopLyricsAvailable
	desktopLyricsAvailable = func() bool { return true }
	t.Cleanup(func() { desktopLyricsAvailable = old })
}

// 安全区变化后，音源和导航仍避开真实按钮范围；面板尺寸不会被重复的标题栏留白挤压。
func TestArcShellGeometryAndSafeArea(t *testing.T) {
	for _, size := range [][2]float32{{1180, 780}, {880, 580}} {
		a := shellTestApp(t)
		tt := newTester(t, a.view, size[0], size[1])
		for _, bar := range []ui.TitleBar{
			{},
			{Height: 42, Bottom: 42, Right: 144},
			{Height: 28, Bottom: 52, Left: 96},
			{Height: 28, Bottom: 52, Left: 280},
			{},
		} {
			tt.SetTitleBar(bar)
			settled(tt)
			panel, ok := tt.Find("Music Library")
			if !ok || panel.X != mainContentLeft() || panel.Y != 0 || panel.W != size[0]-mainContentLeft()-shellInset || panel.H != size[1]-shellInset {
				t.Fatalf("unexpected content panel: %+v, found=%t", panel, ok)
			}
			for _, label := range []string{"Music Source", "Search", "Back"} {
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.X < 0 || r.X+r.W > size[0] {
					t.Fatalf("control %q outside viewport: %+v, found=%t", label, r, ok)
				}
				if r.Y < max(bar.Height, bar.Bottom)+4 && (bar.Left > 0 && r.X < bar.Left || bar.Right > 0 && r.X+r.W > size[0]-bar.Right) {
					t.Errorf("control %q intersects window buttons: rect=%+v bar=%+v", label, r, bar)
				}
			}
			sideDrag := tt.DragRegionAt(ui.Point{X: 120, Y: size[1] - shellInset - 4})
			// 标题文字现在承载截断 Tooltip，不再是窗口拖动区域；空页头仍可拖动窗口。
			headerPoint := ui.Point{X: mainContentLeft() + 8, Y: 20}
			drags := tt.WindowDrags()
			tt.Press(headerPoint, 0)
			tt.Release(headerPoint)
			if !sideDrag || tt.WindowDrags() != drags+1 {
				t.Errorf("empty shell/header stopped dragging the window: sidebar=%t headerDrags=%d", sideDrag, tt.WindowDrags()-drags)
			}
			search, _ := tt.Find("Search")
			if tt.DragRegionAt(search.Center()) {
				t.Error("search input became a window drag region")
			}
		}
		track := *a.pl.Current()
		if err := tt.Click("Back"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.route.page != pageHome || !reflect.DeepEqual(*a.pl.Current(), track) {
			t.Fatal("back navigation was swallowed by window dragging or changed the current track")
		}
	}
}

// 收窄后的播放栏仍保留 Windows 全部入口，长音频的时间和键盘进度操作不被裁掉。
func TestArcShellMinimumPlaybackAndPopovers(t *testing.T) {
	shellWindowsControls(t)
	a := shellTestApp(t)
	// 让列表、当前进度与总时长各不相同，以便分别定位播放栏两处时钟。
	a.playlists["10"].Tracks[0].Duration = 30_000_000
	queue := append([]music.Track(nil), a.playlists["10"].Tracks...)
	queue[0].Duration = 120_000_000
	a.pl.Cue(queue)
	a.pl.Hold(60_000_000 * time.Millisecond)
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	panel, _ := tt.Find("Music Library")
	for _, label := range []string{"Play/Pause", "Next", "Previous", "Mute", "Desktop Lyrics", "Lyrics", "Queue", "Progress", "1000:00", "2000:00"} {
		r, ok := tt.Find(label)
		if !ok || r.W <= 0 || r.X < panel.X || r.X+r.W > panel.X+panel.W || r.Y+r.H > panel.Y+panel.H {
			t.Errorf("control %q outside content panel: %+v, found=%t", label, r, ok)
		}
	}
	img := tt.Image()
	barBounds := mustAccess(t, tt, ui.RoleRegion, T("Playback")).Bounds
	for _, label := range []string{"1000:00", "2000:00"} {
		clock, ok := tt.Find(label)
		if !ok || clock.W < playerClockWidth-1 || clock.H > 18 {
			t.Fatalf("long audio clock %q wrapped or shrank its slot: %+v found=%t", label, clock, ok)
		}
		// 时钟下方保持空白，不能有折出的第二行字形。
		baseY := int(clock.Y) - 4
		for y := int(math.Ceil(float64(clock.Y+clock.H))) + 1; y <= min(int(clock.Y+clock.H+12), int(barBounds.Y+barBounds.H)-4); y++ {
			for x := int(clock.X); x < int(clock.X+clock.W); x++ {
				bg, px := img.RGBAAt(x, baseY), img.RGBAAt(x, y)
				if int(absDiff(px.R, bg.R))+int(absDiff(px.G, bg.G))+int(absDiff(px.B, bg.B)) > 48 {
					t.Fatalf("long audio clock %q shows a second line below %+v at (%d,%d)", label, clock, x, y)
				}
			}
		}
	}
	progress, _ := tt.Find("Progress")
	if progress.W < 80 {
		t.Fatalf("progress track too narrow: %.0f", progress.W)
	}
	before := a.pl.Position()
	tt.Focus("Progress")
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.pl.Position() <= before {
		t.Fatal("keyboard seek stopped working")
	}
	volume, _ := tt.Find("Mute")
	tt.MoveTo(volume.Center())
	tt.Frame()
	for _, label := range []string{"Volume", "50%"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 880 || r.Y+r.H > 580 {
			t.Fatalf("popover %q clipped or outside window: %+v, found=%t", label, r, ok)
		}
	}
	if err := tt.Click("Volume"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if a.volume != 1 {
		t.Fatal("keyboard volume adjustment stopped working")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.volumeOpen {
		t.Fatal("Esc did not close the volume popover")
	}
	if !tt.Focused("Mute") && !tt.Focused("Progress") {
		t.Fatal("closing the popover lost the keyboard focus")
	}
}

// 主题、按钮安全区和材质切换不得重置当前播放或已有滚动；Toast 按纸面边界居中。
func TestArcShellStateAndToast(t *testing.T) {
	a := shellTestApp(t)
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	tt.Scroll(ui.Point{X: 700, Y: 350}, 0, 100)
	settled(tt)
	at := a.trackListScroll.Y()
	track, position := *a.pl.Current(), a.pl.Position()
	tt.SetTitleBar(ui.TitleBar{Height: 42, Bottom: 42, Right: 144})
	tt.SetDark(true)
	settled(tt)
	if !reflect.DeepEqual(*a.pl.Current(), track) || a.pl.Position() != position || a.trackListScroll.Y() == 0 || a.trackListScroll.Y() < at-1 {
		t.Fatal("shell update reset playback or scroll position")
	}
	message := "Couldn't load this page: a long error message that must stay inside the content panel"
	a.showToast(message, true)
	settled(tt)
	r, ok := tt.Find(message)
	panel, _ := tt.Find("Music Library")
	if !ok || r.X < panel.X+16 || r.X+r.W > panel.X+panel.W-16 || math.Abs(float64(r.Center().X-panel.Center().X)) > 1 || r.Y+r.H > panel.Y+panel.H-playerBarHeight-13 {
		t.Fatalf("toast is not aligned above the player: toast=%+v panel=%+v, found=%t", r, panel, ok)
	}
}

// 窗口缩放后使用新封面的窗口坐标，不能沿用上一窗口高度的动画起点。
func TestArcShellCoverOriginAfterResize(t *testing.T) {
	a := shellTestApp(t)
	tt := newTester(t, a.view, 1180, 780)
	settled(tt)
	before := a.npFromRect(1180, 780)
	tt.Resize(880, 580)
	settled(tt)
	after := a.npFromRect(880, 580)
	if before.X != after.X || math.Abs(float64(before.Y-after.Y-200)) > 0.5 {
		t.Fatalf("cover origin did not follow resized window: before=%+v after=%+v", before, after)
	}
	pixel := tt.Image().RGBAAt(int(after.Center().X), int(after.Center().Y))
	if int(max(pixel.R, pixel.G, pixel.B))-int(min(pixel.R, pixel.G, pixel.B)) < 32 {
		t.Fatal("animation origin does not match the visible cover")
	}
}

// 减少透明和高对比偏好恢复实色外壳，关闭偏好后保留原有材质选择而不写回配置。
func TestArcShellOpaqueFallback(t *testing.T) {
	windowMaterialOn(t)
	a := newTestApp()
	a.settings.WindowMaterial = "glass"
	a.settings.MaterialOpacity = 0.5
	want := a.settings
	tt := newTester(t, a.view, 880, 580)
	tt.SetVibrancy(true)
	settled(tt)
	_, _, _, initial := tt.Image().At(12, 450).RGBA()
	for _, prefs := range []ui.Preferences{{ReduceTransparency: true}, {HighContrast: true}} {
		tt.SetPreferences(prefs)
		settled(tt)
		if alpha := tt.Image().RGBAAt(12, 450).A; alpha != 255 {
			t.Fatalf("shell did not become opaque: alpha=%d", alpha)
		}
		if alpha := tt.Image().RGBAAt(800, 32).A; alpha != 255 {
			t.Fatalf("paper is not opaque: alpha=%d", alpha)
		}
	}
	tt.SetPreferences(ui.Preferences{})
	settled(tt)
	_, _, _, restored := tt.Image().At(12, 450).RGBA()
	if initial != restored || !reflect.DeepEqual(a.settings, want) {
		t.Fatalf("fallback failed to restore alpha or changed settings: alpha=%d->%d settingsEqual=%t", initial, restored, reflect.DeepEqual(a.settings, want))
	}
	tt.SetVibrancy(false)
	settled(tt)
	if tt.Image().RGBAAt(12, 450).A != 255 {
		t.Fatal("missing system material left a transparent shell")
	}
}

// 内容面板与窗口上缘齐平，空白纸面保持单一底色，稳定后的窗口不请求空闲帧。
func TestArcShellPaperAndIdleBudget(t *testing.T) {
	a := newTestApp()
	a.settings.WindowMaterial = "opaque"
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	panel, _ := tt.Find("Music Library")
	img := tt.Image()
	if panel.X != mainContentLeft() || panel.Y != 0 || panel.X+panel.W != 880-shellInset || panel.Y+panel.H != 580-shellInset {
		t.Fatalf("main panel is not flush with the top edge: %+v", panel)
	}
	paper := img.RGBAAt(int(panel.X)+int(panel.W)-12, int(panel.Y+mainHeaderHeight(ui.TitleBar{})+12))
	if paper.A != 255 || paper.R != a.pal.paper().R || paper.G != a.pal.paper().G || paper.B != a.pal.paper().B {
		t.Fatalf("paper surface changed: (%d,%d,%d,%d) want %v", paper.R, paper.G, paper.B, paper.A, a.pal.paper())
	}
	tt.Advance(3 * time.Second)
	before := tt.Stats().Frames
	tt.Advance(time.Second)
	if n := tt.Stats().Frames - before; n != 0 {
		t.Fatalf("static shell requested %d idle frames", n)
	}
}

// 高反差壁纸下分别检查浅深主题的实际合成色，不能只凭静态 token 宣称可读。
func TestArcShellWallpaperContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, state := range []struct {
			material string
			opacity  float64
			system   bool
		}{{"opaque", materialDefaultOpacity, false}, {"glass", materialMinOpacity, false}, {"glass", materialMinOpacity, true}, {"glass", materialMaxOpacity, true}} {
			a := shellTestApp(t)
			a.settings.WindowMaterial, a.settings.MaterialOpacity = state.material, state.opacity
			a.settings.Wallpaper, a.settings.WallpaperOpacity = "preview.jpg", 0.5
			a.wallpaper.bmp = ui.NewBitmap(stripes())
			tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
			tt.SetVibrancy(state.system)
			settled(tt)
			img := tt.Image()
			for _, x := range []int{50, 150, 200} {
				pixel := img.RGBAAt(x, 450)
				if ratio := arcContrast(a.pal.muted, style.RGB(pixel.R, pixel.G, pixel.B)); ratio < 4.5 {
					t.Errorf("dark=%t material=%s opacity=%v system=%t contrast=%.2f", dark, state.material, state.opacity, state.system, ratio)
				}
			}
			paper := img.RGBAAt(800, int(mainHeaderHeight(ui.TitleBar{}))+20)
			want := a.pal.paper()
			if paper.A != 255 {
				t.Fatalf("content paper did not cover the window: alpha=%d", paper.A)
			}
			if state.material == "opaque" {
				if paper.R != want.R || paper.G != want.G || paper.B != want.B {
					t.Fatal("wallpaper or glass changed the opaque content paper")
				}
			} else if ratio := arcContrast(a.pal.muted, style.RGB(paper.R, paper.G, paper.B)); ratio < 4.5 {
				t.Errorf("dark=%t glass paper contrast=%.2f", dark, ratio)
			}
		}
	}
}

func absDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

func shellFrame(t *testing.T, dir, name string, w, h float32, dark bool, bar ui.TitleBar, edit func(*app), act func(*ui.Tester)) {
	t.Helper()
	a := shellTestApp(t)
	if edit != nil {
		edit(a)
	}
	tt := newTesterWith(t, a.view, w, h, ui.TesterOptions{Dark: dark})
	tt.SetTitleBar(bar)
	settled(tt)
	if act != nil {
		act(tt)
	}
	saveFrame(t, dir, name, tt.Image())
}

// 固定全按钮和长音频场景，截图覆盖系统按钮、纸面、材质、浮层及沉浸播放页。
func TestArcShellFrames(t *testing.T) {
	dir := framesDir(t)
	shellWindowsControls(t)
	windowMaterialOn(t)
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, size := range [][2]float32{{1180, 780}, {880, 580}} {
			shellFrame(t, dir, fmt.Sprintf("shell-%dx%d-%s.png", int(size[0]), int(size[1]), theme), size[0], size[1], dark, ui.TitleBar{}, nil, nil)
		}
		for i, bar := range []ui.TitleBar{{Height: 42, Bottom: 42, Right: 144}, {Height: 28, Bottom: 52, Left: 96}, {}} {
			shellFrame(t, dir, fmt.Sprintf("shell-titlebar-%d-%s.png", i, theme), 880, 580, dark, bar, nil, nil)
		}
		shellFrame(t, dir, "shell-volume-"+theme+".png", 880, 580, dark, ui.TitleBar{}, nil, func(tt *ui.Tester) {
			volume, _ := tt.Find("Mute")
			tt.MoveTo(volume.Center())
			tt.Frame()
		})
		shellFrame(t, dir, "shell-progress-focus-"+theme+".png", 880, 580, dark, ui.TitleBar{}, nil, func(tt *ui.Tester) {
			tt.Focus("Progress")
			tt.Key(0, ui.KeyRight)
			tt.Frame()
		})
		for _, op := range []float64{materialMinOpacity, materialMaxOpacity} {
			shellFrame(t, dir, fmt.Sprintf("shell-glass-%g-%s.png", op, theme), 880, 580, dark, ui.TitleBar{}, func(a *app) {
				a.settings.WindowMaterial, a.settings.MaterialOpacity = "glass", op
			}, func(tt *ui.Tester) { tt.SetVibrancy(true); settled(tt) })
		}
		shellFrame(t, dir, "shell-wallpaper-"+theme+".png", 880, 580, dark, ui.TitleBar{}, func(a *app) {
			a.settings.Wallpaper, a.settings.WallpaperOpacity = "preview.jpg", 0.5
			a.wallpaper.bmp = ui.NewBitmap(stripes())
		}, nil)
		for _, op := range []float64{materialMinOpacity, materialMaxOpacity} {
			for _, system := range []bool{false, true} {
				shellFrame(t, dir, fmt.Sprintf("shell-wallpaper-glass-%g-system-%t-%s.png", op, system, theme), 880, 580, dark, ui.TitleBar{}, func(a *app) {
					a.settings.WindowMaterial, a.settings.MaterialOpacity = "glass", op
					a.settings.Wallpaper, a.settings.WallpaperOpacity = "preview.jpg", 0.5
					a.wallpaper.bmp = ui.NewBitmap(stripes())
				}, func(tt *ui.Tester) { tt.SetVibrancy(system); settled(tt) })
			}
		}
		for _, size := range [][2]float32{{780, 640}, {640, 420}} {
			a := shellTestApp(t)
			a.settingsPage = "general"
			tt := newTesterWith(t, a.settingsView, size[0], size[1], ui.TesterOptions{Dark: dark})
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("shell-settings-%dx%d-%s.png", int(size[0]), int(size[1]), theme), tt.Image())
		}
		a := shellTestApp(t)
		tt := newTesterWith(t, a.view, 880, 580, ui.TesterOptions{Dark: dark})
		settled(tt)
		a.showToast("Couldn't load this page: a long message stays above the player and inside its content panel", true)
		settled(tt)
		saveFrame(t, dir, "shell-toast-"+theme+".png", tt.Image())
		tt.Advance(5 * time.Second)
		settled(tt)
		if err := tt.Click("Open Now Playing"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(100 * time.Millisecond)
		saveFrame(t, dir, "shell-now-playing-opening-"+theme+".png", tt.Image())
		settled(tt)
		saveFrame(t, dir, "shell-now-playing-open-"+theme+".png", tt.Image())
		if err := tt.Click("Close"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(100 * time.Millisecond)
		saveFrame(t, dir, "shell-now-playing-closing-"+theme+".png", tt.Image())
		settled(tt)
		saveFrame(t, dir, "shell-now-playing-closed-"+theme+".png", tt.Image())
	}
}
