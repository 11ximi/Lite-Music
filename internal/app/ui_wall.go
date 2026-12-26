package app

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/11ximi/lite-music/internal/music"
)

// 选歌页按窗口宽度在封面卡片网格和紧凑歌曲列表之间切换：
// 宽窗用带标题与歌手的封面卡片浏览，窄窗或大字号回退为可读的单列列表。
const (
	wallGridGap     = 10
	wallGridPadX    = 16
	wallGridPadTop  = 4
	wallCardPad     = 6
	wallRingPad     = 2
	wallLabelGap    = 4
	wallLineGap     = 1
	wallTitleSize   = 13.5
	wallArtistSize  = 12
	wallItemPadX    = 10
	wallItemPadY    = 8
	wallItemCover   = 40
	wallItemIndexW  = 22
	wallListLineGap = 3
)

// wallState 保存选歌页自动定位的曲目、键盘选择与紧凑列表的滚动位置。
type wallState struct {
	track  string // 上次自动定位的曲目键，未显示时为空
	sel    *ui.Signal[int]
	scroll *ui.ScrollState
}

func (ws *wallState) ensureSel() *ui.Signal[int] {
	if ws.sel == nil {
		ws.sel = ui.NewSignal(-1)
	}
	return ws.sel
}

// wallCard 是队列中的一个位置，随队列替换一起更新网格或列表内容。
type wallCard struct {
	index int
	track music.Track
}

type wallGridMetrics struct {
	minW, cellW, titleH, artistH, cellH float32
	cols                                int
}

// wallGridFor 计算可按宽度完整放下的卡片列数：每列至少 minW 宽，格子均分剩余宽度。
func wallGridFor(w, scale float32) wallGridMetrics {
	gap := float32(wallGridGap)
	inner := max(0, w-2*wallGridPadX)
	minW := 132 + 28*max(0, scale-1)
	cols := max(1, int(math.Floor(float64((inner+gap)/(minW+gap)))))
	cellW := inner
	if cols > 1 {
		cellW = (inner - gap*float32(cols-1)) / float32(cols)
	}
	titleH := float32(math.Ceil(float64(wallTitleSize * scale * 1.3)))
	artistH := float32(math.Ceil(float64(wallArtistSize * scale * 1.25)))
	frameW := max(float32(0), cellW-2*wallCardPad)
	cellH := 2*wallCardPad + frameW + wallLabelGap + titleH + wallLineGap + artistH
	return wallGridMetrics{minW: minW, cellW: cellW, titleH: titleH, artistH: artistH, cellH: cellH, cols: cols}
}

type wallListMetrics struct {
	titleH, subH, rowHeight float32
}

func wallListFor(scale float32) wallListMetrics {
	titleH := float32(math.Ceil(float64(wallTitleSize * scale * 1.35)))
	subH := float32(math.Ceil(float64(wallArtistSize * scale * 1.3)))
	return wallListMetrics{
		titleH:    titleH,
		subH:      subH,
		rowHeight: max(float32(54), 2*wallItemPadY+wallListLineGap+titleH+subH),
	}
}

// wallPlayingIndex 返回当前曲目在队列数组中的位置，空队列返回 -1。
func (a *app) wallPlayingIndex() int {
	if order, at := a.pl.PlayOrder(); at >= 0 && at < len(order) {
		return order[at]
	}
	return -1
}

func (a *app) playWallCard(card wallCard) {
	if card.track.Unavailable || a.wallPlayingIndex() == card.index {
		return
	}
	a.pl.Jump(card.index)
	a.playChanged()
	a.modelChanged()
}

func (a *app) wall(l npLayout, w float32, p palette) {
	if w <= 0 {
		return
	}
	if l.split && l.scale <= 1.5 {
		a.wallGrid(w, l.scale, p)
		return
	}
	a.wallList(p, wallListFor(l.scale))
}

func (a *app) wallCards() []wallCard {
	a.watchModel()
	queue := a.pl.Queue()
	out := make([]wallCard, len(queue))
	for i := range queue {
		out[i] = wallCard{index: i, track: queue[i]}
	}
	return out
}

// wallFollow 让当前播放曲目在首次显示和切歌后保持可见，并把键盘选择同步到当前曲目。
// 首次定位放到首帧布局之后，网格此时才算好列数与目标行。
func (a *app) wallFollow(scroll func(int, style.Alignment), sel *ui.Signal[int], firstAlign style.Alignment) {
	first, target := true, -1
	ui.AfterFrame(func() {
		if first && target >= 0 {
			first = false
			scroll(target, firstAlign)
		}
	})
	ui.Watch(func() int {
		a.watchModel()
		a.watchPlay()
		return a.wallPlayingIndex()
	}, func(at, _ int) {
		if at < 0 {
			return
		}
		if sel.Peek() != at {
			sel.Set(at)
		}
		target = at
		if !first {
			// 已有布局后只做最小滚动，让正在播放的卡片进入可见范围。
			scroll(at, style.Alignment(0))
		}
	})
}

func wallTip(tr music.Track) string {
	tip := tr.Name
	if tr.Unavailable {
		return tip + " · " + T("This song isn't available")
	}
	if names := tr.ArtistNames(); names != "" {
		tip += " · " + names
	}
	return tip
}

func (a *app) wallGrid(w, scale float32, p palette) {
	ws := &a.wallState
	sel := ws.ensureSel()
	m := wallGridFor(w, scale)
	grid := ui.GridView(a.wallCards, func(card wallCard) int { return card.index }, func(card wallCard, r ui.ListRow) {
		a.wallGridCell(card, r, m, p)
	}).CellSize(m.minW, m.cellH).
		Select(sel).
		OnActivate(a.playWallCard).
		ItemLabel(func(card wallCard) string { return card.track.Name }).
		Style(
			style.Grow(1), style.MinHeight(0), style.Width(style.Fill),
			style.Padding(wallGridPadTop, wallGridPadX, 0, wallGridPadX),
			style.Gap(wallGridGap),
		)
	grid.KeepScrollbars(true)
	a.wallFollow(func(i int, al style.Alignment) { grid.ScrollTo(i, al) }, sel, style.Center)
}

func (a *app) wallGridCell(card wallCard, r ui.ListRow, m wallGridMetrics, p palette) {
	tr := card.track
	hovered := ui.NewSignal(false)
	playing := func() bool {
		a.watchModel()
		a.watchPlay()
		return a.wallPlayingIndex() == card.index
	}
	el := r.Element()
	el.Style(
		style.MinWidth(0), style.Padding(wallCardPad),
		style.Radius(12), style.Align(style.Stretch), style.Justify(style.Start),
		style.Background(func() style.Color {
			switch {
			case r.Selected():
				return p.selected
			case hovered.Get():
				return p.hover
			default:
				return style.Transparent
			}
		}),
		style.Cursor(style.CursorPointer),
	)
	el.OnHover(hovered.Set)
	el.OnClick(func() { a.playWallCard(card) })
	el.ContextMenu(a.songItems(&tr, ""))
	el.Tooltip(wallTip(tr))
	el.Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Start), style.Gap(0)).Children(func() {
			ui.Box().Style(
				style.Width(style.Fill), style.AspectRatio(1), style.MinWidth(0),
				style.Padding(wallRingPad), style.Radius(12),
				style.Background(func() style.Color {
					switch {
					case r.Selected() && r.Focused():
						return p.focus
					case playing():
						return p.accent
					default:
						return style.Transparent
					}
				}),
			).Children(func() {
				a.wallCover(tr.Album.ImageURL, 240, 10)
			})
			ui.Box().Style(style.Height(wallLabelGap))
			ui.Text(tr.Name).Style(
				style.Width(style.Fill), style.MinWidth(0),
				style.FontSize(libraryTextSize(wallTitleSize)), style.FixedLineHeight(m.titleH),
				style.FontWeight(500), style.SingleLine(true),
				style.TextColor(func() style.Color {
					if playing() {
						return p.accent
					}
					return p.text
				}),
			)
			ui.Box().Style(style.Height(wallLineGap))
			if tr.Unavailable {
				ui.Text(T("This song isn't available")).Style(
					style.Width(style.Fill), style.MinWidth(0),
					style.FontSize(libraryTextSize(wallArtistSize)), style.FixedLineHeight(m.artistH),
					style.SingleLine(true), style.TextColor(p.accent),
				)
			} else {
				a.artistLinks(&tr, p.muted, p.text).Style(
					style.Width(style.Fill), style.MinWidth(0),
					style.FontSize(libraryTextSize(wallArtistSize)), style.FixedLineHeight(m.artistH),
					style.SingleLine(true),
				)
			}
		})
	})
}

// wallCover 绘制填充卡片的方形封面，加载期间保留同色占位。
func (a *app) wallCover(url string, px int, radius float32) {
	p := a.pal
	sizedURL := sized(url, px)
	ui.Box().Style(
		style.Width(style.Fill), style.AspectRatio(1), style.MinWidth(0),
		style.Radius(radius), style.Overflow(style.Clip),
		style.Align(style.Center), style.Justify(style.Center),
		style.Dynamic(func() style.Attr {
			a.watchModel()
			if bitmap(a.art.get(sizedURL, false)) != nil {
				return style.Attr{}
			}
			return style.Background(p.hover)
		}),
	).Children(func() {
		ui.DynamicOn(func() *ui.Bitmap {
			a.watchModel()
			return bitmap(a.art.get(sizedURL, false))
		}, func(bmp *ui.Bitmap) {
			if bmp == nil {
				ui.Icon(iconNote).Style(style.Width(28), style.Height(28), style.TextColor(p.faint))
				return
			}
			artImage(bmp, radius, 1)
		})
	})
}

func (a *app) wallList(p palette, m wallListMetrics) {
	ws := &a.wallState
	sel := ws.ensureSel()
	scroll := ensureScroll(&ws.scroll)
	list := ui.List(a.wallCards, func(card wallCard) int { return card.index }, func(card wallCard, r ui.ListRow) {
		a.wallListRow(card, r, p, m)
	}).Select(sel).
		OnActivate(a.playWallCard).
		RowLabel(func(card wallCard) string { return card.track.Name }).
		RowHeight(m.rowHeight).
		Style(
			style.Grow(1), style.MinHeight(0), style.Width(style.Fill),
			style.Padding(4, 4, 20, 4), style.Gap(2),
		)
	list.KeepScrollbars(true).TrackScroll(scroll)
	a.wallFollow(func(i int, al style.Alignment) { list.ScrollTo(i, al) }, sel, style.Start)
}

func (a *app) wallListRow(card wallCard, r ui.ListRow, p palette, m wallListMetrics) {
	tr := card.track
	hovered := ui.NewSignal(false)
	playing := func() bool {
		a.watchModel()
		a.watchPlay()
		return a.wallPlayingIndex() == card.index
	}
	el := r.Element()
	el.Style(
		style.Width(style.Fill), style.MinWidth(0), style.Radius(uiControlRadius),
		style.Background(func() style.Color {
			switch {
			case r.Selected():
				return p.selected
			case hovered.Get():
				return p.hover
			default:
				return style.Transparent
			}
		}),
		style.Cursor(style.CursorPointer),
	)
	el.OnHover(hovered.Set)
	el.OnClick(func() { a.playWallCard(card) })
	el.ContextMenu(a.songItems(&tr, ""))
	el.Tooltip(wallTip(tr))
	ui.Row().PassThrough(true).Style(
		style.Width(style.Fill), style.MinWidth(0), style.MinHeight(m.rowHeight),
		style.Padding(wallItemPadY, wallItemPadX), style.Gap(10), style.Align(style.Center),
	).Children(func() {
		ui.Box().Style(
			style.Width(libraryTextSize(wallItemIndexW)), style.NoShrink(true),
			style.Align(style.Center), style.Justify(style.Center),
		).Children(func() {
			ui.Show(playing, func() {
				ui.Icon(iconPlay).Style(style.Width(13), style.Height(13), style.TextColor(p.accent))
			}, func() {
				showPlay := func() bool { return hovered.Get() || r.Focused() }
				ui.Show(showPlay, func() {
					ui.Icon(iconPlay).Style(style.Width(13), style.Height(13), style.TextColor(p.text))
				}, func() {
					ui.Textf("%d", card.index+1).Style(
						style.FontSize(libraryTextSize(11.5)), style.FontFeatures("tnum"), style.TextColor(p.muted),
					)
				})
			})
		})
		a.cover(tr.Album.ImageURL, 96, wallItemCover, 6).Style(style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(wallListLineGap)).Children(func() {
			ui.Text(tr.Name).Style(
				style.Width(style.Fill), style.MinWidth(0),
				style.FontSize(libraryTextSize(wallTitleSize)), style.FixedLineHeight(m.titleH),
				style.FontWeight(500), style.SingleLine(true),
				style.TextColor(func() style.Color {
					if playing() {
						return p.accent
					}
					return p.text
				}),
			)
			if tr.Unavailable {
				ui.Text(T("This song isn't available")).Style(
					style.Width(style.Fill), style.MinWidth(0),
					style.FontSize(libraryTextSize(wallArtistSize)), style.FixedLineHeight(m.subH),
					style.SingleLine(true), style.TextColor(p.accent),
				)
			} else {
				a.artistLinks(&tr, p.muted, p.text).Style(
					style.Width(style.Fill), style.MinWidth(0),
					style.FontSize(libraryTextSize(wallArtistSize)), style.FixedLineHeight(m.subH),
					style.SingleLine(true),
				)
			}
		})
		ui.Text(clock(tr.Length())).Style(
			style.FontSize(libraryTextSize(12)), style.FontFeatures("tnum"), style.TextColor(p.muted),
			style.Width(libraryTextSize(52)), style.NoShrink(true), style.SingleLine(true), style.TextAlign(style.End),
		)
	})
}

// smoothstep 在 a 到 b 之间由 0 平滑过渡到 1。
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}
