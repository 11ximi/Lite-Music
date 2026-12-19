package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

var white = style.RGB(255, 255, 255)

// npSpring 控制播放页滑入、从播放器封面展开及下拉回弹。
var npSpring = ui.SpringOptions{Duration: 340 * time.Millisecond}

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
				dragging = true
				startY = ev.Window.Y
				lastY = ev.Window.Y
				lastTime = c.Now()
				vy = 0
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
				a.npPull = ev.Window.Y - startY
				h := max(c.Size().Peek().Height, 1)
				sh := ui.Rubberband(a.npPull, 0, h, h)
				pullAnim.Jump(sh)
				a.npShift = sh
				if !a.npHeld {
					a.npHeld = true
					a.modelChanged()
				}
			case ui.PointerRelease, ui.PointerCancel:
				if !dragging {
					return
				}
				dragging = false
				wasHeld := a.npHeld
				a.npHeld = false
				h := max(c.Size().Peek().Height, 1)
				if ev.Kind == ui.PointerRelease && openSig.Peek() {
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
	return ui.Rect{X: mainContentLeft() + shellBorder + 16, Y: h - shellInset - shellBorder - k.height + 4 + (k.top-48)/2, W: 48, H: 48}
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

// npBreathe 在页面打开时平滑调整封面呼吸缩放；飞入或飞出播放器时直接匹配实际封面尺寸。
func (a *app) npBreathe(e ui.Element, scaleFn func() float32) {
	breathe := ui.AnimateTo(scaleFn, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
	e.Style(ui.LivePose(func() style.Transform {
		t := a.npTGet()
		if t < 1 && !a.npStill {
			sc := lerp(1, scaleFn(), clamp01(t))
			return style.Transform{Scale: sc}
		}
		return style.Transform{Scale: breathe.Get()}
	}))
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
			return style.Transform{Y: 24 * (1 - k)}
		}),
	)
}

func (a *app) nowPlayingView() {
	c := ui.Current()
	pl := a.pl
	type artTint struct {
		shown *artwork
		tint  style.Color
	}
	artTintMemo := ui.NewMemo(func() artTint {
		a.watchModel()
		a.watchPlay()
		tr := pl.Current()
		if tr == nil {
			return artTint{tint: style.RGB(120, 120, 130)}
		}
		art := a.art.get(sized(tr.Album.ImageURL, 600), true)
		// 新封面加载期间保持上一首配色，避免切歌间变灰。
		shown := art
		if art == nil && tr.Album.ImageURL != "" {
			shown = a.npArt
		}
		a.npArt = shown
		tint := style.RGB(120, 120, 130)
		if shown != nil && !shown.failed {
			tint = shown.tint
		}
		return artTint{shown: shown, tint: tint}
	})
	accentFn := func() style.Color {
		return artTintMemo.Get().tint.Mix(white, 0.45)
	}

	pointerIn := ui.NewSignal(false)
	root := ui.Box().Key("now-playing").Style(
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Background(func() style.Color {
			// 靠近播放器时仅保留封面，其余内容透明。
			bg := style.Hex("#0b0b0d")
			if t := a.npTGet(); t < 1 && !a.npStill {
				bg = bg.Alpha(smoothstep(0, 0.35, t))
			}
			return bg
		}),
		style.TextColor(white),
	)
	// 指针在窗口内即视为悬停播放页。
	root.OnHover(func(in bool) { pointerIn.Set(in) })
	root.OnPointerMove(func(float32, float32) { pointerIn.Set(true) })

	root.Children(func() {
		// 背景颜色随封面展开向外扩散。
		bloom := ui.Box().Key("bloom").Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			ui.LiveOpacity(func() float32 {
				if t := a.npTGet(); t < 1 && !a.npStill {
					return smoothstep(0.05, 0.55, t)
				}
				return 1
			}),
			ui.LivePose(func() style.Transform {
				t := a.npTGet()
				if t >= 1 || a.npStill {
					return style.Transform{}
				}
				sz := c.Size().Get()
				w, h := max(sz.Width, 1), max(sz.Height, 1)
				from := a.npFromRect(w, h)
				sc := 1 + 0.3*(1-clamp01(t))
				return style.Transform{
					Scale:   sc,
					OriginX: style.Frac((from.X + from.W/2) / w),
					OriginY: style.Frac((from.Y + from.H/2) / h),
				}
			}),
		).PassThrough(true)
		bloom.Children(func() {
			ui.DynamicOn(artTintMemo.Get, func(at artTint) {
				a.backdrop(at.shown, at.tint)
			})
		})
		// 背景也使用定位布局，前景需同样定位以保证绘制顺序。
		ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).Children(func() {
			a.nowPlayingBody(accentFn, pointerIn)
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

func (a *app) nowPlayingBody(accentFn func() style.Color, pointerIn *ui.Signal[bool]) {
	c := ui.Current()
	pl := a.pl
	ui.Watch(func() uint64 {
		return a.watchModel() ^ (a.watchPlay() << 1)
	}, func(_, _ uint64) {
		a.syncNowPlayingPane(pl.Current())
	})

	// 顶部区域可拖动窗口，关闭箭头与标签栏仅在指针位于窗口内时显示。
	a.npRise(ui.Row().Style(
		style.Height(func() style.Length { return style.Px(topBarOf(c)) }),
		style.Justify(style.Center), style.Align(style.Center),
	).DragWindow(), 0).Children(func() {
		reveal(ui.Box().Key("close-reveal"), pointerIn).Children(func() {
			iconButton(iconDown, 22, white.Alpha(0.7), T("Close")).Key("close").OnClick(func() {
				a.nowPlaying = false
				a.modelChanged()
			})
		})
	})

	const (
		modeSplit = iota
		modeStage
		modeWall
	)
	ui.DynamicOn(func() int {
		// 面板在前面的 Watch apply 中按当前歌曲同步，这里只读取结果。
		a.watchModel()
		a.watchPlay()
		switch a.npPane {
		case paneStage:
			return modeStage
		case paneWall:
			return modeWall
		default:
			return modeSplit
		}
	}, func(mode int) {
		if mode == modeStage {
			// 舞台铺满页面，底部仅留紧凑控制栏。
			a.npRise(reveal(npTabsRow(), pointerIn), 0).Children(func() {
				a.paneTabs()
				a.stageStyleButton()
			})
			ui.DynamicOn(accentFn, func(accent style.Color) {
				tr := pl.Current()
				if tr == nil {
					return
				}
				a.stage(tr, accent)
			})
			a.stageBar(accentFn)
			return
		}
		if mode == modeWall {
			// 封面墙也铺满页面，当前歌曲信息置于其上。
			a.wallPane(accentFn, pointerIn)
			return
		}

		// 分栏模式：左侧封面与控制，右侧歌词/队列/评论/节目面板。
		coverSizeFn := func() float32 {
			sz := c.Size().Get()
			side := float32(math.Min(float64(sz.Width)*0.36, 440))
			// 封面上方留出标签栏，与封面墙当前歌曲位置对齐。
			return min(side, sz.Height-436)
		}
		sideFn := func() float32 {
			// 信息列与封面等宽，统一左边缘，同时保证控制栏最小宽度。
			return max(coverSizeFn(), 280)
		}

		clockTick := ui.NewSignal(uint64(0))
		var clockCancel func()
		ui.OnCleanup(func() {
			if clockCancel != nil {
				clockCancel()
				clockCancel = nil
			}
		})
		ui.Effect(func() {
			a.watchPlay()
			clockTick.Get()
			if clockCancel != nil {
				clockCancel()
				clockCancel = nil
			}
			if pl.Playing() {
				clockCancel = c.After(250*time.Millisecond, func() {
					clockCancel = nil
					clockTick.Set(clockTick.Peek() + 1)
				})
			}
		})

		a.npRise(reveal(npTabsRow(), pointerIn), 0).Children(func() { a.paneTabs() })
		ui.Row().Style(
			style.Grow(1),
			style.Dynamic(func() style.Attr {
				padX := npSideX(c.Size().Get().Width)
				return style.Padding(0, padX, 44, padX)
			}),
			style.Gap(72), style.Align(style.Stretch),
		).Children(func() {
			ui.Column().Style(
				style.Width(func() style.Length { return style.Px(sideFn()) }),
				style.Gap(0),
			).Children(func() {
				// 信息列居中但不高于 npCoverTop；电台标签等额外内容向下挤控制区，避免封面贴近顶部标签。
				ui.Box().Key("over-cover").Style(style.Grow(1), style.Basis(0), style.MinHeight(npCoverTop))
				// 封面随页面展开从播放器飞入。
				a.npMorph(ui.Box().Key("cover-morph").Style(
					style.Width(func() style.Length { return style.Px(coverSizeFn()) }),
					style.Height(func() style.Length { return style.Px(coverSizeFn()) }),
					style.AlignSelf(style.Start),
				)).Children(func() {
					a.npCover(coverSizeFn)
				})

				a.npRise(ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(36, 0, 18, 0)), 1).Children(func() {
					ui.DynamicOn(func() uint64 {
						return a.watchModel() ^ (a.watchPlay() << 1)
					}, func(uint64) {
						tr := pl.Current()
						if tr == nil {
							return
						}
						ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
							if r := pl.Radio(); r != "" {
								a.radioChip(r)
							}
							ui.Text(tr.Name).Style(style.FontSize(22), style.FontWeight(700), style.LetterSpacing(-0.3), style.SingleLine(true))
							a.artistLinks(tr, white.Alpha(0.6), white, true).Style(style.FontSize(15), style.SingleLine(true))
						})
						a.likeButton(tr, 22, white.Alpha(0.7)).Key("like")
						a.songMenu(tr, 22, white.Alpha(0.7)).Key("more").Style(style.Margin(0, -8, 0, 0))
					})
				})
				a.npRise(ui.Box().Key("np-scrub-wrap"), 2).Children(func() {
					ui.DynamicOn(accentFn, func(accent style.Color) {
						a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35)).Key("np-scrub")
					})
				})
				// 音质标记消失时保持行高，避免切歌加载中整列移动。
				a.npRise(ui.Row().Style(style.Height(16), style.Align(style.Center)), 2).Children(func() {
					ui.Text(func() string {
						a.watchPlay()
						clockTick.Get()
						return clock(pl.Position())
					}).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
					ui.Spacer()
					ui.DynamicOn(func() *music.Stream {
						a.watchPlay()
						return pl.Stream()
					}, func(st *music.Stream) {
						qualityBadge(st)
					})
					ui.Spacer()
					ui.Text(func() string {
						a.watchPlay()
						clockTick.Get()
						if pl.Loading() {
							return T("Buffering…")
						}
						return "-" + clock(pl.Duration()-pl.Position())
					}).Style(style.FontSize(11), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
				})
				a.npRise(ui.Box().Style(style.Margin(14, 0, 18, 0)), 3).Children(func() {
					ui.DynamicOn(accentFn, func(accent style.Color) {
						a.transport(white, white.Alpha(0.45), accent, 28)
					})
				})
				a.npRise(ui.Row().Style(style.Justify(style.Center)), 4).Children(func() {
					a.volumeSlider(white.Alpha(0.7), white.Alpha(0.18), 180)
				})
				ui.Box().Key("under-controls").Style(style.Grow(1), style.Basis(0))
			})

			pane := ui.Column().Key("pane").Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
			a.npRise(pane, 2)
			pane.Children(func() {
				// 面板从标签下开始，封面居中下沉时也不跟随；否则竖长窗口顶部空白并裁掉当前行之前的歌词。
				ui.Box().Style(style.Height(npCoverTop))
				type paneKey struct {
					pane    int
					trackID string
					src     string
				}
				ui.DynamicOn(func() paneKey {
					a.watchModel()
					a.watchPlay()
					tr := pl.Current()
					if tr == nil {
						return paneKey{pane: a.npPane}
					}
					return paneKey{pane: a.npPane, trackID: tr.ID, src: tr.Source}
				}, func(pk paneKey) {
					tr := pl.Current()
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
						a.captionsPane(tr, c.Size().Peek().Height)
					default:
						a.queuePane()
					}
				})
			})
		})
	})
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
func npTabsRow() ui.Element {
	c := ui.Current()
	return ui.Row().Key("tabs").Style(
		style.Position(style.Absolute),
		style.Top(func() style.Length { return style.Px(topBarOf(c)) }),
		style.Left(func() style.Length { return style.Px(npSideX(c.Size().Get().Width)) }),
		style.Height(npTabsHeight), style.Gap(6), style.Align(style.Center),
	)
}

// reveal 在指针进入窗口时淡入，离开时淡出。
func reveal(e ui.Element, shown *ui.Signal[bool]) ui.Element {
	return e.Style(
		style.Opacity(func() float32 {
			if shown.Get() {
				return 1
			}
			return 0
		}),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond}, Opacity: true}),
	)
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

func (a *app) paneTabs() {
	ui.For(func() []npTab {
		a.watchModel()
		a.watchPlay()
		return a.npTabs()
	}, func(t npTab) int { return t.pane }, func(t npTab) {
		a.paneTab(t.pane, t.label)
	})
}

// choosePane 选择标签，并记住歌词或舞台选择供下一首使用。
func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
	a.modelChanged()
}

// radioChip 显示电台名，点击标签或关闭按钮退出电台但继续播放当前歌曲。
func (a *app) radioChip(name string) {
	exit := Tf("Leave %s", radioLabel(name))
	hovered := ui.NewSignal(false)
	chip := ui.ButtonBase().Key("radio-chip").Style(
		style.Gap(5), style.Padding(3, 6, 3, 8), style.Margin(0, 0, 4, -8), style.Radius(999),
		style.Align(style.Center), style.AlignSelf(style.Start),
		style.Background(style.Transparent), style.TextColor(white.Alpha(0.6)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
		style.Hover(style.Background(white.Alpha(0.12)), style.TextColor(white.Alpha(0.85))),
	).FocusRing(false).Label(exit).Tooltip(exit)
	chip.OnHover(func(in bool) { hovered.Set(in) })
	chip.Children(func() {
		ui.Icon(iconRadio).Style(style.Width(12), style.Height(12))
		ui.Text(radioLabel(name)).Style(style.FontSize(11.5), style.FontWeight(700), style.LetterSpacing(0.3))
		ui.Icon(iconX).Style(
			style.Width(11), style.Height(11),
			style.Opacity(func() float32 {
				if hovered.Get() {
					return 1
				}
				return 0.5
			}),
		)
	})
	chip.OnClick(func() {
		a.exitRadio()
	})
}

// qualityBadge 仅标记正在播放的无损流。
func qualityBadge(st *music.Stream) {
	if st == nil || st.Quality != "lossless" && st.Type != "flac" && st.Type != "wav" {
		return
	}
	ui.Text(T("Lossless")).Style(
		style.FontSize(9.5), style.FontWeight(800), style.LetterSpacing(0.6),
		style.TextColor(style.Hex("#f5d58a")), style.Padding(1, 6), style.Radius(4),
		style.BorderWidth(1), style.BorderColor(style.Hex("#f5d58a").Alpha(0.55)),
	)
}

// stageBar 在舞台底部显示曲目信息、进度和控制。
func (a *app) stageBar(accentFn func() style.Color) {
	c := ui.Current()
	pl := a.pl
	clockTick := ui.NewSignal(uint64(0))
	var clockCancel func()
	ui.OnCleanup(func() {
		if clockCancel != nil {
			clockCancel()
			clockCancel = nil
		}
	})
	ui.Effect(func() {
		a.watchPlay()
		clockTick.Get()
		if clockCancel != nil {
			clockCancel()
			clockCancel = nil
		}
		if pl.Playing() {
			clockCancel = c.After(250*time.Millisecond, func() {
				clockCancel = nil
				clockTick.Set(clockTick.Peek() + 1)
			})
		}
	})

	ui.Column().Style(style.Padding(0, 48, 28, 48), style.Gap(10)).Children(func() {
		a.npRise(ui.Box().Key("stage-scrub-wrap"), 2).Children(func() {
			ui.DynamicOn(accentFn, func(accent style.Color) {
				a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35)).Key("np-scrub")
			})
		})
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(12), style.Align(style.Center)).Children(func() {
				bmpFn := func() *ui.Bitmap {
					a.watchModel()
					a.watchPlay()
					tr := pl.Current()
					if tr == nil {
						return nil
					}
					return bitmap(a.art.get(sized(tr.Album.ImageURL, 600), true))
				}
				inAnim := coverFade(bmpFn)
				ui.DynamicOn(bmpFn, func(bmp *ui.Bitmap) {
					if bmp == nil {
						return
					}
					tr := pl.Current()
					key := ""
					if tr != nil {
						key = tr.ID
					}
					cov := a.npMorph(ui.Box().Key(key).Style(style.Width(44), style.Height(44)))
					cov.Children(func() {
						ui.Image(bmp).Fit(ui.Cover).Style(
							style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
							style.Radius(func() float32 { return a.npRadius(8, 44) }),
							ui.LiveOpacity(inAnim),
						)
					})
				})
				// 封面飞回播放器，其余内容随播放页淡出。
				a.npRise(ui.Row().Style(style.Shrink(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center)), 3).Children(func() {
					ui.DynamicOn(func() uint64 {
						return a.watchModel() ^ (a.watchPlay() << 1)
					}, func(uint64) {
						tr := pl.Current()
						if tr == nil {
							return
						}
						ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
							ui.Text(tr.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
							a.artistLinks(tr, white.Alpha(0.55), white).Style(style.FontSize(12), style.SingleLine(true))
						})
						a.likeButton(tr, 17, white.Alpha(0.6)).Key("like")
						a.songMenu(tr, 17, white.Alpha(0.6)).Key("more").Style(style.Margin(0, 0, 0, -10))
					})
				})
			})
			a.npRise(ui.Row(), 3).Children(func() { a.transport(white, white.Alpha(0.45), white, 22) })
			a.npRise(ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.End)), 4).Children(func() {
				ui.Text(func() string {
					a.watchPlay()
					clockTick.Get()
					return clock(pl.Position()) + " / " + clock(pl.Duration())
				}).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func (a *app) paneTab(i int, label string) {
	selectedFn := func() bool {
		a.watchModel()
		return a.npPane == i
	}
	fgFn := func() style.Color {
		if selectedFn() {
			return white
		}
		return white.Alpha(0.55)
	}
	hovered := ui.NewSignal(false)
	b := ui.ButtonBase().Key(i).Style(
		style.Padding(6, 14), style.Radius(999),
		style.Background(func() style.Color {
			if selectedFn() {
				return white.Alpha(0.14)
			}
			if hovered.Get() {
				return white.Alpha(0.06)
			}
			return style.Transparent
		}),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
	).OnHover(hovered.Set).FocusRing(false).Label(label)
	b.Children(func() {
		if i != paneComments {
			ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(fgFn))
			return
		}
		// 评论数随切歌滚动过渡。
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(fgFn))
		rollCount(&a.tabCount, func() int {
			a.watchModel()
			a.watchPlay()
			return a.commentCount()
		}, fgFn)
	})
	b.OnClick(func() {
		a.choosePane(i)
	})
}

func (a *app) lyricsPane(tr *music.Track) {
	c := ui.Current()
	pl := a.pl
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
		if lineCancel != nil {
			lineCancel()
			lineCancel = nil
		}
		lines, _ := pl.Lyrics()
		if len(lines) == 0 || !pl.Playing() {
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
		hasLines bool
		loaded   bool
	}
	ui.DynamicOn(func() lyricsMode {
		a.watchModel()
		a.watchPlay()
		lines, loaded := pl.Lyrics()
		return lyricsMode{hasLines: len(lines) > 0, loaded: loaded}
	}, func(m lyricsMode) {
		if !m.hasLines {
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
				ui.Text(T("No lyrics. Enjoy the music.")).Style(style.FontSize(24), style.FontWeight(700), style.TextColor(white.Alpha(0.4)))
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

		scroll := ui.ScrollView().Key("lyrics").Style(
			style.Grow(1),
			style.Dynamic(func() style.Attr {
				return style.Padding(0, 8, c.Size().Get().Height*0.5, 0)
			}),
			style.Invisible(func() bool { return q.dim.Get() > 0.98 }),
		).TrackScroll(scrollState)

		var activeEl ui.Element
		var scrollCancel func()
		ui.OnCleanup(func() {
			if scrollCancel != nil {
				scrollCancel()
				scrollCancel = nil
			}
		})

		var scrollToCur func(cur int)
		scrollToCur = func(cur int) {
			if cur == a.lyricAt {
				return
			}
			box := scroll.Bounds()
			target := float32(0)
			if activeEl.Valid() {
				if lb := activeEl.LayoutBounds(); lb.H > 0 && box.H > 0 {
					target = lb.Y - box.Y + scrollState.Y() - box.H*0.3
				} else {
					if scrollCancel != nil {
						scrollCancel()
					}
					scrollCancel = c.After(time.Millisecond, func() {
						scrollCancel = nil
						scrollToCur(cur)
					})
					return
				}
			} else if cur >= 0 {
				return
			}
			a.lyricAt = cur
			a.lyricGlide.to(scrollState, min(max(0, target), scrollState.MaxY()))
			glideLoop.Start()
		}

		scroll.Children(func() {
			ui.Column().Style(
				style.Gap(6),
				ui.LivePose(func() style.Transform {
					if lag := lagSig.Get(); lag != 0 {
						return style.Transform{Y: -lag}
					}
					return style.Transform{}
				}),
			).Children(func() {
				ui.DynamicOn(func() uint64 {
					return a.watchModel() ^ (a.watchPlay() << 1) ^ (lineTick.Get() << 2)
				}, func(uint64) {
					lines, _ := pl.Lyrics()
					pos := pl.Position()
					cur := lyrics.Index(lines, pos)
					lang := lyrics.Lang(lines)
					activeEl = ui.Element{}
					for i, l := range lines {
						l := l
						on := i == cur
						hovered := ui.NewSignal(false)
						scale := float32(0.94)
						if on {
							scale = 1
						}
						line := ui.ButtonBase().Key(i).Style(
							style.Direction(style.Vertical), style.Align(style.Start),
							style.Padding(10, 12), style.Radius(12), style.Gap(6),
							style.Background(style.Transparent),
							style.Hover(style.Background(white.Alpha(0.06))),
							style.Origin(0, 0.5),
							style.Scale(scale),
							ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}}, Pose: true}),
						).FocusRing(false).Label(l.Text)
						line.OnHover(func(in bool) { hovered.Set(in) })
						line.Children(func() {
							text := ui.Column().Style(
								style.Align(style.Start), style.Gap(6),
								style.Opacity(func() float32 {
									alpha := float32(0.28)
									if on {
										alpha = 1
									} else if hovered.Get() {
										alpha = 0.55
									}
									if q.shown.Get() {
										alpha *= quietFaded
									}
									return alpha
								}),
								ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 380 * time.Millisecond}, Opacity: true}),
							)
							text.Children(func() {
								if on && len(l.Words) > 0 {
									ui.RichText(func() {
										for wi, wd := range l.Words {
											lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
											ui.Text(wd.Text).Key(wi).Style(style.TextColor(white.Alpha(0.38 + 0.62*lit)))
										}
									}).Key("words").Lang(lang).Style(style.FontSize(30), style.FontWeight(800), style.LineHeight(1.25), style.LetterSpacing(-0.4))
								} else {
									ui.Text(l.Text).Lang(lang).Style(style.FontSize(30), style.FontWeight(800), style.LineHeight(1.25), style.LetterSpacing(-0.4), style.TextColor(white))
								}
								if l.Translation != "" {
									ui.Text(l.Translation).Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.7)))
								}
							})
						})
						line.OnClick(func() {
							pl.Seek(l.At)
						})
						if on {
							activeEl = line
						}
					}
					scrollToCur(cur)
				})
			})
		})
		a.quietCard(q, topFn)
	})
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
func (a *app) timedLines(scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, foot func()) {
	pl := a.pl
	scrollState := ensureScroll(&a.lyricScroll)
	var active ui.Element
	// 日文歌词使用日文字体；翻译使用界面语言。
	lang := lyrics.Lang(lines)
	scroll.Children(func() {
		ui.Column().Style(style.Gap(6), style.Y(-lag)).Children(func() {
			for i, l := range lines {
				l := l
				on := i == cur
				hovered := ui.NewSignal(false)
				scale := float32(0.94)
				if on {
					scale = 1
				}
				line := ui.ButtonBase().Key(i).Style(
					style.Direction(style.Vertical), style.Align(style.Start),
					style.Padding(10, 12), style.Radius(12), style.Gap(6),
					style.Background(style.Transparent),
					style.Hover(style.Background(white.Alpha(0.06))),
					style.Origin(0, 0.5),
					style.Scale(scale),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}}, Pose: true}),
				).FocusRing(false).Label(l.Text)
				line.OnHover(func(in bool) { hovered.Set(in) })
				line.Children(func() {
					// 行淡入用绘制动画完成，不必按显示刷新率重建视图。
					text := ui.Column().Style(
						style.Align(style.Start), style.Gap(6),
						style.Opacity(func() float32 {
							alpha := float32(0.28)
							if on {
								alpha = 1
							} else if hovered.Get() {
								alpha = 0.55
							}
							if st.quiet {
								// 热评显示时几乎隐藏歌词。
								alpha *= quietFaded
							}
							return alpha
						}),
						ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 380 * time.Millisecond}, Opacity: true}),
					)
					text.Children(func() {
						if on && len(l.Words) > 0 {
							// 当前行随演唱逐字点亮。
							ui.RichText(func() {
								for wi, wd := range l.Words {
									lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
									ui.Text(wd.Text).Key(wi).Style(style.TextColor(white.Alpha(0.38 + 0.62*lit)))
								}
							}).Key("words").Lang(lang).Style(style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)), style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4))
						} else {
							ui.Text(l.Text).Lang(lang).Style(style.FontSize(st.size), style.FontWeight(style.Weight(st.weight)), style.LineHeight(st.lineHeight), style.LetterSpacing(-0.4), style.TextColor(white))
						}
						if l.Translation != "" {
							ui.Text(l.Translation).Style(style.FontSize(17), style.FontWeight(600), style.TextColor(white.Alpha(0.7)))
						}
					})
				})
				line.OnClick(func() {
					pl.Seek(l.At)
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
	// 切行时将当前行移动到面板约三分之一处。
	if cur != a.lyricAt {
		box := scroll.Bounds()
		target := float32(0)
		y := ui.Untrack(func() float32 { return scrollState.Y() })
		maxY := ui.Untrack(func() float32 { return scrollState.MaxY() })
		if active.Valid() {
			// 只取滚动目标位置，不叠加当前动画偏移。
			if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
				target = lb.Y - box.Y + y - box.H*0.3
			} else {
				return // 尚未布局：下一帧再滚动
			}
		}
		a.lyricAt = cur
		a.lyricGlide.to(scrollState, min(max(0, target), maxY))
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

// queuePane 按播放顺序列出完整队列并标记当前曲目，点击播放但不重置列表。
func (a *app) queuePane() {
	pl := a.pl
	scrollState := ensureScroll(&a.queueScroll)

	var list *ui.ListElement[queueRowItem, int]

	ui.Row().Key("queue-actions").Style(style.Height(28), style.Padding(0, 8, 0, 8), style.Gap(4), style.Align(style.Center)).Children(func() {
		ui.Spacer()
		ui.DynamicOn(func() uint64 {
			return a.watchModel() ^ (a.watchPlay() << 1)
		}, func(uint64) {
			order, at := pl.PlayOrder()
			if pl.Radio() == "" && at+1 < len(order) {
				iconButton(iconTrash, 15, white.Alpha(0.65), T("Clear Upcoming Songs")).Key("clear").
					Menu(func(m *ui.Menu) {
						m.Item(T("Clear Upcoming Songs")).OnClick(func() {
							a.queueEdit(func() bool { return a.pl.ClearUpcoming() })
						})
					})
			}
			if at >= 0 {
				atIdx := at
				iconButton(iconLocate, 15, white.Alpha(0.65), T("Locate Current Song")).Key("locate").OnClick(func() {
					if list != nil {
						list.ScrollTo(atIdx, style.Center)
					}
				})
			}
		})
	})

	list = ui.List(func() []queueRowItem {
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
		bg := style.Transparent
		hoverBg := white.Alpha(0.08)
		if playing {
			bg = white.Alpha(0.12)
			hoverBg = white.Alpha(0.12)
		}
		rowAttrs := []style.Attr{
			style.Height(58), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(12), style.Align(style.Center),
			style.Background(bg),
			style.Hover(style.Background(hoverBg)),
		}
		if tr.Unavailable {
			rowAttrs = append(rowAttrs, style.Opacity(0.4))
		}
		row := ui.ButtonBase().Key(i).Style(rowAttrs...).FocusRing(false).Label(tr.Name).
			Tooltip(tip).ContextMenu(items)
		row.Children(func() {
			a.cover(tr.Album.ImageURL, 96, 42, 7)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(tr.Name).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
				a.artistLinks(&tr, white.Alpha(0.55), white).Style(style.FontSize(12.5), style.SingleLine(true))
			})
			if playing {
				ui.Icon(iconPlay).Style(style.Width(12), style.Height(12), style.TextColor(white.Alpha(0.85))).Label(T("Current Song"))
			}
			if it.mixed {
				name := tr.Source
				if lib := a.libOf(tr.Source); lib != nil {
					name = T(lib.src.Info().Name)
				}
				ui.Text(name).Style(style.FontSize(10), style.TextColor(white.Alpha(0.6)), style.SingleLine(true), style.MaxWidth(68)).Tooltip(name)
			}
			ui.Text(clock(tr.Length())).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.55)))
			iconButton(iconMore, 16, white.Alpha(0.65), Tf("Queue Actions: %s", tr.Name)).Key("more").Menu(items)
		})
		row.OnClick(func() {
			if !tr.Unavailable && !playing {
				pl.Jump(i)
				a.playChanged()
				a.modelChanged()
			}
		})
	}).RowHeight(58).Style(style.Grow(1), style.Padding(8, 0, 40, 0), style.Gap(2))
	list.Key("queue").TrackScroll(scrollState)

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
