package app

import (
	"math"
	"sync"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// 封面随指针倾斜并显示反光，拖动时摆动；左甩切下一首，右甩切上一首，力度不足则回弹。
// 按钮、快捷键或队列切歌也按播放方向滑入；减少动态效果时关闭倾斜摆动，改用交叉淡入。

// coverState 保存指针和触控板驱动的封面状态。
type coverState struct {
	gen   int     // 甩动计数，每次换用新元素
	flung int     // 1 表示飞向下一首，-1 表示上一首
	enter float32 // 新封面进入方向，0 表示无
	// 记录触控板位移、最后移动时间与手势是否已判定；判定后吞掉惯性事件。
	swipe   float32
	swipeAt time.Time
	decided bool
	// 记录当前歌曲、播放顺序位置及切歌滑入方向。
	track    string
	at       int
	slideDir float32
	genSig   *ui.Signal[int]
}

type coverKey struct {
	id  string
	gen int
}

// coverFade 在封面异步加载完成后淡入，首次显示时已就绪则直接为 1。
func coverFade(bmpFn func() *ui.Bitmap) *ui.Animated {
	initVal := float32(0)
	if ui.Untrack(bmpFn) != nil {
		initVal = 1
	}
	anim := ui.NewAnimated(initVal, artFade)
	ui.Watch(bmpFn, func(next, prev *ui.Bitmap) {
		if next != nil && prev == nil {
			anim.Set(1)
		} else if next == nil {
			anim.Jump(0)
		}
	})
	return anim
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

var glareShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glareSource) })

var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest 为不发送惯性事件的触控板设置静止后松手的判定时长。
const swipeRest = 140 * time.Millisecond

// npCover 绘制支持倾斜、拖动和甩动的封面。
func (a *app) npCover(sizeFn func() float32) {
	c := ui.Current()
	cs, pl := &a.npCoverState, a.pl
	if cs.genSig == nil {
		cs.genSig = ui.NewSignal(cs.gen)
	}
	var exitDir float32
	holder := ui.Box().Key("cover-holder").Style(
		mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
	).ChildExit(mygostyle.Dynamic(func() mygostyle.Attr {
		a.watchModel()
		a.watchPlay()
		cs.genSig.Get()
		d := exitDir
		if d == 0 {
			return mygostyle.Of(mygostyle.Opacity(0))
		}
		sz := sizeFn()
		return mygostyle.Of(mygostyle.X(d*sz*0.5), mygostyle.Scale(0.92), mygostyle.Opacity(0))
	}))

	holder.Children(func() {
		ui.DynamicOn(func() coverKey {
			a.watchModel()
			a.watchPlay()
			gen := cs.genSig.Get()
			tr := pl.Current()
			if tr == nil {
				return coverKey{}
			}
			// 非甩动切歌时按播放顺序决定进入方向，旧封面向反方向退出。
			if order, at := pl.PlayOrder(); cs.track != tr.Source+"\x00"+tr.ID {
				if cs.track != "" && cs.enter == 0 {
					dir := float32(stepDir(cs.at, at, len(order)))
					cs.slideDir = dir
					exitDir = -dir
				} else {
					cs.slideDir = 0
					exitDir = 0
				}
				cs.track, cs.at = tr.Source+"\x00"+tr.ID, at
			}
			return coverKey{tr.ID, gen}
		}, func(k coverKey) {
			tr := pl.Current()
			if tr == nil {
				return
			}
			initSize := ui.Untrack(sizeFn)
			farFn := func() float32 { return sizeFn() * 1.5 }

			entering := cs.enter != 0
			startOff := ui.Point{}
			if entering {
				// 新封面的首帧直接放到进入动画起点。
				startOff = ui.Point{X: cs.enter}
				cs.enter = 0
			}
			enterDir := cs.slideDir
			cs.slideDir = 0

			offSig := ui.NewSignal(startOff)
			shownSig := ui.NewSignal(startOff)
			draggingSig := ui.NewSignal(false)
			hoveredSig := ui.NewSignal(false)
			ptrSig := ui.NewSignal(ui.Point{})

			fling := func(dir int) {
				far := ui.Untrack(farFn)
				cs.flung = dir
				offSig.Set(ui.Point{X: -float32(dir) * far})
			}
			finishFling := func() {
				if cs.flung == 0 {
					return
				}
				dir := cs.flung
				far := ui.Untrack(farFn)
				cs.flung, cs.gen, cs.enter = 0, cs.gen+1, float32(dir)*far
				cs.slideDir = 0
				exitDir = 0
				cs.genSig.Set(cs.gen)
				if dir > 0 {
					pl.Next()
				} else {
					pl.Prev()
				}
				a.modelChanged()
			}

			var enterCancel, swipeCancel func()
			ui.OnCleanup(func() {
				if enterCancel != nil {
					enterCancel()
					enterCancel = nil
				}
				if swipeCancel != nil {
					swipeCancel()
					swipeCancel = nil
				}
			})

			overFn := func() bool {
				return hoveredSig.Get() && a.npTGet() >= 1
			}
			tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
			ry := ui.AnimateTo(func() float32 {
				if c.Preferences().ReduceMotion {
					return 0
				}
				sz := max(sizeFn(), 1)
				tx := float32(0)
				if overFn() && !draggingSig.Get() {
					tx = clamp1(ptrSig.Get().X/sz*2 - 1)
				}
				swing := clamp1(shownSig.Get().X/sz) * 16
				return tx*7 + swing
			}, tilt)
			rx := ui.AnimateTo(func() float32 {
				if c.Preferences().ReduceMotion {
					return 0
				}
				sz := max(sizeFn(), 1)
				ty := float32(0)
				if overFn() && !draggingSig.Get() {
					ty = clamp1(ptrSig.Get().Y/sz*2 - 1)
				}
				return -ty * 7
			}, tilt)
			shine := ui.AnimateTo(func() float32 {
				if overFn() {
					return 1
				}
				return 0
			}, ui.Animation{Duration: 300 * time.Millisecond})
			gx := ui.AnimateTo(func() float32 { return ptrSig.Get().X }, tilt)
			gy := ui.AnimateTo(func() float32 { return ptrSig.Get().Y }, tilt)

			wrapAttrs := []mygostyle.Attr{
				mygostyle.Width(func() mygostyle.Length { return mygostyle.Px(sizeFn()) }),
				mygostyle.Height(func() mygostyle.Length { return mygostyle.Px(sizeFn()) }),
				mygostyle.AlignSelf(mygostyle.Start),
				mygostyle.Cursor(func() mygostyle.CursorShape {
					if overFn() || draggingSig.Get() {
						return mygostyle.CursorGrab
					}
					return mygostyle.CursorDefault
				}),
				ui.LiveOpacity(func() float32 {
					far := max(farFn(), 1)
					if f := float32(math.Abs(float64(shownSig.Get().X))) / far; f > 0.01 {
						return 1 - 0.85*min(f, 1)
					}
					return 1
				}),
				ui.Animate(&ui.Transition{Animation: coverSlide, Colors: true, Pose: true, Opacity: true}),
				mygostyle.Exit(mygostyle.Scale(0.92), mygostyle.Opacity(0)),
			}
			if enterDir != 0 {
				wrapAttrs = append(wrapAttrs, mygostyle.Enter(mygostyle.X(enterDir*initSize*0.5), mygostyle.Scale(0.92), mygostyle.Opacity(0)))
			}
			wrap := ui.Box().Key(k).Style(wrapAttrs...).Label(T("Album Cover"))

			wrap.Draggable(offSig, ui.DraggableOptions{
				Axis:      mygostyle.Horizontal,
				Dragging:  draggingSig,
				Shown:     shownSig,
				Animation: coverSwing,
				Snap: func(p ui.Point) ui.Point {
					sz := ui.Untrack(sizeFn)
					switch {
					case p.X < -sz*0.4:
						fling(1)
					case p.X > sz*0.4:
						fling(-1)
					default:
						return ui.Point{}
					}
					return offSig.Peek()
				},
				OnSettle: func(at ui.Point) {
					far := ui.Untrack(farFn)
					if cs.flung != 0 && math.Abs(float64(at.X)) >= float64(far)*0.95 {
						finishFling()
					}
				},
			})

			ui.Watch(shownSig.Get, func(at, _ ui.Point) {
				far := ui.Untrack(farFn)
				if cs.flung != 0 && math.Abs(float64(at.X)) >= float64(far)*0.97 {
					finishFling()
				}
			})

			if entering {
				enterCancel = c.After(time.Millisecond, func() {
					enterCancel = nil
					offSig.Set(ui.Point{})
				})
			}

			// 触控板双指横滑按拖动处理。
			wrap.OnScroll(func(ev ui.ScrollEvent) bool {
				if !ev.Precise || cs.flung != 0 {
					return false
				}
				sz := ui.Untrack(sizeFn)
				if ev.Momentum {
					if cs.swipe != 0 {
						if swipeCancel != nil {
							swipeCancel()
							swipeCancel = nil
						}
						a.letSwipeGo(sz, fling, offSig)
					}
					return cs.decided
				}
				if cs.swipe == 0 && math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
					return false
				}
				cs.decided = false
				cs.swipe -= ev.DX
				cs.swipeAt = c.Now()
				offSig.Set(ui.Point{X: rubber(cs.swipe, sz)})
				if swipeCancel != nil {
					swipeCancel()
				}
				swipeCancel = c.After(swipeRest, func() {
					swipeCancel = nil
					if cs.swipe != 0 {
						a.letSwipeGo(ui.Untrack(sizeFn), fling, offSig)
					}
				})
				return true
			})

			wrap.OnHover(func(in bool) { hoveredSig.Set(in) })
			wrap.OnPointerMove(func(x, y float32) { ptrSig.Set(ui.Point{X: x, Y: y}) })

			// 暂停时封面略缩小，悬停时略靠近；复古播放器通过停止转动表现暂停。
			scaleTargetFn := func() float32 {
				a.watchPlay()
				a.watchModel()
				sc := float32(1)
				if !pl.Playing() && a.settings.PlayerStyle == "" {
					sc = 0.88
				}
				if overFn() {
					sc *= 1.02
				}
				return sc
			}
			breathe := ui.AnimateTo(scaleTargetFn, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
			tiltPose := func() mygostyle.Transform {
				t := a.npTGet()
				sc := breathe.Get()
				if t < 1 && !a.npStill {
					sc = lerp(1, scaleTargetFn(), clamp01(t))
				}
				rvx, rvy := rx.Get(), ry.Get()
				if math.Abs(float64(rvx))+math.Abs(float64(rvy)) > 0.05 {
					// 仅倾斜时启用三维变换，平放时按普通图像绘制。
					return mygostyle.Transform{Scale: sc, RotateX: rvx, RotateY: rvy, Perspective: 900}
				}
				return mygostyle.Transform{Scale: sc}
			}

			wrap.Children(func() {
				type coverMode struct {
					style string
					art   *artwork
					size  float32
				}
				ui.DynamicOn(func() coverMode {
					a.watchModel()
					return coverMode{
						style: a.settings.PlayerStyle,
						art:   a.art.get(sized(tr.Album.ImageURL, 600), true),
						size:  sizeFn(),
					}
				}, func(m coverMode) {
					if m.style != "" {
						box := ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), ui.LivePose(tiltPose))
						tint := mygostyle.RGB(120, 120, 130)
						if s := a.npArt; s != nil && !s.failed {
							tint = s.tint
						}
						box.Children(func() { a.retroPlayer(m.style, tr, m.art, m.size, tint) })
						return
					}
					art := m.art
					size := m.size
					bmpFn := func() *ui.Bitmap {
						a.watchModel()
						return bitmap(a.art.get(sized(tr.Album.ImageURL, 600), true))
					}
					inAnim := coverFade(bmpFn)
					// 无封面或加载失败时显示默认封面；加载中只显示空卡片，避免每次加载都闪现音符。
					missing := tr.Album.ImageURL == "" || (art != nil && art.failed)
					boxAttrs := []mygostyle.Attr{
						mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
						mygostyle.Radius(func() float32 { return a.npRadius(16, size) }),
						mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 30, Blur: 60, Spread: -12, Color: mygostyle.RGBA(0, 0, 0, 0.55)}),
						ui.LivePose(tiltPose),
					}
					if missing {
						boxAttrs = append(boxAttrs,
							ui.GradientFill(ui.LinearGradient{Angle: 160, Oklab: true, From: mygostyle.RGB(84, 84, 92), To: mygostyle.RGB(38, 38, 44)}),
							mygostyle.BorderWidth(1), mygostyle.BorderColor(white.Alpha(0.07)),
							mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
						)
					} else {
						boxAttrs = append(boxAttrs, mygostyle.Background(func() mygostyle.Color {
							if inAnim.Get() < 1 {
								return white.Alpha(0.08)
							}
							return mygostyle.Transparent
						}))
					}
					box := ui.Box().Style(boxAttrs...)
					box.Children(func() {
						if missing {
							ui.Icon(iconNote).Style(mygostyle.Width(size*0.3), mygostyle.Height(size*0.3), mygostyle.TextColor(white.Alpha(0.32)))
						}
						if bmp := bitmap(art); bmp != nil {
							ui.Image(bmp).Fit(ui.Cover).Style(
								mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0),
								mygostyle.Radius(func() float32 { return a.npRadius(16, size) }),
								ui.LiveOpacity(inAnim),
							)
						}
						glare := ui.Box().Style(
							mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0),
							mygostyle.Invisible(func() bool { return shine.Get() <= 0.01 }),
						).PassThrough(true)
						ui.Effect(func() {
							shine.Get()
							gx.Get()
							gy.Get()
							glare.Repaint()
						})
						glare.Draw(func(p *ui.Painter, r ui.Rect) {
							sh := shine.Peek()
							if sh <= 0.01 {
								return
							}
							rad := a.npRadiusPeek(16, size)
							glareShader().Draw(p, r, shader.Options{Radius: rad, Uniforms: map[string]any{
								"Center": [2]float32{gx.Peek(), gy.Peek()}, "Core": r.W * 0.16, "Sigma": r.W * 0.225, "Alpha": 0.26 * sh,
							}})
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
