package app

import (
	"fmt"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/lyrics"
	"github.com/11ximi/lite-music/internal/music"
	"github.com/11ximi/lite-music/internal/speech"
)

// arcNPFrame 创建指定窗口/主题/文字缩放的测试器并保存截图，可在稳定后调整焦点或指针。
func arcNPFrame(t *testing.T, dir, name string, a *app, w, h int, dark bool, scale float32, after func(*ui.Tester)) {
	t.Helper()
	tt := newTesterWith(t, a.view, float32(w), float32(h), ui.TesterOptions{Dark: dark})
	if scale != 1 {
		tt.SetPreferences(ui.Preferences{TextScale: scale})
	}
	settled(tt)
	if after != nil {
		after(tt)
		settled(tt)
	}
	saveFrame(t, dir, name+".png", tt.Image())
}

func arcNPTheme(dark bool) string {
	if dark {
		return "dark"
	}
	return "light"
}

// arcNPWallpaper 给播放页加入自定义壁纸，用于检查壁纸层在各面板中的可见度与文字对比。
func arcNPWallpaper(a *app, bright bool) *app {
	if bright {
		a.wallpaper.bmp = ui.NewBitmap(coverImage(mygostyle.RGB(248, 236, 214), mygostyle.RGB(214, 196, 170)))
		a.wallpaper.tint, a.wallpaper.hasTint = mygostyle.RGB(234, 220, 198), true
	} else {
		a.wallpaper.bmp = ui.NewBitmap(coverImage(mygostyle.RGB(18, 44, 92), mygostyle.RGB(214, 118, 86)))
		a.wallpaper.tint, a.wallpaper.hasTint = mygostyle.RGB(72, 88, 124), true
	}
	a.settings.Wallpaper = "preview.jpg"
	return a
}

func arcNPBase() *app {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	a.pl.Cue(framesTracks(a))
	a.pl.Hold(10 * time.Second)
	a.pl.SetLyrics(lyrics.Build(
		"[00:04.00]The sky goes green at the edges\n[00:09.00]And everyone stops to look\n[00:14.00]Nobody says a word\n[00:19.00]Nobody needs to\n[00:24.00]We stand out on the ice\n[00:29.00]Until the light goes home",
		"[00:09.00]所有的人都停下来看\n[00:14.00]没有人说一句话"))
	a.nowPlaying, a.npPane = true, paneLyrics
	return a
}

func arcNPNoCover() *app {
	a := arcNPBase()
	for i := range a.pl.Queue() {
		a.pl.Queue()[i].Album.ImageURL = ""
	}
	return a
}

func arcNPRadio() *app {
	a := arcNPBase()
	a.pl.AttachRadio(radioName("fake", &music.Station{ID: "night", Name: "Night Harbor Radio"}), func(func([]music.Track)) {})
	a.pl.Hold(10 * time.Second)
	a.npPane = paneQueue
	return a
}

func arcNPQueue(mixed bool, unavailable bool) *app {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	if mixed {
		qq := newFakeSource("qqmusic")
		qq.info.Name = "QQ Music"
		addFake(a, qq)
	}
	tracks := framesTracks(a)
	for i := range tracks {
		if mixed {
			tracks[i].Source = "fake"
			if i%2 == 1 {
				tracks[i].Source = "qqmusic"
			}
		}
	}
	if unavailable {
		tracks[1].Unavailable = true
		tracks[1].Name = "A very long unavailable song title that needs a tooltip"
		tracks[1].Artists = []music.Artist{{ID: "1", Name: "A long artist name and collaborator"}}
	}
	a.pl.Cue(tracks)
	a.pl.Hold(10 * time.Second)
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneQueue
	return a
}

func arcNPComments(kind string) *app {
	a := arcNPBase()
	tr := a.pl.Current()
	a.npPane = paneComments
	cs := &a.comments
	cs.track, cs.lib, cs.id = tr.Source+"\x00"+tr.ID, a.trackLib(tr), tr.ID
	switch kind {
	case "list":
		cs.loaded, cs.total, cs.more = true, 128, true
		cs.list = []music.Comment{
			{ID: "1", Author: "Alex", Text: "This sounds even better on a quiet evening. The last verse stays with you.", Likes: 128, Liked: true, Time: time.Now().Add(-time.Hour).UnixMilli()},
			{ID: "2", Author: "林间听众", Text: "第二次听才发现背景里的和声，和主旋律叠在一起很舒服。", Likes: 32, Time: time.Now().Add(-3 * time.Hour).UnixMilli()},
			{ID: "3", Author: "Northbound", Text: "A long comment that keeps going so the row and wrapping can be checked at the narrow viewport without clipping any of the text.", Likes: 7, Time: time.Now().Add(-5 * time.Hour).UnixMilli()},
		}
	case "empty":
		cs.loaded, cs.total = true, 0
	case "error":
		cs.err = "Couldn't load the comments: offline"
	case "page-error":
		cs.loaded, cs.total, cs.more = true, 128, true
		cs.err = "Couldn't load the comments: offline"
		cs.list = []music.Comment{{ID: "1", Author: "Alex", Text: "This sounds even better on a quiet evening. The last verse stays with you.", Likes: 128, Time: time.Now().Add(-time.Hour).UnixMilli()}}
	}
	return a
}

func arcNPShow() *app {
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	giveCover(a, "cover:show", coverImage(mygostyle.RGB(60, 110, 170), mygostyle.RGB(200, 130, 160)))
	tr := music.Track{
		ID: "ep12", Source: "fake", Name: "第 12 期：夜里的一段长谈", ShowID: "42",
		Artists:  []music.Artist{{ID: "9", Name: "Northbound Studio"}},
		Album:    music.Album{ID: "42", Name: "Night Harbor", ImageURL: "cover:show"},
		Duration: 1800000, Description: "本期节目从夜班渡轮说起，聊到城市边缘的声音、旧磁带里的海浪，以及深夜里仍然亮着灯的唱片店。",
	}
	a.pl.Cue([]music.Track{tr})
	a.pl.Hold(20 * time.Second)
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneShow
	return a
}

func arcNPCaptions(kind string, installed bool) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Captions = true
	tr := music.Track{
		ID: "7", Source: "fake", Name: "第 12 期：夜里的一段长谈", ShowID: "42",
		Artists:  []music.Artist{{Name: "Northbound Studio"}},
		Album:    music.Album{ID: "42", Name: "Night Harbor"},
		Duration: 600000, Description: "本期节目从夜班渡轮说起。",
	}
	a.pl.Cue([]music.Track{tr})
	a.pl.Hold(18 * time.Second)
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	a.captions.model = modelState{checked: true, installed: installed}
	switch kind {
	case "model":
		a.npPane = paneCaptions
	case "note":
		a.settings.Captions = false
		a.npPane = paneCaptions
	case "lines":
		segs := []speech.Segment{
			{Start: 12 * time.Second, End: 16 * time.Second, Text: "有些话题是绕不开的。"},
			{Start: 17 * time.Second, End: 20 * time.Second, Text: "比如说，我的婚姻结束了。"},
		}
		a.captions.program = testEpisode
		a.captions.tr = &transcript{Model: "qwen", Segments: segs, Spans: []span{{0, 20 * time.Second}}}
		a.captions.lines = speech.Lines(segs)
		a.npPane = paneCaptions
	case "failed":
		a.captions.program = testEpisode
		a.captions.failed = testEpisode
		a.npPane = paneCaptions
	}
	return a
}

func arcNPStage(styleID string, sparks bool, playing bool) *app {
	a := newTestApp()
	a.settings.StageStyle = styleID
	a.settings.StageSparks = sparks
	a.pl.Cue([]music.Track{song("7", "海屿你", "马也_Crabbit")})
	a.pl.SetLyrics(lyrics.FromSource(&music.Lyrics{Lines: []music.LyricLine{
		{Start: 13010, End: 17790, Translation: "I never show weakness first", Words: []music.LyricWord{
			{Start: 13010, End: 13670, Text: "从"}, {Start: 13670, End: 14340, Text: "不 "},
			{Start: 14370, End: 14850, Text: "主"}, {Start: 14850, End: 15460, Text: "动 "},
			{Start: 15490, End: 15820, Text: "示"}, {Start: 15820, End: 16890, Text: "弱"},
		}},
		{Start: 17790, End: 19560, Text: "我们的过去", Translation: "Our past"},
	}}))
	if playing {
		a.pl.Hold(14600 * time.Millisecond)
	} else {
		a.pl.Seek(14600 * time.Millisecond)
	}
	a.nowPlaying, a.npPane = true, paneStage
	return a
}

func arcNPWall(n, at int, playing bool) *app {
	a := newTestApp()
	base := framesTracks(a)
	tracks := make([]music.Track, n)
	for i := range tracks {
		tr := base[i%len(base)]
		tr.ID = fmt.Sprint(i + 1)
		tr.Name = fmt.Sprintf("Night Harbor %03d", i)
		tracks[i] = tr
	}
	a.pl.Cue(tracks)
	if at > 0 {
		a.pl.Jump(at)
	}
	a.pl.SetLyrics(lyrics.Build("[00:00.00]The harbor lights are fading\n[00:20.00]We row toward the morning", ""))
	if playing {
		a.pl.Hold(8 * time.Second)
	} else {
		a.pl.Seek(8 * time.Second)
	}
	a.nowPlaying, a.npPane = true, paneWall
	return a
}

// TestArcNowPlayingFrames exports the playback-page matrix for visual review.
// MM_FRAMES selects the output directory; without it the test is skipped.
func TestArcNowPlayingFrames(t *testing.T) {
	dir := framesDir(t)
	// Matrix: two regular windows, both themes, 100/125/150/200% text scale.
	for _, size := range [][2]int{{880, 580}, {1180, 780}} {
		for _, dark := range []bool{false, true} {
			for _, scale := range []float32{1, 1.25, 1.5, 2} {
				a := arcNPBase()
				name := fmt.Sprintf("np-matrix-%dx%d-%s-%d", size[0], size[1], arcNPTheme(dark), int(scale*100+0.5))
				arcNPFrame(t, dir, name, a, size[0], size[1], dark, scale, nil)
			}
		}
	}

	// States: no cover, radio, buffering, error, 640x420 single column.
	for _, dark := range []bool{false, true} {
		arcNPFrame(t, dir, fmt.Sprintf("np-nocover-880x580-%s", arcNPTheme(dark)), arcNPNoCover(), 880, 580, dark, 1, nil)
		arcNPFrame(t, dir, fmt.Sprintf("np-radio-880x580-%s", arcNPTheme(dark)), arcNPRadio(), 880, 580, dark, 1, nil)
		arcNPFrame(t, dir, fmt.Sprintf("np-single-640x420-%s-100", arcNPTheme(dark)), arcNPBase(), 640, 420, dark, 1, nil)
		arcNPFrame(t, dir, fmt.Sprintf("np-single-640x420-%s-200", arcNPTheme(dark)), arcNPBase(), 640, 420, dark, 2, nil)
	}
	for _, state := range []string{"buffer", "error"} {
		a := arcNPBase()
		if state == "buffer" {
			a.pl.Buffer()
		} else {
			a.pl.Fail("Couldn't play this song: offline")
		}
		arcNPFrame(t, dir, "np-"+state+"-1180x780-light", a, 1180, 780, false, 1, nil)
	}

	// Queues: themes, narrow 200%, mixed sources, unavailable row, long lists.
	for _, dark := range []bool{false, true} {
		for _, size := range [][2]int{{880, 580}, {1180, 780}} {
			arcNPFrame(t, dir, fmt.Sprintf("np-queue-%dx%d-%s", size[0], size[1], arcNPTheme(dark)), arcNPQueue(false, false), size[0], size[1], dark, 1, nil)
		}
		arcNPFrame(t, dir, fmt.Sprintf("np-queue-mixed-1180x780-%s", arcNPTheme(dark)), arcNPQueue(true, false), 1180, 780, dark, 1, nil)
		arcNPFrame(t, dir, fmt.Sprintf("np-queue-unavailable-880x580-%s", arcNPTheme(dark)), arcNPQueue(false, true), 880, 580, dark, 1, nil)
	}
	arcNPFrame(t, dir, "np-queue-880x580-light-200", arcNPQueue(true, false), 880, 580, false, 2, nil)
	arcNPFrame(t, dir, "np-queue-640x420-light-200", arcNPQueue(true, false), 640, 420, false, 2, nil)
	arcNPFrame(t, dir, "np-queue-640x420-dark-200", arcNPQueue(true, false), 640, 420, true, 2, nil)
	{
		a := arcNPQueue(true, false)
		arcNPFrame(t, dir, "np-queue-800x580-light", a, 800, 580, false, 1, nil)
	}

	// Lyrics: no lyrics, translated, focused line, and current line at 200%.
	arcNPFrame(t, dir, "np-lyrics-empty-1180x780-light", func() *app {
		a := arcNPBase()
		a.pl.SetLyrics([]lyrics.Line{})
		return a
	}(), 1180, 780, false, 1, nil)
	arcNPFrame(t, dir, "np-lyrics-focus-1180x780-dark", arcNPBase(), 1180, 780, true, 1, func(tt *ui.Tester) {
		if err := tt.Focus("And everyone stops to look"); err != nil {
			t.Fatal(err)
		}
	})
	arcNPFrame(t, dir, "np-lyrics-880x580-light-200", arcNPBase(), 880, 580, false, 2, nil)

	// Comments: list, empty, inline error with Retry focus.
	for _, dark := range []bool{false, true} {
		arcNPFrame(t, dir, fmt.Sprintf("np-comments-list-1180x780-%s", arcNPTheme(dark)), arcNPComments("list"), 1180, 780, dark, 1, nil)
	}
	arcNPFrame(t, dir, "np-comments-empty-880x580-light", arcNPComments("empty"), 880, 580, false, 1, nil)
	arcNPFrame(t, dir, "np-comments-error-1180x780-light", arcNPComments("error"), 1180, 780, false, 1, func(tt *ui.Tester) {
		if err := tt.Focus("Retry"); err != nil {
			t.Fatal(err)
		}
	})
	arcNPFrame(t, dir, "np-comments-page-error-880x580-light", arcNPComments("page-error"), 880, 580, false, 1, func(tt *ui.Tester) {
		tt.Scroll(ui.Point{X: 600, Y: 400}, 0, 2000)
	})

	// Custom wallpaper: lyrics, short wall queue and comments keep the library
	// wallpaper visible in both themes, plus a bright wallpaper with light tone.
	for _, dark := range []bool{false, true} {
		name := arcNPTheme(dark)
		arcNPFrame(t, dir, "np-wallpaper-lyrics-1180x780-"+name, arcNPWallpaper(arcNPBase(), false), 1180, 780, dark, 1, nil)
		arcNPFrame(t, dir, "np-wallpaper-lyrics-880x580-"+name, arcNPWallpaper(arcNPBase(), false), 880, 580, dark, 1, nil)
		arcNPFrame(t, dir, "np-wallpaper-wall-1180x780-"+name, arcNPWallpaper(arcNPWall(30, 0, false), false), 1180, 780, dark, 1, nil)
		arcNPFrame(t, dir, "np-wallpaper-comments-1180x780-"+name, arcNPWallpaper(arcNPComments("list"), false), 1180, 780, dark, 1, nil)
	}
	arcNPFrame(t, dir, "np-wallpaper-lyrics-1180x780-light-tone", arcNPWallpaper(arcNPBase(), true), 1180, 780, false, 1, nil)
	arcNPFrame(t, dir, "np-wallpaper-wall-1180x780-light-tone", arcNPWallpaper(arcNPWall(30, 0, false), true), 1180, 780, false, 1, nil)

	// Podcast show, captions note/model/lines/failed.
	for _, dark := range []bool{false, true} {
		arcNPFrame(t, dir, fmt.Sprintf("np-show-1180x780-%s", arcNPTheme(dark)), arcNPShow(), 1180, 780, dark, 1, nil)
	}
	oldAvail, oldInstalled := captionsAvailable, modelInstalled
	captionsAvailable = func() bool { return true }
	modelInstalled = func(string) bool { return true }
	for _, kind := range []string{"model", "note", "lines", "failed"} {
		a := arcNPCaptions(kind, kind != "model")
		arcNPFrame(t, dir, "np-captions-"+kind+"-1180x780-light", a, 1180, 780, false, 1, nil)
	}
	arcNPFrame(t, dir, "np-captions-failed-1180x780-dark", arcNPCaptions("failed", true), 1180, 780, true, 1, nil)
	captionsAvailable, modelInstalled = oldAvail, oldInstalled

	// Quiet hot comments in the lyrics pane and stage, plus narrow boundary frames.
	{
		a, _, _ := quietApp(5 * time.Second)
		a.pl.Hold(5 * time.Second)
		a.settings.HotComments = true
		a.nowPlaying, a.npPane = true, paneLyrics
		arcNPFrame(t, dir, "np-lyrics-hotcomment-1180x780-light", a, 1180, 780, false, 1, nil)
	}
	{
		a, _, _ := quietApp(5 * time.Second)
		a.pl.Hold(5 * time.Second)
		a.settings.HotComments = true
		a.nowPlaying, a.npPane = true, paneLyrics
		arcNPFrame(t, dir, "np-lyrics-hotcomment-640x420-light-200", a, 640, 420, false, 2, nil)
	}
	arcNPFrame(t, dir, "np-boundary-672x580-light", arcNPBase(), 672, 580, false, 1, nil)
	arcNPFrame(t, dir, "np-boundary-671x580-light", arcNPBase(), 671, 580, false, 1, nil)
	arcNPFrame(t, dir, "np-radio-880x580-light-200", arcNPRadio(), 880, 580, false, 2, nil)
	arcNPFrame(t, dir, "np-show-880x580-light-200", arcNPShow(), 880, 580, false, 2, nil)

	// Stage: Flow / Steps / Tilt in both themes, Sparks on/off, narrow 200%.
	for _, dark := range []bool{false, true} {
		for _, style := range stageStyles {
			name := style.id
			if name == "" {
				name = "flow"
			}
			arcNPFrame(t, dir, fmt.Sprintf("np-stage-%s-1180x780-%s", name, arcNPTheme(dark)), arcNPStage(style.id, false, true), 1180, 780, dark, 1, nil)
		}
	}
	arcNPFrame(t, dir, "np-stage-tilt-sparks-1180x780-dark", arcNPStage("tilt", true, true), 1180, 780, true, 1, nil)
	arcNPFrame(t, dir, "np-stage-partita-sparks-1180x780-light", arcNPStage("partita", true, true), 1180, 780, false, 1, nil)
	for _, style := range []string{"", "tilt"} {
		name := style
		if name == "" {
			name = "flow"
		}
		for _, dark := range []bool{false, true} {
			a := arcNPStage(style, true, true)
			a.pl.Hold(13300 * time.Millisecond)
			arcNPFrame(t, dir, fmt.Sprintf("np-stage-%s-motion-%s", name, arcNPTheme(dark)), a, 1180, 780, dark, 1, nil)
		}
	}
	arcNPFrame(t, dir, "np-stage-flow-880x580-light-200", arcNPStage("", false, true), 880, 580, false, 2, nil)

	// Wall: 300-item wall, short queue, hover caption, narrow 200%.
	for _, dark := range []bool{false, true} {
		arcNPFrame(t, dir, fmt.Sprintf("np-wall-300-1180x780-%s", arcNPTheme(dark)), arcNPWall(300, 250, true), 1180, 780, dark, 1, nil)
		arcNPFrame(t, dir, fmt.Sprintf("np-wall-7-880x580-%s", arcNPTheme(dark)), arcNPWall(7, 3, true), 880, 580, dark, 1, nil)
	}
	arcNPFrame(t, dir, "np-wall-300-hover-1180x780-light", arcNPWall(300, 250, true), 1180, 780, false, 1, func(tt *ui.Tester) {
		for _, n := range tt.AccessAll() {
			if n.Role == ui.RoleListItem && n.Name == "Night Harbor 256" && n.Bounds.W > 0 {
				tt.MoveTo(ui.Point{X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2})
				return
			}
		}
	})
	arcNPFrame(t, dir, "np-wall-300-880x580-light-200", arcNPWall(300, 250, true), 880, 580, false, 2, nil)

	arcNPFrame(t, dir, "np-stage-flow-640x420-light-200", arcNPStage("", false, true), 640, 420, false, 2, nil)
	arcNPFrame(t, dir, "np-wall-7-640x420-light-200", arcNPWall(7, 3, true), 640, 420, false, 2, nil)

	// Keyboard focus and selected states.
	for _, dark := range []bool{false, true} {
		for _, target := range []string{"Close", "Queue", "Progress", "Volume"} {
			arcNPFrame(t, dir, fmt.Sprintf("np-focus-%s-%s", target, arcNPTheme(dark)), arcNPBase(), 1180, 780, dark, 1, func(tt *ui.Tester) {
				if err := tt.Focus(target); err != nil {
					t.Fatal(err)
				}
			})
		}
		arcNPFrame(t, dir, fmt.Sprintf("np-like-focus-%s", arcNPTheme(dark)), func() *app {
			a := arcNPBase()
			a.library.liked = map[string]bool{}
			a.library.liked[a.pl.Current().ID] = true
			return a
		}(), 1180, 780, dark, 1, func(tt *ui.Tester) {
			if err := tt.Focus("Unlike"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
