package app

import (
	"math"
	"sync"
	"time"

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
	// 记录当前歌曲、播放顺序位置及切歌退出位置。
	track string
	at    int
	exit  *ui.Motion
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

var glareShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glareSource) })

var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest 为不发送惯性事件的触控板设置静止后松手的判定时长。
const swipeRest = 140 * time.Millisecond

// npCover 绘制支持倾斜、拖动和甩动的封面。
func (a *app) npCover(c *ui.Context, tr *music.Track, art *artwork, size float32) {
	cs, pl := &a.npCoverState, a.pl
	far := size * 1.5 // 封面飞出的方向
	fling := func(dir int) {
		cs.flung = dir
		cs.off = ui.Point{X: -float32(dir) * far}
	}
	wrap := ui.Box(c.Key(coverKey{tr.ID, cs.gen})).Size(size, size).AlignSelf(ui.Start).Label(T("Album Cover"))
	entering := cs.enter != 0
	if entering {
		// 新封面的首帧直接放到进入动画起点。
		cs.off, cs.enter = ui.Point{X: cs.enter}, 0
	}
	// 非甩动切歌时按播放顺序决定进入方向，旧封面向反方向退出。
	var enter *ui.Motion
	if order, at := pl.PlayOrder(); cs.track != tr.Source+"\x00"+tr.ID {
		if cs.exit != nil && !entering {
			dir := float32(stepDir(cs.at, at, len(order)))
			// 本帧首次确定退出方向，从此开始移动副本。
			cs.exit.X = -dir * size * 0.5
			enter = &ui.Motion{X: dir * size * 0.5, Scale: 0.92}
		}
		cs.track, cs.at, cs.exit = tr.Source+"\x00"+tr.ID, at, &ui.Motion{Scale: 0.92}
	}
	exit := cs.exit
	if cs.flung != 0 {
		exit = nil
	}
	wrap.Transition(ui.ElementTransition{Animation: &coverSlide, Colors: true, Enter: enter, Exit: exit})
	wrap.Draggable(&cs.off, ui.DraggableOptions{
		Axis: ui.Horizontal,
		Snap: func(p ui.Point) ui.Point {
			switch {
			case p.X < -size*0.4:
				fling(1)
			case p.X > size*0.4:
				fling(-1)
			default:
				return ui.Point{}
			}
			return cs.off
		},
		Animation: coverSwing,
	})
	if entering {
		cs.off = ui.Point{}
		c.AnimationFrame()
	}
	// 触控板双指横滑按拖动处理。
	wrap.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll || !ev.Precise || cs.flung != 0 {
			return false
		}
		if ev.Momentum {
			if cs.swipe != 0 {
				a.letSwipeGo(size, fling)
			}
			return cs.decided
		}
		if cs.swipe == 0 && math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
			return false
		}
		cs.decided = false
		cs.swipe -= ev.DX
		cs.swipeAt = ev.Time
		cs.off = ui.Point{X: rubber(cs.swipe, size)}
		return true
	})
	if cs.swipe != 0 {
		if c.Now().Sub(cs.swipeAt) >= swipeRest {
			a.letSwipeGo(size, fling)
		} else {
			c.After(swipeRest)
		}
	}

	at := wrap.DragOffset()
	if cs.flung != 0 && math.Abs(float64(at.X)) >= float64(far)*0.97 {
		// 旧封面退出后，新封面从另一侧进入。
		dir := cs.flung
		cs.flung, cs.gen, cs.enter = 0, cs.gen+1, float32(dir)*far
		if dir > 0 {
			pl.Next()
		} else {
			pl.Prev()
		}
	}

	px, py, over := wrap.PointerPosition()
	// 向播放器封面飞入或飞出时关闭倾斜和反光。
	over = over && a.npT >= 1
	tx, ty := float32(0), float32(0)
	if over && !wrap.Dragging() {
		tx = clamp1(px/size*2 - 1)
		ty = clamp1(py/size*2 - 1)
	}
	swing := clamp1(at.X/size) * 16
	if c.Preferences().ReduceMotion {
		tx, ty, swing = 0, 0, 0
	}
	tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
	ry := wrap.AnimateTo("ry", tx*7+swing, tilt)
	rx := wrap.AnimateTo("rx", -ty*7, tilt)
	shine := float32(0)
	if over {
		shine = 1
	}
	shine = wrap.AnimateTo("shine", shine, ui.Animation{Duration: 300 * time.Millisecond})
	gx := wrap.AnimateTo("gx", px, tilt)
	gy := wrap.AnimateTo("gy", py, tilt)
	if over || wrap.Dragging() {
		wrap.Cursor(ui.CursorGrab)
	}
	// 退出时同步淡出。
	if f := float32(math.Abs(float64(at.X))) / far; f > 0.01 {
		wrap.Opacity(1 - 0.85*min(f, 1))
	}

	wrap.Children(func() {
		// 暂停时封面略缩小，悬停时略靠近；复古播放器通过停止转动表现暂停。
		style := a.settings.PlayerStyle
		scale := float32(1)
		if !pl.Playing() && style == "" {
			scale = 0.88
		}
		if over {
			scale *= 1.02
		}
		if style != "" {
			box := ui.Box(c).Fill()
			if math.Abs(float64(rx))+math.Abs(float64(ry)) > 0.05 {
				box.RotateX(rx).RotateY(ry).Perspective(900)
			}
			a.npBreathe(box, scale)
			tint := ui.RGB(120, 120, 130)
			if s := a.npArt; s != nil && !s.failed {
				tint = s.tint
			}
			box.Children(func() { a.retroPlayer(c, style, tr, art, size, tint) })
			return
		}
		radius := a.npRadius(c, 16, size)
		box := ui.Box(c).Fill().Radius(radius).Shadow(0, 30, 60, -12, ui.RGBA(0, 0, 0, 0.55))
		if math.Abs(float64(rx))+math.Abs(float64(ry)) > 0.05 {
			// 仅倾斜时启用三维变换，平放时按普通图像绘制。
			box.RotateX(rx).RotateY(ry).Perspective(900)
		}
		a.npBreathe(box, scale)
		in := artIn(box, bitmap(art))
		// 无封面或加载失败时显示默认封面；加载中只显示空卡片，避免每次加载都闪现音符。
		missing := tr.Album.ImageURL == "" || (art != nil && art.failed)
		switch {
		case missing:
			box.LinearGradient(ui.LinearGradient{Angle: 160, Oklab: true, From: ui.RGB(84, 84, 92), To: ui.RGB(38, 38, 44)}).
				Border(1, white.Alpha(0.07)).Center()
		case in < 1:
			box.Background(white.Alpha(0.08))
		}
		box.Children(func() {
			if missing {
				ui.Icon(c, iconNote).Size(size*0.3, size*0.3).TextColor(white.Alpha(0.32))
			}
			artImage(c, bitmap(art), radius, in)
			if shine > 0.01 {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
					glareShader().Draw(p, r, shader.Options{Radius: radius, Uniforms: map[string]any{
						"Center": [2]float32{gx, gy}, "Core": r.W * 0.16, "Sigma": r.W * 0.225, "Alpha": 0.26 * shine,
					}})
				})
			}
		})
	})
}

// letSwipeGo 按位移决定甩出或回弹。
func (a *app) letSwipeGo(size float32, fling func(int)) {
	cs := &a.npCoverState
	switch {
	case cs.swipe < -size*0.3:
		fling(1)
	case cs.swipe > size*0.3:
		fling(-1)
	default:
		cs.off = ui.Point{}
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
