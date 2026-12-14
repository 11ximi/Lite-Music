package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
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
func (a *app) wallPane(tr *music.Track, art *artwork, accent s.Color, w, h float32, pointerIn bool) {
	// 当前歌曲从左上标签栏下方开始。
	top := topBar() + npTabsHeight
	songH := min(max(h*0.36, 200), 320)
	// 墙面延伸到磨砂区下方，但静止时首尾行避开顶部磨砂和底部模糊区。
	const frost, foot = 72, 112
	wallY := top + songH - frost/2
	a.wall(wallY, w, h-wallY, frost, foot, frost)
	// 封面向上时逐渐模糊并叠加同一背景，磨砂顶部完全不透明，与上方无缝衔接。
	a.npRise(ui.Box().Key("wall-frost"), 2).Style(s.Position(s.Absolute), s.Top(wallY), s.Left(0), s.Right(0), s.Height(frost)).PassThrough(true).
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 {
				return 1 - smoothstep(0.1, 0.85, t)
			})
		})
	// 控件下方的封面模糊并大幅淡出，保证控制可读。
	a.npRise(ui.Box().Key("wall-foot"), 2).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(foot)).PassThrough(true).
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 0}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
		})
	a.wallSong(tr, art, top, songH)
	a.wallBar(accent)
	a.npRise(reveal(npTabsRow(w), pointerIn), 0).Children(func() { a.paneTabs() })
}

// wallSong 在墙面上方显示呼吸封面、曲名、当前歌词和下一行。
func (a *app) wallSong(tr *music.Track, art *artwork, top, h float32) {
	a.ensureSignals()
	c := ui.Current()
	pl := a.pl
	ui.Row().Key("wall-song").Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Height(h), s.Padding(0, 72), s.Gap(36), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		// 此处不使用可倾斜甩动的播放页封面，指针应移动墙面。
		size := h - 48
		radius := a.npRadius(16, size)
		// 飞入按角落缩放，呼吸按中心缩放，因此用两层容器分开处理。
		fly := ui.Box().Key(coverKey{tr.ID, 0}).Style(s.Width(size), s.Height(size), s.NoShrink(true))
		a.npMorph(fly).Children(func() {
			getBmp := func() *ui.Bitmap {
				a.sigUI.artRev.Get()
				return bitmap(a.art.get(sized(tr.Album.ImageURL, 600), true))
			}
			in := artFadeIn(getBmp)
			cov := ui.Box().Style(
				s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius),
				s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}),
				s.Background(func() s.Color {
					if in.Get() < 1 {
						return white.Alpha(0.08)
					}
					return s.Transparent
				}),
			)
			scale := float32(1)
			if !pl.Playing() {
				scale = 0.92
			}
			a.npBreathe(cov, scale)
			cov.Children(func() { artImageReactive(getBmp, radius, in) })
		})
		a.npRise(ui.Column().Style(s.Width(440), s.Shrink(1), s.MinWidth(0), s.Gap(4)), 1).Children(func() {
			if r := pl.Radio(); r != "" {
				a.radioChip(r)
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(tr.Name).Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.4), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				a.likeButton(tr, 20, white.Alpha(0.7))
				a.songMenu(tr, 20, white.Alpha(0.7)).Style(s.Margin(0, -8, 0, 0))
			})
			a.artistLinks(tr, white.Alpha(0.6), white, true).Style(s.FontSize(14), s.SingleLine(true))
			var cancelNext func()
			ui.OnCleanup(func() {
				if cancelNext != nil {
					cancelNext()
					cancelNext = nil
				}
			})
			ui.Dynamic(func() {
				a.sigUI.playRev.Get()
				a.sigUI.posSig.Get()
				if cancelNext != nil {
					cancelNext()
					cancelNext = nil
				}
				lines, _ := pl.Lyrics()
				if len(lines) == 0 {
					return
				}
				pos := pl.Position()
				cur := lyrics.Index(lines, pos)
				// 下一行开始时重绘。
				if pl.Playing() && cur+1 < len(lines) {
					cancelNext = c.After(lines[cur+1].At-pos+20*time.Millisecond, func() {
						cancelNext = nil
						a.bumpPlayback()
					})
				}
				sung := ""
				if cur >= 0 {
					sung = lines[cur].Text
				}
				lang := lyrics.Lang(lines)
				ui.Text(sung).Lang(lang).Style(s.FontSize(17), s.FontWeight(700), s.TextColor(white.Alpha(0.85)), s.MaxLines(2), s.Margin(14, 0, 0, 0))
				if cur+1 < len(lines) {
					ui.Text(lines[cur+1].Text).Lang(lang).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.38)), s.SingleLine(true))
				}
			})
		})
	})
}

// wall 将封面放入给定区域，首行留 top、末行留 foot，顶部磨砂高 frost。
func (a *app) wall(y, w, h, top, foot, frost float32) {
	a.ensureSignals()
	c := ui.Current()
	pl, ws := a.pl, &a.wallState

	playingIdx := func() int {
		if order, at := pl.PlayOrder(); at >= 0 && at < len(order) {
			return order[at]
		}
		return -1
	}

	// 初次显示居中定位当前歌曲，在创建 Draggable 信号前设定初值以避免首帧跳动。
	if tr := pl.Current(); tr != nil && tr.Source+"\x00"+tr.ID != ws.track {
		queue := pl.Queue()
		l := layWall(len(queue), w, h, top, foot)
		if playing := playingIdx(); playing >= 0 {
			if ws.track == "" {
				ws.pan, ws.off = ui.Point{}, l.centre(playing, w, h, top, foot)
				ws.shown = ws.off
			} else if !l.shows(playing, addPoint(ws.shown, ws.pan), w, h, top, foot) {
				ws.off = subPoint(l.centre(playing, w, h, top, foot), ws.pan)
			}
			ws.track = tr.Source + "\x00" + tr.ID
		}
	}

	offSig := ui.NewSignal(ws.off)
	panSig := ui.NewSignal(ws.pan)
	shownSig := ui.NewSignal(ws.shown)
	draggingSig := ui.NewSignal(false)
	hoverIdx := ui.NewSignal(-1)
	pressedSig := ui.NewSignal(false)
	swayTick := ui.NewSignal[uint64](0)

	ui.Watch(offSig.Get, func(v, _ ui.Point) { ws.off = v })
	ui.Watch(panSig.Get, func(v, _ ui.Point) { ws.pan = v })
	ui.Watch(shownSig.Get, func(v, _ ui.Point) { ws.shown = v })

	initLayout := layWall(len(pl.Queue()), w, h, top, foot)
	dragBounds := initLayout.bounds
	dragBounds.X -= ws.pan.X
	dragBounds.Y -= ws.pan.Y
	syncBounds := func() {
		l := layWall(len(pl.Queue()), w, h, top, foot)
		dragBounds = l.bounds
		dragBounds.X -= ws.pan.X
		dragBounds.Y -= ws.pan.Y
	}

	ui.Watch(func() uint64 {
		a.sigUI.trackKeySig.Get()
		return a.sigUI.playRev.Get()
	}, func(_, _ uint64) {
		queue := pl.Queue()
		l := layWall(len(queue), w, h, top, foot)
		syncBounds()
		if tr := pl.Current(); tr != nil && tr.Source+"\x00"+tr.ID != ws.track {
			if playing := playingIdx(); playing >= 0 {
				if ws.track == "" {
					ws.pan, ws.off = ui.Point{}, l.centre(playing, w, h, top, foot)
					ws.shown = ws.off
					panSig.Set(ws.pan)
					offSig.Set(ws.off)
					shownSig.Set(ws.shown)
					syncBounds()
				} else if !l.shows(playing, addPoint(shownSig.Peek(), ws.pan), w, h, top, foot) {
					ws.off = subPoint(l.centre(playing, w, h, top, foot), ws.pan)
					offSig.Set(ws.off)
				}
				ws.track = tr.Source + "\x00" + tr.ID
			}
		}
	})

	// 播放时调度行摆动反向时间。
	var cancelSway func()
	ui.OnCleanup(func() {
		if cancelSway != nil {
			cancelSway()
			cancelSway = nil
		}
	})
	ui.Effect(func() {
		swayTick.Get()
		a.sigUI.playingSig.Get()
		a.sigUI.playRev.Get()
		if cancelSway != nil {
			cancelSway()
			cancelSway = nil
		}
		if pl.Playing() && !c.Preferences().ReduceMotion {
			_, turn := rowSwayTarget(0, c.Now())
			cancelSway = c.After(turn, func() {
				cancelSway = nil
				swayTick.Set(swayTick.Peek() + 1)
			})
		}
	})

	// 裁剪区域固定，只允许封面进入磨砂区，不能越过顶部覆盖歌曲信息。
	area := ui.Box().Key("wall").Style(s.Position(s.Absolute), s.Top(y), s.Left(0), s.Right(0), s.Bottom(0), s.Overflow(s.Clip))
	a.npRise(area, 2)
	// 触控板和滚轮直接移动墙面，沿用输入的惯性距离。
	area.OnScroll(func(ev ui.ScrollEvent) bool {
		l := layWall(len(pl.Queue()), w, h, top, foot)
		curShown := shownSig.Peek()
		ws.off = curShown
		offSig.Set(curShown)
		at := addPoint(curShown, ws.pan)
		nextPan := subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), curShown)
		ws.pan = nextPan
		panSig.Set(nextPan)
		syncBounds()
		return true
	})

	area.Children(func() {
		rowEls := map[int]ui.Element{}
		var plane ui.Element
		ptrX, ptrY := float32(0), float32(0)

		hitTile := func(px, py float32) int {
			if draggingSig.Peek() || px < 0 || py < 0 {
				return -1
			}
			at := addPoint(shownSig.Peek(), panSig.Peek())
			if at.Y+py <= frost/2 || at.Y+py >= h-foot || py-float32(int(py/wallPitch))*wallPitch >= wallTile {
				return -1
			}
			r := int(py / wallPitch)
			x := px
			if rowEl, ok := rowEls[r]; ok {
				if b, pb := rowEl.Bounds(), plane.Bounds(); b.W > 0 {
					x -= b.X - pb.X // 此前的摆动幅度
				}
			}
			queue := pl.Queue()
			l := layWall(len(queue), w, h, top, foot)
			col := int(math.Floor(float64(x / wallPitch)))
			if i := r*l.cols + col; x >= 0 && col < l.cols && i < len(queue) && x-float32(col)*wallPitch < wallTile {
				return i
			}
			return -1
		}

		plane = ui.Box().Key("wall-plane").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0),
			s.Width(func() s.Length {
				a.sigUI.playRev.Get()
				return s.Px(float32(layWall(len(pl.Queue()), w, h, top, foot).cols) * wallPitch)
			}),
			s.Height(func() s.Length {
				a.sigUI.playRev.Get()
				return s.Px(float32(layWall(len(pl.Queue()), w, h, top, foot).rows) * wallPitch)
			}),
			s.X(func() float32 { return panSig.Get().X }),
			s.Y(func() float32 { return panSig.Get().Y }),
			s.Cursor(func() s.CursorShape {
				if hoverIdx.Get() >= 0 {
					return s.CursorPointer
				}
				return s.CursorDefault
			}),
		).Draggable(offSig, ui.DraggableOptions{
			Bounds:    &dragBounds,
			Snap:      func(p ui.Point) ui.Point { return p },
			Animation: wallGlide,
			Dragging:  draggingSig,
			Shown:     shownSig,
		})

		plane.OnHover(func(in bool) {
			if !in {
				hoverIdx.Set(-1)
			}
		})
		plane.OnPointerMove(func(x, y float32) {
			ptrX, ptrY = x, y
			hoverIdx.Set(hitTile(x, y))
		})
		plane.OnPointer(func(ev ui.PointerEvent) {
			ptrX, ptrY = ev.X, ev.Y
			switch ev.Kind {
			case ui.PointerPress:
				pressedSig.Set(true)
				hoverIdx.Set(hitTile(ev.X, ev.Y))
			case ui.PointerMove:
				hoverIdx.Set(hitTile(ev.X, ev.Y))
			case ui.PointerRelease, ui.PointerCancel:
				pressedSig.Set(false)
				if ev.Kind == ui.PointerRelease {
					hoverIdx.Set(hitTile(ev.X, ev.Y))
				}
			}
		})
		plane.OnClick(func() {
			idx := hitTile(ptrX, ptrY)
			if idx < 0 {
				idx = hoverIdx.Peek()
			}
			queue := pl.Queue()
			playing := playingIdx()
			if idx >= 0 && idx < len(queue) && idx != playing && !queue[idx].Unavailable {
				pl.Jump(idx)
				a.bumpPlayback()
			}
		})

		// 仅构建视口内及摆动范围附近的封面行。
		visibleRows := func() []int {
			a.sigUI.playRev.Get()
			l := layWall(len(pl.Queue()), w, h, top, foot)
			at := addPoint(shownSig.Get(), panSig.Get())
			r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
			r1 := min(l.rows-1, int(math.Floor(float64((h-at.Y)/wallPitch))))
			out := make([]int, 0, max(0, r1-r0+1))
			for r := r0; r <= r1; r++ {
				// 完全位于不透明磨砂顶部下方的行不构建。
				if at.Y+float32(r)*wallPitch+wallTile < frost*0.1 {
					continue
				}
				out = append(out, r)
			}
			return out
		}

		plane.Children(func() {
			ui.For(visibleRows, func(r int) wallRow { return wallRow(r) }, func(r int) {
				// 行摆动仅请求绘制，不重建视图。
				swayX := ui.NewAnimated(0, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
				ui.Effect(func() {
					swayTick.Get()
					a.sigUI.playingSig.Get()
					a.sigUI.playRev.Get()
					if pl.Playing() && !c.Preferences().ReduceMotion {
						to, _ := rowSwayTarget(r, c.Now())
						swayX.Animate(to, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
					} else {
						swayX.Animate(0, ui.Animation{Spring: ui.SpringOptions{Duration: 1200 * time.Millisecond}})
					}
				})
				row := ui.Box().Key(wallRow(r)).Style(
					s.Position(s.Absolute), s.Top(float32(r)*wallPitch), s.Left(0),
					s.Width(func() s.Length {
						a.sigUI.playRev.Get()
						return s.Px(float32(layWall(len(pl.Queue()), w, h, top, foot).cols) * wallPitch)
					}),
					s.Height(wallTile),
					ui.LivePose(ui.AnimatedPose{X: swayX}),
				)
				rowEls[r] = row
				ui.OnCleanup(func() { delete(rowEls, r) })

				visibleCols := func() []int {
					a.sigUI.playRev.Get()
					queue := pl.Queue()
					l := layWall(len(queue), w, h, top, foot)
					at := addPoint(shownSig.Get(), panSig.Get())
					c0 := max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch))))
					c1 := min(l.cols-1, int(math.Floor(float64((w-at.X+wallSway)/wallPitch))))
					out := make([]int, 0, max(0, c1-c0+1))
					for col := c0; col <= c1; col++ {
						if r*l.cols+col >= len(queue) {
							break
						}
						out = append(out, col)
					}
					return out
				}
				row.Children(func() {
					ui.For(visibleCols, func(col int) int { return col }, func(col int) {
						queue := pl.Queue()
						l := layWall(len(queue), w, h, top, foot)
						i := r*l.cols + col
						if i >= len(queue) {
							return
						}
						a.wallTile(&queue[i], i, float32(col)*wallPitch, playingIdx, hoverIdx, pressedSig)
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

var wallPlayingShadow = []s.BoxShadow{{X: 0, Y: 14, Blur: 30, Spread: -8, Color: s.RGBA(0, 0, 0, 0.6)}}

// wallTile 绘制队列封面，当前歌曲加环突出，悬停时显示信息。
func (a *app) wallTile(tr *music.Track, i int, x float32, playingIdx func() int, hoverIdx *ui.Signal[int], pressedSig *ui.Signal[bool]) {
	isPlaying := func() bool {
		a.sigUI.trackKeySig.Get()
		a.sigUI.playRev.Get()
		return playingIdx() == i
	}
	isHovered := func() bool { return hoverIdx.Get() == i }
	attrs := []s.Attr{
		s.Position(s.Absolute), s.Left(x), s.Top(0), s.Width(wallTile), s.Height(wallTile), s.Radius(12),
		s.Scale(func() float32 {
			switch {
			case isPlaying():
				return 1.08
			case isHovered() && pressedSig.Get():
				return 0.96
			case isHovered():
				return 1.04
			default:
				return 1
			}
		}),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}}, Pose: true}),
		s.Shadow(func() []s.BoxShadow {
			if isPlaying() {
				return wallPlayingShadow
			}
			return nil
		}),
	}
	if tr.Unavailable {
		attrs = append(attrs, ui.LiveOpacity(0.4))
	}
	tile := ui.Box().Key(i).Style(attrs...).Label(tr.Name).ContextMenu(a.songItems(tr, ""))
	tile.Children(func() {
		a.cover(tr.Album.ImageURL, 240, wallTile, 12)
		ui.Show(isHovered, func() {
			// 名称和歌手绘制在封面底部阴影上，随封面一起移动。
			ui.Column().Key("caption").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(12), s.Padding(8), s.Gap(1), s.Justify(s.End), s.TextColor(white), ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.78), To: s.Transparent, Angle: 0})).PassThrough(true).
				Children(func() {
					ui.Text(tr.Name).Style(s.FontSize(12), s.FontWeight(700), s.SingleLine(true))
					if names := tr.ArtistNames(); names != "" {
						ui.Text(names).Style(s.FontSize(10.5), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
					}
				})
		})
		ui.Show(isPlaying, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(12), s.BorderWidth(2), s.BorderColor(white.Alpha(0.9))).PassThrough(true)
		})
	})
}

// wallBar 在墙面底部显示进度及居中的播放控制。
func (a *app) wallBar(accent s.Color) {
	a.ensureSignals()
	pl := a.pl
	a.npRise(ui.Column().Key("wall-bar").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, 48, 24, 48), s.Gap(10)), 3).Children(func() {
		a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(func() string {
					a.sigUI.posSig.Get()
					a.sigUI.playRev.Get()
					return clock(pl.Position())
				}).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text(func() string {
					a.sigUI.posSig.Get()
					a.sigUI.playRev.Get()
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
