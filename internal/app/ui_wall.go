package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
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
func (a *app) wallPane(c *ui.Context, tr *music.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool) {
	// 当前歌曲从左上标签栏下方开始。
	top := topBar(c) + npTabsHeight
	songH := min(max(h*0.36, 200), 320)
	// 墙面延伸到磨砂区下方，但静止时首尾行避开顶部磨砂和底部模糊区。
	const frost, foot = 72, 112
	wallY := top + songH - frost/2
	a.wall(c, wallY, w, h-wallY, frost, foot, frost)
	// 封面向上时逐渐模糊并叠加同一背景，磨砂顶部完全不透明，与上方无缝衔接。
	a.npRise(ui.Box(c.Key("wall-frost")), 2).Absolute().Top(wallY).Left(0).Right(0).Height(frost).PassThrough().
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: ui.RGB(0, 0, 0), To: ui.Transparent, Angle: 180}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 {
				return 1 - smoothstep(0.1, 0.85, t)
			})
		})
	// 控件下方的封面模糊并大幅淡出，保证控制可读。
	a.npRise(ui.Box(c.Key("wall-foot")), 2).Absolute().Left(0).Right(0).Bottom(0).Height(foot).PassThrough().
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: ui.RGB(0, 0, 0), To: ui.Transparent, Angle: 0}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
		})
	a.wallSong(c, tr, art, top, songH)
	a.wallBar(c, accent)
	a.npRise(reveal(npTabsRow(c, w), pointerIn), 0).Children(func() { a.paneTabs(c) })
}

// wallSong 在墙面上方显示呼吸封面、曲名、当前歌词和下一行。
func (a *app) wallSong(c *ui.Context, tr *music.Track, art *artwork, top, h float32) {
	pl := a.pl
	ui.Row(c.Key("wall-song")).Absolute().Top(top).Left(0).Right(0).Height(h).Padding(0, 72).Gap(36).
		Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		// 此处不使用可倾斜甩动的播放页封面，指针应移动墙面。
		size := h - 48
		radius := a.npRadius(c, 16, size)
		// 飞入按角落缩放，呼吸按中心缩放，因此用两层容器分开处理。
		fly := ui.Box(c.Key(coverKey{tr.ID, 0})).Size(size, size).Shrink(0)
		a.npMorph(c, fly).Children(func() {
			cov := ui.Box(c).Fill().Radius(radius).Shadow(0, 24, 50, -12, ui.RGBA(0, 0, 0, 0.55))
			scale := float32(1)
			if !pl.Playing() {
				scale = 0.92
			}
			a.npBreathe(cov, scale)
			in := artIn(cov, bitmap(art))
			if in < 1 {
				cov.Background(white.Alpha(0.08))
			}
			cov.Children(func() { artImage(c, bitmap(art), radius, in) })
		})
		a.npRise(ui.Column(c).Width(440).Shrink(1).MinWidth(0).Gap(4), 1).Children(func() {
			if r := pl.Radio(); r != "" {
				a.radioChip(c, r)
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tr.Name).FontSize(26).FontWeight(800).LetterSpacing(-0.4).SingleLine().Shrink(1).MinWidth(0)
				a.likeButton(c.Key("like"), tr, 20, white.Alpha(0.7))
				a.songMenu(c.Key("more"), tr, 20, white.Alpha(0.7)).Margin(0, -8, 0, 0)
			})
			a.artistLinks(c, tr, white.Alpha(0.6), white, true).FontSize(14).SingleLine()
			lines, _ := pl.Lyrics()
			if len(lines) == 0 {
				return
			}
			pos := pl.Position()
			cur := lyrics.Index(lines, pos)
			// 下一行开始时重绘。
			if pl.Playing() && cur+1 < len(lines) {
				c.After(lines[cur+1].At - pos + 20*time.Millisecond)
			}
			sung := ""
			if cur >= 0 {
				sung = lines[cur].Text
			}
			lang := lyrics.Lang(lines)
			ui.Text(c, sung).Lang(lang).FontSize(17).FontWeight(700).TextColor(white.Alpha(0.85)).MaxLines(2).Margin(14, 0, 0, 0)
			if cur+1 < len(lines) {
				ui.Text(c, lines[cur+1].Text).Lang(lang).FontSize(14).FontWeight(600).TextColor(white.Alpha(0.38)).SingleLine()
			}
		})
	})
}

// wall 将封面放入给定区域，首行留 top、末行留 foot，顶部磨砂高 frost。
func (a *app) wall(c *ui.Context, y, w, h, top, foot, frost float32) {
	pl, ws := a.pl, &a.wallState
	queue := pl.Queue()
	l := layWall(len(queue), w, h, top, foot)
	playing := -1
	if order, at := pl.PlayOrder(); at >= 0 && at < len(order) {
		playing = order[at]
	}
	// 初次显示居中定位当前歌曲，之后仅做必要滚动以显示新曲，拖动中不自动定位。
	if tr := pl.Current(); tr != nil && tr.Source+"\x00"+tr.ID != ws.track && playing >= 0 {
		if ws.track == "" {
			ws.pan, ws.off = ui.Point{}, l.centre(playing, w, h, top, foot)
		} else if !l.shows(playing, addPoint(ws.shown, ws.pan), w, h, top, foot) {
			ws.off = subPoint(l.centre(playing, w, h, top, foot), ws.pan)
		}
		ws.track = tr.Source + "\x00" + tr.ID
	}

	// 裁剪区域固定，只允许封面进入磨砂区，不能越过顶部覆盖歌曲信息。
	area := ui.Box(c.Key("wall")).Absolute().Top(y).Left(0).Right(0).Bottom(0).Clip()
	a.npRise(area, 2)
	// 触控板和滚轮直接移动墙面，沿用输入的惯性距离。
	area.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputScroll {
			return false
		}
		ws.off = ws.shown // 滑动停止时显示的位置
		at := addPoint(ws.shown, ws.pan)
		ws.pan = subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), ws.shown)
		return true
	})
	area.Children(func() {
		bounds := l.bounds
		bounds.X -= ws.pan.X
		bounds.Y -= ws.pan.Y
		plane := ui.Box(c.Key("wall-plane")).Absolute().Top(0).Left(0).
			Size(float32(l.cols)*wallPitch, float32(l.rows)*wallPitch).
			Translate(ws.pan.X, ws.pan.Y).
			Draggable(&ws.off, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p }, Animation: wallGlide})
		ws.shown = plane.DragOffset()
		at := addPoint(ws.shown, ws.pan)
		// 播放时各行摆动，暂停后归稳。
		swaying := pl.Playing() && !c.Preferences().ReduceMotion
		now := c.Now()
		if swaying {
			_, turn := rowSwayTarget(0, now)
			c.After(turn)
		}
		// 封面不单独接收按下事件，以免阻止拖墙；按上一帧实际摆动位置命中，排除控制区、深磨砂区及被控件占用的指针。
		pointRow, pointX := -1, float32(0)
		if px, py, over := plane.PointerPosition(); over && plane.Hovered() && !plane.Dragging() && px >= 0 && py >= 0 &&
			at.Y+py > frost/2 && at.Y+py < h-foot && py-float32(int(py/wallPitch))*wallPitch < wallTile {
			pointRow, pointX = int(py/wallPitch), px
		}
		planeX := plane.Bounds().X
		hover := -1
		pressed := plane.Pressed()
		// 仅构建视口内及摆动范围附近的封面。
		c0 := max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch))))
		c1 := min(l.cols-1, int(math.Floor(float64((w-at.X+wallSway)/wallPitch))))
		r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
		r1 := min(l.rows-1, int(math.Floor(float64((h-at.Y)/wallPitch))))
		plane.Children(func() {
			for r := r0; r <= r1; r++ {
				// 完全位于不透明磨砂顶部下方的行不构建。
				if at.Y+float32(r)*wallPitch+wallTile < frost*0.1 {
					continue
				}
				// 行摆动仅请求绘制，不重建视图。
				row := ui.Box(c.Key(wallRow(r))).Absolute().Top(float32(r)*wallPitch).Left(0).
					Size(float32(l.cols)*wallPitch, wallTile)
				if swaying {
					to, _ := rowSwayTarget(r, now)
					row.AnimatePose(ui.Pose{X: to}, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
				} else {
					row.AnimatePose(ui.Pose{}, ui.Animation{Spring: ui.SpringOptions{Duration: 1200 * time.Millisecond}})
				}
				if r == pointRow {
					x := pointX
					if b := row.Bounds(); b.W > 0 {
						x -= b.X - planeX // 此前的摆动幅度
					}
					col := int(math.Floor(float64(x / wallPitch)))
					if i := r*l.cols + col; x >= 0 && col < l.cols && i < len(queue) && x-float32(col)*wallPitch < wallTile {
						hover = i
						plane.Cursor(ui.CursorPointer)
					}
				}
				row.Children(func() {
					for col := c0; col <= c1; col++ {
						i := r*l.cols + col
						if i >= len(queue) {
							break
						}
						lift := float32(1)
						switch {
						case i == playing:
							lift = 1.08
						case i == hover && pressed:
							lift = 0.96
						case i == hover:
							lift = 1.04
						}
						a.wallTile(c, &queue[i], i, float32(col)*wallPitch, i == playing, i == hover, lift)
					}
				})
			}
		})
		if plane.Clicked() && hover >= 0 && hover != playing && !queue[hover].Unavailable {
			pl.Jump(hover)
		}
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
func (a *app) wallTile(c *ui.Context, tr *music.Track, i int, x float32, playing, hovered bool, lift float32) {
	tile := ui.Box(c.Key(i)).Absolute().Left(x).Top(0).Size(wallTile, wallTile).Radius(12).
		Label(tr.Name).ContextMenu(a.songItems(tr, ""))
	tile.AnimatePose(ui.Pose{Scale: lift}, ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}})
	if tr.Unavailable {
		tile.Opacity(0.4)
	}
	if playing {
		tile.Shadow(0, 14, 30, -8, ui.RGBA(0, 0, 0, 0.6))
	}
	tile.Children(func() {
		a.cover(c, tr.Album.ImageURL, 240, wallTile, 12)
		if hovered {
			// 名称和歌手绘制在封面底部阴影上，随封面一起移动。
			ui.Column(c.Key("caption")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(12).Padding(8).Gap(1).
				Justify(ui.End).PassThrough().TextColor(white).
				Gradient(ui.RGBA(0, 0, 0, 0.78), ui.Transparent, 0).
				Children(func() {
					ui.Text(c, tr.Name).FontSize(12).FontWeight(700).SingleLine()
					if names := tr.ArtistNames(); names != "" {
						ui.Text(c, names).FontSize(10.5).TextColor(white.Alpha(0.7)).SingleLine()
					}
				})
		}
		if playing {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(12).Border(2, white.Alpha(0.9)).PassThrough()
		}
	})
}

// wallBar 在墙面底部显示进度及居中的播放控制。
func (a *app) wallBar(c *ui.Context, accent ui.Color) {
	pl := a.pl
	a.npRise(ui.Column(c.Key("wall-bar")).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 48, 24, 48).Gap(10), 3).Children(func() {
		a.scrubber(c.Key("wall-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				ui.Text(c, clock(pl.Position())).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
			})
			a.transport(c, white, white.Alpha(0.45), white, 22)
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).Children(func() {
				ui.Text(c, "-"+clock(pl.Duration()-pl.Position())).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.5))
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
