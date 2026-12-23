package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 正在播放页关闭时作为整体覆盖内容页和侧栏，动画结束后移除。
func TestNowPlayingClosesAsOneLayer(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "宝船", "DOUDOU")})
	a.pl.SetLyrics(nil)
	tt := newTester(t, a.view, 1200, 800)
	tt.SetDark(false)
	a.nowPlaying = true
	a.modelChanged()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("Queue") {
		t.Fatal("now playing did not open")
	}
	// 关闭动画中仍覆盖内容页和侧栏。
	a.nowPlaying = false
	a.modelChanged()
	tt.Frame()
	tt.Advance(44 * time.Millisecond)
	img := tt.Image()
	sx, sy := img.Bounds().Dx(), img.Bounds().Dy()
	paper, sidebar := a.pal.paper(), a.pal.solidShell()
	at := func(x, y float32) (uint8, uint8, uint8) {
		r, g, b, _ := img.At(int(x*float32(sx)/1200), int(y*float32(sy)/800)).RGBA()
		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
	}
	// 右侧内容区域仍是播放页纸面；左下角侧栏也必须被结算动画中的播放页覆盖，
	// 不露出外壳底色（滑动过程中这里可能经过封面或纸面）。
	if r, g, b := at(900, 780); absDiff(r, paper.R) > 2 || absDiff(g, paper.G) > 2 || absDiff(b, paper.B) > 2 {
		t.Errorf("page pixel is (%d,%d,%d), want paper (%d,%d,%d)", r, g, b, paper.R, paper.G, paper.B)
	}
	if r, g, b := at(100, 780); absDiff(r, sidebar.R) <= 2 && absDiff(g, sidebar.G) <= 2 && absDiff(b, sidebar.B) <= 2 {
		t.Errorf("sidebar shows through the closing layer at (%d,%d,%d)", r, g, b)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.npT > 0 || a.nowPlaying {
		t.Error("now playing still shows after closing")
	}
}

// 点击队列歌曲立即播放，之前的歌曲仍保留在列表。
func TestQueueStaysAsATrackIsPlayed(t *testing.T) {
	a := newTestApp()
	var tracks []music.Track
	for i := range 12 {
		tracks = append(tracks, song(fmt.Sprint(i+1), fmt.Sprintf("歌%02d", i)))
	}
	a.pl.Cue(tracks)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("歌05"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌05" {
		t.Fatalf("playing %q, want 歌05", got)
	}
	for _, s := range []string{"歌01", "歌04", "歌06", "歌09"} {
		if !tt.HasText(s) {
			t.Errorf("missing %q in %q", s, tt.Texts())
		}
	}
}

// 选择播放页标签时播放器可能尚未初始化；此前启动时查询播放器会崩溃。
func TestLyricsPaneBeforePlayer(t *testing.T) {
	a := &app{settings: settings{LyricsStage: true}}
	if pane := a.lyricsPaneChosen(); pane != paneStage {
		t.Errorf("pane %d", pane)
	}
}

// 上一首始终切换歌曲；此前播放数秒后会先回到本曲开头，需要再点一次。
func TestPrevGoesBackASong(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "一"), song("2", "二")})
	a.pl.SetLyrics(nil)
	a.pl.Hold(30 * time.Second)
	a.nowPlaying = true
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Previous"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id := a.pl.Current().ID; id != "2" {
		t.Errorf("playing %s, want the one before, 2", id)
	}
}

// 音质标记在切歌时消失和恢复都不移动布局；此前时间行高度变化会带动整列。
func TestNowPlayingHoldsStillWithoutBadge(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "一")})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := newTester(t, a.view, 1200, 800)
	var at []float32
	for _, st := range []*music.Stream{{Quality: "lossless"}, nil} {
		a.pl.SetStream(st)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, ok := tt.Find("Album Cover")
		if !ok {
			t.Fatal("no cover")
		}
		at = append(at, r.Y)
	}
	if at[0] != at[1] {
		t.Errorf("the cover moved from %v to %v as the badge went", at[0], at[1])
	}
}

// ⌘加数字按位置选择标签，歌曲和节目的标签不同，最后一个都是评论。
func TestCmdNumberChoosesTab(t *testing.T) {
	for _, c := range []struct {
		track music.Track
		keys  []int // 从 1 开始，最后一个标签为 0
		panes []int
	}{
		{song("1", "宝船"), []int{4, 2, 1}, []int{paneWall, paneStage, paneLyrics}},
		{music.Track{ID: "2", Name: "节目", ShowID: "9", Duration: 200000}, []int{0, 1}, []int{paneComments, paneShow}},
	} {
		a := newTestApp()
		a.pl.Cue([]music.Track{c.track})
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
		tt := newTester(t, a.view, 1200, 800)
		tt.Frame()
		for i, n := range c.keys {
			if n == 0 {
				n = len(a.npTabs())
			}
			tt.Key(ui.Cmd, ui.Key1+ui.Key(n-1))
			tt.Frame()
			if a.npPane != c.panes[i] {
				t.Errorf("%s: ⌘%d chose pane %d, want %d", c.track.Name, n, a.npPane, c.panes[i])
			}
		}
	}
}

// 切换播放页标签和评论数变化时标签位置固定；此前不同面板位置不一致，长计数还会挤动其他标签。
func TestNowPlayingTabsStayPut(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "一")})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := newTester(t, a.view, 1200, 800)
	settle := func() {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	settle()
	first, ok := tt.Find("Lyrics")
	if !ok {
		t.Fatal("no Lyrics tab")
	}
	for _, tab := range []string{"Stage", "Queue", "Wall", "Lyrics"} {
		tt.Click(tab)
		settle()
		if a.npPane == paneLyrics && tab != "Lyrics" {
			t.Fatalf("%s was not chosen", tab)
		}
		if r, _ := tt.Find("Lyrics"); r.X != first.X || r.Y != first.Y {
			t.Errorf("on %s the Lyrics tab is at %v,%v, was at %v,%v", tab, r.X, r.Y, first.X, first.Y)
		}
	}
	for _, pane := range []int{paneStage, paneLyrics} {
		a.npPane = pane
		a.comments.loaded, a.comments.total = true, 0
		a.modelChanged()
		settle()
		a.comments.total = 12345678
		a.modelChanged()
		settle()
		if r, _ := tt.Find("Lyrics"); r.X != first.X || r.Y != first.Y {
			t.Errorf("in pane %d, with the count, the Lyrics tab is at %v,%v, was at %v,%v", pane, r.X, r.Y, first.X, first.Y)
		}
	}
}

// pullNowPlaying 在队列页封面与列表间每 16 ms 下拉一次，静止 rest 后松手以控制甩动速度。
func pullNowPlaying(t *testing.T, dy float32, steps int, rest time.Duration) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "宝船", "DOUDOU")})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := newTester(t, a.view, 1200, 800)
	tt.Advance(time.Second)
	x, y := float32(404), float32(300)
	tt.Press(ui.Point{X: x, Y: y}, 0)
	for i := 1; i <= steps; i++ {
		tt.MoveTo(ui.Point{X: x, Y: y + dy*float32(i)/float32(steps)})
	}
	if rest > 0 {
		tt.Advance(rest)
	}
	tt.Release(ui.Point{X: x, Y: y + dy})
	tt.Advance(time.Second)
	return a, tt
}

// 大幅下拉后松手关闭正在播放页。
func TestPullNowPlayingDownCloses(t *testing.T) {
	a, _ := pullNowPlaying(t, 320, 12, 300*time.Millisecond)
	if a.nowPlaying || a.npT > 0 {
		t.Error("still open after a long pull")
	}
}

// 短距离慢速下拉会回弹，页面保持打开并静止。
func TestShortPullSpringsBack(t *testing.T) {
	a, tt := pullNowPlaying(t, 60, 6, 300*time.Millisecond)
	if !a.nowPlaying || !tt.HasText("Queue") {
		t.Fatal("closed after a short pull")
	}
	if a.npShift != 0 || a.npPull != 0 {
		t.Errorf("not back in place: shift %v, pull %v", a.npShift, a.npPull)
	}
}

// 快速下甩即使距离很短也会关闭播放页。
func TestFlickNowPlayingDownCloses(t *testing.T) {
	a, _ := pullNowPlaying(t, 80, 3, 0)
	if a.nowPlaying {
		t.Error("still open after a flick")
	}
}

// 播放页缩回播放器时每帧都显示封面；此前浮层消失的当帧播放器仍隐藏封面，导致闪烁。
func TestClosingCoverLandsWithoutABlink(t *testing.T) {
	a := newTestApp()
	a.settings.GrowFromCover = true
	a.pl.Cue(framesTracks(a))
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := newTester(t, a.view, 1180, 780)
	tt.Advance(time.Second)
	a.nowPlaying = false
	a.modelChanged()
	tt.Frame()
	// 逐毫秒推进以检查每一帧。
	for i := range 1500 {
		tt.Advance(time.Millisecond)
		if a.npT > 0.05 {
			continue // 尚未靠近播放器
		}
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1180
		at := a.npFromRect(1180, 780)
		// 封面为彩色，播放器背景在明暗主题下均为灰色。
		r, g, b, _ := img.At(int((at.X+at.W/2)*sc), int((at.Y+at.H/2)*sc)).RGBA()
		if max(r, g, b)-min(r, g, b) < 0x2000 {
			t.Fatalf("at %d ms: no cover where the bar's is", i)
		}
	}
}

// 播放页从窗口底部滑入；从封面展开时则先保持窗口顶部不变。
func TestNowPlayingSlidesUpUnlessItGrows(t *testing.T) {
	// opening 记录打开前后窗口右侧两角及队列标题的下移距离。
	opening := func(grow bool) (before, during [2][3]uint32, below float32) {
		a := newTestApp()
		a.settings.GrowFromCover = grow
		a.pl.Cue([]music.Track{song("1", "宝船", "DOUDOU")})
		a.pl.SetLyrics(nil)
		a.npPane = paneQueue
		tt := newTester(t, a.view, 1200, 800)
		tt.SetDark(false)
		tt.Frame()
		at := func() (px [2][3]uint32) {
			img := tt.Image()
			sc := float32(img.Bounds().Dx()) / 1200
			for i, pt := range [][2]float32{{1100, 60}, {100, 780}} {
				r, g, b, _ := img.At(int(pt[0]*sc), int(pt[1]*sc)).RGBA()
				px[i] = [3]uint32{r, g, b}
			}
			return px
		}
		before = at()
		a.nowPlaying = true
		a.modelChanged()
		tt.Frame()
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		tt.Advance(60 * time.Millisecond)
		tt.Frame()
		during = at()
		mid, _ := tt.Find("Queue")
		tt.Advance(time.Second)
		tt.Frame()
		rest, ok := tt.Find("Queue")
		if !ok {
			t.Fatal("now playing did not open")
		}
		return before, during, mid.Y - rest.Y
	}
	if before, during, _ := opening(true); before[0] != during[0] {
		t.Fatalf("growing, the top right changed at once: %v to %v", before[0], during[0])
	}
	before, during, below := opening(false)
	// 从底部滑入时，半途的侧栏下角已被纸面覆盖，颜色不再等于外壳。
	if during[1] == before[1] {
		t.Errorf("sliding, the bottom left stayed %v: not covered, or not yet moving", before[1])
	}
	if below < 100 {
		t.Errorf("sliding, the queue was only %v below its place", below)
	}
}

// 竖长窗口的歌词从标签下方开始，当前行在约三分之一处；此前跟随居中的封面下移，导致顶部空白和前文裁切。
func TestLyricsFillATallWindow(t *testing.T) {
	var lines []lyrics.Line
	for i := range 30 {
		at := time.Duration(i) * 5 * time.Second
		lines = append(lines, lyrics.Line{At: at, End: at + 5*time.Second, Text: fmt.Sprintf("第%02d句", i)})
	}
	for _, size := range [][2]int{{1200, 800}, {750, 1330}, {600, 1400}} {
		a := newTestApp()
		a.pl.Cue([]music.Track{song("1", "改变", "与非门")})
		a.pl.SetLyrics(lines)
		a.pl.Hold(77 * time.Second) // 第15句
		a.nowPlaying = true
		w, h := size[0], size[1]
		tt := newTester(t, a.view, float32(w), float32(h))
		settled(tt)
		settled(tt)
		tab, ok := tt.Find("Lyrics")
		if !ok {
			t.Fatal("no Lyrics tab")
		}
		lit, ok := tt.Find("第15句")
		if !ok {
			t.Fatalf("%dx%d: the line sung isn't shown", w, h)
		}
		cover, _ := tt.Find("Album Cover")
		// 封面占满列高时面板与其顶对齐，否则紧随标签栏。
		top := max(cover.Y, tab.Y+tab.H+8)
		if h > w {
			top = tab.Y + tab.H + 8
		}
		if want := top + (float32(h)-top)*0.3; lit.Y > want+60 {
			t.Errorf("%dx%d: the line sung is at %v, want about %v, a third of the way down the lyrics", w, h, lit.Y, want)
		}
	}
}

// 正在播放页顶部空白带拖动窗口，关闭按钮仍正常点击。
func TestNowPlayingTopBandDrag(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "宝船", "DOUDOU")})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := newTester(t, a.view, 1200, 800)
	settled(tt)
	for _, p := range []ui.Point{{X: 400, Y: 20}, {X: 600, Y: 20}, {X: 1000, Y: 20}} {
		before := tt.WindowDrags()
		if !tt.DragRegionAt(p) {
			t.Fatalf("now playing top band point %v did not drag window", p)
		}
		tt.Press(p, 0)
		tt.Release(p)
		if tt.WindowDrags() != before+1 {
			t.Fatalf("now playing drag at %v moved window %d times", p, tt.WindowDrags()-before)
		}
	}
	close, ok := tt.Find(T("Close"))
	if !ok {
		t.Fatalf("now playing close button missing: %q", tt.Texts())
	}
	if tt.DragRegionAt(close.Center()) {
		t.Fatal("now playing close button became a drag region")
	}
	if err := tt.Click(T("Close")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.nowPlaying {
		t.Fatal("now playing close button did not close")
	}
}
