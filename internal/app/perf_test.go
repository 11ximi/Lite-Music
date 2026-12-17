package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 完整歌单等待辅助权限时应保持空闲，不能用持续重绘的加载动画替代已经可见的歌曲。
func TestProgressivePlaylistIdleFrameBudget(t *testing.T) {
	a := newTestApp()
	a.playlists["list"] = &music.Playlist{ID: "list", Tracks: []music.Track{song("1", "第一首")}, PermissionsPending: true}
	a.loadingPl["list"] = true
	a.liked = map[string]bool{"1": false}
	a.route = route{page: pagePlaylist, src: a.id, id: "list"}
	builds := 0
	tt := newTester(t, func() { builds++; a.view() }, 880, 580)
	settled(tt)
	tt.Advance(2 * time.Second)
	before := builds
	for range 120 {
		tt.Advance(time.Second / 60)
	}
	if n := builds - before; n > 1 {
		t.Fatalf("等待权限的静态歌单在两秒内重建 %d 次", n)
	}
}

// 切页归还只在空闲堆足够多时发生，且两次之间有冷却：在页面间来回点击
// 不应反复让运行时归还内存，但浏览后真正停下时必须归还。
func TestTrimIdleCoolsDown(t *testing.T) {
	a := newTestApp()
	freed := make(chan struct{}, 1)
	a.trimFree = func() { freed <- struct{}{} }
	wait := func(want bool) {
		t.Helper()
		select {
		case <-freed:
			if !want {
				t.Error("gave the heap back when it should have waited")
			}
		case <-time.After(100 * time.Millisecond):
			if want {
				t.Error("idle after browsing, but the heap was never given back")
			}
		}
	}
	a.trimNow(trimHeap - 1)
	wait(false)
	a.trimNow(trimHeap)
	wait(true)
	a.trimNow(trimHeap)
	wait(false)
	a.trimmed = time.Now().Add(-trimEvery)
	a.trimNow(trimHeap)
	wait(true)
}

// 暂停的播放队列和新增管理按钮不应持续请求帧，包括延迟任务带来的重建。
func TestQueueIdleFrameBudget(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "一"), song("2", "二"), song("3", "三")})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneQueue
	builds := 0
	tt := newTester(t, func() { builds++; a.view() }, 1180, 780)
	settled(tt)
	tt.Advance(2 * time.Second)
	before := builds
	for range 120 {
		tt.Advance(time.Second / 60)
	}
	if n := builds - before; n > 1 {
		t.Fatalf("暂停队列空闲时在两秒内重建 %d 次", n)
	}
}

// 静态壁纸不应让空闲窗口持续重绘，包括延迟定时器触发的构建。
func TestWallpaperIdleFrameBudget(t *testing.T) {
	a := newTestApp()
	a.wallpaper.bmp = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 64, 32)))
	builds := 0
	tt := newTester(t, func() { builds++; a.view() }, 1180, 780)
	settled(tt)
	tt.Advance(2 * time.Second)
	before := builds
	tt.Advance(time.Second)
	if n := builds - before; n > 1 {
		t.Fatalf("静态壁纸空闲时重建 %d 次/秒", n)
	}
}

// 显示定位键的长列表在暂停后不持续请求帧，避免新增浮动控件带来空闲消耗。
func TestLocateIdleFrameBudget(t *testing.T) {
	a := newTestApp()
	r := locatePlaylist(a, a.library, "列表")
	a.open(r)
	a.pl.Cue(a.playlists[r.id].Tracks)
	a.pl.Jump(60)
	a.pl.Seek(12 * time.Second)
	builds := 0
	tt := newTester(t, func() { builds++; a.view() }, 1180, 780)
	settled(tt)
	tt.Advance(2 * time.Second)
	before := builds
	tt.Advance(time.Second)
	if n := builds - before; n > 1 {
		t.Fatalf("带定位键的暂停列表空闲时重建 %d 次/秒", n)
	}
}

// 暂停的逐字歌词和正在播放的无歌词窗口都应空闲；统计构建以覆盖 After 定时器，避免 FramePending 漏检。
func TestDesktopLyricsIdleFrameBudget(t *testing.T) {
	for _, playing := range []bool{false, true} {
		t.Run(fmt.Sprintf("playing=%t", playing), func(t *testing.T) {
			a := newTestApp()
			a.settings.DesktopLyricsMode = "karaoke"
			a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
			if playing {
				a.pl.Hold(0)
				a.pl.SetLyrics(nil)
			} else {
				lines := lyrics.Build("[00:00.00]第一句\n[00:10.00]第二句\n", "")
				lines[0].End = 10 * time.Second
				lines[0].Words = lyrics.SpreadWords(lines[0].Text, 0, lines[0].End)
				a.pl.SetLyrics(lines)
				a.pl.Seek(2 * time.Second)
			}
			builds := 0
			tt := newTester(t, func() { builds++; a.desktopLyricsView() }, desktopLyricsWidth, desktopLyricsHeight)
			settled(tt)
			tt.Advance(2 * time.Second)
			before := builds
			for range 300 {
				tt.Advance(time.Second / 60)
			}
			if n := builds - before; n > 1 {
				t.Fatalf("空闲桌面歌词在 5 秒内重建 %d 次", n)
			}
		})
	}
}

// playingApp 返回正在播放带歌词歌曲的应用、测试器和视图构建次数。
// 测试通过 pl.Seek 设置播放位置。
func playingApp(t *testing.T) (*app, *ui.Tester, *int) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	// 每 10 秒一行，前 5 秒唱完。
	var lrc string
	for i := range 12 {
		lrc += "[0" + string(rune('0'+i*10/60)) + ":" + string(rune('0'+i*10%60/10)) + "0.00]一二三四五六\n"
	}
	lines := lyrics.Build(lrc, "")
	for i := range lines {
		l := &lines[i]
		l.End = l.At + 5*time.Second
		l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(0)
	builds := 0
	tt := newTester(t, func() { builds++; a.view() }, 1200, 800)
	return a, tt, &builds
}

// framesAt 统计播放位置固定在 pos 时，一秒内视图请求的帧数（按 60 帧/秒推进）。
func framesAt(a *app, tt *ui.Tester, pos time.Duration) int {
	a.pl.Seek(pos)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FrameRequested() {
			asked++
			tt.Frame()
		}
	}
	return asked
}

// 正在播放只按内容变化请求帧。Tester 在稳定帧时执行定时器，
// 因此这里只统计一段时间内不变的部分；其余帧由 MYGO_FRAME_STATS 统计。
func TestNowPlayingFrameBudget(t *testing.T) {
	a, tt, _ := playingApp(t)
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("a page under the player: %d frames a second", n)
	}
	// 静止的墙只随歌词刷新，不应额外请求帧。
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.nowPlaying, a.npPane = true, paneLyrics
	lyricsFrames := framesAt(a, tt, 12*time.Second)
	a.npPane = paneWall
	if n := framesAt(a, tt, 12*time.Second); n > lyricsFrames+3 {
		t.Errorf("the wall, still: %d frames a second, the lyrics %d", n, lyricsFrames)
	}
	tt.SetPreferences(ui.Preferences{})
	a.npPane = paneStage
	a.settings.StageSparks = true
	for _, s := range stageStyles {
		a.settings.StageStyle = s.id
		if n := framesAt(a, tt, 18*time.Second); n > 12 {
			t.Errorf("the stage between lines, in %s: %d frames a second", s.label, n)
		}
	}
}

// 统计实际视图构建，包含 After 定时器触发的刷新。
func TestLyricsIdleBuildBudget(t *testing.T) {
	a, tt, builds := playingApp(t)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.nowPlaying, a.npPane = true, paneLyrics
	a.pl.Seek(18 * time.Second)
	tt.Frame()
	tt.Advance(2 * time.Second)
	before := *builds
	tt.Advance(time.Second)
	n := *builds - before
	t.Logf("歌词唱完后的视图构建：%d 次/秒", n)
	if n > 3 {
		t.Errorf("歌词空闲时仍频繁重建：%d 次/秒", n)
	}
}

// 音源首页在无播放时显示后不再请求帧。
func TestHomeFrameBudget(t *testing.T) {
	a := newTestApp()
	a.home = &music.Browse{Sections: []music.Section{
		{Title: "For You", Tracks: []music.Track{song("1", "一"), song("2", "二")}},
		{Title: "New Albums", Albums: []music.Album{{ID: "8", Name: "迷跡波"}}},
	}}
	tt := newTester(t, a.view, 1200, 800)
	tt.Advance(2 * time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Error("Home asks for frames while idle")
	}
}

// 下一首的封面淡入完成后，上一首的封面被释放，背景不再请求帧。
func TestBackdropFadeEnds(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.art.art[sized("a", 600)+"#backdrop"] = &artwork{tint: mygostyle.RGB(200, 40, 40)}
	a.art.art[sized("b", 600)+"#backdrop"] = &artwork{tint: mygostyle.RGB(40, 40, 200)}
	q := a.pl.Queue()
	q[1].Album.ImageURL, q[2].Album.ImageURL = "a", "b"
	a.modelChanged()
	tt.Frame()
	a.pl.Next()
	a.playChanged()
	a.modelChanged()
	tt.Frame()
	if a.backdropCache.before == nil {
		t.Fatal("the backdrop changed songs without fading")
	}
	tt.Advance(backdropFade + 100*time.Millisecond)
	tt.Frame()
	if a.backdropCache.before != nil {
		t.Error("the last song's backdrop still fades after the fade")
	}
}

// 暂停的复古播放器不再请求帧。
func TestRetroPlayerPausedFrameBudget(t *testing.T) {
	for _, style := range playerStyles[1:] {
		a := newTestApp()
		a.settings.PlayerStyle = style.id
		a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
		a.pl.Seek(12 * time.Second) // 已选入队列，未播放
		a.nowPlaying, a.npPane = true, paneQueue
		tt := newTester(t, a.view, 1200, 800)
		settled(tt)
		tt.Advance(2 * time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Errorf("%s paused: asks for frames", style.id)
		}
	}
}
