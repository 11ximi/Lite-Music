package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// planCApp 构建启用方案 C 默认布局（56px 悬浮玻璃 Rail + 宽屏伴侣歌词栏）的测试应用。
func planCApp() *app {
	a := newTestApp()
	a.startSidebarOpen = false
	a.startCompanionClosed = false
	a.account = &music.Account{ID: "1", Name: "Suyu"}
	tracks := framesTracks(a)
	a.mine = []music.Playlist{
		{ID: "10", Name: "Midnight Synth", ImageURL: "cover:0", Mine: true, TrackCount: 24},
		{ID: "11", Name: "Deep Focus", ImageURL: "cover:1", Mine: true, TrackCount: 18},
		{ID: "12", Name: "Late Drive", ImageURL: "cover:2", Mine: true, TrackCount: 31},
	}
	a.home = &music.Browse{
		Sections: []music.Section{
			{Title: "Daily Mix", Tracks: tracks},
			{Title: "Recommended Playlists", Playlists: []music.Playlist{
				{ID: "10", Name: "Midnight Synth", ImageURL: "cover:0", TrackCount: 24},
				{ID: "11", Name: "Deep Focus", ImageURL: "cover:1", TrackCount: 18},
				{ID: "12", Name: "Late Drive", ImageURL: "cover:2", TrackCount: 31},
				{ID: "13", Name: "Rainy Jazz", ImageURL: "cover:0", TrackCount: 15},
			}},
		},
	}
	a.settings.StageSparks = true
	a.pl.Cue(tracks)
	// Keep bilingual lyric fixtures independent of the interface language.
	language := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	lines := []lyrics.Line{
		{At: 0, End: 4 * time.Second, Text: "Across the quiet northern sky", Translation: T("Across the quiet northern sky")},
		{At: 4 * time.Second, End: 8 * time.Second, Text: "The ribbon lights begin to rise", Translation: T("The ribbon lights begin to rise"), Words: []lyrics.Word{
			{Text: "The ", Start: 4000 * time.Millisecond, End: 4500 * time.Millisecond},
			{Text: "ribbon ", Start: 4500 * time.Millisecond, End: 5200 * time.Millisecond},
			{Text: "lights ", Start: 5200 * time.Millisecond, End: 5900 * time.Millisecond},
			{Text: "begin ", Start: 5900 * time.Millisecond, End: 6600 * time.Millisecond},
			{Text: "to ", Start: 6600 * time.Millisecond, End: 7000 * time.Millisecond},
			{Text: "rise", Start: 7000 * time.Millisecond, End: 8000 * time.Millisecond},
		}},
		{At: 8 * time.Second, End: 12 * time.Second, Text: "We hold the glow until the dawn", Translation: T("We hold the glow until the dawn")},
		{At: 12 * time.Second, End: 16 * time.Second, Text: "And let the harbor drift away", Translation: T("And let the harbor drift away")},
		{At: 16 * time.Second, End: 20 * time.Second, Text: "Paper boats along the tide", Translation: T("Paper boats along the tide")},
		{At: 20 * time.Second, End: 24 * time.Second, Text: "Every whisper turns to gold", Translation: T("Every whisper turns to gold")},
		{At: 24 * time.Second, End: 28 * time.Second, Text: "Underneath the polar night", Translation: T("Underneath the polar night")},
	}
	i18n.SetLanguage(language)
	a.pl.SetLyrics(lines)
	a.pl.Hold(5500 * time.Millisecond)
	return a
}

// 方案 C 默认以 56px 玻璃 Rail 与宽屏伴侣栏启动，⌘\ 可展开/收起侧栏，窄屏自动折叠伴侣栏。
func TestPlanCLayoutAndShortcuts(t *testing.T) {
	a := planCApp()
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)

	if a.sigUI.sidebarOpenSig.Peek() {
		t.Fatal("Plan C should start with collapsed floating glass rail")
	}
	if _, ok := tt.Find("Expand Sidebar"); !ok {
		t.Fatal("floating glass rail expand button missing")
	}
	if !tt.HasText("The ribbon lights begin to rise") {
		t.Fatal("wide viewport should show live companion lyrics by default")
	}

	// ⌘\ 展开为 216px 完整歌单侧栏。
	tt.Key(ui.Cmd, ui.KeyBackslash)
	settled(tt)
	if !a.sigUI.sidebarOpenSig.Peek() {
		t.Fatal("Cmd+\\ did not expand sidebar")
	}
	if _, ok := tt.Find("Midnight Synth"); !ok {
		t.Fatal("expanded sidebar did not show user playlists")
	}

	// ⌘\ 再次收起回 56px 玻璃 Rail。
	tt.Key(ui.Cmd, ui.KeyBackslash)
	settled(tt)
	if a.sigUI.sidebarOpenSig.Peek() {
		t.Fatal("Cmd+\\ did not collapse sidebar back to rail")
	}

	// ⌘K 呼出全局命令面板并可执行切歌或打开舞台。
	tt.Key(ui.Cmd, ui.KeyK)
	settled(tt)
	if !a.sigUI.cmdPal.Open.Peek() {
		t.Fatal("Cmd+K did not open command palette")
	}
	tt.Key(0, ui.KeyEscape)
	settled(tt)
	if a.sigUI.cmdPal.Open.Peek() {
		t.Fatal("Escape did not close command palette")
	}

	// 缩小至最小桌面视口 880x580 时右侧伴侣栏自动隐藏，但不会覆写用户宽屏偏好。
	tt.Resize(880, 580)
	settled(tt)
	if tt.HasText("The ribbon lights begin to rise") {
		t.Fatal("companion lyrics pane should auto-collapse below 980px")
	}
	if a.settings.CompanionHidden {
		t.Fatal("narrow viewport auto-collapse must not overwrite persisted companion preference")
	}
	// 拉宽回 1180px 时伴侣栏自动恢复。
	tt.Resize(1180, 780)
	settled(tt)
	if !tt.HasText("The ribbon lights begin to rise") {
		t.Fatal("companion lyrics pane should automatically return when widened back")
	}
}

// 方案 C 空间布局偏好与封面氛围微光开关写入磁盘，并在下次启动时准确恢复。
func TestPlanCPreferencesPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a := planCApp()
	a.settings.path = path
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)

	// 1. 主窗展开侧栏与隐藏伴侣栏均静默持久化。
	tt.Key(ui.Cmd, ui.KeyBackslash)
	settled(tt)
	if err := tt.Click("Hide Companion Pane"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !a.settings.SidebarExpanded || !a.settings.CompanionHidden {
		t.Fatalf("layout prefs not updated: sidebar=%v companionHidden=%v", a.settings.SidebarExpanded, a.settings.CompanionHidden)
	}

	// 2. 设置页切换封面氛围微光档位与强调色预设，立即生效并持久化。
	stt := ui.NewTester(a.settingsView, 780, 640)
	settled(stt)
	if err := stt.Click("Off"); err != nil {
		t.Fatal(err)
	}
	settled(stt)
	if !a.settings.AmbientGlowOff || a.settings.glowLevel() != "off" {
		t.Fatalf("Ambient Canvas Glow did not switch to off: off=%v level=%q", a.settings.AmbientGlowOff, a.settings.AmbientGlowLevel)
	}
	if err := stt.Click("Indigo"); err != nil {
		t.Fatal(err)
	}
	settled(stt)
	if a.settings.Accent != "indigo" {
		t.Fatalf("Accent preset did not switch to indigo: %q", a.settings.Accent)
	}

	// 3. 重新读取磁盘配置并启动新实例，确认全部偏好恢复。
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	loaded := defaultSettings()
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	if !loaded.SidebarExpanded || !loaded.CompanionHidden || !loaded.AmbientGlowOff || loaded.Accent != "indigo" {
		t.Fatalf("persisted settings mismatch: %+v", loaded)
	}
	b := planCApp()
	b.settings = loaded
	tt2 := ui.NewTester(b.view, 1180, 780)
	settled(tt2)
	if !b.sigUI.sidebarOpenSig.Peek() || b.sigUI.companionOpenSig.Peek() {
		t.Fatalf("restarted app did not restore layout prefs: sidebar=%v companion=%v",
			b.sigUI.sidebarOpenSig.Peek(), b.sigUI.companionOpenSig.Peek())
	}
}

// Companion lyrics anchor the opening lines under the header, follow later lines to the upper third, allow manual scrolling, and stop requesting frames.
func TestPlanCCompanionLyricsFollowAndRest(t *testing.T) {
	a := planCApp()
	a.ensureSignals()
	lines, _ := a.pl.Lyrics()
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			a.companionLyrics(a.pl.Current())
		})
	}, 260, 580)
	for _, idx := range []int{0, 1, len(lines) - 1} {
		a.sigUI.posSig.Set(lines[idx].At)
		settled(tt)
		tt.Advance(2 * time.Second)
		r, ok := tt.Find(lines[idx].Text)
		if !ok {
			t.Fatalf("active lyric %d is outside the viewport", idx)
		}
		if idx == len(lines)-1 {
			if center := r.Y + r.H*0.5; center < 150 || center > 250 {
				t.Fatalf("active lyric %d did not settle near upper-middle zone: y=%v height=%v", idx, r.Y, r.H)
			}
		} else if r.Y < 10 || r.Y+r.H > 320 {
			t.Fatalf("opening lyric %d out of upper viewport: y=%v height=%v", idx, r.Y, r.H)
		}
		if tt.FrameRequested() {
			t.Fatalf("companion lyrics request idle frames after line %d settles", idx)
		}
	}
	last := lines[len(lines)-1]
	beforeLast, _ := tt.Find(last.Text)
	tt.Scroll(ui.Point{X: 130, Y: 290}, 0, -90)
	settled(tt)
	r, ok := tt.Find(last.Text)
	if !ok || r.Y <= beforeLast.Y+10 {
		t.Fatalf("manual scroll was pulled back to the active lyric: before=%+v after=%+v", beforeLast, r)
	}
	if err := tt.Click(last.Text); err != nil {
		t.Fatal(err)
	}
	if got := a.pl.Position(); got != last.At {
		t.Fatalf("clicking a lyric sought to %v, want %v", got, last.At)
	}
}

// Companion tabs retain their actions and the mini-header opens Now Playing without a persistent idle animation.
func TestPlanCCompanionActionsAndIdle(t *testing.T) {
	a := newTestApp()
	a.pl.Cue(framesTracks(a))
	a.pl.SetLyrics([]lyrics.Line{{Text: "Across the quiet northern sky"}})
	tt := ui.NewTester(a.companionPane, 1180, 780)
	settled(tt)
	for _, tab := range []struct {
		label string
		index int
	}{{"Queue", 1}, {"Lyrics", 0}} {
		if err := tt.Click(tab.label); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if got := a.sigUI.companionTabSig.Peek(); got != tab.index {
			t.Fatalf("clicking %s selected companion tab %d", tab.label, got)
		}
		if tt.FrameRequested() {
			t.Fatalf("companion %s requests frames while idle", tab.label)
		}
	}
	if err := tt.Click(a.pl.Current().Name); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if !a.nowPlaying || !a.sigUI.nowPlayingSig.Peek() {
		t.Fatal("companion mini-header did not open Now Playing")
	}
}

// 设置 MM_FRAMES 后，导出方案 C 全部核心状态截图供产品经理视觉验收。
func TestPlanCFrames(t *testing.T) {
	dir := framesDir(t)

	// 1. 暗色默认画布（1180x780）：悬浮玻璃 Rail + 首页 + 右侧实时歌词伴侣栏 + 底部悬浮播放岛。
	a := planCApp()
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetDark(true)
	settled(tt)
	saveFrame(t, dir, "planc-home-dark-1180.png", tt.Image())

	// Real NetEase Home starts with Discover links, followed by recommended playlists.
	na := planCApp()
	na.home.Sections[0] = music.Section{Title: "Discover", Links: []music.Link{
		{Title: "Daily Picks", Page: "daily", Subtitle: "Recommendations for your taste", ImageURL: "cover:0"},
		{Title: "Charts", Page: "charts", Subtitle: "Discover trending music", ImageURL: "cover:1"},
	}}
	nt := ui.NewTester(na.view, 1180, 780)
	nt.SetDark(true)
	settled(nt)
	saveFrame(t, dir, "planc-netease-home-1180.png", nt.Image())

	// The 280px island, Windows controls, queue, and lyric endpoints keep the same floating geometry.
	nt.Resize(1040, 780)
	settled(nt)
	saveFrame(t, dir, "planc-companion-1040.png", nt.Image())
	nt.Resize(1180, 780)
	nt.SetTitleBar(ui.TitleBar{Right: 138, Height: 32})
	settled(nt)
	saveFrame(t, dir, "planc-companion-windows-1180.png", nt.Image())
	nt.SetTitleBar(ui.TitleBar{})
	na.sigUI.companionTabSig.Set(1)
	settled(nt)
	saveFrame(t, dir, "planc-companion-queue-1180.png", nt.Image())
	na.sigUI.companionTabSig.Set(0)
	for _, endpoint := range []struct {
		name string
		pos  time.Duration
	}{{"first", 0}, {"last", 25 * time.Second}} {
		na.pl.Hold(endpoint.pos)
		na.syncSignals()
		settled(nt)
		saveFrame(t, dir, "planc-companion-"+endpoint.name+"-1180.png", nt.Image())
	}

	// 2. 浅色温润陶瓷画布（1180x780）。
	tt.SetDark(false)
	settled(tt)
	saveFrame(t, dir, "planc-home-light-1180.png", tt.Image())

	// 3. 暗色展开 216px 侧栏 + ⌘K 命令面板打开（1180x780）。
	tt.SetDark(true)
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Key(ui.Cmd, ui.KeyK)
	settled(tt)
	saveFrame(t, dir, "planc-sidebar-cmd-1180.png", tt.Image())
	tt.Key(0, ui.KeyEscape)
	tt.Key(ui.Cmd, ui.KeyBackslash)
	settled(tt)

	// 4. 最小桌面视口（880x580）：伴侣栏自动折叠，玻璃 Rail 与悬浮播放岛无拥挤遮挡。
	tt.Resize(880, 580)
	settled(tt)
	saveFrame(t, dir, "planc-compact-880.png", tt.Image())

	// The expanded glass sidebar stays usable without a companion pane or duplicate search.
	pa := planCApp()
	pt := ui.NewTester(pa.view, 1180, 780)
	pt.SetDark(true)
	pa.setSidebarOpen(true)
	pa.setCompanionOpen(false)
	settled(pt)
	saveFrame(t, dir, "planc-expanded-nocomp-1180.png", pt.Image())

	// A populated playlist shows the compact glass hero and the current track capsule together.
	pa.playlists["10"] = &music.Playlist{
		ID: "10", Name: "Midnight Synth", Owner: "Suyu", ImageURL: "cover:0", Mine: true,
		Description: "For the long way home, under the northern lights.", Tracks: pa.pl.Queue(),
	}
	pa.open(route{page: pagePlaylist, src: "fake", id: "10"})
	settled(pt)
	saveFrame(t, dir, "planc-playlist-dark-1180.png", pt.Image())

	// Compact detail pages keep long metadata and playback actions above the visible tracks in both themes.
	pa.playlists["10"].Name = "Midnight Synth and the Northern Lights on the Long Way Home"
	pa.playlists["10"].Description += "\nAn extended playlist description that stays inside the compact hero banner."
	pa.likedList, pa.likedPaged.loaded = pa.pl.Queue(), true
	pt.Resize(880, 580)
	for _, dark := range []bool{true, false} {
		pt.SetDark(dark)
		theme := "light"
		if dark {
			theme = "dark"
		}
		pa.route = route{page: pagePlaylist, src: "fake", id: "10"}
		pa.syncSignals()
		settled(pt)
		saveFrame(t, dir, "planc-playlist-"+theme+"-880.png", pt.Image())
		pa.route = route{page: pageLiked, src: "fake"}
		pa.syncSignals()
		settled(pt)
		saveFrame(t, dir, "planc-liked-"+theme+"-880.png", pt.Image())
	}

	// 混合浏览页滚动到卡片区时，卡片与操作同样避让常驻定位键。
	pa.browses["mixed"] = &browseData{at: time.Now(), page: &music.Browse{
		Title: "Tracks & Playlists",
		Sections: []music.Section{
			{Title: "Tracks", Tracks: pa.pl.Queue()},
			{Title: "Playlists", MorePage: "playlists", Playlists: pa.mine},
		},
	}}
	pa.open(route{page: pageBrowse, src: "fake", id: "mixed"})
	pt.SetDark(true)
	settled(pt)
	saveFrame(t, dir, "planc-browse-mixed-880.png", pt.Image())
	pt.Scroll(ui.Point{X: 500, Y: 350}, 0, 420)
	settled(pt)
	saveFrame(t, dir, "planc-browse-mixed-scrolled-880.png", pt.Image())

	// 5. 全屏 Now Playing 歌词页（1180x780）：双态常驻顶栏 + 毛玻璃标签胶囊。
	tt.Resize(1180, 780)
	a.nowPlaying, a.npPane = true, paneLyrics
	a.syncSignals()
	settled(tt)
	saveFrame(t, dir, "planc-nowplaying-lyrics-1180.png", tt.Image())

	// 6. 全屏 Now Playing 歌词律动舞台（1180x780）：100% 保留 Folia Flow + Sparks + 底部悬浮胶囊播控。
	a.npPane = paneStage
	a.syncSignals()
	settled(tt)
	saveFrame(t, dir, "planc-nowplaying-stage-1180.png", tt.Image())

	// 7. 设置窗多页面截图：General（暗 780x640、浅 780x640、最小视口 640x420）、Keyboard Shortcuts、Music Sources。
	sa := planCApp()
	stt := ui.NewTester(sa.settingsView, 780, 640)
	stt.SetDark(true)
	settled(stt)
	saveFrame(t, dir, "planc-settings-780.png", stt.Image())

	stt.SetDark(false)
	settled(stt)
	saveFrame(t, dir, "planc-settings-light-780.png", stt.Image())

	stt.SetDark(true)
	stt.Resize(640, 420)
	settled(stt)
	saveFrame(t, dir, "planc-settings-640.png", stt.Image())
	stt.Scroll(ui.Point{X: 500, Y: 300}, 0, 10000)
	settled(stt)
	saveFrame(t, dir, "planc-settings-scrolled-640.png", stt.Image())

	stt.Resize(780, 640)
	sa.settingsPage = "shortcuts"
	sa.bumpSettings()
	settled(stt)
	saveFrame(t, dir, "planc-settings-shortcuts-780.png", stt.Image())

	sa.settingsPage = "sources"
	sa.bumpSettings()
	settled(stt)
	saveFrame(t, dir, "planc-settings-sources-780.png", stt.Image())

	// 8. 透明玻璃材质下新建歌单弹窗与底部悬浮播放岛必须保持高不透明，绝不让专辑封面透穿。
	ga := planCApp()
	ga.settings.WindowMaterial = "glass"
	ga.settings.MaterialOpacity = materialMinOpacity
	ga.setSidebarOpen(true)
	ga.setCompanionOpen(false)
	gt := ui.NewTester(ga.view, 1180, 780)
	gt.SetDark(true)
	gt.SetVibrancy(true)
	ga.naming = nameDialog{open: true}
	ga.bumpDialog()
	settled(gt)
	saveFrame(t, dir, "planc-dialog-glass-1180.png", gt.Image())
}
