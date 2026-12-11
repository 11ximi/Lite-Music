package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

var white = ui.RGB(255, 255, 255)

// npSpring 控制播放页滑入、从播放器封面展开及下拉回弹。
var npSpring = ui.SpringOptions{Duration: 340 * time.Millisecond}

// npFade 在减少动态效果时使用原位淡入淡出。
var npFade = ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}

// npState 记录最近一帧的展开和静止状态，每次构建只调用一次，且早于窗口内容。
func (a *app) npState(c *ui.Context) (open, settled bool) {
	open = a.nowPlaying && a.pl.Current() != nil
	if open != a.npOpen {
		a.npOpen = open
		// Windows 窗口按钮在播放页深背景上用亮色，其他页面跟随主题。
		if a.win != nil {
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
	}
	return open, a.npAtRest(open)
}

// npAtRest 仅在完全打开且未拖动，或完全关闭时返回 true。
func (a *app) npAtRest(open bool) bool {
	if open {
		return a.npT >= 1 && a.npShift == 0 && !a.npHeld
	}
	return a.npT <= 0
}

// nowPlayingLayer 覆盖整个窗口，默认从底部滑入，减少动态时改为淡入；可选从播放器封面展开。
// 下拉跟随指针，达到距离或速度阈值则关闭，否则回弹。退出全程保持最上层，避免侧栏与内容页遮挡不一致。
func (a *app) nowPlayingLayer(c *ui.Context, open, settled bool) {
	w, h := c.Size()
	layer := ui.Box(c.Key("now-playing-layer")).Absolute().Top(0).Left(0).Right(0).Bottom(0)
	// 未启用封面展开时使用滑入，减少动态时仅淡入。
	reduce := c.Preferences().ReduceMotion
	a.npStill = reduce || !a.settings.GrowFromCover
	slide := a.npStill && !reduce
	spring := npSpring
	_, dy, held := layer.Dragged()
	held = held && open
	if held {
		a.npPull += dy
	}
	if _, vy, ok := layer.DragEnded(); ok && open {
		if a.npPull > h*0.2 || a.npPull > 24 && vy > 700 {
			// 下拉距离或速度足够时按松手速度继续退出。
			a.nowPlaying, open = false, false
			spring.Velocity = -max(vy, 0) / h
		}
	}
	if !held {
		a.npPull = 0
	}
	a.npHeld = held

	target := float32(0)
	if open {
		target = 1
	}
	var t, shift float32
	if reduce {
		t = layer.AnimateTo("open", target, npFade)
	} else {
		t = layer.AnimateTo("open", target, ui.Animation{Spring: spring})
	}
	if held {
		// 向上拉时逐渐增加阻力。
		shift = layer.Jump("pull", ui.Rubberband(a.npPull, 0, h, h))
	} else {
		shift = layer.AnimateTo("pull", 0, ui.Animation{Spring: npSpring})
	}
	fresh, was := a.npT <= 0 && t > 0, a.npT
	a.npT, a.npShift = t, shift
	if a.npAtRest(open) != settled {
		// 再构建一帧，同步底层页面和播放器封面的显隐。
		c.AnimationFrame()
	}
	// 收回后多画一帧封面；播放器本帧已先构建并隐藏了自己的封面，下帧才恢复。
	if t <= 0 && !open && was <= 0 || a.pl.Current() == nil {
		layer.Invisible()
		a.queueAt, a.wallState.track = -1, ""
		return
	}
	switch {
	case fresh:
		// 首帧只布局以确定动画目标，下一帧再显示。
		layer.Opacity(0)
		c.AnimationFrame()
	case slide:
		// 下拉时跟随指针，与封面展开模式一致。
		if k := 1 - clamp01(t); k > 0 || shift != 0 {
			layer.Translate(0, h*k+shift)
		}
	case a.npStill:
		if t < 1 {
			layer.Opacity(max(t, 0))
		}
	default:
		a.npCard(layer, t, shift, w, h)
	}
	if !open {
		// 退出期间点击穿透到底层窗口。
		layer.PassThrough()
	}
	layer.Children(func() { a.nowPlayingView(c) })
}

// npCard 按展开进度从播放器封面过渡到全窗口，下拉时缩小并增加圆角。
func (a *app) npCard(layer ui.Element, t, shift, w, h float32) {
	k := 1 - clamp01(t) // 距播放器封面的接近程度
	pulled := clamp01(shift / h)
	if k == 0 && shift == 0 {
		return
	}
	from := a.npFromRect(w, h)
	radius := npFromRadius*k + 28*clamp01(shift/120)
	layer.ClipInset(from.Y*k, (w-from.X-from.W)*k, (h-from.Y-from.H)*k, from.X*k, radius)
	if shift != 0 {
		s := 1 - 0.12*pulled
		layer.TransformOrigin(0.5, 0).Scale(s, s).Translate(0, shift)
	}
}

// npFromRect 优先使用播放器最近显示的封面位置，尚未布局时估算位置。
func (a *app) npFromRect(w, h float32) ui.Rect {
	if a.npFrom.W > 0 {
		return a.npFrom
	}
	return ui.Rect{X: sidebarWidth + 21, Y: h - (playerBarHeight+48)/2, W: 48, H: 48}
}

// npMorph 在播放器封面与播放页封面位置之间移动和缩放。
func (a *app) npMorph(c *ui.Context, e ui.Element) ui.Element {
	if a.npT >= 1 || a.npStill {
		return e
	}
	b := e.LayoutBounds()
	if b.W <= 0 {
		// 尚未布局，等待下一帧确定位置。
		c.AnimationFrame()
		return e.Opacity(0)
	}
	w, h := c.Size()
	from := a.npFromRect(w, h)
	k := 1 - a.npT
	s := 1 + (from.W/b.W-1)*k
	return e.TransformOrigin(0, 0).Scale(s, s).Translate((from.X-b.X)*k, (from.Y-b.Y)*k)
}

// npBreathe 在页面打开时平滑调整封面呼吸缩放；飞入或飞出播放器时直接匹配实际封面尺寸。
func (a *app) npBreathe(e ui.Element, scale float32) {
	if a.npT < 1 && !a.npStill {
		s := lerp(1, scale, clamp01(a.npT))
		e.Scale(s, s)
		return
	}
	e.AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
}

// npRadius 随封面缩放补偿圆角，到达播放器时与其封面圆角一致，避免先变尖再突然变圆。
func (a *app) npRadius(c *ui.Context, r, size float32) float32 {
	if a.npT >= 1 || a.npStill {
		return r
	}
	w, h := c.Size()
	k := 1 - clamp01(a.npT)
	s := 1 + (a.npFromRect(w, h).W/size-1)*k // npMorph 缩放时使用
	return min(lerp(r, npFromRadius, k)/s, size/2)
}

const npFromRadius = 8

// npRise 在封面开始移动后按序淡入和抬升内容，关闭时反向退出。
func (a *app) npRise(e ui.Element, n int) ui.Element {
	if a.npT >= 1 || a.npStill {
		return e
	}
	from := 0.3 + 0.07*float32(n)
	k := smoothstep(from, from+0.4, a.npT)
	return e.Opacity(k).Translate(0, 24*(1-k))
}

func (a *app) nowPlayingView(c *ui.Context) {
	pl := a.pl
	tr := pl.Current()
	w, h := c.Size()
	art := a.art.get(sized(tr.Album.ImageURL, 600), true)
	// 新封面加载期间保持上一首配色，避免切歌间变灰。
	shown := art
	if art == nil && tr.Album.ImageURL != "" {
		shown = a.npArt
	}
	a.npArt = shown
	tint := ui.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)

	// 靠近播放器时仅保留封面，其余内容透明。
	bg := ui.Hex("#0b0b0d")
	if t := a.npT; t < 1 && !a.npStill {
		bg = bg.Alpha(smoothstep(0, 0.35, t))
	}
	root := ui.Box(c.Key("now-playing")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(bg).TextColor(white)
	// 指针在窗口内即视为悬停播放页。
	pointerIn := root.Hovered()
	root.Children(func() {
		// 背景颜色随封面展开向外扩散。
		bloom := ui.Box(c.Key("bloom")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough()
		if t := a.npT; t < 1 && !a.npStill {
			from := a.npFromRect(w, h)
			s := 1 + 0.3*(1-clamp01(t))
			bloom.Opacity(smoothstep(0.05, 0.55, t)).
				TransformOrigin((from.X+from.W/2)/w, (from.Y+from.H/2)/h).Scale(s, s)
		}
		bloom.Children(func() { a.backdrop(c, shown, tint) })
		// 背景也使用定位布局，前景需同样定位以保证绘制顺序。
		ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() { a.nowPlayingBody(c, tr, art, accent, w, h, pointerIn) })
	})
}

func (a *app) nowPlayingBody(c *ui.Context, tr *music.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool) {
	pl := a.pl
	a.commentsFor(tr)
	// 节目显示简介和字幕，歌曲显示歌词；评论标签按音源能力提供。
	switch episode := tr.ShowID != ""; {
	case episode && a.npPane == paneWall:
		a.npPane = paneQueue
	case episode && (a.npPane == paneLyrics || a.npPane == paneStage):
		a.npPane = paneShow
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case episode && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneShow
	case !episode && (a.npPane == paneShow || a.npPane == paneCaptions):
		a.npPane = a.lyricsPaneChosen()
	}
	if a.npPane == paneComments && !a.trackLib(tr).can("comments") {
		a.npPane = paneQueue
	}
	if a.npPane != paneQueue {
		a.queueAt = -1
	}
	if a.npPane != paneWall {
		a.wallState.track = ""
	}
	{
		// 顶部区域可拖动窗口，关闭箭头与标签栏仅在指针位于窗口内时显示。
		a.npRise(ui.Row(c).Height(topBar(c)).Justify(ui.Center).AlignItems(ui.Center).DragWindow(), 0).Children(func() {
			reveal(ui.Box(c.Key("close-reveal")), pointerIn).Children(func() {
				if iconButton(c.Key("close"), iconDown, 22, white.Alpha(0.7), T("Close")).Clicked() {
					a.nowPlaying = false
				}
			})
		})
		if a.npPane == paneStage {
			// 舞台铺满页面，底部仅留紧凑控制栏。
			a.npRise(reveal(npTabsRow(c, w), pointerIn), 0).Children(func() {
				a.paneTabs(c)
				a.stageStyleButton(c)
			})
			a.stage(c, tr, accent)
			a.stageBar(c, tr, art, accent)
			return
		}
		if a.npPane == paneWall {
			// 封面墙也铺满页面，当前歌曲信息置于其上。
			a.wallPane(c, tr, art, accent, w, h, pointerIn)
			return
		}

		side := float32(math.Min(float64(w)*0.36, 440))
		// 封面上方留出标签栏，与封面墙当前歌曲位置对齐。
		coverSize := min(side, h-436)
		// 信息列与封面等宽，统一左边缘，同时保证控制栏最小宽度。
		side = max(coverSize, 280)
		padX := npSideX(w)
		a.npRise(reveal(npTabsRow(c, w), pointerIn), 0).Children(func() { a.paneTabs(c) })
		ui.Row(c).Grow(1).Padding(0, padX, 44, padX).Gap(72).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(side).Gap(0).Children(func() {
				// 信息列居中但不高于 npCoverTop；电台标签等额外内容向下挤控制区，避免封面贴近顶部标签。
				ui.Box(c.Key("over-cover")).Grow(1).Basis(0).MinHeight(npCoverTop)
				// 封面随页面展开从播放器飞入。
				a.npMorph(c, ui.Box(c.Key("cover-morph")).Size(coverSize, coverSize).AlignSelf(ui.Start)).Children(func() {
					a.npCover(c, tr, art, coverSize)
				})

				a.npRise(ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(36, 0, 18, 0), 1).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
						if r := pl.Radio(); r != "" {
							a.radioChip(c, r)
						}
						ui.Text(c, tr.Name).FontSize(22).FontWeight(700).LetterSpacing(-0.3).SingleLine()
						a.artistLinks(c, tr, white.Alpha(0.6), white, true).FontSize(15).SingleLine()
					})
					a.likeButton(c.Key("like"), tr, 22, white.Alpha(0.7))
					a.songMenu(c.Key("more"), tr, 22, white.Alpha(0.7)).Margin(0, -8, 0, 0)
				})
				a.npRise(a.scrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35)), 2)
				// 音质标记消失时保持行高，避免切歌加载中整列移动。
				a.npRise(ui.Row(c).Height(16).AlignItems(ui.Center), 2).Children(func() {
					ui.Text(c, clock(pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
					ui.Spacer(c)
					qualityBadge(c, pl.Stream())
					ui.Spacer(c)
					status := "-" + clock(pl.Duration()-pl.Position())
					if pl.Loading() {
						status = T("Buffering…")
					}
					ui.Text(c, status).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
				})
				a.npRise(ui.Box(c).Margin(14, 0, 18, 0), 3).Children(func() {
					a.transport(c, white, white.Alpha(0.45), accent, 28)
				})
				a.npRise(ui.Row(c).Justify(ui.Center), 4).Children(func() {
					a.volumeSlider(c, white.Alpha(0.7), white.Alpha(0.18), 180)
				})
				ui.Box(c.Key("under-controls")).Grow(1).Basis(0)
			})

			pane := ui.Column(c.Key("pane")).Grow(1).Basis(0).MinWidth(0)
			a.npRise(pane, 2)
			pane.Children(func() {
				// 面板从标签下开始，封面居中下沉时也不跟随；否则竖长窗口顶部空白并裁掉当前行之前的歌词。
				ui.Box(c).Height(npCoverTop)
				switch a.npPane {
				case paneLyrics:
					a.lyricsPane(c, tr, h)
				case paneComments:
					a.commentsPane(c, tr)
				case paneShow:
					a.showPane(c, tr)
				case paneCaptions:
					a.captionsPane(c, tr, h)
				default:
					a.queuePane(c)
				}
			})
		})
	}
}

const npMaxWidth = 1280

// npSideX 限制宽屏中封面与面板的总宽，使两者居中相邻。
func npSideX(w float32) float32 {
	return max(72, (w-npMaxWidth)/2)
}

const npTabsHeight = 28

// npCoverTop 是封面和面板的最小顶部位置，避开标签栏。
const npCoverTop = npTabsHeight + 22

// npTabsRow 在所有面板中保持相同位置并左对齐，评论数增长只移动最后一项。
func npTabsRow(c *ui.Context, w float32) ui.Element {
	return ui.Row(c.Key("tabs")).Absolute().Top(topBar(c)).Left(npSideX(w)).Height(npTabsHeight).Gap(6).AlignItems(ui.Center)
}

// reveal 在指针进入窗口时淡入，离开时淡出。
func reveal(e ui.Element, shown bool) ui.Element {
	pose := ui.Pose{Fade: 1}
	if shown {
		pose = ui.Pose{}
	}
	return e.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond})
}

// lyricsPaneChosen 返回上次歌词面板选择，可在播放器创建前读取；节目始终使用简介替代。
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneShow
	paneCaptions
	paneWall
)

type npTab struct {
	pane  int
	label string
}

// npTabs 按当前曲目返回有序标签，⌘加数字按位置选择。
func (a *app) npTabs() []npTab {
	tr := a.pl.Current()
	var tabs []npTab
	if tr != nil && tr.ShowID != "" {
		tabs = []npTab{{paneShow, T("About")}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, T("Captions")})
		}
		tabs = append(tabs, npTab{paneQueue, T("Queue")})
	} else {
		tabs = []npTab{{paneLyrics, T("Lyrics")}, {paneStage, T("Stage")}, {paneQueue, T("Queue")}, {paneWall, T("Wall")}}
	}
	if tr != nil && a.trackLib(tr).can("comments") {
		tabs = append(tabs, npTab{paneComments, T("Comments")})
	}
	return tabs
}

func (a *app) paneTabs(c *ui.Context) {
	for _, t := range a.npTabs() {
		a.paneTab(c, t.pane, t.label)
	}
}

// choosePane 选择标签，并记住歌词或舞台选择供下一首使用。
func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// radioChip 显示电台名，点击标签或关闭按钮退出电台但继续播放当前歌曲。
func (a *app) radioChip(c *ui.Context, name string) {
	exit := Tf("Leave %s", radioLabel(name))
	chip := ui.ButtonBase(c.Key("radio-chip")).Gap(5).Padding(3, 6, 3, 8).Margin(0, 0, 4, -8).Radius(999).
		AlignItems(ui.Center).AlignSelf(ui.Start).FocusRing(false).Label(exit).Tooltip(exit)
	bg, fg, cross := ui.Transparent, white.Alpha(0.6), float32(0.5)
	if chip.Hovered() {
		bg, fg, cross = white.Alpha(0.12), white.Alpha(0.85), 1
	}
	chip.Background(chip.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})).TextColor(fg)
	chip.Children(func() {
		ui.Icon(c, iconRadio).Size(12, 12)
		ui.Text(c, radioLabel(name)).FontSize(11.5).FontWeight(700).LetterSpacing(0.3)
		ui.Icon(c, iconX).Size(11, 11).Opacity(cross)
	})
	if chip.Clicked() {
		a.exitRadio()
	}
}

// qualityBadge 仅标记正在播放的无损流。
func qualityBadge(c *ui.Context, st *music.Stream) {
	if st == nil || st.Quality != "lossless" && st.Type != "flac" && st.Type != "wav" {
		return
	}
	ui.Text(c, T("Lossless")).FontSize(9.5).FontWeight(800).LetterSpacing(0.6).TextColor(ui.Hex("#f5d58a")).
		Padding(1, 6).Radius(4).Border(1, ui.Hex("#f5d58a").Alpha(0.55))
}

// stageBar 在舞台底部显示曲目信息、进度和控制。
func (a *app) stageBar(c *ui.Context, tr *music.Track, art *artwork, accent ui.Color) {
	pl := a.pl
	ui.Column(c).Padding(0, 48, 28, 48).Gap(10).Children(func() {
		a.npRise(a.scrubber(c.Key("stage-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35)), 2)
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
				if bmp := bitmap(art); bmp != nil {
					cov := a.npMorph(c, ui.Box(c.Key(tr.ID)).Size(44, 44))
					in := artIn(cov, bmp)
					cov.Children(func() { artImage(c, bmp, a.npRadius(c, 8, 44), in) })
				}
				// 封面飞回播放器，其余内容随播放页淡出。
				a.npRise(ui.Row(c).Shrink(1).MinWidth(0).Gap(12).AlignItems(ui.Center), 3).Children(func() {
					ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, tr.Name).FontSize(14).FontWeight(700).SingleLine()
						a.artistLinks(c, tr, white.Alpha(0.55), white).FontSize(12).SingleLine()
					})
					a.likeButton(c.Key("like"), tr, 17, white.Alpha(0.6))
					a.songMenu(c.Key("more"), tr, 17, white.Alpha(0.6)).Margin(0, 0, 0, -10)
				})
			})
			a.npRise(ui.Row(c), 3).Children(func() { a.transport(c, white, white.Alpha(0.45), white, 22) })
			a.npRise(ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End), 4).Children(func() {
				ui.Text(c, clock(pl.Position())+" / "+clock(pl.Duration())).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			})
		})
	})
}

func (a *app) paneTab(c *ui.Context, i int, label string) {
	b := ui.ButtonBase(c.Key(i)).Padding(6, 14).Radius(999).FocusRing(false).Label(label)
	bg, fg := ui.Transparent, white.Alpha(0.55)
	if a.npPane == i {
		bg, fg = white.Alpha(0.14), white
	} else if b.Hovered() {
		bg = white.Alpha(0.06)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		if i != paneComments {
			ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg)
			return
		}
		// 评论数随切歌滚动过渡。
		n, text := a.commentCount(), ""
		if n > 0 {
			text = " " + count(n)
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg)
		rollCount(c, &a.tabCount, n, text, fg)
	})
	if b.Clicked() {
		a.choosePane(i)
	}
}

func (a *app) lyricsPane(c *ui.Context, tr *music.Track, h float32) {
	pl := a.pl
	lines, loaded := pl.Lyrics()
	if len(lines) == 0 {
		col := ui.Column(c).Grow(1)
		if loaded {
			col.Center()
		}
		dim, _ := a.quietShown(c, col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(c, npShimmer(c))
				return
			}
			ui.Text(c, T("No lyrics. Enjoy the music.")).FontSize(24).FontWeight(700).TextColor(white.Alpha(0.4))
		})
		a.quietCard(c, dim, h*0.18)
		return
	}
	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	// 下一行开始时重绘。
	if pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	if key := tr.Source + "\x00" + tr.ID; a.lyricTrack != key {
		a.lyricTrack, a.lyricAt = key, -2
		a.lyricScroll, a.lyricGlide = ui.ScrollState{}, lyricGlide{}
	}
	lag := a.lyricGlide.step(c, &a.lyricScroll)

	scroll := ui.Scroll(c.Key("lyrics")).Grow(1).TrackScroll(&a.lyricScroll).Padding(0, 8, h*0.5, 0)
	dim, quiet := a.quietShown(c, scroll, tr, lines, loaded)
	if dim > 0.98 {
		// 热评下方的歌词完全隐藏，不能仅降低透明度。
		scroll.Invisible()
	}
	defer a.quietCard(c, dim, h*0.18)
	a.timedLines(c, scroll, lines, pos, cur, lag, linesStyle{size: 30, weight: 800, lineHeight: 1.25, quiet: quiet}, nil)
}

// linesStyle 设置歌词字号、字重和行距，quiet 在热评下隐藏歌词。
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	quiet      bool
}

// timedLines 高亮 cur 行并在切行时滚到约三分之一处，首行前 cur 为 -1；点击行可跳转。
// lag 补偿滚动动画的剩余位移，foot 可追加尾部内容。
func (a *app) timedLines(c *ui.Context, scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, foot func()) {
	pl := a.pl
	var active ui.Element
	// 日文歌词使用日文字体；翻译使用界面语言。
	lang := lyrics.Lang(lines)
	scroll.Children(func() {
		ui.Column(c).Gap(6).Translate(0, -lag).Children(func() {
			for i, l := range lines {
				line := ui.ButtonBase(c.Key(i)).Column().AlignItems(ui.Start).Padding(10, 12).Radius(12).Gap(6).FocusRing(false).Label(l.Text)
				on := i == cur
				alpha := float32(0.28)
				if on {
					alpha = 1
				} else if line.Hovered() {
					alpha = 0.55
				}
				if st.quiet {
					// 热评显示时几乎隐藏歌词。
					alpha *= quietFaded
				}
				if line.Hovered() {
					line.Background(white.Alpha(0.06))
				}
				scale := float32(0.94)
				if on {
					scale = 1
				}
				line.TransformOrigin(0, 0.5).AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})
				line.Children(func() {
					// 行淡入用绘制动画完成，不必按显示刷新率重建视图。
					text := ui.Column(c).AlignItems(ui.Start).Gap(6)
					text.AnimatePose(ui.Pose{Fade: 1 - alpha}, ui.Animation{Duration: 380 * time.Millisecond})
					text.Children(func() {
						if on && len(l.Words) > 0 {
							// 当前行随演唱逐字点亮。
							ui.RichText(c.Key("words")).Lang(lang).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).Children(func() {
								for wi, wd := range l.Words {
									lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
									ui.Text(c.Key(wi), wd.Text).TextColor(white.Alpha(0.38 + 0.62*lit))
								}
							})
							if pl.Playing() {
								// 仅在字高亮变化时刷新；字间停顿等到下个字开始。
								var next time.Duration
								for _, wd := range l.Words {
									end := wd.Start + max(50*time.Millisecond, wd.End-wd.Start)
									if pos >= end {
										continue
									}
									delay := 40 * time.Millisecond
									if pos < wd.Start {
										delay = wd.Start - pos
									}
									if next == 0 || delay < next {
										next = delay
									}
								}
								if next > 0 {
									c.After(next)
								}
							}
						} else {
							ui.Text(c, l.Text).Lang(lang).FontSize(st.size).FontWeight(st.weight).LineHeight(st.lineHeight).LetterSpacing(-0.4).TextColor(white)
						}
						if l.Translation != "" {
							ui.Text(c, l.Translation).FontSize(17).FontWeight(600).TextColor(white.Alpha(0.7))
						}
					})
				})
				if line.Clicked() {
					pl.Seek(l.At)
				}
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	// 切行时将当前行移动到面板约三分之一处。
	if cur != a.lyricAt {
		box := scroll.Bounds()
		target := float32(0)
		if active.Valid() {
			// 只取滚动目标位置，不叠加当前动画偏移。
			if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
				target = lb.Y - box.Y + a.lyricScroll.Y - box.H*0.3
			} else {
				return // 尚未布局：下一帧再滚动
			}
		}
		a.lyricAt = cur
		a.lyricGlide.to(c, &a.lyricScroll, min(max(0, target), a.lyricScroll.MaxY))
	}
}

// lyricGlide 用临界阻尼滑动跟随歌词；直接 ScrollTo 会逐帧重建视图，末像素还会缓慢移动半秒。
// 因此一帧内设置目标滚动位置，再用绘制偏移 lag 回补，剩余距离小于半像素即停止。
type lyricGlide struct {
	on bool
	// 起始后 t 时刻的剩余位移为 (a + b·t)·e^(−ωt)，单位为逻辑像素。
	a, b  float64
	start time.Time
	// pending 在下一帧设置目标偏移；本帧布局也会接受目标值，因此用 lag 保持原显示位置。
	target  float32
	pending bool
	set     float32 // 设置的偏移
}

// lyricOmega 控制阻尼速度，一两行距离约 800 ms 内收敛到半像素。
const lyricOmega = 10

// at 返回当前剩余位移及速度，单位为逻辑像素和逻辑像素每秒。
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-lyricOmega * t)
	return (g.a + g.b*t) * e, (g.b - lyricOmega*(g.a+g.b*t)) * e
}

// to 从下一帧滚到目标，沿用当前显示位置和已有速度。
func (g *lyricGlide) to(c *ui.Context, s *ui.ScrollState, target float32) {
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	g.b = v + lyricOmega*g.a
	c.AnimationFrame()
}

// step 返回本帧剩余位移，动画未结束时请求下一帧；用户滚动立即接管。
func (g *lyricGlide) step(c *ui.Context, s *ui.ScrollState) float32 {
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
	}
	if !g.on {
		return 0
	}
	lag, v := g.at(c.Now())
	if s.Y != g.set {
		// 用户接管时，将偏移同步到实际显示位置。
		s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	c.AnimationFrame()
	return float32(lag)
}

// queuePane 按播放顺序列出完整队列并标记当前曲目，点击播放但不重置列表。
func (a *app) queuePane(c *ui.Context) {
	pl := a.pl
	order, at := pl.PlayOrder()
	// 首次打开将当前曲目放到顶部，之后仅滚动必要距离使其可见。
	if at >= 0 && at != a.queueAt {
		if a.queueAt < 0 {
			a.queueList.ScrollTo(at, ui.Start)
		} else {
			a.queueList.ScrollIntoView(at)
		}
		a.queueAt = at
	}
	mixed := false
	queue := pl.Queue()
	for _, tr := range queue {
		if tr.Source != queue[0].Source {
			mixed = true
			break
		}
	}
	ui.Row(c.Key("queue-actions")).Height(28).PaddingX(8).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Spacer(c)
		if pl.Radio() == "" && at+1 < len(order) {
			iconButton(c.Key("clear-upcoming"), iconTrash, 15, white.Alpha(0.65), T("Clear Upcoming Songs")).
				Menu(func(m *ui.Menu) {
					if m.Item(T("Clear Upcoming Songs")).Chosen() {
						a.queueEdit(func() bool { return a.pl.ClearUpcoming() })
					}
				})
		}
		if at >= 0 {
			if iconButton(c.Key("locate-queue"), iconLocate, 15, white.Alpha(0.65), T("Locate Current Song")).Clicked() {
				a.queueList.ScrollTo(at, ui.Center)
			}
		}
	})
	a.queueList.Key = func(row int) any { return order[row] }
	ui.List(c.Key("queue"), &a.queueList, len(order), func(r int) {
		i := order[r]
		tr := &pl.Queue()[i]
		playing := r == at
		items := a.queueItems(*tr, i)
		tip := tr.Name
		if names := tr.ArtistNames(); names != "" {
			tip += " · " + names
		}
		row := ui.ButtonBase(c.Key(i)).Height(58).PaddingX(10).Gap(10).Radius(12).AlignItems(ui.Center).FocusRing(false).Label(tr.Name).
			Tooltip(tip).ContextMenu(items)
		switch {
		case playing:
			row.Background(white.Alpha(0.12))
		case row.Hovered():
			row.Background(white.Alpha(0.08))
		}
		if tr.Unavailable {
			row.Opacity(0.4)
		}
		row.Children(func() {
			a.cover(c, tr.Album.ImageURL, 96, 42, 7)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, tr.Name).FontSize(14).FontWeight(600).SingleLine()
				a.artistLinks(c, tr, white.Alpha(0.55), white).FontSize(12.5).SingleLine()
			})
			if playing {
				ui.Icon(c, iconPlay).Size(12, 12).TextColor(white.Alpha(0.85)).Label(T("Current Song"))
			}
			if mixed {
				name := tr.Source
				if lib := a.libOf(tr.Source); lib != nil {
					name = T(lib.src.Info().Name)
				}
				ui.Text(c, name).FontSize(10).TextColor(white.Alpha(0.6)).SingleLine().MaxWidth(68).Tooltip(name)
			}
			ui.Text(c, clock(tr.Length())).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(0.55))
			iconButton(c.Key("queue-more"), iconMore, 16, white.Alpha(0.65), Tf("Queue Actions: %s", tr.Name)).Menu(items)
		})
		if row.Clicked() && !tr.Unavailable && !playing {
			pl.Jump(i)
		}
	}).Grow(1).Padding(8, 0, 40, 0).Gap(2)
}
