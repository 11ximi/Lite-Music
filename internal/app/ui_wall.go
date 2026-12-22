package app

import (
	"math"
	"reflect"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 封面墙显示队列，支持全向拖动、甩动惯性和触控板跟手滚动，点击封面播放；
// 顶部显示当前歌曲信息与两行歌词，卡片保持静止，不再摇摆、抬升或模糊背景。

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

// layWall 使长队列形成可双向移动的宽墙，短队列按所需宽度居中。
func layWall(n int, w, h, top, foot float32) wallLayout {
	const pad = 40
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

// centre 计算使第 i 首封面尽量居于可移动区域中间的偏移。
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

// wallSong 在墙面上方显示当前封面的静态信息、操作与两行歌词。
func (a *app) wallSong(l npLayout, p palette) {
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
		active := c.WindowActive().Get()
		if lyricCancel != nil {
			lyricCancel()
			lyricCancel = nil
		}
		lines, _ := pl.Lyrics()
		if len(lines) == 0 || !pl.Playing() || !active {
			return
		}
		pos := pl.Position()
		cur := lyrics.Index(lines, pos)
		if cur+1 < len(lines) {
			lyricCancel = c.After(max(time.Millisecond, lines[cur+1].At-pos+20*time.Millisecond), func() {
				lyricCancel = nil
				lyricTick.Set(lyricTick.Peek() + 1)
			})
		}
	})

	coverSize := min(float32(96), l.wallHeaderH-16)
	if coverSize < 56 {
		coverSize = 56
	}
	ui.Row().Key("wall-song").Style(
		s.Width(s.Fill), s.Height(l.wallHeaderH), s.NoShrink(true), s.MinWidth(0),
		s.Padding(8, 0), s.Gap(16), s.Align(s.Center),
	).Children(func() {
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
			a.cover(tr.Album.ImageURL, 240, coverSize, 12).Style(s.NoShrink(true))
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(0)).Children(func() {
			a.npTitleRow(l.titleRowH, float32(20), 32, p)
			ui.Box().Style(s.Height(4))
			a.npMetaRow(l.metaRowH, l.metaFont, p)
			ui.Box().Style(s.Height(8))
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
					lp.next, lp.hasNext = lines[cur+1].Text, true
				}
				return lp
			}, func(lp lyricPair) {
				if lp.sung == "" && !lp.hasNext {
					return
				}
				ui.Text(lp.sung).Lang(lp.lang).TooltipTruncated().Style(
					s.Width(s.Fill), s.MinWidth(0), s.FontSize(libraryTextSize(16)), s.FontWeight(600),
					s.SingleLine(true), s.TextColor(p.text),
				)
				if lp.hasNext {
					ui.Text(lp.next).Lang(lp.lang).TooltipTruncated().Style(
						s.Width(s.Fill), s.MinWidth(0), s.FontSize(libraryTextSize(13)), s.FontWeight(500),
						s.SingleLine(true), s.TextColor(p.muted),
					)
				}
			})
		})
	})
}

// wall 将封面网格放入给定区域，卡片保持静止，仅保留拖动、抛掷惯性和触控板滚动。
func (a *app) wall(w, h float32, _ func() float32, p palette) {
	pl, ws := a.pl, &a.wallState
	ws.ensureSignals()

	layoutFn := func() wallLayout {
		a.watchModel()
		a.watchPlay()
		return layWall(len(pl.Queue()), w, h, 0, 0)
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
		l := layWall(len(pl.Queue()), w, h, 0, 0)
		if ws.track == "" {
			ws.setPan(ui.Point{})
			ws.setOff(l.centre(playing, w, h, 0, 0))
			ws.shown = ws.off
			ws.shownSig.Set(ws.off)
		} else if !l.shows(playing, addPoint(ws.shown, ws.pan), w, h, 0, 0) {
			ws.setOff(subPoint(l.centre(playing, w, h, 0, 0), ws.pan))
		}
		ws.track = tk
		syncBounds()
	}

	ui.Watch(ws.shownSig.Get, func(pt, _ ui.Point) {
		ws.shown = pt
	})
	ui.Watch(ws.offSig.Get, func(pt, _ ui.Point) {
		ws.off = pt
	})
	ui.Watch(func() uint64 {
		ws.panSig.Get()
		return a.watchModel() ^ (a.watchPlay() << 1)
	}, func(_, _ uint64) {
		centerCurrent()
		syncBounds()
	})

	area := ui.Box().Key("wall").Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Overflow(s.Clip), s.Background(p.paper()),
	)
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

		hitTile := func(px, py float32) int {
			// 指针回调拿到的是 wall-plane 局部坐标，可以用整面墙的尺寸，
			// 不能拿视口宽高提前拒绝滚动后的列/行。
			if px < 0 || py < 0 {
				return -1
			}
			queue := pl.Queue()
			l := layWall(len(queue), w, h, 0, 0)
			col := int(math.Floor(float64(px / wallPitch)))
			r := int(py / wallPitch)
			if col < 0 || col >= l.cols || r < 0 || r >= l.rows {
				return -1
			}
			if px-float32(col)*wallPitch >= wallTile || py-float32(r)*wallPitch >= wallTile {
				return -1
			}
			i := r*l.cols + col
			if i >= len(queue) {
				return -1
			}
			return i
		}

		plane := ui.Box().Key("wall-plane").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0),
			s.Width(func() s.Length { return s.Px(float32(layoutFn().cols) * wallPitch) }),
			s.Height(func() s.Length { return s.Px(float32(layoutFn().rows) * wallPitch) }),
			ui.LivePose(func() s.Transform {
				pt := ws.panSig.Get()
				return s.Transform{X: pt.X, Y: pt.Y}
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
			Snap:      func(pt ui.Point) ui.Point { return pt },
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
			}
		})

		type rowRange struct{ r0, r1 int }
		visibleRows := ui.NewMemo(func() rowRange {
			l := layoutFn()
			at := addPoint(ws.shownSig.Get(), ws.panSig.Get())
			r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
			r1 := min(l.rows-1, int(math.Floor(float64((h-at.Y)/wallPitch))))
			return rowRange{r0: r0, r1: r1}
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
		type colRange struct{ c0, c1 int }
		visibleCols := ui.NewMemo(func() colRange {
			l := layoutFn()
			at := addPoint(ws.shownSig.Get(), ws.panSig.Get())
			c0 := max(0, int(math.Floor(float64(-at.X/wallPitch))))
			c1 := min(l.cols-1, int(math.Floor(float64((w-at.X)/wallPitch))))
			return colRange{c0: c0, c1: c1}
		})

		plane.Children(func() {
			ui.For(rowKeys, func(r int) wallRow { return wallRow(r) }, func(r int) {
				row := ui.Box().Key(wallRow(r)).Style(
					s.Position(s.Absolute),
					s.Top(float32(r)*wallPitch), s.Left(0),
					s.Width(func() s.Length { return s.Px(float32(layoutFn().cols) * wallPitch) }),
					s.Height(wallTile),
				)
				tileItems := ui.NewMemoFunc(func() []wallTileItem {
					a.watchModel()
					a.watchPlay()
					cr := visibleCols.Get()
					l := layoutFn()
					queue := pl.Queue()
					if cr.c0 > cr.c1 {
						return nil
					}
					out := make([]wallTileItem, 0, cr.c1-cr.c0+1)
					for col := cr.c0; col <= cr.c1; col++ {
						i := r*l.cols + col
						if i >= len(queue) {
							break
						}
						out = append(out, wallTileItem{index: i, track: queue[i]})
					}
					return out
				}, func(a, b []wallTileItem) bool {
					if len(a) != len(b) {
						return false
					}
					for i := range a {
						if a[i].index != b[i].index || !reflect.DeepEqual(a[i].track, b[i].track) {
							return false
						}
					}
					return true
				})
				row.Children(func() {
					ui.For(tileItems, func(item wallTileItem) int { return item.index }, func(item wallTileItem) {
						a.wallTile(item.index, item.track, r, layoutFn, playingIdxFn, hoverSig, p)
					})
				})
			})
		})
	})
}

// wallRow 为行提供稳定键；wallTileItem 携带曲目快照，队列替换后同一位置的
// 卡片也必须重建，不能继续显示旧标题、封面与右键菜单。
type wallRow int

type wallTileItem struct {
	index int
	track music.Track
}

func (a *app) wallTile(i int, tr music.Track, r int, layoutFn func() wallLayout, playingIdxFn func() int, hoverSig *ui.Signal[int], p palette) {
	playing := func() bool { return playingIdxFn() == i }
	hovered := func() bool { return hoverSig.Get() == i }
	attrs := []s.Attr{
		s.Position(s.Absolute),
		s.Left(func() s.Length {
			l := layoutFn()
			col := i - r*l.cols
			return s.Px(float32(col) * wallPitch)
		}),
		s.Top(0), s.Width(wallTile), s.Height(wallTile), s.Radius(8),
		s.Background(func() s.Color {
			switch {
			case playing():
				return p.selected
			case hovered():
				return p.hover
			default:
				return p.surface
			}
		}),
		s.BorderWidth(func() float32 {
			if playing() {
				return 2
			}
			return 1
		}),
		s.BorderColor(func() s.Color {
			if playing() {
				return p.accent
			}
			return p.hairline
		}),
	}
	tip := tr.Name
	if tr.Unavailable {
		tip += " · " + T("This song isn't available")
	} else if names := tr.ArtistNames(); names != "" {
		tip += " · " + names
	}
	tile := ui.Box().Key(i).Label(tr.Name).Tooltip(tip).Style(attrs...).ContextMenu(a.songItems(&tr, ""))
	tile.Children(func() {
		const inset = float32(3)
		a.cover(tr.Album.ImageURL, 240, wallTile-2*inset, 6).Style(
			s.Position(s.Absolute), s.Top(inset), s.Left(inset),
		)
		ui.Show(hovered, func() {
			// 名称与歌手画在不透明主题条上，不再依赖覆盖封面的黑色渐变。
			ui.Column().Key("caption").Style(
				s.Position(s.Absolute), s.Left(inset), s.Right(inset), s.Bottom(inset),
				s.Padding(5, 6), s.Radius(4), s.Gap(1), s.Background(p.raised),
				s.BorderWidth(1), s.BorderColor(p.hairline),
			).PassThrough(true).Children(func() {
				ui.Text(tr.Name).TooltipTruncated().Style(
					s.Width(s.Fill), s.FontSize(libraryTextSize(10.5)), s.FontWeight(600),
					s.SingleLine(true), s.TextColor(p.text),
				)
				if tr.Unavailable {
					ui.Text(T("This song isn't available")).Style(
						s.Width(s.Fill), s.FontSize(libraryTextSize(9.5)), s.SingleLine(true), s.TextColor(p.accent),
					)
				} else if names := tr.ArtistNames(); names != "" {
					ui.Text(names).TooltipTruncated().Style(
						s.Width(s.Fill), s.FontSize(libraryTextSize(9.5)), s.SingleLine(true), s.TextColor(p.muted),
					)
				}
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
