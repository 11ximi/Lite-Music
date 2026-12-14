package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// queueFrame 用给定尺寸、主题和队列状态构建播放页并保存一张截图。
func queueFrame(t *testing.T, dir, name string, w, h int, dark bool, edit func(*app)) {
	t.Helper()
	a := newTestApp()
	tracks := framesTracks(a)
	a.pl.Cue(tracks)
	a.pl.Hold(10 * time.Second)
	a.pl.SetLyrics(nil)
	if edit != nil {
		edit(a)
	}
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTesterWith(a.view, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	settled(tt)
	saveFrame(t, dir, name, tt.Image())
}

// 设置 MM_FRAMES 后保存播放队列在浅深主题、最小视口、混合音源和电台下的画面，供产品验收。
func TestQueueFrames(t *testing.T) {
	dir := framesDir(t)

	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		queueFrame(t, dir, "queue-1180x780-"+theme+".png", 1180, 780, dark, nil)
		queueFrame(t, dir, "queue-min-long-880x580-"+theme+".png", 880, 580, dark, func(a *app) {
			tracks := a.pl.Queue()
			for i := range tracks {
				tracks[i].Name = "这是一首名字非常非常长的歌曲，用来检查最小窗口下是否截断或重叠"
				tracks[i].Artists = []music.Artist{{ID: "1", Name: "名字同样很长的歌手与另一位合作者"}}
			}
		})
	}

	// 滚动到当前曲目之外，确认行内容与时长完整可辨。
	a := newTestApp()
	base := framesTracks(a)
	var many []music.Track
	for i := range 24 {
		tr := base[i%len(base)]
		tr.ID, tr.Name = fmt.Sprint(i), fmt.Sprintf("%s %d", tr.Name, i/len(base)+1)
		many = append(many, tr)
	}
	a.pl.Cue(many)
	a.pl.Hold(10 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	tt.Scroll(ui.Point{X: 900, Y: 400}, 0, 10000)
	tt.MoveTo(ui.Point{X: 50, Y: 50})
	settled(tt)
	saveFrame(t, dir, "queue-scrolled-1180x780.png", tt.Image())

	// 菜单由系统原生弹出，不进入测试器截图；菜单项由 queue_test.go 的交互测试覆盖。

	// 混合音源中的同名歌曲用来源标签区分。
	a = newTestApp()
	other := newFakeSource("other")
	other.info.Name = "Online Music"
	addFake(a, other)
	tracks := framesTracks(a)
	tracks[2].Source, tracks[2].Name = "other", "Northern Lights"
	tracks[5].Source, tracks[5].Name = "other", "Slow Tide"
	a.pl.Cue(tracks)
	a.pl.Hold(10 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	tt = ui.NewTester(a.view, 1180, 780)
	settled(tt)
	saveFrame(t, dir, "queue-mixed-1180x780.png", tt.Image())

	// 仅剩当前曲目时不显示清空入口。
	queueFrame(t, dir, "queue-only-current-880x580.png", 880, 580, false, func(a *app) {
		a.pl.Cue(a.pl.Queue()[:1])
	})

	// 电台名称采用真实编码，在最小窗口也能辨认并离开。
	for _, size := range [][2]int{{1180, 780}, {880, 580}} {
		queueFrame(t, dir, fmt.Sprintf("queue-radio-%dx%d.png", size[0], size[1]), size[0], size[1], false, func(a *app) {
			a.pl.AttachRadio(radioName("fake", &music.Station{ID: "night", Name: "深夜电台"}), func(func([]music.Track)) {})
		})
	}

	// 清空待播后只保留当前曲目。
	queueFrame(t, dir, "queue-cleared-1180x780.png", 1180, 780, false, func(a *app) {
		a.pl.ClearUpcoming()
	})

	// 中文最小窗口混合音源，显示同名歌曲、完整来源和长内容提示。
	oldLanguage := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(oldLanguage)
	a = newTestApp()
	a.library.id = "netease"
	fake(a).info.ID, fake(a).info.Name = "netease", "NetEase Cloud Music"
	qq := newFakeSource("qqmusic")
	qq.info.Name = "QQ Music"
	addFake(a, qq)
	tracks = framesTracks(a)
	for i := range tracks {
		tracks[i].Source = "netease"
		if i%2 == 1 {
			tracks[i].Source = "qqmusic"
		}
		tracks[i].Name = "这是一首很长的同名歌曲，来自不同音源，用来检验完整内容提示"
		tracks[i].Artists = []music.Artist{{Name: "名字很长的歌手与另一位合作者"}}
	}
	a.pl.Cue(tracks)
	a.pl.Hold(10 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	tt = ui.NewTester(a.view, 880, 580)
	tt.MoveTo(ui.Point{X: 50, Y: 50})
	settled(tt)
	saveFrame(t, dir, "queue-mixed-zh-880x580.png", tt.Image())
	// 悬停行上的长歌名，提示应在窗口内完整换行。
	r, ok := tt.Find(Tf("Queue Actions: %s", tracks[0].Name))
	if !ok {
		t.Fatal("current row not found")
	}
	tt.MoveTo(ui.Point{X: r.X - 300, Y: r.Y + r.H/2})
	settled(tt)
	saveFrame(t, dir, "queue-long-tooltip-zh-880x580.png", tt.Image())
	// 来源标签也有完整提示。
	r, ok = tt.Find("QQ音乐")
	if !ok {
		t.Fatal("source label not found")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settled(tt)
	saveFrame(t, dir, "queue-source-tooltip-zh-880x580.png", tt.Image())
}
