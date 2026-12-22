package app

import (
	"math"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 封面支持拖动、甩动和触控板横滑：左甩切下一首，右甩切上一首，力度不足则回弹。
// 按钮、快捷键或队列切歌也按播放方向滑入；减少动态效果时缩短摆动。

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
	id     string
	source string
	cover  string
	gen    int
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

var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest 为不发送惯性事件的触控板设置静止后松手的判定时长。
const swipeRest = 140 * time.Millisecond

// npCover 绘制支持拖动、甩动和切歌滑入的封面。表面与边框来自主题，
// 不再叠倾斜反光、呼吸缩放或投影；统一由外层卡片承载尺寸与圆角变形。
func (a *app) npCover(sizeFn func() float32) {
	c := ui.Current()
	cs, pl := &a.npCoverState, a.pl
	p := a.pal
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
			return coverKey{id: tr.ID, source: tr.Source, cover: tr.Album.ImageURL, gen: gen}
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

			wrapAttrs := []mygostyle.Attr{
				mygostyle.Width(func() mygostyle.Length { return mygostyle.Px(sizeFn()) }),
				mygostyle.Height(func() mygostyle.Length { return mygostyle.Px(sizeFn()) }),
				mygostyle.AlignSelf(mygostyle.Start),
				mygostyle.Cursor(func() mygostyle.CursorShape {
					if draggingSig.Get() {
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
				ui.Animate(&ui.Transition{Animation: coverSlide, Pose: true, Opacity: true}),
				mygostyle.Exit(mygostyle.Opacity(0)),
			}
			if enterDir != 0 {
				wrapAttrs = append(wrapAttrs, mygostyle.Enter(mygostyle.X(enterDir*initSize*0.5), mygostyle.Opacity(0)))
			}
			wrap := ui.Box().Key(k).Style(wrapAttrs...).Role(ui.RoleImage).Label(T("Album Cover"))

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
						art:   a.art.get(sized(tr.Album.ImageURL, 600), false),
						size:  sizeFn(),
					}
				}, func(m coverMode) {
					if m.style != "" {
						box := ui.Box().Style(
							mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
						)
						tint := p.surface
						if m.art != nil && !m.art.failed {
							tint = m.art.tint
						}
						box.Children(func() { a.retroPlayer(m.style, tr, m.art, m.size, tint) })
						return
					}
					art := m.art
					size := m.size
					bmpFn := func() *ui.Bitmap {
						a.watchModel()
						return bitmap(a.art.get(sized(tr.Album.ImageURL, 600), false))
					}
					inAnim := coverFade(bmpFn)
					// 无封面或加载失败时显示默认封面；加载中只显示空卡片，避免每次加载都闪现音符。
					missing := tr.Album.ImageURL == "" || (art != nil && art.failed)
					boxAttrs := []mygostyle.Attr{
						mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
						mygostyle.Radius(func() float32 { return a.npRadius(16, size) }),
						mygostyle.Background(p.surface),
						mygostyle.BorderWidth(1), mygostyle.BorderColor(p.hairline),
					}
					if missing {
						boxAttrs = append(boxAttrs, mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
					}
					box := ui.Box().Style(boxAttrs...)
					box.Children(func() {
						if missing {
							ui.Icon(iconNote).Style(
								mygostyle.Width(size*0.28), mygostyle.Height(size*0.28), mygostyle.TextColor(p.muted),
							)
						}
						if bmp := bitmap(art); bmp != nil {
							ui.Image(bmp).Fit(ui.Cover).Style(
								mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0),
								mygostyle.Radius(func() float32 { return a.npRadius(16, size) }),
								ui.LiveOpacity(inAnim),
							)
						}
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
