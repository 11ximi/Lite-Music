package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/lyrics"
	"github.com/11ximi/lite-music/internal/music"
)

var white = style.RGB(255, 255, 255)

// npSpring 控制播放页滑入、从播放器封面展开及下拉回弹。
var npSpring = ui.SpringOptions{Duration: 240 * time.Millisecond}

// npFade 在减少动态效果时使用原位淡入淡出。
var npFade = ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}

// npAnims 保存每个 app 实例当前挂载播放页的展开动画，供子组件响应式读取展开进度。
var npAnims sync.Map // *app -> *ui.Animated

func untrack(fn func()) {
	ui.Untrack(func() struct{} {
		fn()
		return struct{}{}
	})
}

func (a *app) npTGet() float32 {
	if v, ok := npAnims.Load(a); ok {
		return v.(*ui.Animated).Get()
	}
	return a.npT
}

func (a *app) npTPeek() float32 {
	if v, ok := npAnims.Load(a); ok {
		return v.(*ui.Animated).Peek()
	}
	return a.npT
}

// npState 记录最近一帧的展开和静止状态，每次构建只调用一次，且早于窗口内容。
func (a *app) npState() (open, settled bool) {
	open = a.nowPlaying && a.pl.Current() != nil
	if open != a.npOpen {
		a.npOpen = open
		// 播放页与内容面板共用同一主题纸面，窗口按钮跟随应用外观。
		if a.win != nil {
			a.win.SetWindowButtonsTheme(mygo.ThemeSystem)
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
func (a *app) nowPlayingLayer(open, settled bool) {
	c := ui.Current()
	initOpen := open && a.pl.Current() != nil
	initReduce := ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
	initStill := initReduce || !a.settings.GrowFromCover
	initSlide := initStill && !initReduce
	a.npStill = initStill

	initT := float32(0)
	if initOpen {
		initT = 1
	}
	a.npT = initT
	initOpt := ui.Animation{Spring: npSpring}
	if initReduce {
		initOpt = npFade
	}
	openAnim := ui.NewAnimated(initT, initOpt)
	pullAnim := ui.NewAnimated(0, ui.Animation{Spring: npSpring})
	npAnims.Store(a, openAnim)

	mountedSig := ui.NewSignal(initOpen)
	openSig := ui.NewSignal(initOpen)
	stillSig := ui.NewSignal(initStill)
	slideSig := ui.NewSignal(initSlide)
	var closeVel float32

	ui.OnCleanup(func() {
		npAnims.Delete(a)
		a.npT, a.npShift, a.npPull, a.npHeld = 0, 0, 0, false
		a.queueAt, a.wallState.track = -1, ""
	})

	ui.Watch(func() bool {
		a.watchModel()
		a.watchPlay()
		return a.nowPlaying && a.pl.Current() != nil
	}, func(nowOpen, _ bool) {
		if nowOpen == openSig.Peek() {
			return
		}
		reduce := ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
		still := reduce || !a.settings.GrowFromCover
		slide := still && !reduce
		a.npStill = still
		stillSig.Set(still)
		slideSig.Set(slide)
		openSig.Set(nowOpen)
		if nowOpen {
			mountedSig.Set(true)
			opt := ui.Animation{Spring: npSpring}
			if reduce {
				opt = npFade
			}
			openAnim.Animate(1, opt)
			return
		}
		a.npHeld = false
		a.npPull = 0
		if a.pl.Current() == nil {
			openAnim.Jump(0)
			pullAnim.Jump(0)
			a.npT, a.npShift = 0, 0
			a.queueAt, a.wallState.track = -1, ""
			mountedSig.Set(false)
			return
		}
		spring := npSpring
		if closeVel > 0 {
			h := max(c.Size().Peek().Height, 1)
			spring.Velocity = -closeVel / h
			closeVel = 0
		}
		opt := ui.Animation{Spring: spring}
		if reduce {
			opt = npFade
		}
		openAnim.Animate(0, opt)
		if pullAnim.Peek() != 0 {
			pullAnim.Animate(0, ui.Animation{Spring: npSpring})
		}
	})

	ui.Watch(openAnim.Get, func(v, _ float32) {
		a.npT = v
	})
	ui.Watch(openAnim.Settled, func(rest, _ bool) {
		if !rest {
			return
		}
		if openSig.Peek() {
			if openAnim.Peek() >= 0.99 {
				a.npT = 1
				a.modelChanged()
			}
			return
		}
		if openAnim.Peek() <= 0.01 {
			a.npT, a.npShift, a.npPull, a.npHeld = 0, 0, 0, false
			a.queueAt, a.wallState.track = -1, ""
			mountedSig.Set(false)
			a.modelChanged()
		}
	})
	ui.Watch(pullAnim.Get, func(v, _ float32) {
		a.npShift = v
	})
	ui.Watch(pullAnim.Settled, func(rest, _ bool) {
		if rest && !a.npHeld {
			a.npShift = 0
			a.modelChanged()
		}
	})

	ui.Show(mountedSig.Get, func() {
		layer := ui.Box().Key("now-playing-layer").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Origin(0.5, 0),
			style.ClipInset(func() style.Inset {
				if stillSig.Get() {
					return style.Inset{}
				}
				sz := c.Size().Get()
				w, h := sz.Width, sz.Height
				t := openAnim.Get()
				sh := pullAnim.Get()
				k := 1 - clamp01(t)
				if k == 0 && sh == 0 {
					return style.Inset{}
				}
				fr := a.npFromRect(w, h)
				radius := npFromRadius*k + 28*clamp01(sh/120)
				return style.Inset{
					Top:    fr.Y * k,
					Right:  (w - fr.X - fr.W) * k,
					Bottom: (h - fr.Y - fr.H) * k,
					Left:   fr.X * k,
					Radius: radius,
				}
			}),
			ui.LiveOpacity(func() float32 {
				if stillSig.Get() && !slideSig.Get() {
					return clamp01(openAnim.Get())
				}
				return 1
			}),
			ui.LivePose(func() style.Transform {
				if slideSig.Get() {
					h := c.Size().Get().Height
					k := 1 - clamp01(openAnim.Get())
					sh := pullAnim.Get()
					if k > 0 || sh != 0 {
						return style.Transform{Y: h*k + sh}
					}
					return style.Transform{}
				}
				if !stillSig.Get() {
					sh := pullAnim.Get()
					if sh == 0 {
						return style.Transform{}
					}
					h := max(c.Size().Get().Height, 1)
					pulled := clamp01(sh / h)
					sc := 1 - 0.12*pulled
					return style.Transform{Y: sh, Scale: sc, OriginX: style.Frac(0.5), OriginY: style.Frac(0)}
				}
				return style.Transform{}
			}),
		)
		ui.Effect(func() {
			layer.PassThrough(!openSig.Get())
		})

		// 下拉手势：跟踪指针窗口纵坐标，达到距离或速度阈值后关闭播放页，否则回弹。
		var (
			dragging bool
			startY   float32
			lastY    float32
			lastTime time.Time
			vy       float32
		)
		layer.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 || !openSig.Peek() {
					return
				}
				// 页面内的滑块、文本框自行处理按下，不从它们开始下拉关闭。
				dragging = true
				startY, lastY = ev.Window.Y, ev.Window.Y
				lastTime = c.Now()
				vy = 0
				a.npHeld = true
				a.npPull = 0
			case ui.PointerMove:
				if !dragging {
					return
				}
				now := c.Now()
				dy := ev.Window.Y - lastY
				if dt := now.Sub(lastTime).Seconds(); dt > 0 {
					vy = dy / float32(dt)
				}
				lastY, lastTime = ev.Window.Y, now
				a.npPull = max(0, ev.Window.Y-startY)
				h := max(c.Size().Peek().Height, 1)
				sh := ui.Rubberband(a.npPull, 0, h, h)
				pullAnim.Jump(sh)
				a.npShift = sh
			case ui.PointerRelease, ui.PointerCancel:
				if !dragging {
					return
				}
				dragging = false
				wasHeld := a.npHeld
				a.npHeld = false
				h := max(c.Size().Peek().Height, 1)
				if ev.Kind == ui.PointerRelease {
					if c.Now().Sub(lastTime) > 80*time.Millisecond {
						vy = 0
					}
					if a.npPull > h*0.2 || a.npPull > 24 && vy > 700 {
						closeVel = max(vy, 0)
						a.nowPlaying = false
						a.npPull = 0
						a.modelChanged()
						return
					}
				}
				a.npPull = 0
				if pullAnim.Peek() != 0 {
					pullAnim.Animate(0, ui.Animation{Spring: npSpring})
				} else if wasHeld {
					a.npShift = 0
					a.modelChanged()
				}
			}
		})

		layer.Children(func() { a.nowPlayingView() })
	})
}

// npFromRect 优先使用播放器最近显示的封面位置，尚未布局时估算位置。
func (a *app) npFromRect(w, h float32) ui.Rect {
	if a.npFrom.W > 0 {
		return a.npFrom
	}
	k := a.barLayout
	if k.height == 0 {
		k = barLayoutAt(1)
	}
	return ui.Rect{
		X: mainContentLeft() + shellBorder + playerBarFloatX + shellBorder + playerBarPadX,
		Y: h - shellInset - shellBorder - playerBarFloatBottom - k.height + (k.height-48)/2,
		W: 48, H: 48,
	}
}

// npMorph 在播放器封面与播放页封面位置之间移动和缩放。
func (a *app) npMorph(e ui.Element) ui.Element {
	c := ui.Current()
	layoutReady := ui.NewSignal(e.LayoutBounds().W > 0)
	if !layoutReady.Peek() && a.npTPeek() < 1 && !a.npStill {
		cancel := c.After(time.Millisecond, func() {
			if e.LayoutBounds().W > 0 {
				layoutReady.Set(true)
			}
		})
		ui.OnCleanup(cancel)
	}
	return e.Style(
		style.Origin(0, 0),
		ui.LiveOpacity(func() float32 {
			t := a.npTGet()
			if t >= 1 || a.npStill {
				return 1
			}
			layoutReady.Get()
			if e.LayoutBounds().W <= 0 {
				return 0
			}
			return 1
		}),
		ui.LivePose(func() style.Transform {
			t := a.npTGet()
			if t >= 1 || a.npStill {
				return style.Transform{}
			}
			layoutReady.Get()
			b := e.LayoutBounds()
			if b.W <= 0 {
				return style.Transform{}
			}
			sz := c.Size().Get()
			from := a.npFromRect(sz.Width, sz.Height)
			k := 1 - t
			sc := 1 + (from.W/b.W-1)*k
			return style.Transform{
				X:       (from.X - b.X) * k,
				Y:       (from.Y - b.Y) * k,
				Scale:   sc,
				OriginX: style.Frac(0),
				OriginY: style.Frac(0),
			}
		}),
	)
}

// npRadius 随封面缩放补偿圆角，到达播放器时与其封面圆角一致，避免先变尖再突然变圆。
func (a *app) npRadius(r, size float32) float32 {
	c := ui.Current()
	t := a.npTGet()
	if t >= 1 || a.npStill {
		return r
	}
	sz := c.Size().Get()
	k := 1 - clamp01(t)
	s := 1 + (a.npFromRect(sz.Width, sz.Height).W/size-1)*k // npMorph 缩放时使用
	return min(lerp(r, npFromRadius, k)/s, size/2)
}

// npRadiusPeek 用于 Draw 回调内无追踪地读取补偿后的圆角半径。
func (a *app) npRadiusPeek(r, size float32) float32 {
	c := ui.Current()
	t := a.npTPeek()
	if t >= 1 || a.npStill {
		return r
	}
	sz := c.Size().Peek()
	k := 1 - clamp01(t)
	s := 1 + (a.npFromRect(sz.Width, sz.Height).W/size-1)*k
	return min(lerp(r, npFromRadius, k)/s, size/2)
}

const npFromRadius = 8

// npRise 在封面开始移动后按序淡入和抬升内容，关闭时反向退出。
func (a *app) npRise(e ui.Element, n int) ui.Element {
	return e.Style(
		ui.LiveOpacity(func() float32 {
			t := a.npTGet()
			if t >= 1 || a.npStill {
				return 1
			}
			from := 0.3 + 0.07*float32(n)
			return smoothstep(from, from+0.4, t)
		}),
		ui.LivePose(func() style.Transform {
			t := a.npTGet()
			if t >= 1 || a.npStill {
				return style.Transform{}
			}
			from := 0.3 + 0.07*float32(n)
			k := smoothstep(from, from+0.4, t)
			return style.Transform{Y: 12 * (1 - k)}
		}),
	)
}

func (a *app) nowPlayingView() {
	c := ui.Current()
	root := ui.Box().Key("now-playing").Role(ui.RoleRegion).Label(T("Now Playing")).Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Background(func() style.Color {
			a.watchModel()
			c.Theme()
			if a.wallpaper.bmp != nil {
				return a.nowPlayingPaper(a.pal)
			}
			return a.pal.paper()
		}),
		style.TextColor(func() style.Color {
			a.watchModel()
			c.Theme()
			return a.pal.text
		}),
	)
	root.Children(func() {
		ui.Column().Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		).Children(func() {
			a.nowPlayingBody()
		})
	})
}

func (a *app) syncNowPlayingPane(tr *music.Track) {
	if tr == nil {
		return
	}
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
}

const (
	npModeSplit = iota
	npModeStage
	npModeWall
)

type npBodyKey struct {
	l    npLayout
	p    palette
	lang string
}

func (a *app) nowPlayingBody() {
	c := ui.Current()
	pl := a.pl
	ui.Watch(func() uint64 {
		return a.watchModel() ^ (a.watchPlay() << 1)
	}, func(_, _ uint64) {
		a.syncNowPlayingPane(pl.Current())
	})

	ui.DynamicOn(func() npBodyKey {
		a.watchModel()
		sz := c.Size().Get()
		c.TitleBar().Get()
		c.Theme()
		return npBodyKey{l: npLayoutFor(c, sz.Width, sz.Height), p: a.pal, lang: a.settings.Language}
	}, func(k npBodyKey) {
		l, p := k.l, k.p
		a.npDragBand(l, p)
		ui.DynamicOn(func() int {
			a.watchModel()
			a.watchPlay()
			switch a.npPane {
			case paneStage:
				return npModeStage
			case paneWall:
				return npModeWall
			default:
				return npModeSplit
			}
		}, func(mode int) {
			switch mode {
			case npModeStage:
				a.npStagePane(l, p)
			case npModeWall:
				a.npWallPane(l, p)
			default:
				if l.split {
					a.npSplitPane(l, p)
				} else {
					a.npSinglePane(l, p)
				}
			}
		})
	})
}

// npDragBand 保持系统窗口按钮安全区与常驻关闭入口，并作为空白拖动带。
func (a *app) npDragBand(l npLayout, _ palette) {
	ui.Row().Key("np-top").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
		style.Height(l.topH), style.Padding(0, l.x, 0, l.x), style.Align(style.Center),
	).DragWindow().Children(func() {
		b := a.barButton(iconDown, T("Close"), 32, nil).Key("close")
		b.OnClick(func() {
			a.nowPlaying = false
			a.modelChanged()
		})
	})
}

func (a *app) npSplitPane(l npLayout, p palette) {
	var queueList *ui.ListElement[queueRowItem, int]
	ui.Box().Key("np-body").Style(
		style.Position(style.Absolute), style.Top(l.bodyTop), style.Left(l.x),
		style.Width(l.contentW), style.Height(l.bodyH),
		style.Direction(style.Horizontal), style.Gap(l.gap), style.Align(style.Stretch), style.MinWidth(0),
	).Children(func() {
		ui.Column().Key("np-left").Style(
			style.Width(l.leftW), style.NoShrink(true), style.MinWidth(0), style.Justify(style.Center),
		).Children(func() {
			a.npMorph(ui.Box().Key("cover-morph").Style(
				style.Width(l.cover), style.Height(l.cover), style.NoShrink(true),
			)).Children(func() {
				a.npCover(func() float32 { return l.cover })
			})
			ui.Box().Style(style.Height(l.coverGap))
			a.npTrackInfo(l, p)
			ui.Box().Style(style.Height(l.infoGap))
			a.npControls(l, p)
		})
		ui.Column().Key("np-right").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
			a.npTabStrip(l, p, &queueList)
			ui.Box().Style(style.Height(1), style.Background(p.hairline), style.NoShrink(true))
			ui.Column().Key("pane").Style(style.Grow(1), style.MinHeight(0), style.MinWidth(0)).Children(func() {
				a.npPaneContent(l, p, &queueList)
			})
		})
	})
}

func (a *app) npSinglePane(l npLayout, p palette) {
	var queueList *ui.ListElement[queueRowItem, int]
	ui.Column().Key("np-single").Style(
		style.Position(style.Absolute), style.Top(l.bodyTop), style.Left(l.x),
		style.Width(l.contentW), style.Height(l.bodyH), style.MinWidth(0), style.Gap(0),
	).Children(func() {
		verticalScrollView().Key("np-single-upper").Style(
			style.Width(style.Fill), style.Height(l.singleUpperH), style.NoShrink(true), style.MinWidth(0),
		).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0)).Children(func() {
				a.npSingleInfo(l, p)
				ui.Box().Style(style.Height(l.infoGap))
				a.npControls(l, p)
			})
		})
		a.npTabStrip(l, p, &queueList)
		ui.Box().Style(style.Height(1), style.Background(p.hairline), style.NoShrink(true))
		ui.Column().Key("pane").Style(style.Grow(1), style.MinHeight(0), style.MinWidth(0)).Children(func() {
			a.npPaneContent(l, p, &queueList)
		})
	})
}

func (a *app) npStagePane(l npLayout, p palette) {
	c := ui.Current()
	ui.Column().Key("np-stage").Style(
		style.Position(style.Absolute), style.Top(l.bodyTop), style.Left(l.x),
		style.Width(l.contentW), style.Height(l.bodyH), style.MinWidth(0), style.Gap(0),
	).Children(func() {
		a.npInsetTabs(l, p)
		ui.Box().Style(style.Height(1), style.Background(p.hairline), style.NoShrink(true))
		stageH := max(float32(0), l.bodyH-l.tabH-1-l.bottomBarH)
		ui.Box().Key("stage-wrap").Style(
			style.Width(style.Fill), style.Height(stageH), style.NoShrink(true), style.MinWidth(0), style.Overflow(style.Clip),
		).Children(func() {
			type stageKey struct {
				hasTrack bool
				scale    float32
			}
			ui.DynamicOn(func() stageKey {
				a.watchPlay()
				return stageKey{hasTrack: a.pl.Current() != nil, scale: textScaleNow(c)}
			}, func(k stageKey) {
				if !k.hasTrack {
					return
				}
				a.stage(p, k.scale, l.contentW, stageH)
			})
		})
		a.npBottomBar(l, p)
	})
}

func (a *app) npWallPane(l npLayout, p palette) {
	ui.Column().Key("np-wall").Style(
		style.Position(style.Absolute), style.Top(l.bodyTop), style.Left(l.x),
		style.Width(l.contentW), style.Height(l.bodyH), style.MinWidth(0), style.Gap(0),
	).Children(func() {
		a.npInsetTabs(l, p)
		ui.Box().Style(style.Height(1), style.Background(p.hairline), style.NoShrink(true))
		wallH := max(float32(0), l.bodyH-l.tabH-1-l.bottomBarH)
		ui.Box().Key("wall-area").Style(
			style.Width(style.Fill), style.Height(wallH), style.NoShrink(true), style.MinWidth(0), style.Overflow(style.Clip),
		).Children(func() {
			a.wall(l, l.contentW, p)
		})
		a.npBottomBar(l, p)
	})
}

func (a *app) npTrackInfo(l npLayout, p palette) {
	ui.Column().Key("np-info").Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(0), style.NoShrink(true)).Children(func() {
		a.npTitleRow(l.titleRowH, l.titleFont, 32, p)
		ui.Box().Style(style.Height(6))
		a.npMetaRow(l.metaRowH, l.metaFont, p)
	})
}

func (a *app) npSingleInfo(l npLayout, p palette) {
	ui.Row().Style(style.Width(style.Fill), style.Height(l.infoRowH), style.MinWidth(0), style.Align(style.Center), style.Gap(10)).Children(func() {
		if !l.hideSingleCover {
			a.npMorph(ui.Box().Key("single-cover-morph").Style(style.Width(l.cover), style.Height(l.cover), style.NoShrink(true))).Children(func() {
				a.npCover(func() float32 { return l.cover })
			})
		}
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(0)).Children(func() {
			a.npTitleRow(l.titleRowH, l.titleFont, 32, p)
			ui.Box().Style(style.Height(6))
			a.npMetaRow(l.metaRowH, l.metaFont, p)
		})
	})
}

// npTrackKey 只标识当前曲目及影响操作按钮的能力；状态变化由内部 signal 订阅，
// 避免每次后台 modelChanged 都重建按钮并打断菜单/焦点。
type npTrackKey struct {
	has     bool
	id      string
	source  string
	name    string
	cover   string
	canLike bool
}

func (a *app) currentTrackKey() npTrackKey {
	tr := a.pl.Current()
	if tr == nil {
		return npTrackKey{}
	}
	return npTrackKey{
		has: true, id: tr.ID, source: tr.Source, name: tr.Name,
		cover: tr.Album.ImageURL, canLike: a.trackLib(tr).canLike(tr),
	}
}

func (a *app) npTitleRow(rowH, font float32, buttonSize float32, p palette) {
	ui.Row().Style(style.Width(style.Fill), style.Height(rowH), style.MinWidth(0), style.Align(style.Center), style.Gap(4)).Children(func() {
		ui.Text(func() string {
			a.watchModel()
			if tr := a.pl.Current(); tr != nil {
				return tr.Name
			}
			return T("Not Playing")
		}).TooltipTruncated().Style(
			style.Grow(1), style.MinWidth(0),
			style.FontSize(libraryTextSize(font)), style.FontWeight(600),
			style.FixedLineHeight(func() float32 { return rowH }),
			style.SingleLine(true), style.TextColor(p.text),
		)
		ui.DynamicOn(func() npTrackKey {
			a.watchModel()
			a.watchPlay()
			return a.currentTrackKey()
		}, func(k npTrackKey) {
			if !k.has {
				return
			}
			tr := a.pl.Current()
			if tr == nil {
				return
			}
			ui.Row().Style(style.NoShrink(true), style.Gap(4), style.Align(style.Center)).Children(func() {
				a.npLikeButton(tr, buttonSize)
				a.npMoreButton(tr, buttonSize)
			})
		})
	})
}

type npMetaKey struct {
	id, src, radio, err string
}

func (a *app) npMetaRow(rowH, font float32, p palette) {
	ui.DynamicOn(func() npMetaKey {
		a.watchModel()
		a.watchPlay()
		k := npMetaKey{radio: a.pl.Radio(), err: a.pl.Err()}
		if tr := a.pl.Current(); tr != nil {
			k.id, k.src = tr.ID, tr.Source
		}
		return k
	}, func(k npMetaKey) {
		ui.Row().Style(style.Width(style.Fill), style.Height(rowH), style.MinWidth(0), style.Align(style.Center), style.Gap(6)).Children(func() {
			if k.radio != "" {
				a.radioChip(k.radio)
			}
			tr := a.pl.Current()
			if tr == nil || tr.ID != k.id || tr.Source != k.src {
				return
			}
			switch {
			case k.err != "":
				ui.Text(k.err).TooltipTruncated().Style(
					style.Grow(1), style.MinWidth(0), style.FontSize(libraryTextSize(font)),
					style.FixedLineHeight(func() float32 { return rowH }), style.SingleLine(true), style.TextColor(p.accent),
				)
			default:
				a.artistLinks(tr, p.muted, p.text).TooltipTruncated().Style(
					style.Grow(1), style.MinWidth(0), style.FontSize(libraryTextSize(font)),
					style.FixedLineHeight(func() float32 { return rowH }), style.SingleLine(true),
				)
			}
		})
	})
}

func (a *app) npLikeButton(tr *music.Track, size float32) {
	lib := a.trackLib(tr)
	if !lib.canLike(tr) {
		return
	}
	track := *tr
	a.wantLike(&track)
	liked := func() bool {
		a.watchModel()
		return a.isLiked(&track)
	}
	label := func() string {
		if liked() {
			return T("Unlike")
		}
		return T("Like")
	}
	b := a.barButton(nil, T("Like"), size, liked).Key("like").Label(label).Tooltip(label)
	b.Children(func() {
		ui.DynamicOn(liked, func(on bool) {
			icon := iconHeart
			if on {
				icon = iconHeartFill
			}
			ui.Icon(icon).Style(style.Width(16), style.Height(16))
		})
	})
	b.OnClick(func() { a.toggleLike(&track) })
}

func (a *app) npMoreButton(tr *music.Track, size float32) {
	b := a.barButton(iconMore, T("More"), size, nil).Key("more")
	b.Menu(a.songItems(tr, ""))
}

func (a *app) npClockTick() *ui.Signal[uint64] {
	c := ui.Current()
	tick := ui.NewSignal(uint64(0))
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	})
	ui.Effect(func() {
		a.watchPlay()
		tick.Get()
		active := c.WindowActive().Get()
		visible := a.watchVisible()
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if a.pl.Playing() && active && visible {
			cancel = c.After(250*time.Millisecond, func() {
				cancel = nil
				tick.Set(tick.Peek() + 1)
			})
		}
	})
	return tick
}

func (a *app) npControls(l npLayout, p palette) {
	tick := a.npClockTick()
	ui.Column().Key("np-controls").Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(0), style.NoShrink(true)).Children(func() {
		s := a.scrubber(&a.npScrub, p.controlBorder, p.accent, 28, p.accent, true).Key("np-scrub").Style(style.Width(style.Fill))
		s.Disabled(func() bool {
			a.watchPlay()
			return a.pl.Current() == nil || a.pl.Duration() <= 0
		})
		ui.Box().Style(style.Height(2))
		ui.Row().Style(style.Height(l.clockLine), style.MinWidth(0), style.Align(style.Center), style.Gap(4)).Children(func() {
			ui.Text(func() string {
				a.watchPlay()
				tick.Get()
				return clock(a.pl.Position())
			}).Style(
				style.FontSize(libraryTextSize(12)), style.FixedLineHeight(func() float32 { return l.clockLine }),
				style.FontFeatures("tnum"), style.TextColor(p.muted), style.Width(l.clockW), style.NoShrink(true),
				style.SingleLine(true),
			)
			ui.Spacer()
			if l.leftW >= 320 || l.scale <= 1.5 {
				ui.DynamicOn(func() *music.Stream {
					a.watchPlay()
					return a.pl.Stream()
				}, func(st *music.Stream) {
					a.qualityBadge(st)
				})
			}
			ui.Spacer()
			ui.Text(func() string {
				a.watchPlay()
				tick.Get()
				if a.pl.Loading() {
					return T("Buffering…")
				}
				return "-" + clock(max(0, a.pl.Duration()-a.pl.Position()))
			}).Style(
				style.FontSize(libraryTextSize(12)), style.FixedLineHeight(func() float32 { return l.clockLine }),
				style.FontFeatures("tnum"), style.TextColor(p.muted), style.MinWidth(l.clockW), style.NoShrink(true),
				style.SingleLine(true),
			)
		})
		ui.Box().Style(style.Height(8))
		ui.Row().Style(style.Height(44), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			a.barTransport()
		})
		ui.Box().Style(style.Height(4))
		a.npVolumeRow(l, p)
	})
}

func (a *app) qualityBadge(st *music.Stream) {
	if st == nil || st.Quality != "lossless" && st.Type != "flac" && st.Type != "wav" {
		return
	}
	p := a.pal
	ui.Text(T("Lossless")).Style(
		style.FontSize(libraryTextSize(9.5)), style.LineHeight(1.2), style.FontWeight(600), style.LetterSpacing(0.3),
		style.TextColor(p.muted), style.Padding(2, 6), style.Radius(4),
		style.BorderWidth(1), style.BorderColor(p.controlBorder), style.Background(p.surface),
		style.SingleLine(true), style.NoShrink(true),
	)
}

func (a *app) npVolumeRow(_ npLayout, p palette) {
	label := func() string {
		a.watchPlay()
		a.watchModel()
		if a.volume == 0 {
			return T("Unmute")
		}
		return T("Mute")
	}
	ui.Row().Style(style.Height(28), style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(4)).Children(func() {
		b := a.barButton(nil, T("Mute"), 32, func() bool {
			a.watchModel()
			return a.volume == 0
		}).Key("np-mute").Label(label).Tooltip(label)
		b.Children(func() {
			ui.DynamicOn(func() *ui.SVG {
				a.watchPlay()
				a.watchModel()
				return volumeIcon(a.volume)
			}, func(ic *ui.SVG) {
				ui.Icon(ic).Style(style.Width(16), style.Height(16))
			})
		})
		b.OnClick(func() {
			a.toggleMute()
			a.playChanged()
			a.modelChanged()
		})
		b.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev) })

		volSig := ui.NewSignal(a.volume)
		hovered, pressed := ui.NewSignal(false), ui.NewSignal(false)
		s := ui.SliderBase(volSig, 0.0, 1.0).Key("np-volume").Label(T("Volume")).Style(
			style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(28),
		).FocusRing(true).FocusRingOffset(0)
		s.OnChange(func() {
			a.setVolume(volSig.Peek())
			a.playChanged()
			a.modelChanged()
		})
		s.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev) })
		s.OnHover(hovered.Set)
		s.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					pressed.Set(true)
				}
			case ui.PointerRelease, ui.PointerCancel:
				pressed.Set(false)
			}
		})
		ui.Watch(func() float64 {
			a.watchPlay()
			a.watchModel()
			return a.volume
		}, func(v, _ float64) {
			if volSig.Peek() != v {
				volSig.Set(v)
			}
			s.Repaint()
		})
		ui.Effect(func() {
			hovered.Get()
			pressed.Get()
			s.FocusVisible()
			s.Repaint()
		})
		s.Draw(func(pt *ui.Painter, r ui.Rect) {
			const inset, track = float32(6), float32(4)
			x := r.X + inset
			w := max(0, r.W-2*inset)
			v := clamp01(float32(volSig.Peek()))
			y := r.Y + (r.H-track)/2
			head := x + w*v
			pt.Fill(ui.Rect{X: x, Y: y, W: w, H: track}, p.controlBorder, track/2)
			pt.Fill(ui.Rect{X: x, Y: y, W: max(track, head-x), H: track}, p.accent, track/2)
			knob := float32(8)
			fill := p.raised
			if hovered.Peek() || pressed.Peek() || s.FocusVisible() {
				knob = 12
				if pressed.Peek() {
					fill = p.accent
				}
			}
			k := ui.Rect{X: head - knob/2, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}
			pt.Fill(k, fill, knob/2)
			pt.Border(k, p.controlBorder, 1, knob/2)
		})
	})
}

func (a *app) npTabStrip(l npLayout, p palette, queueList **ui.ListElement[queueRowItem, int]) {
	c := ui.Current()
	tabScroll := ensureScroll(&a.npTabScroll)
	var scrollEl ui.Element
	ui.Row().Key("np-tabs").Style(
		style.Height(l.tabH), style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(2),
	).Children(func() {
		sv := ui.ScrollView().Key("np-tab-scroll").Style(
			style.Direction(style.Horizontal), style.Overflow(style.ScrollX),
			style.Height(l.tabH), style.Grow(1), style.Basis(0), style.MinWidth(0),
		).Scrollbars(false).TrackScroll(tabScroll)
		scrollEl = sv
		sv.Children(func() {
			ui.Row().Style(style.Height(l.tabH), style.Gap(2), style.Align(style.Center)).Children(func() {
				ui.For(func() []npTab {
					a.watchModel()
					a.watchPlay()
					return a.npTabs()
				}, func(t npTab) int { return t.pane }, func(t npTab) {
					a.npPaneTab(l, p, t, c, scrollEl, tabScroll)
				})
			})
		})
		ui.DynamicOn(func() int {
			a.watchModel()
			a.watchPlay()
			return a.npPane
		}, func(pane int) {
			a.npPaneTools(l, p, pane, queueList)
		})
	})
}

func (a *app) npPaneTab(l npLayout, p palette, t npTab, c *ui.Context, scrollEl ui.Element, tabScroll *ui.ScrollState) {
	selected := func() bool {
		a.watchModel()
		return a.npPane == t.pane
	}
	pad := max(float32(4), 8/max(l.scale, 1))
	b := ui.ButtonBase().Key(t.pane).Label(t.label).AccessSelected(selected).Style(
		style.Height(32), style.Padding(0, pad), style.Gap(2), style.NoShrink(true),
		style.Radius(uiControlRadius), style.Align(style.Center), style.Justify(style.Center),
		style.Background(func() style.Color {
			if selected() {
				return p.selected
			}
			return style.Transparent
		}),
		style.TextColor(func() style.Color {
			if selected() {
				return p.accent
			}
			return p.muted
		}),
		style.Hover(style.Background(p.hover)), style.Pressed(style.Background(p.press)),
	).FocusRingOffset(-2)
	b.Children(func() {
		fgFn := func() style.Color {
			if selected() {
				return p.accent
			}
			return p.muted
		}
		if t.pane != paneComments {
			ui.Text(t.label).Style(
				style.FontSize(libraryTextSize(13)), style.LineHeight(1.2), style.FontWeight(600),
				style.SingleLine(true), style.TextColor(fgFn),
			)
			return
		}
		ui.Text(t.label).Style(
			style.FontSize(libraryTextSize(13)), style.LineHeight(1.2), style.FontWeight(600),
			style.SingleLine(true), style.TextColor(fgFn),
		)
		rollCount(&a.tabCount, func() int {
			a.watchModel()
			a.watchPlay()
			return a.commentCount()
		}, fgFn, l.scale)
	})
	b.OnClick(func() { a.choosePane(t.pane) })
	var revealCancel func()
	ui.OnCleanup(func() {
		if revealCancel != nil {
			revealCancel()
			revealCancel = nil
		}
	})
	ui.Watch(b.FocusVisible, func(on, _ bool) {
		if revealCancel != nil {
			revealCancel()
			revealCancel = nil
		}
		if !on {
			return
		}
		revealCancel = c.After(time.Millisecond, func() {
			revealCancel = nil
			if !b.FocusVisible() {
				return
			}
			lb, sb := b.LayoutBounds(), scrollEl.Bounds()
			if lb.W <= 0 || sb.W <= 0 {
				return
			}
			x := tabScroll.X()
			switch {
			case lb.X < sb.X:
				x -= sb.X - lb.X
			case lb.X+lb.W > sb.X+sb.W:
				x += lb.X + lb.W - (sb.X + sb.W)
			}
			x = min(max(0, x), tabScroll.MaxX())
			if x != tabScroll.X() {
				tabScroll.ScrollTo(x, 0)
			}
		})
	})
}

func (a *app) npPaneTools(l npLayout, p palette, pane int, queueList **ui.ListElement[queueRowItem, int]) {
	switch pane {
	case paneStage:
		ui.Row().Style(style.Height(l.tabH), style.NoShrink(true), style.Align(style.Center)).Children(func() {
			a.stageStyleButton()
		})
	case paneQueue:
		ui.Row().Style(style.Height(l.tabH), style.NoShrink(true), style.Align(style.Center), style.Gap(4)).Children(func() {
			type queueToolsKey struct {
				count   int
				at      int
				radio   string
				hasList bool
			}
			ui.DynamicOn(func() queueToolsKey {
				a.watchModel()
				a.watchPlay()
				order, at := a.pl.PlayOrder()
				return queueToolsKey{count: len(order), at: at, radio: a.pl.Radio(), hasList: queueList != nil}
			}, func(k queueToolsKey) {
				order, at := k.count, k.at
				if k.radio == "" && at+1 < order {
					b := a.barButton(iconTrash, T("Clear Upcoming Songs"), 32, nil).Key("clear")
					b.Menu(func(m *ui.Menu) {
						a.styleMenu(m)
						m.Item(T("Clear Upcoming Songs")).OnClick(func() {
							a.queueEdit(func() bool { return a.pl.ClearUpcoming() })
						})
					})
				}
				if at >= 0 {
					atIdx := at
					b := actionIconButton(iconLocate, p.muted, T("Locate Current Song")).Key("locate").Style(style.Width(32), style.Height(32))
					b.OnClick(func() {
						if queueList != nil && *queueList != nil {
							(*queueList).ScrollTo(atIdx, style.Center)
						}
					})
				}
			})
		})
	}
}

// npInsetTabs keeps the tab row at the panel's left edge in stage and wall
// modes, so switching panes never moves the same tab.
func (a *app) npInsetTabs(l npLayout, p palette) {
	inset := float32(0)
	// 宽窗让舞台/墙面标签与右侧面板左缘对齐；窄窗优先保证五个标签完整可读。
	if l.split && l.w >= 1000 {
		inset = l.leftW + l.gap
	}
	ui.Box().Style(style.Width(style.Fill), style.Height(l.tabH), style.MinWidth(0), style.Padding(0, 0, 0, inset)).Children(func() {
		a.npTabStrip(l, p, nil)
	})
}

func (a *app) npPaneContent(l npLayout, p palette, queueList **ui.ListElement[queueRowItem, int]) {
	type paneKey struct {
		pane    int
		trackID string
		src     string
		lang    string
	}
	ui.DynamicOn(func() paneKey {
		a.watchModel()
		a.watchPlay()
		k := paneKey{pane: a.npPane, lang: a.settings.Language}
		if tr := a.pl.Current(); tr != nil {
			k.trackID, k.src = tr.ID, tr.Source
		}
		return k
	}, func(pk paneKey) {
		tr := a.pl.Current()
		if tr == nil {
			return
		}
		switch pk.pane {
		case paneLyrics:
			a.lyricsPane(tr)
		case paneComments:
			a.commentsPane(tr)
		case paneShow:
			a.showPane(tr)
		case paneCaptions:
			a.captionsPane(tr, l.bodyH)
		default:
			a.queuePane(l, queueList)
		}
	})
}

func (a *app) npBottomBar(l npLayout, p palette) {
	pl := a.pl
	tick := a.npClockTick()
	ui.Column().Key("np-bottom-bar").Style(
		style.Width(style.Fill), style.Height(l.bottomBarH), style.NoShrink(true), style.MinWidth(0), style.Gap(0),
	).Children(func() {
		s := a.scrubber(&a.npScrub, p.controlBorder, p.accent, 28, p.accent, true).Key("np-scrub").Style(style.Width(style.Fill))
		s.Disabled(func() bool {
			a.watchPlay()
			return pl.Current() == nil || pl.Duration() <= 0
		})
		ui.Box().Style(style.Height(8))
		rowH := l.bottomBarH - 36
		ui.Row().Style(style.Height(rowH), style.Width(style.Fill), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.DynamicOn(func() npTrackKey {
					a.watchModel()
					a.watchPlay()
					return a.currentTrackKey()
				}, func(k npTrackKey) {
					if !k.has {
						return
					}
					tr := pl.Current()
					if tr == nil {
						return
					}
					a.cover(tr.Album.ImageURL, 96, 40, 8).Style(style.NoShrink(true))
					ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(1)).Children(func() {
						ui.Text(tr.Name).TooltipTruncated().Style(
							style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(13)),
							style.FixedLineHeight(libLineH(17, l.scale)), style.FontWeight(600),
							style.SingleLine(true), style.TextColor(p.text),
						)
						errText := func() string {
							a.watchPlay()
							a.watchModel()
							return pl.Err()
						}
						ui.DynamicOn(func() string {
							return errText()
						}, func(err string) {
							if err != "" {
								ui.Text(err).TooltipTruncated().Style(
									style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(11.5)),
									style.FixedLineHeight(libLineH(15, l.scale)), style.SingleLine(true), style.TextColor(p.accent),
								)
								return
							}
							ui.DynamicOn(func() npTrackKey {
								a.watchModel()
								a.watchPlay()
								return a.currentTrackKey()
							}, func(k npTrackKey) {
								if !k.has {
									return
								}
								if tr := pl.Current(); tr != nil {
									a.artistLinks(tr, p.muted, p.text).TooltipTruncated().Style(
										style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(11.5)),
										style.FixedLineHeight(libLineH(15, l.scale)), style.SingleLine(true),
									)
								}
							})
						})
					})
					ui.Row().Style(style.NoShrink(true), style.Gap(4), style.Align(style.Center)).Children(func() {
						a.npLikeButton(tr, 32)
						a.npMoreButton(tr, 32)
					})
				})
			})
			a.barTransport()
			ui.Text(func() string {
				a.watchPlay()
				tick.Get()
				if pl.Loading() {
					return T("Buffering…")
				}
				return clock(pl.Position()) + " / " + clock(pl.Duration())
			}).Style(
				style.FontSize(libraryTextSize(12)), style.FixedLineHeight(func() float32 { return l.clockLine }),
				style.FontFeatures("tnum"), style.TextColor(p.muted),
				style.NoShrink(true), style.SingleLine(true),
			)
		})
	})
}

func libLineH(base, scale float32) func() float32 {
	return func() float32 { return float32(math.Ceil(float64(base * scale))) }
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

// choosePane 选择标签，并记住歌词或舞台选择供下一首使用。
func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.saveSettings()
	}
	a.modelChanged()
}

// radioChip 显示电台名，点击标签或关闭按钮退出电台但继续播放当前歌曲。
func (a *app) radioChip(name string) {
	p := a.pal
	exit := Tf("Leave %s", radioLabel(name))
	chip := ui.ButtonBase().Key("radio-chip").Style(
		style.Gap(4), style.Padding(2, 6), style.Radius(uiControlRadius),
		style.Align(style.Center), style.AlignSelf(style.Start), style.NoShrink(true),
		style.Background(p.surface), style.BorderWidth(1), style.BorderColor(p.hairline),
		style.TextColor(p.muted),
		style.Hover(style.Background(p.hover), style.TextColor(p.text)),
		style.Pressed(style.Background(p.press)),
	).Label(exit).Tooltip(exit)
	chip.Children(func() {
		ui.Icon(iconRadio).Style(style.Width(12), style.Height(12))
		// 广播名与歌手共享副信息行；高缩放下给歌手留出可读宽度，完整名称留给 Tooltip。
		ui.Text(radioLabel(name)).Style(style.FontSize(func() float32 {
			return min(float32(12.5), libraryTextSize(11.5)())
		}), style.FontWeight(600), style.SingleLine(true))
		ui.Icon(iconX).Style(style.Width(11), style.Height(11))
	})
	chip.OnClick(func() {
		a.exitRadio()
	})
}

func (a *app) lyricsPane(tr *music.Track) {
	c := ui.Current()
	pl := a.pl
	p := a.pal
	q := a.startQuiet(func() *music.Track { return pl.Current() }, pl.Lyrics)
	topFn := func() float32 { return c.Size().Get().Height * 0.18 }

	lineTick := ui.NewSignal(uint64(0))
	var lineCancel func()
	ui.OnCleanup(func() {
		if lineCancel != nil {
			lineCancel()
			lineCancel = nil
		}
	})
	ui.Effect(func() {
		a.watchModel()
		a.watchPlay()
		lineTick.Get()
		active := c.WindowActive().Get()
		if lineCancel != nil {
			lineCancel()
			lineCancel = nil
		}
		lines, _ := pl.Lyrics()
		if len(lines) == 0 || !pl.Playing() || !active {
			return
		}
		pos := pl.Position()
		cur := lyrics.Index(lines, pos)
		var next time.Duration
		// 下一行开始时重绘。
		if cur+1 < len(lines) {
			next = max(time.Millisecond, lines[cur+1].At-pos+20*time.Millisecond)
		}
		// 当前行有逐字时间戳时，在字高亮变化时刷新。
		if cur >= 0 && len(lines[cur].Words) > 0 {
			for _, wd := range lines[cur].Words {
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
		}
		if next > 0 {
			lineCancel = c.After(next, func() {
				lineCancel = nil
				lineTick.Set(lineTick.Peek() + 1)
			})
		}
	})

	type lyricsMode struct {
		first  *lyrics.Line
		count  int
		loaded bool
	}
	ui.DynamicOn(func() lyricsMode {
		a.watchModel()
		a.watchPlay()
		lines, loaded := pl.Lyrics()
		m := lyricsMode{count: len(lines), loaded: loaded}
		if len(lines) != 0 {
			m.first = &lines[0]
		}
		return m
	}, func(m lyricsMode) {
		if m.count == 0 {
			attrs := []style.Attr{style.Grow(1)}
			if m.loaded {
				attrs = append(attrs, style.Align(style.Center), style.Justify(style.Center))
			}
			col := quietUnder(ui.Column().Style(attrs...), q)
			col.Children(func() {
				if !m.loaded {
					lyricsSkeleton(npShimmer())
					return
				}
				ui.Text(T("No lyrics. Enjoy the music.")).Style(
					style.FontSize(libraryTextSize(22)), style.FontWeight(600), style.TextColor(p.muted),
					style.TextAlign(style.Center),
				)
			})
			a.quietCard(q, topFn)
			return
		}

		if key := tr.Source + "\x00" + tr.ID; a.lyricTrack != key {
			a.lyricTrack, a.lyricAt = key, -2
			a.lyricScroll, a.lyricGlide = ui.NewScrollState(), lyricGlide{}
		}
		scrollState := ensureScroll(&a.lyricScroll)
		lagSig := ui.NewSignal(float32(0))
		glideLoop := ui.OnFrame(func(ui.Frame) bool {
			lag := a.lyricGlide.step(scrollState)
			lagSig.Set(lag)
			return a.lyricGlide.on || a.lyricGlide.pending
		})
		glideLoop.Stop()
		ui.OnCleanup(glideLoop.Stop)

		// 播放位置只驱动当前句的逐字颜色。切行才切换两行的排版，保留
		// 其余行的按钮、焦点和滚动容器，避免按逐字节奏重建整首歌词。
		lines, _ := pl.Lyrics()
		lang := lyrics.Lang(lines)
		position := ui.NewMemo(func() time.Duration {
			a.watchModel()
			a.watchPlay()
			lineTick.Get()
			c.WindowActive().Get()
			return pl.Position()
		})
		current := ui.NewMemo(func() int { return lyrics.Index(lines, position.Get()) })
		scroll := quietUnder(verticalScrollView().Key("lyrics").Style(
			style.Grow(1), style.MinHeight(0),
			style.Dynamic(func() style.Attr {
				return style.Padding(24, 16, c.Size().Get().Height*0.6, 0)
			}),
		).TrackScroll(scrollState), q)

		rows := make([]ui.Element, len(lines))
		var holdingBar bool
		var resumeCancel func()
		cancelResume := func() {
			if resumeCancel != nil {
				resumeCancel()
				resumeCancel = nil
			}
		}
		ui.OnCleanup(cancelResume)
		// 拖动和滚轮操作期间让用户控制视口，暂停时保持阅读位置。
		browse := func() {
			cancelResume()
			resumeCancel = c.After(3*time.Second, func() {
				resumeCancel = nil
				if pl.Playing() && c.WindowActive().Peek() {
					a.lyricAt = -2
				}
			})
		}
		scroll.OnScroll(func(ui.ScrollEvent) bool {
			browse()
			return false
		})
		releaseBar := func() {
			if holdingBar {
				holdingBar = false
				browse()
			}
		}
		scroll.ObserveInput(func(ev ui.InputEvent) {
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button == 0 && ev.X >= scroll.Bounds().W-16 {
					cancelResume()
					holdingBar = true
				}
			case ui.InputPointerUp:
				releaseBar()
			}
		})
		// ObserveInput 仅收到在视口内的松开事件，拖出边界也要恢复计时。
		scroll.OnHover(func(in bool) {
			if !in {
				releaseBar()
			}
		})
		ui.Watch(scrollState.Y, func(_, _ float32) {
			if resumeCancel != nil {
				browse()
			}
		})
		// 在行切换后的布局完成时读取位置，避免在新字号和译文尚未布局时轮询。
		ui.AfterFrame(func() {
			cur := current.Peek()
			if holdingBar || resumeCancel != nil || cur == a.lyricAt || !c.WindowActive().Peek() {
				return
			}
			box := scroll.Bounds()
			if box.H <= 0 {
				return
			}
			target := float32(0)
			if cur >= 0 {
				lb := rows[cur].LayoutBounds()
				offset := min(box.H*0.34, max(float32(0), box.H-lb.H-8))
				target = lb.Y - box.Y + scrollState.Y() - offset
			}
			// 首帧的布局先于 ScrollState 发布，等范围就绪后再记录已跟随的行。
			if target > 0 && scrollState.MaxY() == 0 {
				return
			}
			a.lyricAt = cur
			a.lyricGlide.to(scrollState, min(max(0, target), scrollState.MaxY()))
			glideLoop.Start()
		})

		scroll.Children(func() {
			ui.Column().Style(
				style.Gap(6),
				ui.LivePose(func() style.Transform { return style.Transform{Y: -lagSig.Get()} }),
			).Children(func() {
				for i, l := range lines {
					on := func() bool { return i == current.Get() }
					hovered := ui.NewSignal(false)
					line := ui.ButtonBase().Key(i).Ref(&rows[i]).Style(
						style.Direction(style.Vertical), style.Align(style.Start),
						style.Padding(10, 14, 10, 22), style.Radius(uiControlRadius),
						style.Background(style.Transparent),
						style.Hover(style.Background(p.hover)), style.Pressed(style.Background(p.press)),
					).FocusRingOffset(-2).Label(l.Text).AccessSelected(on)
					line.OnHover(hovered.Set)
					line.Children(func() {
						ui.DynamicOn(on, func(active bool) {
							lyricLine(l, lang, p, active, hovered, position)
						})
					})
					line.OnClick(func() {
						cancelResume()
						a.lyricAt = -2
						pl.Seek(l.At)
						a.playChanged()
					})
				}
			})
		})
		// 壁纸模式下歌词直接滚动裁切在透明面板边缘，避免不透明渐隐条在壁纸上
		// 形成一条与壁纸无关的纯色带。
		if a.wallpaper.bmp == nil {
			a.lyricsEdgeFade(p, topFn, true)
			a.lyricsEdgeFade(p, topFn, false)
		}
		a.quietCard(q, topFn)
	})
}

func lyricLine(l lyrics.Line, lang string, p palette, active bool, hovered *ui.Signal[bool], position *ui.Memo[time.Duration]) {
	size, weight := float32(23), 500
	if active {
		size, weight = 32, 700
		ui.Box().PassThrough(true).Style(
			style.Position(style.Absolute), style.Left(5), style.Top(20),
			style.Width(4), style.Height(28), style.Radius(2), style.Background(p.accent),
		)
	}
	attrs := []style.Attr{
		style.FontSize(libraryTextSize(size)), style.FontWeight(weight),
		style.LineHeight(1.35), style.LetterSpacing(-0.3),
	}
	if active && len(l.Words) > 0 {
		ui.RichText(func() {
			for wi, wd := range l.Words {
				ui.Text(wd.Text).Key(wi).Style(style.TextColor(func() style.Color {
					lit := clamp01(float32((position.Get() - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
					return p.text.Mix(p.accent, lit)
				}))
			}
		}).Key("words").Lang(lang).Style(attrs...)
	} else {
		ui.Text(l.Text).Lang(lang).Style(attrs...).Style(style.TextColor(func() style.Color {
			if active {
				return p.accent
			}
			if hovered.Get() {
				return p.text
			}
			return p.muted
		}))
	}
	if l.Translation != "" {
		color := p.muted
		if active {
			color = p.text
		}
		ui.Text(l.Translation).Style(style.Margin(5, 0, 0, 0), style.FontSize(libraryTextSize(16)), style.FontWeight(500), style.TextColor(color))
	}
}

// lyricsEdgeFade 在歌词滚动区上下添加与纸面同色的渐隐遮罩，让缩放后的滚动裁切不呈现硬切字形。
func (a *app) lyricsEdgeFade(p palette, _ func() float32, top bool) {
	paper := p.paper()
	opaque, clear := paper, paper.Alpha(0)
	stops := []ui.GradientStop{{Color: opaque, At: 0}, {Color: clear, At: 1}}
	layout := []style.Attr{style.Position(style.Absolute), style.Left(0), style.Right(14), style.Height(44)}
	if top {
		layout = append(layout, style.Top(0))
	} else {
		layout = append(layout, style.Bottom(0))
		stops = []ui.GradientStop{{Color: clear, At: 0}, {Color: opaque, At: 1}}
	}
	ui.Box().Style(layout...).Style(ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: stops})).IgnoreInput(true).PassThrough(true)
}

func ifBool(b bool, yes, no int) int {
	if b {
		return yes
	}
	return no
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
func (a *app) timedLines(scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, st linesStyle, foot func()) {
	pl := a.pl
	p := a.pal
	scrollState := ensureScroll(&a.lyricScroll)
	var active ui.Element
	lang := lyrics.Lang(lines)
	scroll.Children(func() {
		ui.Column().Style(style.Gap(6)).Children(func() {
			for i, l := range lines {
				l := l
				on := i == cur
				line := ui.ButtonBase().Key(i).Style(
					style.Direction(style.Vertical), style.Align(style.Start),
					style.Padding(8, 12), style.Radius(12), style.Gap(4),
					style.Background(style.Transparent),
					style.Hover(style.Background(p.hover)), style.Pressed(style.Background(p.press)),
				).FocusRingOffset(-2).Label(l.Text).AccessSelected(on)
				line.Children(func() {
					text := ui.Column().Style(
						style.Align(style.Start), style.Gap(6),
						style.Opacity(func() float32 {
							if st.quiet {
								return quietFaded
							}
							return 1
						}),
					)
					fg := func() style.Color {
						if on {
							return p.accent
						}
						return p.muted
					}
					text.Children(func() {
						if on && len(l.Words) > 0 {
							ui.RichText(func() {
								for wi, wd := range l.Words {
									lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
									ui.Text(wd.Text).Key(wi).Style(style.TextColor(p.text.Mix(p.accent, lit)))
								}
							}).Key("words").Lang(lang).Style(
								style.FontSize(libraryTextSize(st.size)), style.FontWeight(style.Weight(st.weight)),
								style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4),
							)
						} else {
							ui.Text(l.Text).Lang(lang).Style(
								style.FontSize(libraryTextSize(st.size)), style.FontWeight(style.Weight(st.weight)),
								style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4), style.TextColor(fg),
							)
						}
						if l.Translation != "" {
							ui.Text(l.Translation).Style(
								style.FontSize(libraryTextSize(17)), style.FontWeight(600), style.TextColor(p.muted),
							)
						}
					})
				})
				line.OnClick(func() {
					pl.Seek(l.At)
					a.playChanged()
				})
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	// 切行时将当前行滚到视口中央；ScrollIntoView 在行尚未布局时会等到下一帧，
	// 不再像旧实现那样在 LayoutBounds 为零时直接放弃跟随。
	if cur != a.lyricAt {
		if cur >= 0 && active.Valid() {
			active.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center})
		} else if cur < 0 {
			scrollState.ScrollTo(0, 0)
		}
		a.lyricAt = cur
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
func (g *lyricGlide) to(s *ui.ScrollState, target float32) {
	c := ui.Current()
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(ui.Untrack(s.Y)) + lag
	g.target, g.pending = target, true
	g.on = !ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
	g.start, g.a = now, shown-float64(target)
	g.b = v + lyricOmega*g.a
}

// step 返回本帧剩余位移；用户滚动立即接管。
func (g *lyricGlide) step(s *ui.ScrollState) float32 {
	c := ui.Current()
	justSet := g.pending
	if g.pending {
		s.ScrollTo(0, g.target)
		g.set, g.pending = g.target, false
	}
	if !g.on {
		return 0
	}
	lag, v := g.at(c.Now())
	if !justSet && math.Abs(float64(s.Y()-g.set)) > 0.5 {
		// 用户接管时，将偏移同步到实际显示位置。
		s.ScrollTo(0, max(0, min(s.Y()+float32(lag), s.MaxY())))
		g.on = false
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	return float32(lag)
}

type queueRowItem struct {
	orderIdx int
	trackIdx int
	track    music.Track
	playing  bool
	mixed    bool
}

type queueMetrics struct {
	scale           float32
	titleFont       float32
	subFont         float32
	durationFont    float32
	durationWidth   float32
	titleSlotHeight float32
	subSlotHeight   float32
	rowHeight       float32
}

func queueMetricsAt(scale float32) queueMetrics {
	if scale <= 0 {
		scale = 1
	}
	k := queueMetrics{
		scale:           scale,
		titleFont:       14 * scale,
		subFont:         12.5 * scale,
		durationFont:    12.5 * scale,
		durationWidth:   52 * scale,
		titleSlotHeight: 14 * scale * 1.35,
		subSlotHeight:   12.5 * scale * 1.3,
	}
	k.rowHeight = max(float32(52), 2*8+3+k.titleSlotHeight+k.subSlotHeight)
	return k
}

// queuePane 按播放顺序列出完整队列并标记当前曲目，点击播放但不重置列表。
func (a *app) queuePane(l npLayout, listOut **ui.ListElement[queueRowItem, int]) {
	p := a.pal
	pl := a.pl
	scrollState := ensureScroll(&a.queueScroll)
	km := queueMetricsAt(l.scale)

	list := ui.List(func() []queueRowItem {
		a.watchModel()
		a.watchPlay()
		order, at := pl.PlayOrder()
		queue := pl.Queue()
		mixed := false
		for _, tr := range queue {
			if tr.Source != queue[0].Source {
				mixed = true
				break
			}
		}
		items := make([]queueRowItem, len(order))
		for r, i := range order {
			items[r] = queueRowItem{
				orderIdx: r,
				trackIdx: i,
				track:    queue[i],
				playing:  r == at,
				mixed:    mixed,
			}
		}
		return items
	}, func(it queueRowItem) int { return it.trackIdx }, func(it queueRowItem, _ ui.ListRow) {
		tr := it.track
		i := it.trackIdx
		playing := it.playing
		items := a.queueItems(tr, i)
		tip := tr.Name
		if names := tr.ArtistNames(); names != "" {
			tip += " · " + names
		}
		hovered := ui.NewSignal(false)
		reason := ""
		if tr.Unavailable {
			reason = T("This song isn't available")
		}
		var root ui.Element
		root = ui.Box().Key(i).Group().Style(
			style.Width(style.Fill), style.MinWidth(0), style.Radius(uiControlRadius),
			style.Background(func() style.Color {
				if playing {
					return p.selected
				}
				if hovered.Get() {
					return p.hover
				}
				return style.Transparent
			}),
		)
		root.OnHover(hovered.Set)
		root.ContextMenu(items)
		root.OnClick(func() {
			if !tr.Unavailable && !playing {
				pl.Jump(i)
				a.playChanged()
				a.modelChanged()
			}
		})
		root.Children(func() {
			play := ui.ButtonBase().Key("play").Label(tr.Name).Tooltip(tip).Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				style.Padding(0), style.Radius(uiControlRadius), style.Background(style.Transparent),
				style.Disabled(style.Opacity(1)),
			).AccessSelected(playing).FocusRingOffset(-2)
			if tr.Unavailable {
				play.Disabled(true).Tooltip(reason)
			}
			play.OnClick(func() {
				if !tr.Unavailable && !playing {
					pl.Jump(i)
					a.playChanged()
					a.modelChanged()
				}
			})
			ui.Row().PassThrough(true).Style(
				style.Width(style.Fill), style.MinWidth(0), style.MinHeight(km.rowHeight),
				style.Padding(8, 10), style.Gap(10), style.Align(style.Center),
			).Children(func() {
				a.cover(tr.Album.ImageURL, 96, 38, 6).Style(style.NoShrink(true))
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Text(tr.Name).TooltipTruncated().Style(
						style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(14)),
						style.LineHeight(1.35), style.FontWeight(500), style.SingleLine(true),
						style.TextColor(func() style.Color {
							if playing {
								return p.accent
							}
							return p.text
						}),
					)
					if tr.Unavailable {
						ui.Text(reason).TooltipTruncated().Style(
							style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(12.5)),
							style.LineHeight(1.3), style.SingleLine(true), style.TextColor(p.accent),
						)
					} else {
						a.artistLinks(&tr, p.muted, p.text).TooltipTruncated().Style(
							style.Width(style.Fill), style.MinWidth(0), style.FontSize(libraryTextSize(12.5)),
							style.LineHeight(1.3), style.SingleLine(true),
						)
					}
				})
				ui.Box().Style(style.Width(20), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					if playing {
						ui.Icon(iconPlay).Style(style.Width(12), style.Height(12), style.TextColor(p.accent)).Label(T("Current Song"))
					}
				})
				if it.mixed {
					name := tr.Source
					if lib := a.libOf(tr.Source); lib != nil {
						name = T(lib.src.Info().Name)
					}
					ui.Text(name).TooltipTruncated().Style(
						style.FontSize(libraryTextSize(10)), style.TextColor(p.muted),
						style.SingleLine(true), style.MaxWidth(libraryTextSize(68)),
					)
				}
				ui.Text(clock(tr.Length())).Style(
					style.FontSize(libraryTextSize(12.5)), style.FontFeatures("tnum"), style.TextColor(p.muted),
					style.Width(libraryTextSize(52)), style.NoShrink(true), style.SingleLine(true), style.TextAlign(style.End),
				)
				b := a.barButton(iconMore, Tf("Queue Actions: %s", tr.Name), 28, nil).Key("more")
				b.Menu(items)
			})
		})
	}).RowHeight(km.rowHeight).Style(
		style.Grow(1), style.MinHeight(0), style.Width(style.Fill),
		style.Padding(4, 0, 48, 0), style.Gap(2),
	)
	list.Key("queue").KeepScrollbars(true).TrackScroll(scrollState)
	if listOut != nil {
		*listOut = list
	}
	ui.OnCleanup(func() {
		if listOut != nil && *listOut == list {
			*listOut = nil
		}
	})

	// 首次打开将当前曲目放到顶部，之后仅滚动必要距离使其可见。
	scrollToPlaying := func() {
		_, at := pl.PlayOrder()
		if at >= 0 && at != a.queueAt {
			if a.queueAt < 0 {
				list.ScrollTo(at, style.Start)
			} else {
				list.ScrollTo(at, 0)
			}
			a.queueAt = at
		}
	}
	untrack(scrollToPlaying)
	ui.Watch(func() int {
		a.watchModel()
		a.watchPlay()
		_, at := pl.PlayOrder()
		return at
	}, func(_, _ int) {
		scrollToPlaying()
	})
}
