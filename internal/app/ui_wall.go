package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
)

// 封面墙显示队列，支持全向拖动、甩动惯性和触控板跟手滚动，点击封面播放；顶部封面逐渐模糊并融入当前歌曲区域。

const (
	wallTile  = 112
	wallGap   = 14
	wallPitch = wallTile + wallGap
)

var wallGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 800 * time.Millisecond}}

// wallState 保存指针和触控板驱动的墙面状态。
type wallState struct {
	off   ui.Point // Draggable 静止位置
	pan   ui.Point // 触控板移动后的额外位置
	shown ui.Point // Draggable 上一帧显示位置
	// 上次自动定位的歌曲，尚未显示时为 0。
	track string

	offSig   *ui.Signal[ui.Point]
	panSig   *ui.Signal[ui.Point]
	shownSig *ui.Signal[ui.Point]
}

func (ws *wallState) ensureSignals() {
	if ws.offSig == nil {
		ws.offSig = ui.NewSignal(ws.off)
		ws.panSig = ui.NewSignal(ws.pan)
		ws.shownSig = ui.NewSignal(ws.shown)
	}
}

func (ws *wallState) setOff(p ui.Point) {
	ws.off = p
	ws.ensureSignals()
	ws.offSig.Set(p)
}

func (ws *wallState) setPan(p ui.Point) {
	ws.pan = p
	ws.ensureSignals()
	ws.panSig.Set(p)
}

// wallLayout 保存行列布局及允许停留的偏移范围。
type wallLayout struct {
	cols, rows int
	bounds     ui.Rect
}

// layWall 使首行避开顶部磨砂区、末行避开底部控制；长队列形成可双向移动的宽墙，短队列按所需宽度居中。
func layWall(n int, w, h, top, foot float32) wallLayout {
	const pad = 48
	fit := max(1, int((w-2*pad+wallGap)/wallPitch))
	cols := max(min(n, fit), int(math.Ceil(math.Sqrt(float64(n)*2.5))))
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	cw, ch := float32(cols)*wallPitch-wallGap, float32(rows)*wallPitch-wallGap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return wallLayout{cols, rows, b}
}

// clamp 将偏移限制在允许停留的范围。
func (l wallLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

// cell 返回第 i 首歌封面在墙上的位置。
func (l wallLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * wallPitch, Y: float32(i/l.cols) * wallPitch}
}

// centre 计算使第 i 首封面尽量居于上下边界中间的偏移。
func (l wallLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - wallTile/2, Y: (top+h-foot)/2 - at.Y - wallTile/2})
}

// shows 判断第 i 首封面是否完整位于可见范围。
func (l wallLayout) shows(i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+wallTile <= w && y >= top && y+wallTile <= h-foot
}

// wallPane 铺满播放页，当前歌曲在上方，控制在底部。
func (a *app) wallPane(accentFn func() s.Color, pointerIn *ui.Signal[bool]) {
	c := ui.Current()
	// 当前歌曲从左上标签栏下方开始。
	topFn := func() float32 { return topBarOf(c) + npTabsHeight }
	songHFn := func() float32 { return min(max(c.Size().Get().Height*0.36, 200), 320) }
	// 墙面延伸到磨砂区下方，但静止时首尾行避开顶部磨砂和底部模糊区。
	const frost, foot = 72, 112
	wallYFn := func() float32 { return topFn() + songHFn() - frost/2 }
	a.wall(wallYFn, func() float32 { return c.Size().Get().Width }, func() float32 { return c.Size().Get().Height - wallYFn() }, frost, foot, frost)
	// 封面向上时逐渐模糊并叠加同一背景，磨砂顶部完全不透明，与上方无缝衔接。
	frostBox := a.npRise(ui.Box().Key("wall-frost"), 2).Style(
		s.Position(s.Absolute),
		s.Top(func() s.Length { return s.Px(wallYFn()) }),
		s.Left(0), s.Right(0), s.Height(frost),
	).PassThrough(true).
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			sz := c.Size().Peek()
			a.backdropOver(p, ui.Rect{W: sz.Width, H: sz.Height}, r, func(t float32) float32 {
				return 1 - smoothstep(0.1, 0.85, t)
			})
		})
	// 控件下方的封面模糊并大幅淡出，保证控制可读。
	footBox := a.npRise(ui.Box().Key("wall-foot"), 2).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(foot)).PassThrough(true).
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 0}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			sz := c.Size().Peek()
			a.backdropOver(p, ui.Rect{W: sz.Width, H: sz.Height}, r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
		})
	ui.Effect(func() {
		a.watchModel()
		a.watchPlay()
		c.Size().Get()
		frostBox.Repaint()
		footBox.Repaint()
	})
	a.wallSong(topFn, songHFn)
	a.wallBar(accentFn)
	a.npRise(reveal(npTabsRow(), pointerIn), 0).Children(func() { a.paneTabs() })
}

// wallSong 在墙面上方显示呼吸封面、曲名、当前歌词和下一行。
func (a *app) wallSong(topFn, hFn func() float32) {
	c := ui.Current()
	pl := a.pl
	lyricTick := ui.NewSignal(uint64(0))
	var lyricCancel func()
	ui.OnCleanup(func() {
		if lyricCancel != nil {
			lyricCancel()
			lyricCancel = nil
		}
	})
	ui.Effect(func() {
		a.watchModel()
		a.watchPlay()
		lyricTick.Get()
		if lyricCancel != nil {
			lyricCancel()
			lyricCancel = nil
		}
		lines, _ := pl.Lyrics()
		if len(lines) == 0 || !pl.Playing() {
			return
		}
		pos := pl.Position()
		cur := lyrics.Index(lines, pos)
		if cur+1 < len(lines) {
			delay := max(time.Millisecond, lines[cur+1].At-pos+20*time.Millisecond)
			lyricCancel = c.After(delay, func() {
				lyricCancel = nil
				lyricTick.Set(lyricTick.Peek() + 1)
			})
		}
	})

	ui.Row().Key("wall-song").Style(
		s.Position(s.Absolute),
		s.Top(func() s.Length { return s.Px(topFn()) }),
		s.Left(0), s.Right(0),
		s.Height(func() s.Length { return s.Px(hFn()) }),
		s.Padding(0, 72), s.Gap(36), s.Justify(s.Center), s.Align(s.Center),
	).Children(func() {
		// 此处不使用可倾斜甩动的播放页封面，指针应移动墙面。
		sizeFn := func() float32 { return hFn() - 48 }
		// 飞入按角落缩放，呼吸按中心缩放，因此用两层容器分开处理。
		fly := ui.Box().Key("wall-song-cover").Style(
			s.Width(func() s.Length { return s.Px(sizeFn()) }),
			s.Height(func() s.Length { return s.Px(sizeFn()) }),
			s.NoShrink(true),
		)
		a.npMorph(fly).Children(func() {
			cov := ui.Box().Style(
				s.Width(s.Fill), s.Height(s.Fill),
				s.Radius(func() float32 { return a.npRadius(16, sizeFn()) }),
				s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}),
			)
			a.npBreathe(cov, func() float32 {
				a.watchPlay()
				if !pl.Playing() {
					return 0.92
				}
				return 1
			})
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
			cov.Style(s.Background(func() s.Color {
				if inAnim.Get() < 1 {
					return white.Alpha(0.08)
				}
				return s.Transparent
			}))
			cov.Children(func() {
				ui.DynamicOn(bmpFn, func(bmp *ui.Bitmap) {
					if bmp == nil {
						return
					}
					ui.Image(bmp).Fit(ui.Cover).Style(
						s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
						s.Radius(func() float32 { return a.npRadius(16, sizeFn()) }),
						ui.LiveOpacity(inAnim),
					)
				})
			})
		})
		a.npRise(ui.Column().Style(s.Width(440), s.Shrink(1), s.MinWidth(0), s.Gap(4)), 1).Children(func() {
			ui.DynamicOn(func() uint64 {
				return a.watchModel() ^ (a.watchPlay() << 1)
			}, func(uint64) {
				tr := pl.Current()
				if tr == nil {
					return
				}
				if r := pl.Radio(); r != "" {
					a.radioChip(r)
				}
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(tr.Name).Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.4), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
					a.likeButton(tr, 20, white.Alpha(0.7)).Key("like")
					a.songMenu(tr, 20, white.Alpha(0.7)).Key("more").Style(s.Margin(0, -8, 0, 0))
				})
				a.artistLinks(tr, white.Alpha(0.6), white, true).Style(s.FontSize(14), s.SingleLine(true))
			})
			type lyricPair struct {
				sung, next, lang string
				hasNext          bool
			}
			ui.DynamicOn(func() lyricPair {
				a.watchModel()
				a.watchPlay()
				lyricTick.Get()
				lines, _ := pl.Lyrics()
				if len(lines) == 0 {
					return lyricPair{}
				}
				pos := pl.Position()
				cur := lyrics.Index(lines, pos)
				lp := lyricPair{lang: lyrics.Lang(lines)}
				if cur >= 0 {
					lp.sung = lines[cur].Text
				}
				if cur+1 < len(lines) {
					lp.next = lines[cur+1].Text
					lp.hasNext = true
				}
				return lp
			}, func(lp lyricPair) {
				if lp.sung == "" && !lp.hasNext {
					return
				}
				ui.Text(lp.sung).Lang(lp.lang).Style(s.FontSize(17), s.FontWeight(700), s.TextColor(white.Alpha(0.85)), s.MaxLines(2), s.Margin(14, 0, 0, 0))
				if lp.hasNext {
					ui.Text(lp.next).Lang(lp.lang).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.38)), s.SingleLine(true))
				}
			})
		})
	})
}

// wall 将封面放入给定区域，首行留 top、末行留 foot，顶部磨砂高 frost。
func (a *app) wall(yFn, wFn, hFn func() float32, top, foot, frost float32) {
	c := ui.Current()
	pl, ws := a.pl, &a.wallState
	ws.ensureSignals()

	layoutFn := func() wallLayout {
		a.watchModel()
		a.watchPlay()
		return layWall(len(pl.Queue()), wFn(), hFn(), top, foot)
	}
	playingIdxFn := func() int {
		a.watchModel()
		a.watchPlay()
		if order, at := pl.PlayOrder(); at >= 0 && at < len(order) {
			return order[at]
		}
		return -1
	}

	boundsRect := new(ui.Rect)
	syncBounds := func() {
		l := ui.Untrack(layoutFn)
		b := l.bounds
		b.X -= ws.pan.X
		b.Y -= ws.pan.Y
		*boundsRect = b
	}

	// 初次显示居中定位当前歌曲，之后仅做必要滚动以显示新曲，拖动中不自动定位。
	centerCurrent := func() {
		tr := pl.Current()
		playing := ui.Untrack(playingIdxFn)
		if tr == nil || playing < 0 {
			return
		}
		tk := tr.Source + "\x00" + tr.ID
		if tk == ws.track {
			return
		}
		w, h := ui.Untrack(wFn), ui.Untrack(hFn)
		l := layWall(len(pl.Queue()), w, h, top, foot)
		if ws.track == "" {
			ws.setPan(ui.Point{})
			ws.setOff(l.centre(playing, w, h, top, foot))
			ws.shown = ws.off
			ws.shownSig.Set(ws.off)
		} else if !l.shows(playing, addPoint(ws.shown, ws.pan), w, h, top, foot) {
			ws.setOff(subPoint(l.centre(playing, w, h, top, foot), ws.pan))
		}
		ws.track = tk
		syncBounds()
	}

	ui.Watch(ws.shownSig.Get, func(p, _ ui.Point) {
		ws.shown = p
	})
	ui.Watch(ws.offSig.Get, func(p, _ ui.Point) {
		ws.off = p
	})
	ui.Watch(func() uint64 {
		wFn()
		hFn()
		ws.panSig.Get()
		return a.watchModel() ^ (a.watchPlay() << 1)
	}, func(_, _ uint64) {
		centerCurrent()
		syncBounds()
	})

	// 播放时各行摆动，暂停后归稳。
	swayTick := ui.NewSignal(uint64(0))
	var swayCancel func()
	ui.OnCleanup(func() {
		if swayCancel != nil {
			swayCancel()
			swayCancel = nil
		}
	})
	ui.Effect(func() {
		a.watchPlay()
		swayTick.Get()
		reduce := c.Preferences().ReduceMotion
		if swayCancel != nil {
			swayCancel()
			swayCancel = nil
		}
		if pl.Playing() && !reduce {
			_, turn := rowSwayTarget(0, c.Now())
			swayCancel = c.After(max(time.Millisecond, turn), func() {
				swayCancel = nil
				swayTick.Set(swayTick.Peek() + 1)
			})
		}
	})

	// 裁剪区域固定，只允许封面进入磨砂区，不能越过顶部覆盖歌曲信息。
	area := ui.Box().Key("wall").Style(
		s.Position(s.Absolute),
		s.Top(func() s.Length { return s.Px(yFn()) }),
		s.Left(0), s.Right(0), s.Bottom(0),
		s.Overflow(s.Clip),
	)
	a.npRise(area, 2)
	// 触控板和滚轮直接移动墙面，沿用输入的惯性距离。
	area.OnScroll(func(ev ui.ScrollEvent) bool {
		l := ui.Untrack(layoutFn)
		ws.setOff(ws.shown) // 滑动停止时显示的位置
		at := addPoint(ws.shown, ws.pan)
		ws.setPan(subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), ws.shown))
		syncBounds()
		return true
	})

	area.Children(func() {
		draggingSig := ui.NewSignal(false)
		hoverSig := ui.NewSignal(-1)
		pressedSig := ui.NewSignal(false)
		rowAnims := make(map[int]*ui.Animated)

		hitTile := func(px, py float32) int {
			if px < 0 || py < 0 {
				return -1
			}
			h := ui.Untrack(hFn)
			at := addPoint(ws.shown, ws.pan)
			if at.Y+py <= frost/2 || at.Y+py >= h-foot {
				return -1
			}
			r := int(py / wallPitch)
			if py-float32(r)*wallPitch >= wallTile {
				return -1
			}
			x := px
			if anim, ok := rowAnims[r]; ok {
				x -= anim.Peek()
			}
			if x < 0 {
				return -1
			}
			col := int(math.Floor(float64(x / wallPitch)))
			queue := pl.Queue()
			l := layWall(len(queue), ui.Untrack(wFn), h, top, foot)
			i := r*l.cols + col
			if col >= l.cols || i >= len(queue) || x-float32(col)*wallPitch >= wallTile {
				return -1
			}
			return i
		}

		plane := ui.Box().Key("wall-plane").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0),
			s.Width(func() s.Length { return s.Px(float32(layoutFn().cols) * wallPitch) }),
			s.Height(func() s.Length { return s.Px(float32(layoutFn().rows) * wallPitch) }),
			ui.LivePose(func() s.Transform {
				p := ws.panSig.Get()
				return s.Transform{X: p.X, Y: p.Y}
			}),
			s.Cursor(func() s.CursorShape {
				if hoverSig.Get() >= 0 && !draggingSig.Get() {
					return s.CursorPointer
				}
				return s.CursorDefault
			}),
		).Draggable(ws.offSig, ui.DraggableOptions{
			Bounds:    boundsRect,
			Dragging:  draggingSig,
			Shown:     ws.shownSig,
			Snap:      func(p ui.Point) ui.Point { return p },
			Animation: wallGlide,
		})

		plane.OnPointerMove(func(px, py float32) {
			if draggingSig.Peek() {
				hoverSig.Set(-1)
				return
			}
			hoverSig.Set(hitTile(px, py))
		})
		plane.OnHover(func(in bool) {
			if !in {
				hoverSig.Set(-1)
			}
		})

		var downWin ui.Point
		var downBtn bool
		var movedFar bool
		plane.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button == 0 {
					downBtn = true
					movedFar = false
					downWin = ev.Window
					pressedSig.Set(true)
					hoverSig.Set(hitTile(ev.X, ev.Y))
				}
			case ui.PointerMove:
				if downBtn && !movedFar {
					if math.Hypot(float64(ev.Window.X-downWin.X), float64(ev.Window.Y-downWin.Y)) > 6 {
						movedFar = true
					}
				}
			case ui.PointerRelease:
				if downBtn && ev.Button == 0 {
					wasMoved := movedFar
					downBtn = false
					movedFar = false
					pressedSig.Set(false)
					if !wasMoved {
						hit := hitTile(ev.X, ev.Y)
						playing := ui.Untrack(playingIdxFn)
						queue := pl.Queue()
						if hit >= 0 && hit != playing && hit < len(queue) && !queue[hit].Unavailable {
							pl.Jump(hit)
							a.playChanged()
							a.modelChanged()
						}
					}
				}
			case ui.PointerCancel:
				downBtn = false
				movedFar = false
				pressedSig.Set(false)
			}
		})

		type rowRange struct {
			r0, r1 int
			cols   int
		}
		visibleRows := ui.NewMemo(func() rowRange {
			l := layoutFn()
			h := hFn()
			at := addPoint(ws.shownSig.Get(), ws.panSig.Get())
			r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
			r1 := min(l.rows-1, int(math.Floor(float64((h-at.Y)/wallPitch))))
			for r0 <= r1 && at.Y+float32(r0)*wallPitch+wallTile < frost*0.1 {
				r0++
			}
			return rowRange{r0: r0, r1: r1, cols: l.cols}
		})
		rowKeys := ui.NewMemoFunc(func() []int {
			rr := visibleRows.Get()
			if rr.r0 > rr.r1 {
				return nil
			}
			out := make([]int, 0, rr.r1-rr.r0+1)
			for r := rr.r0; r <= rr.r1; r++ {
				out = append(out, r)
			}
			return out
		}, func(a, b []int) bool {
			if len(a) != len(b) {
				return false
			}
			for i := range a {
				if a[i] != b[i] {
					return false
				}
			}
			return true
		})

		type colRange struct {
			c0, c1 int
		}
		visibleCols := ui.NewMemo(func() colRange {
			l := layoutFn()
			w := wFn()
			at := addPoint(ws.shownSig.Get(), ws.panSig.Get())
			c0 := max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch))))
			c1 := min(l.cols-1, int(math.Floor(float64((w-at.X+wallSway)/wallPitch))))
			return colRange{c0: c0, c1: c1}
		})

		plane.Children(func() {
			ui.For(rowKeys, func(r int) wallRow { return wallRow(r) }, func(r int) {
				rowAnim := ui.NewAnimated(0, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
				rowAnims[r] = rowAnim
				ui.OnCleanup(func() {
					delete(rowAnims, r)
				})
				syncRowSway := func() {
					if pl.Playing() && !c.Preferences().ReduceMotion {
						to, _ := rowSwayTarget(r, c.Now())
						rowAnim.Animate(to, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
					} else {
						rowAnim.Animate(0, ui.Animation{Spring: ui.SpringOptions{Duration: 1200 * time.Millisecond}})
					}
				}
				untrack(syncRowSway)
				ui.Watch(func() uint64 {
					a.watchPlay()
					reduce := uint64(0)
					if c.Preferences().ReduceMotion {
						reduce = 1
					}
					playing := uint64(0)
					if pl.Playing() {
						playing = 1
					}
					return (swayTick.Get() << 2) | (playing << 1) | reduce
				}, func(_, _ uint64) {
					syncRowSway()
				})

				row := ui.Box().Key(wallRow(r)).Style(
					s.Position(s.Absolute),
					s.Top(float32(r)*wallPitch), s.Left(0),
					s.Width(func() s.Length { return s.Px(float32(layoutFn().cols) * wallPitch) }),
					s.Height(wallTile),
					ui.LivePose(ui.AnimatedPose{X: rowAnim}),
				)

				tileIndices := ui.NewMemoFunc(func() []int {
					a.watchModel()
					a.watchPlay()
					cr := visibleCols.Get()
					l := layoutFn()
					qLen := len(pl.Queue())
					if cr.c0 > cr.c1 {
						return nil
					}
					out := make([]int, 0, cr.c1-cr.c0+1)
					for col := cr.c0; col <= cr.c1; col++ {
						i := r*l.cols + col
						if i >= qLen {
							break
						}
						out = append(out, i)
					}
					return out
				}, func(a, b []int) bool {
					if len(a) != len(b) {
						return false
					}
					for i := range a {
						if a[i] != b[i] {
							return false
						}
					}
					return true
				})

				row.Children(func() {
					ui.For(tileIndices, func(i int) int { return i }, func(i int) {
						a.wallTile(i, r, layoutFn, playingIdxFn, hoverSig, pressedSig)
					})
				})
			})
		})
	})
}

// wallRow 为行提供稳定键。
type wallRow int

const (
	wallSway     = 36
	wallSwayHalf = 7 * time.Second
)

// rowSwayTarget 计算当前摆动目标与反向时间，相邻行方向相反。
func rowSwayTarget(r int, now time.Time) (float32, time.Duration) {
	half := int64(wallSwayHalf)
	k := now.UnixNano() / half
	to := float32(wallSway)
	if (k+int64(r))%2 != 0 {
		to = -to
	}
	return to, time.Duration(half - now.UnixNano()%half)
}

// wallTile 绘制队列封面，当前歌曲加环突出，悬停时显示信息。
func (a *app) wallTile(i, r int, layoutFn func() wallLayout, playingIdxFn func() int, hoverSig *ui.Signal[int], pressedSig *ui.Signal[bool]) {
	pl := a.pl
	queue := pl.Queue()
	if i < 0 || i >= len(queue) {
		return
	}
	tr := queue[i]
	isPlayingFn := func() bool { return playingIdxFn() == i }
	isHoveredFn := func() bool { return hoverSig.Get() == i }
	liftAnim := ui.AnimateTo(func() float32 {
		switch {
		case isPlayingFn():
			return 1.08
		case isHoveredFn() && pressedSig.Get():
			return 0.96
		case isHoveredFn():
			return 1.04
		default:
			return 1
		}
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}})

	attrs := []s.Attr{
		s.Position(s.Absolute),
		s.Left(func() s.Length {
			l := layoutFn()
			col := i - r*l.cols
			return s.Px(float32(col) * wallPitch)
		}),
		s.Top(0), s.Width(wallTile), s.Height(wallTile), s.Radius(12),
		ui.LivePose(ui.AnimatedPose{Scale: liftAnim}),
		s.Dynamic(func() s.Attr {
			if isPlayingFn() {
				return s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 30, Spread: -8, Color: s.RGBA(0, 0, 0, 0.6)})
			}
			return s.Attr{}
		}),
	}
	if tr.Unavailable {
		attrs = append(attrs, s.Opacity(0.4))
	}
	tile := ui.Box().Key(i).Style(attrs...).Label(tr.Name).ContextMenu(a.songItems(&tr, ""))
	tile.Children(func() {
		ui.DynamicOn(func() *ui.Bitmap {
			a.watchModel()
			return bitmap(a.art.get(sized(tr.Album.ImageURL, 240), false))
		}, func(*ui.Bitmap) {
			a.cover(tr.Album.ImageURL, 240, wallTile, 12)
		})
		ui.Show(isHoveredFn, func() {
			// 名称和歌手绘制在封面底部阴影上，随封面一起移动。
			ui.Column().Key("caption").Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
				s.Radius(12), s.Padding(8), s.Gap(1), s.Justify(s.End), s.TextColor(white),
				ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.78), To: s.Transparent, Angle: 0}),
			).PassThrough(true).Children(func() {
				ui.Text(tr.Name).Style(s.FontSize(12), s.FontWeight(700), s.SingleLine(true))
				if names := tr.ArtistNames(); names != "" {
					ui.Text(names).Style(s.FontSize(10.5), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
				}
			})
		})
		ui.Show(isPlayingFn, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(12), s.BorderWidth(2), s.BorderColor(white.Alpha(0.9))).PassThrough(true)
		})
	})
}

// wallBar 在墙面底部显示进度及居中的播放控制。
func (a *app) wallBar(accentFn func() s.Color) {
	c := ui.Current()
	pl := a.pl
	clockTick := ui.NewSignal(uint64(0))
	var tickCancel func()
	ui.OnCleanup(func() {
		if tickCancel != nil {
			tickCancel()
			tickCancel = nil
		}
	})
	ui.Effect(func() {
		a.watchPlay()
		clockTick.Get()
		if tickCancel != nil {
			tickCancel()
			tickCancel = nil
		}
		if pl.Playing() {
			tickCancel = c.After(250*time.Millisecond, func() {
				tickCancel = nil
				clockTick.Set(clockTick.Peek() + 1)
			})
		}
	})

	a.npRise(ui.Column().Key("wall-bar").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, 48, 24, 48), s.Gap(10)), 3).Children(func() {
		ui.DynamicOn(accentFn, func(accent s.Color) {
			a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35)).Key("np-scrub")
		})
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(func() string {
					a.watchPlay()
					clockTick.Get()
					return clock(pl.Position())
				}).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text(func() string {
					a.watchPlay()
					clockTick.Get()
					return "-" + clock(pl.Duration()-pl.Position())
				}).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func addPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X + q.X, Y: p.Y + q.Y} }

func subPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X - q.X, Y: p.Y - q.Y} }

// smoothstep 在 a 到 b 之间由 0 平滑过渡到 1。
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}
