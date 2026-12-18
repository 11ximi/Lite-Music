package app

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// collectionRow describes one virtual row of a collection: its scrolling header, a grid of cards,
// a single list item, or the fixed footer that carries pagination, error and empty feedback.
type collectionRowKind uint8

const (
	collectionHeader collectionRowKind = iota
	collectionGridRow
	collectionItemRow
	collectionFooter
)

type collectionRow struct {
	kind     collectionRowKind
	from, to int
	cols     int
	lastCard bool
	last     bool
}

type collectionRowKey struct {
	kind collectionRowKind
	id   string
}

type collectionListKey struct {
	route route
	grid  bool
	min   float32
}

type collectionSpec struct {
	grid     bool
	minWidth float32
	count    int
	itemKey  func(int) string
	header   func()
	item     func(int)
	footer   func()
	paged    *paged
}

func collectionRows(count, cols int, grid bool, hasFooter bool) []collectionRow {
	rows := []collectionRow{{kind: collectionHeader}}
	if count > 0 {
		if grid {
			cols = max(cols, 1)
			for from := 0; from < count; from += cols {
				rows = append(rows, collectionRow{kind: collectionGridRow, from: from, to: min(from+cols, count), cols: cols})
			}
		} else {
			for i := range count {
				rows = append(rows, collectionRow{kind: collectionItemRow, from: i, to: i + 1})
			}
		}
	}
	if hasFooter {
		rows = append(rows, collectionRow{kind: collectionFooter})
	}
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].kind == collectionGridRow || rows[i].kind == collectionItemRow {
			rows[i].lastCard = true
			break
		}
	}
	if len(rows) > 0 {
		rows[len(rows)-1].last = true
	}
	return rows
}

// virtualCollection 让搜索、收藏、购买、歌手专辑、播客与电台卡片只在视口构建。
// 没有当前曲目定位语义的页面不预留工具槽，仅给播放栏留出空间。
func (a *app) virtualCollection(spec collectionSpec) {
	c := ui.Current()
	top, bottom := a.insets()
	a.underTop, a.underBottom = false, false
	colsMemo := ui.NewMemo(func() int {
		if !spec.grid {
			return 1
		}
		return a.columns(spec.minWidth)
	})
	sideMemo := ui.NewMemo(func() float32 { return pagePadding(c) - 12 })
	state := ensureScroll(&a.trackListScroll)
	var list *ui.ListElement[collectionRow, collectionRowKey]
	lastCols, anchorItem := 0, -1
	var shownRows []collectionRow
	_, resizedAnchor := a.collectionAnchors[state]
	correcting := false
	applyAnchor := func(target int) bool {
		if !spec.grid {
			return false
		}
		for i, r := range shownRows {
			if r.kind == collectionGridRow && r.from <= target && target < r.to {
				list.ScrollTo(i, style.Start)
				return true
			}
		}
		return false
	}
	rowsFn := func() []collectionRow {
		cols := colsMemo.Get()
		if spec.grid && lastCols > 0 && cols != lastCols && list != nil {
			if first, _ := list.Visible(); first > 0 {
				for j := first; j < len(shownRows); j++ {
					if r := shownRows[j]; r.kind == collectionGridRow {
						anchorItem = r.from
						break
					}
				}
			}
		}
		lastCols = cols
		shownRows = collectionRows(spec.count, cols, spec.grid, spec.footer != nil)
		return shownRows
	}
	rowKey := func(r collectionRow) collectionRowKey {
		switch r.kind {
		case collectionHeader:
			return collectionRowKey{kind: r.kind, id: "header"}
		case collectionFooter:
			return collectionRowKey{kind: r.kind, id: "footer"}
		}
		id := ""
		if spec.itemKey != nil {
			id = spec.itemKey(r.from)
		}
		if id == "" {
			id = "#" + strconv.Itoa(r.from)
		}
		return collectionRowKey{kind: r.kind, id: id}
	}

	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 0, playerBarHeight, 0)).Children(func() {
		list = ui.List(rowsFn, rowKey, func(r collectionRow, _ ui.ListRow) {
			if r.last {
				defer a.endMark()
			}
			switch r.kind {
			case collectionHeader:
				a.startMark()
				ui.Box().Style(style.Padding(0, 12)).Children(func() { spec.header() })
			case collectionGridRow:
				bottomGap := float32(cardRowGap)
				if r.lastCard {
					bottomGap = 0
				}
				ui.Box().Style(
					style.Columns(style.Repeat(r.cols, style.Fr(1))), style.GapX(20),
					style.Margin(0, 12, bottomGap, 12),
				).Children(func() {
					for i := r.from; i < r.to; i++ {
						spec.item(i)
					}
				})
			case collectionItemRow:
				ui.Box().Style(style.Padding(0, 12)).Children(func() { spec.item(r.from) })
			case collectionFooter:
				box := ui.Box().Style(style.Padding(0, 12))
				box.Children(func() {
					if spec.footer != nil {
						spec.footer()
					}
				})
			}
		})
		list.Key(collectionListKey{route: a.route, grid: spec.grid, min: spec.minWidth}).
			TrackScroll(state).
			Style(style.Grow(1), style.Padding(func() style.Edges {
				return style.Pad(top+pageGap, sideMemo.Get(), bottom+32, sideMemo.Get())
			})).
			ScrollbarInsets(style.Pad(top, 0, bottom, 0))

		if spec.grid {
			ui.Watch(colsMemo.Get, func(cols, prev int) {
				if prev == 0 || cols == prev || anchorItem < 0 {
					return
				}
				if applyAnchor(anchorItem) {
					if a.collectionAnchors == nil {
						a.collectionAnchors = map[*ui.ScrollState]int{}
					}
					a.collectionAnchors[state] = anchorItem
					resizedAnchor, correcting = true, true
				}
				anchorItem = -1
			})
			ui.Watch(func() float32 { return state.Y() }, func(_, _ float32) {
				if a.trackListScroll != state || !list.Valid() {
					return
				}
				if _, last := list.Visible(); last <= 0 && len(shownRows) > 1 {
					return
				}
				if resizedAnchor {
					if target, ok := a.collectionAnchors[state]; ok && applyAnchor(target) {
						correcting, resizedAnchor = true, false
					}
					return
				}
				if correcting {
					correcting = false
				} else if _, ok := a.collectionAnchors[state]; ok {
					if first, last := list.Visible(); first >= 0 {
						for j := first; j <= last && j < len(shownRows); j++ {
							if r := shownRows[j]; r.kind == collectionGridRow {
								a.collectionAnchors[state] = r.from
								break
							}
						}
					}
				}
			})
		}
		if spec.paged != nil {
			pg := spec.paged
			cancel := c.After(time.Millisecond, func() {
				if !list.Valid() {
					return
				}
				err := pg.err
				if err == "" {
					pg.notifiedErr = ""
					return
				}
				if spec.count == 0 || !pg.loaded || len(shownRows) == 0 || pg.notifiedErr == err {
					return
				}
				pg.notifiedErr = err
				// 错误抵达时若已离开底部（剩余滚动明显大于页脚与底距），只在视口提示一次。
				if state.MaxY()-state.Y() > 120 {
					a.showToast(err, true)
				}
			})
			ui.OnCleanup(cancel)
		}
	})
}

// collectionStatus 是收藏、播客、电台等无分页集合页的固定页脚，保持状态行高度稳定。
func (a *app) collectionStatus(message string) {
	ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		if message != "" {
			a.footMessage(message)
		}
	})
}

func (a *app) footMessage(message string) {
	ui.Text(message).Style(
		style.FontSize(13), style.TextColor(a.pal.muted), style.TextAlign(style.Center),
		style.MaxLines(2), style.Shrink(1), style.MinWidth(0),
	)
}

type collectionSkeletonSpec struct {
	grid     bool
	round    bool
	minWidth float32
	header   func()
}

// collectionSkeleton 与真实集合页共享 Header、列宽与网格间距，并在播放栏上缘前裁切。
func (a *app) collectionSkeleton(s shimmer, spec collectionSkeletonSpec) {
	c := ui.Current()
	top, _ := a.insets()
	a.underTop, a.underBottom = false, false
	sideMemo := ui.NewMemo(func() float32 { return pagePadding(c) - 12 })
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 0, playerBarHeight, 0)).Children(func() {
		ui.Column().Key("collection-skeleton").Style(
			style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip),
			style.Padding(func() style.Edges { return style.Pad(top+pageGap, sideMemo.Get(), 32, sideMemo.Get()) }),
		).Children(func() {
			a.startMark()
			defer a.endMark()
			ui.Box().Style(style.Padding(0, 12)).Children(func() { spec.header() })
			if !spec.grid {
				for i := range 5 {
					a.collectionListSkeletonRow(s, i)
				}
				return
			}
			ui.DynamicOn(func() int { return a.columns(spec.minWidth) }, func(cols int) {
				a.collectionGridSkeleton(s, cols, spec.round)
			})
		})
	})
}

func (a *app) collectionGridSkeleton(s shimmer, cols int, round bool) {
	ui.Box().Style(style.Padding(0, 12), style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28), style.Margin(0, 0, cardRowGap, 0)).Children(func() {
		for i := range cols * 3 {
			ui.Column().Key(i).Style(style.Gap(10), style.Align(style.Stretch)).Children(func() {
				if round {
					s.bone(999).Style(style.AspectRatio(1))
					s.text(13, 1.35).Style(style.Width(style.Percent(72)), style.AlignSelf(style.Center))
					return
				}
				s.bone(10).Style(style.AspectRatio(1))
				ui.Column().Style(style.Gap(0)).Children(func() {
					s.text(13, 1.35).Style(style.Width(style.Percent(92)))
					s.text(13, 1.35).Style(style.Width(style.Percent(60)))
				})
				s.text(12, 1.3).Style(style.Width(style.Percent(45)), style.Margin(-6, 0, 0, 0))
			})
		}
	})
}

func (a *app) collectionListSkeletonRow(s shimmer, i int) {
	ui.Box().Style(style.Padding(0, 12)).Children(func() {
		ui.Row().Key(i).Style(style.Padding(10, 12), style.Gap(14), style.Align(style.Center)).Children(func() {
			s.bone(8).Style(style.Width(64), style.Height(64), style.NoShrink(true))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				s.text(14, 1.3).Style(style.Width(style.Percent(60)))
				s.text(12.5, 1.3).Style(style.Width(style.Percent(35)))
				s.text(12.5, 1.3).Style(style.Width(style.Percent(72)))
			})
		})
	})
}
