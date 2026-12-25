package app

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

// wallApp 创建 n 首歌的选歌页，并播放第 at 首。
func wallApp(t *testing.T, n, at int) (*app, *ui.Tester) {
	return wallAppSized(t, n, at, 1200, 800, 1)
}

func wallAppSized(t *testing.T, n, at, w, h int, scale float32) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	var tracks []music.Track
	for i := range n {
		tracks = append(tracks, song(fmt.Sprint(i+1), fmt.Sprintf("歌%03d", i)))
	}
	a.pl.Cue(tracks)
	if at > 0 {
		a.pl.Jump(at)
	}
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneWall
	tt := newTester(t, a.view, float32(w), float32(h))
	if scale != 1 {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
	}
	settled(tt)
	return a, tt
}

// find 查找选歌卡片/列表行的位置，未构建时使测试失败。
func find(t *testing.T, tt *ui.Tester, s string) ui.Rect {
	t.Helper()
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleListItem && n.Name == s && n.Bounds.W > 0 && n.Bounds.H > 0 {
			return n.Bounds
		}
	}
	t.Fatalf("no selectable item %q in %q", s, tt.Texts())
	return ui.Rect{}
}

// 点击卡片播放对应歌曲，键盘方向键选择后回车也可播放。
func TestWallPlaysTheCoverClicked(t *testing.T) {
	a, tt := wallApp(t, 30, 0)
	r := find(t, tt, "歌003")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settled(tt)
	if got := a.pl.Current().Name; got != "歌003" {
		t.Fatalf("clicking the card played %q, want 歌003", got)
	}
	if err := tt.Click("歌005"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if got := a.pl.Current().Name; got != "歌005" {
		t.Errorf("playing %s, want 歌005", got)
	}
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if got := a.pl.Current().Name; got != "歌006" {
		t.Errorf("Right+Enter played %q, want 歌006", got)
	}
}

// 播放期间卡片保持静止，不随时间摇摆。
func TestWallKeepsTilesStill(t *testing.T) {
	a, tt := wallApp(t, 30, 0)
	a.pl.Hold(0) // 播放中
	a.playChanged()
	r := find(t, tt, "歌005")
	for range 5 {
		tt.Advance(time.Second)
		tt.Frame()
		if moved := find(t, tt, "歌005"); moved != r {
			t.Fatalf("card moved while playing from %v to %v", r, moved)
		}
	}
}

// 长队列使用虚拟网格，打开时定位当前曲目，切歌后自动滚到新曲目附近。
func TestWallShowsTheSongPlaying(t *testing.T) {
	a, tt := wallApp(t, 300, 250)
	if r := find(t, tt, "歌250"); r.X < 0 || r.Y < 0 || r.X+r.W > 1200 || r.Y+r.H > 800 {
		t.Fatalf("the second page opened away from the playing song: %+v", r)
	}
	a.pl.Jump(20)
	a.playChanged()
	a.modelChanged()
	settled(tt)
	if r := find(t, tt, "歌020"); r.X < 0 || r.Y < 0 || r.X+r.W > 1200 || r.Y+r.H > 800 {
		t.Fatalf("the grid stayed away from the song played next: %+v", r)
	}
	built := 0
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleListItem {
			built++
		}
	}
	if built > 80 {
		t.Errorf("grid built %d cards for 300 songs", built)
	}
}

// 网格支持滚轮垂直浏览，长队列不再依赖二维拖拽。
func TestWallScrollsVertically(t *testing.T) {
	_, tt := wallApp(t, 300, 0)
	r := find(t, tt, "歌010")
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 140)
	settled(tt)
	moved := find(t, tt, "歌010")
	if moved.Y > r.Y-110 || moved.Y < r.Y-170 {
		t.Fatalf("scrolling 140 moved the card from %v to %v", r, moved)
	}
}

// 小窗与大字号改用紧凑列表：可读的两行文字、竖直滚动、点击与回车播放保持不变。
func TestWallCompactList(t *testing.T) {
	for _, tc := range []struct {
		name  string
		w, h  int
		scale float32
	}{
		{"640x420-100", 640, 420, 1},
		{"640x420-200", 640, 420, 2},
		{"1180x780-200", 1180, 780, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := wallAppSized(t, 30, 0, tc.w, tc.h, tc.scale)
			r := find(t, tt, "歌002")
			if r.X < 0 || r.X+r.W > float32(tc.w)+0.5 || r.Y < 0 || r.Y+r.H > float32(tc.h)+0.5 {
				t.Fatalf("list row outside window: %+v", r)
			}
			if r.W < float32(tc.w)*0.6 {
				t.Errorf("compact row is %v wide in a %d window", r.W, tc.w)
			}
			tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			settled(tt)
			if got := a.pl.Current().Name; got != "歌002" {
				t.Fatalf("clicking compact row played %q", got)
			}
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
			settled(tt)
			if got := a.pl.Current().Name; got != "歌003" {
				t.Errorf("Down+Enter played %q, want 歌003", got)
			}
		})
	}
}

// 网格按宽度完整分列，卡片不会在半列处被裁切，也不产生横向溢出。
func TestWallGridFitsColumns(t *testing.T) {
	for _, tc := range []struct {
		w     float32
		scale float32
	}{
		{1132, 1}, {848, 1}, {848, 1.25}, {640, 1}, {1132, 1.5},
	} {
		m := wallGridFor(tc.w, tc.scale)
		inner := tc.w - 2*wallGridPadX
		right := float32(wallGridPadX) + float32(m.cols)*m.cellW + float32(m.cols-1)*wallGridGap
		if m.cols < 1 || m.cellW < m.minW-0.01 {
			t.Errorf("w=%v scale=%v: %d cols of %v < min %v", tc.w, tc.scale, m.cols, m.cellW, m.minW)
		}
		if right > tc.w+0.01 {
			t.Errorf("w=%v scale=%v: %d cols end at %v", tc.w, tc.scale, m.cols, right)
		}
		if expect := (inner + wallGridGap) / (m.minW + wallGridGap); float32(m.cols) > expect+0.01 {
			t.Errorf("w=%v scale=%v: %d cols exceed fit %.2f", tc.w, tc.scale, m.cols, expect)
		}
		frame := m.cellW - 2*wallCardPad
		if want := 2*wallCardPad + frame + wallLabelGap + m.titleH + wallLineGap + m.artistH; m.cellH != want {
			t.Errorf("w=%v scale=%v: cell height %v, want %v", tc.w, tc.scale, m.cellH, want)
		}
	}
	if m := wallGridFor(1132, 1); m.cols != 7 {
		t.Errorf("1180 window grid = %d columns, want 7", m.cols)
	}
	if m := wallGridFor(848, 1); m.cols != 5 {
		t.Errorf("880 window grid = %d columns, want 5", m.cols)
	}
}

// 队列替换后旧的选歌卡片不会残留。
func TestWallRebuildsAfterQueueReplaced(t *testing.T) {
	a, tt := wallApp(t, 12, 0)
	next := make([]music.Track, 12)
	for i := range next {
		next[i] = song(fmt.Sprintf("new-%02d", i), fmt.Sprintf("新歌%02d", i))
		next[i].Source = "fake"
	}
	a.pl.Cue(next)
	a.playChanged()
	a.modelChanged()
	settled(tt)
	if _, ok := tt.Find("新歌00"); !ok {
		t.Fatalf("wall did not rebuild new tracks: %q", tt.Texts())
	}
	if _, ok := tt.Find("歌000"); ok {
		t.Fatalf("wall kept old track card: %q", tt.Texts())
	}
}

// 不可播歌曲仍显示原因，点击不会改变当前曲目。
func TestWallUnavailableCard(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{
		song("1", "可播放"),
		song("2", "不可播放"),
	}
	tracks[1].Unavailable = true
	a.pl.Cue(tracks)
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneWall
	tt := newTester(t, a.view, 880, 580)
	settled(tt)
	if !tt.HasText(T("This song isn't available")) {
		t.Fatalf("unavailable reason missing: %q", tt.Texts())
	}
	r := find(t, tt, "不可播放")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settled(tt)
	if got := a.pl.Current().Name; got != "可播放" {
		t.Errorf("clicking unavailable card played %q", got)
	}
}

// 设置 MM_FRAMES 后，保存长队列和短队列的选歌页。
func TestWallFrames(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	colors := []style.Color{style.RGB(220, 120, 160), style.RGB(90, 140, 220), style.RGB(240, 200, 110), style.RGB(120, 200, 170), style.RGB(170, 120, 230)}
	for _, n := range []int{300, 7} {
		a, tt := wallApp(t, n, min(n-1, 40))
		for i := range a.pl.Queue() {
			url := fmt.Sprintf("art%d", i)
			a.pl.Queue()[i].Album.ImageURL = url
			a.art.art[sized(url, 240)] = &artwork{bmp: solidBitmap(colors[i%len(colors)]), tint: colors[i%len(colors)]}
		}
		a.modelChanged()
		settled(tt)
		saveFrame(t, dir, fmt.Sprintf("wall-%d.png", n), tt.Image())
		tt.Scroll(ui.Point{X: 600, Y: 400}, 0, 180)
		tt.Frame()
		saveFrame(t, dir, fmt.Sprintf("wall-%d-scrolled.png", n), tt.Image())
	}
}

// solidBitmap 创建底部较亮的纯色封面。
func solidBitmap(col style.Color) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		c := col.Mix(style.RGB(255, 255, 255), float32(y)/64)
		for x := range 32 {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
		}
	}
	return ui.NewBitmap(img)
}
