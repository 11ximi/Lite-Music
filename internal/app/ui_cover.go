package app

import (
	"math"
	"sync"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 封面随指针倾斜并显示反光，拖动时摆动；左甩切下一首，右甩切上一首，力度不足则回弹。
// 按钮、快捷键或队列切歌也按播放方向滑入；减少动态效果时关闭倾斜摆动，改用交叉淡入。

// coverState 保存指针和触控板驱动的封面状态。
type coverState struct {
	off   ui.Point // Draggable 静止位置相对原位置的偏移
	gen   int      // 甩动计数，每次换用新元素
	flung int      // 1 表示飞向下一首，-1 表示上一首
	enter float32  // 新封面进入方向，0 表示无
	// 记录触控板位移、最后移动时间与手势是否已判定；判定后吞掉惯性事件。
	swipe   float32
	swipeAt time.Time
	decided bool
	// 记录当前歌曲和播放顺序位置。
	track string
	at    int
}

type coverKey struct {
	id  string
	gen int
}

// glareSource 以模糊方形模拟反光，自行处理圆角，避免三维倾斜时每帧重新栅格化裁剪。
const glareSource = `package main

var Center vec2
var Core float
var Sigma float
var Alpha float

func erf(x float) float {
	x2 := x * x
	return sign(x) * sqrt(1.0-exp(-x2*(1.2732395+0.147*x2)/(1.0+0.147*x2)))
}

func spread(d float) float {
	k := 0.70710678 / Sigma
	return 0.5 * (erf((d+Core)*k) - erf((d-Core)*k))
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := pos - Center
	a := Alpha * spread(d.x) * spread(d.y)
	return vec4(a, a, a, a)
}
`

type glareUniforms struct {
	sh     *shader.Shader
	vals   *shader.Values
	center shader.Uniform
	core   shader.Uniform
	sigma  shader.Uniform
	alpha  shader.Uniform
}

var glareShader = sync.OnceValue(func() *glareUniforms {
	sh := shader.MustCompile(glareSource)
	return &glareUniforms{
		sh:     sh,
		vals:   sh.NewValues(),
		center: sh.Uniform("Center"),
		core:   sh.Uniform("Core"),
		sigma:  sh.Uniform("Sigma"),
		alpha:  sh.Uniform("Alpha"),
	}
})

var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest 为不发送惯性事件的触控板设置静止后松手的判定时长。
const swipeRest = 140 * time.Millisecond

// npCover 绘制支持倾斜、拖动和甩动的封面。
func (a *app) npCover(tr *music.Track, art *artwork, size float32) {
	a.ensureSignals()
	c := ui.Current()
	cs, pl := &a.npCoverState, a.pl
	far := size * 1.5 // 封面飞出的方向

	keyFn := func() coverKey {
		cur := pl.Current()
		if cur == nil {
			cur = tr
		}
		return coverKey{id: cur.ID, gen: cs.gen}
	}

	ui.DynamicOn(keyFn, func(k coverKey) {
		cur := pl.Current()
		if cur == nil {
			cur = tr
		}
		entering := cs.enter != 0
		enterFrom := float32(0)
		if entering {
			enterFrom, cs.enter = cs.enter, 0
			cs.off = ui.Point{}
		}
		// 非甩动切歌时按播放顺序决定进入方向，旧封面向反方向退出。
		slideDir := float32(0)
		if order, at := pl.PlayOrder(); cs.track != cur.Source+"\x00"+cur.ID {
			if cs.track != "" && !entering {
				slideDir = float32(stepDir(cs.at, at, len(order)))
			}
			cs.track, cs.at = cur.Source+"\x00"+cur.ID, at
		}

		offSig := ui.NewSignal(cs.off)
		shownSig := ui.NewSignal(cs.off)
		draggingSig := ui.NewSignal(false)
		overSig := ui.NewSignal(false)
		ptrXSig := ui.NewSignal(size / 2)
		ptrYSig := ui.NewSignal(size / 2)

		var cancelSwipe func()
		ui.OnCleanup(func() {
			if cancelSwipe != nil {
				cancelSwipe()
				cancelSwipe = nil
			}
		})

		fling := func(dir int) {
			cs.flung = dir
			target := ui.Point{X: -float32(dir) * far}
			cs.off = target
			offSig.Set(target)
		}
		finishFling := func() {
			if cs.flung == 0 {
				return
			}
			dir := cs.flung
			cs.flung, cs.gen, cs.enter = 0, cs.gen+1, float32(dir)*far
			cs.off = ui.Point{}
			if dir > 0 {
				pl.Next()
			} else {
				pl.Prev()
			}
			a.bumpPlayback()
		}

		ui.Watch(offSig.Get, func(v, _ ui.Point) { cs.off = v })
		ui.Watch(shownSig.Get, func(at, _ ui.Point) {
			if cs.flung != 0 && math.Abs(float64(at.X)) >= float64(far)*0.97 {
				finishFling()
			}
		})

		isOver := func() bool { return overSig.Get() && a.npT >= 1 }

		wrapAttrs := []mygostyle.Attr{
			mygostyle.Width(size), mygostyle.Height(size), mygostyle.AlignSelf(mygostyle.Start),
			mygostyle.Cursor(func() mygostyle.CursorShape {
				if isOver() || draggingSig.Get() {
					return mygostyle.CursorGrab
				}
				return mygostyle.CursorDefault
			}),
			ui.LiveOpacity(func() float32 {
				if f := float32(math.Abs(float64(shownSig.Get().X))) / far; f > 0.01 {
					return 1 - 0.85*min(f, 1)
				}
				return 1
			}),
		}
		var slideAttrs []mygostyle.Attr
		startX := float32(0)
		anim := coverSlide
		switch {
		case entering:
			startX = enterFrom
			anim = coverSwing
			slideAttrs = []mygostyle.Attr{
				mygostyle.Exit(mygostyle.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: coverSwing, Pose: true, Opacity: true, ExitDuration: -1}),
			}
		case slideDir != 0:
			startX = slideDir * size * 0.5
			slideAttrs = []mygostyle.Attr{
				mygostyle.Exit(mygostyle.X(-slideDir*size*0.5), mygostyle.Scale(0.92), mygostyle.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: coverSlide, Pose: true, Opacity: true, Colors: true}),
			}
		default:
			slideAttrs = []mygostyle.Attr{
				mygostyle.Exit(mygostyle.Scale(0.92), mygostyle.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: coverSlide, Pose: true, Opacity: true, Colors: true}),
			}
		}
		reduce := ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
		if reduce {
			startX = 0
		}
		slideX := ui.NewAnimated(startX, anim)
		if startX != 0 {
			slideX.Set(0)
		}

		// 外层负责切歌滑入/退场过渡，内层负责 Draggable 拖动，避免 Draggable 覆写位移。
		outer := ui.Box().Key(k).Style(append([]mygostyle.Attr{
			mygostyle.Width(size), mygostyle.Height(size), mygostyle.AlignSelf(mygostyle.Start),
			ui.LivePose(ui.AnimatedPose{X: slideX}),
		}, slideAttrs...)...)

		var wrap ui.Element
		outer.Children(func() {
			wrap = ui.Box().Key("drag").Style(wrapAttrs...).Label(T("Album Cover"))
			wrap.Draggable(offSig, ui.DraggableOptions{
				Axis: mygostyle.Horizontal,
				Snap: func(p ui.Point) ui.Point {
					switch {
					case p.X < -size*0.4:
						fling(1)
					case p.X > size*0.4:
						fling(-1)
					default:
						cs.off = ui.Point{}
						return ui.Point{}
					}
					return cs.off
				},
				Animation: coverSwing,
				Dragging:  draggingSig,
				Shown:     shownSig,
				OnSettle: func(at ui.Point) {
					if cs.flung != 0 && math.Abs(float64(at.X)) >= float64(far)*0.97 {
						finishFling()
					}
				},
			})
			wrap.OnHover(func(in bool) {
				overSig.Set(in)
			})
			wrap.OnPointerMove(func(x, y float32) {
				ptrXSig.Set(x)
				ptrYSig.Set(y)
				if !overSig.Peek() {
					overSig.Set(true)
				}
			})
			wrap.OnPointer(func(ev ui.PointerEvent) {
				ptrXSig.Set(ev.X)
				ptrYSig.Set(ev.Y)
			})
			// 触控板双指横滑按拖动处理。
			wrap.OnScroll(func(ev ui.ScrollEvent) bool {
				if !ev.Precise || cs.flung != 0 {
					return false
				}
				if ev.Momentum {
					if cs.swipe != 0 {
						a.letSwipeGo(size, fling, offSig)
					}
					return cs.decided
				}
				if cs.swipe == 0 && math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
					return false
				}
				cs.decided = false
				cs.swipe -= ev.DX
				cs.swipeAt = c.Now()
				p := ui.Point{X: rubber(cs.swipe, size)}
				cs.off = p
				offSig.Set(p)
				if cancelSwipe != nil {
					cancelSwipe()
				}
				cancelSwipe = c.After(swipeRest, func() {
					cancelSwipe = nil
					if cs.swipe != 0 && c.Now().Sub(cs.swipeAt) >= swipeRest {
						a.letSwipeGo(size, fling, offSig)
					}
				})
				return true
			})

			tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
			ry := ui.AnimateTo(func() float32 {
				if c.Preferences().ReduceMotion {
					return 0
				}
				tx := float32(0)
				if isOver() && !draggingSig.Get() {
					tx = clamp1(ptrXSig.Get()/size*2 - 1)
				}
				swing := clamp1(shownSig.Get().X/size) * 16
				return tx*7 + swing
			}, tilt)
			rx := ui.AnimateTo(func() float32 {
				if c.Preferences().ReduceMotion {
					return 0
				}
				if isOver() && !draggingSig.Get() {
					ty := clamp1(ptrYSig.Get()/size*2 - 1)
					return -ty * 7
				}
				return 0
			}, tilt)
			shine := ui.AnimateTo(func() float32 {
				if isOver() {
					return 1
				}
				return 0
			}, ui.Animation{Duration: 300 * time.Millisecond, NonMotion: true})
			gx := ui.AnimateTo(func() float32 { return ptrXSig.Get() }, tilt)
			gy := ui.AnimateTo(func() float32 { return ptrYSig.Get() }, tilt)

			tiltPose := ui.LivePose(func() mygostyle.Transform {
				x, y := rx.Get(), ry.Get()
				if math.Abs(float64(x))+math.Abs(float64(y)) > 0.05 {
					// 仅倾斜时启用三维变换，平放时按普通图像绘制。
					return mygostyle.Transform{RotateX: x, RotateY: y, Perspective: 900}
				}
				return mygostyle.Transform{}
			})

			wrap.Children(func() {
				ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), tiltPose).Children(func() {
					ui.Dynamic(func() {
						a.sigUI.settingsRev.Get()
						a.sigUI.playingSig.Get()
						// 暂停时封面略缩小，悬停时略靠近；复古播放器通过停止转动表现暂停。
						playerStyle := a.settings.PlayerStyle
						scale := float32(1)
						if !pl.Playing() && playerStyle == "" {
							scale = 0.88
						}
						if isOver() {
							scale *= 1.02
						}
						if playerStyle != "" {
							box := ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill))
							a.npBreathe(box, scale)
							tint := mygostyle.RGB(120, 120, 130)
							if s := a.npArt; s != nil && !s.failed {
								tint = s.tint
							}
							curArt := art
							if cur != tr {
								curArt = a.art.get(sized(cur.Album.ImageURL, 600), true)
							}
							box.Children(func() { a.retroPlayer(playerStyle, cur, curArt, size, tint) })
							return
						}
						radius := a.npRadius(16, size)
						getArt := func() *artwork {
							a.sigUI.artRev.Get()
							return a.art.get(sized(cur.Album.ImageURL, 600), true)
						}
						getBmp := func() *ui.Bitmap { return bitmap(getArt()) }
						in := artFadeIn(getBmp)
						isMissing := func() bool {
							curArt := getArt()
							return cur.Album.ImageURL == "" || (curArt != nil && curArt.failed)
						}
						box := ui.Box().Style(
							mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
							mygostyle.Radius(radius),
							mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 30, Blur: 60, Spread: -12, Color: mygostyle.RGBA(0, 0, 0, 0.55)}),
							mygostyle.Dynamic(func() mygostyle.Attr {
								// 无封面或加载失败时显示默认封面；加载中只显示空卡片，避免每次加载都闪现音符。
								switch {
								case isMissing():
									return mygostyle.Of(
										ui.GradientFill(ui.LinearGradient{Angle: 160, Oklab: true, From: mygostyle.RGB(84, 84, 92), To: mygostyle.RGB(38, 38, 44)}),
										mygostyle.BorderWidth(1), mygostyle.BorderColor(white.Alpha(0.07)),
										mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
									)
								case in.Get() < 1:
									return mygostyle.Background(white.Alpha(0.08))
								default:
									return mygostyle.Of()
								}
							}),
						)
						a.npBreathe(box, scale)
						box.Children(func() {
							ui.Show(isMissing, func() {
								ui.Icon(iconNote).Style(mygostyle.Width(size*0.3), mygostyle.Height(size*0.3), mygostyle.TextColor(white.Alpha(0.32)))
							})
							artImageReactive(getBmp, radius, in)
							ui.Show(func() bool { return shine.Get() > 0.01 }, func() {
								glare := ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
									sh := shine.Peek()
									if sh <= 0.01 {
										return
									}
									g := glareShader()
									g.vals.Vec2(g.center, gx.Peek(), gy.Peek()).
										Float(g.core, r.W*0.16).
										Float(g.sigma, r.W*0.225).
										Float(g.alpha, 0.26*sh)
									g.sh.Draw(p, r, shader.Options{Radius: radius, Values: g.vals})
								})
								ui.Effect(func() {
									shine.Get()
									gx.Get()
									gy.Get()
									glare.Repaint()
								})
							})
						})
					})
				})
			})
		})
	})
}

// letSwipeGo 按位移决定甩出或回弹。
func (a *app) letSwipeGo(size float32, fling func(int), offSig *ui.Signal[ui.Point]) {
	cs := &a.npCoverState
	switch {
	case cs.swipe < -size*0.3:
		fling(1)
	case cs.swipe > size*0.3:
		fling(-1)
	default:
		cs.off = ui.Point{}
		offSig.Set(ui.Point{})
	}
	cs.swipe, cs.decided = 0, true
}

// stepDir 根据循环播放顺序判断方向：1 为下一首，-1 为上一首。
func stepDir(from, to, n int) int {
	switch {
	case n > 2 && from == n-1 && to == 0:
		return 1
	case n > 2 && from == 0 && to == n-1:
		return -1
	case to < from:
		return -1
	}
	return 1
}

// rubber 在超过甩动阈值后增加阻力，模拟越界拖动。
func rubber(d, size float32) float32 {
	return ui.Rubberband(d, -size*0.5, size*0.5, size)
}

func clamp1(v float32) float32 { return max(-1, min(v, 1)) }
