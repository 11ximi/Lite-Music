package app

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// wallApp 创建 n 首歌的封面墙，并播放第 at 首。
func wallApp(t *testing.T, n, at int) (*app, *ui.Tester) {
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
	tt := newTester(t, a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

// find 查找指定歌曲封面的位置，未构建时使测试失败。标题栏也显示当前歌名，
// 因此按 112 DIP 方形封面筛选出墙面卡片。
func find(t *testing.T, tt *ui.Tester, s string) ui.Rect {
	t.Helper()
	for _, n := range tt.AccessAll() {
		if n.Name == s && n.Bounds.W > wallTile-2 && n.Bounds.W < wallTile+2 && n.Bounds.H > wallTile-2 && n.Bounds.H < wallTile+2 {
			return n.Bounds
		}
	}
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no cover of %s", s)
	}
	return r
}

// 点击封面播放歌曲，从封面开始拖动则只移动墙面。
func TestWallPlaysTheCoverClicked(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	r := find(t, tt, "歌003")
	drag(tt, r, -300, 200*time.Millisecond)
	if got := a.pl.Current().Name; got != "歌000" {
		t.Fatalf("a drag played %s", got)
	}
	if moved := find(t, tt, "歌003"); moved.X > r.X-280 || moved.X < r.X-320 {
		t.Fatalf("dragged by 300, the cover went from %v to %v", r.X, moved.X)
	}
	if err := tt.Click("歌005"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌005" {
		t.Errorf("playing %s, want 歌005", got)
	}
}

// 播放期间墙面卡片保持静止，点击命中与静止位置一致，不会随时间摇摆。
func TestWallKeepsTilesStill(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	a.pl.Hold(0) // 播放中
	a.playChanged()
	r := find(t, tt, "歌005")
	for range 5 {
		tt.Advance(time.Second)
		tt.Frame()
		if moved := find(t, tt, "歌005"); moved != r {
			t.Fatalf("tile moved while playing from %v to %v", r, moved)
		}
	}
	tt.ClickAt(ui.Point{X: r.X + 4, Y: r.Y + r.H/2})
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌005" {
		t.Fatalf("clicked at its edge, played %s", got)
	}
}

// 甩动后继续惯性滑行，到边缘停止而不越界。
func TestWallGlidesAndStops(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	ws := &a.wallState
	from := ws.shown.X
	r := find(t, tt, "歌003")
	drag(tt, r, -240, 0)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if ws.shown.X > from-480 {
		t.Errorf("thrown 240 DIPs, the wall went from %v to %v", from, ws.shown.X)
	}
	// 反向大力甩动后停在首列可见的位置。
	drag(tt, r, 3000, 0)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if first := find(t, tt, "歌000"); first.X < 0 || first.X > 100 {
		t.Errorf("the first column stopped at %v", first.X)
	}
}

// 触控板双指滚动立即带动墙面。
func TestWallFollowsTheTrackpad(t *testing.T) {
	_, tt := wallApp(t, 300, 0)
	r := find(t, tt, "歌003")
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 180, 60)
	tt.Frame()
	moved := find(t, tt, "歌003")
	if dx, dy := moved.X-r.X, moved.Y-r.Y; dx > -170 || dx < -190 || dy > -50 || dy < -70 {
		t.Errorf("scrolled by (180, 60), the cover moved by (%v, %v)", dx, dy)
	}
}

// 打开封面墙时定位当前歌曲，切歌到视口外歌曲时自动滚动过去。
func TestWallShowsTheSongPlaying(t *testing.T) {
	a, tt := wallApp(t, 300, 250)
	in := func(s string) bool {
		r, ok := tt.Find(s)
		return ok && r.X >= 0 && r.X+r.W <= 1200 && r.Y >= 0 && r.Y+r.H <= 800
	}
	if !in("歌250") {
		t.Fatal("the wall opened away from the song playing")
	}
	a.pl.Jump(20)
	a.playChanged()
	a.modelChanged()
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !in("歌020") {
		t.Error("the wall stayed away from the song played next")
	}
}

// 设置 MM_FRAMES 后，保存长队列和短队列的封面墙。
func TestWallFrames(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, n := range []int{300, 7} {
		a, tt := wallApp(t, n, min(n-1, 40))
		colors := []style.Color{style.RGB(220, 120, 160), style.RGB(90, 140, 220), style.RGB(240, 200, 110), style.RGB(120, 200, 170), style.RGB(170, 120, 230)}
		for i := range a.pl.Queue() {
			url := fmt.Sprintf("art%d", i)
			a.pl.Queue()[i].Album.ImageURL = url
			a.art.art[sized(url, 240)] = &artwork{bmp: solidBitmap(colors[i%len(colors)]), tint: colors[i%len(colors)]}
		}
		tt.Advance(time.Second)
		tt.Frame()
		saveFrame(t, dir, fmt.Sprintf("wall-%d.png", n), tt.Image())
		// 向上滚动一半进入磨砂区域。
		tt.Scroll(ui.Point{X: 600, Y: 600}, 0, 70)
		tt.Frame()
		saveFrame(t, dir, fmt.Sprintf("wall-%d-up.png", n), tt.Image())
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
