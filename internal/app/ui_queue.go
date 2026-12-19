package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// queueEdit 在下一帧修改播放队列：菜单项在构建同一页面的过程中执行，
// 若立即改变列表行数，本次布局仍会按旧行数取行。队列已变时放弃旧操作。
func (a *app) queueEdit(edit func() bool) {
	gen := a.pl.QueueGeneration()
	a.post(func() {
		if a.pl.QueueGeneration() == gen {
			edit()
		}
	})
}

// editUpcoming 延迟编辑待播行；执行前确认队列未变、该行仍在当前曲目之后，
// 且行上仍是听众选中的歌曲，避免误改替换后的队列。
func (a *app) editUpcoming(track music.Track, row int, edit func(row int) bool) {
	gen := a.pl.QueueGeneration()
	a.post(func() {
		if a.pl.QueueGeneration() != gen {
			return
		}
		order, at := a.pl.PlayOrder()
		queue := a.pl.Queue()
		if row <= at || row >= len(order) || !sameTrack(&queue[order[row]], &track) {
			return
		}
		edit(row)
	})
}

// queueItems 只编辑本次播放安排；菜单打开期间切歌或改队后，重新校验条目和当前位置。
func (a *app) queueItems(track music.Track, index int) func(*ui.Menu) {
	return func(m *ui.Menu) {
		a.styleMenu(m)
		queue := a.pl.Queue()
		order, at := a.pl.PlayOrder()
		row := -1
		if index >= 0 && index < len(queue) && sameTrack(&queue[index], &track) {
			for r, i := range order {
				if i == index {
					row = r
					break
				}
			}
		}
		if a.pl.Radio() == "" && row > at {
			if row > at+1 {
				m.Item(T("Move Up in Queue")).OnClick(func() {
					a.editUpcoming(track, row, func(r int) bool { return a.pl.MoveUpcoming(r, -1) })
				})
			}
			if row+1 < len(order) {
				m.Item(T("Move Down in Queue")).OnClick(func() {
					a.editUpcoming(track, row, func(r int) bool { return a.pl.MoveUpcoming(r, 1) })
				})
			}
			m.Item(T("Remove from Queue")).OnClick(func() {
				a.editUpcoming(track, row, func(r int) bool { return a.pl.RemoveUpcoming(r) })
			})
			m.Separator()
		}
		a.songItems(&track, "")(m)
	}
}
