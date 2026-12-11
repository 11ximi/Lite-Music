package player

import "github.com/YisuCoder/Lite-Music/internal/music"

// Enqueue 排入曲目而不开始播放；按音源和 ID 去重。
// next 把新曲或已有的非当前曲目放到当前下一位，否则追加到末尾。
// 当前曲目、已有的队尾追加、电台和不可用曲目均不改变队列并返回 false。
func (p *Player) Enqueue(t music.Track, next bool) bool {
	if p.radio != "" || p.feed != nil || t.Unavailable {
		return false
	}
	if len(p.order) == 0 {
		p.Cue([]music.Track{t})
		p.playing, p.loading, p.pending, p.err = false, false, 0, ""
		p.queueChanged()
		return true
	}
	for row, i := range p.order {
		queued := p.queue[i]
		if queued.Source != t.Source || queued.ID != t.ID {
			continue
		}
		if !next || row == p.at || row == p.at+1 {
			return false
		}
		copy(p.order[row:], p.order[row+1:])
		p.order = p.order[:len(p.order)-1]
		if row < p.at {
			p.at--
		}
		p.insertUpcoming(i)
		p.queueChanged()
		return true
	}
	i := len(p.queue)
	p.queue = append(p.queue, t)
	if next {
		p.insertUpcoming(i)
	} else {
		p.order = append(p.order, i)
	}
	p.queueChanged()
	return true
}

// insertUpcoming 把队列下标 i 放在当前曲目之后。
func (p *Player) insertUpcoming(i int) {
	row := max(p.at+1, 0)
	p.order = append(p.order, 0)
	copy(p.order[row+1:], p.order[row:])
	p.order[row] = i
}

// RemoveUpcoming 移除 PlayOrder 中 row 处的待播曲目；当前和历史不能移除。
func (p *Player) RemoveUpcoming(row int) bool {
	if !p.editableUpcoming(row) {
		return false
	}
	copy(p.order[row:], p.order[row+1:])
	p.order = p.order[:len(p.order)-1]
	p.compactQueue()
	p.queueChanged()
	return true
}

// MoveUpcoming 把 PlayOrder 中 row 处的待播曲目上下移动一位。
// delta 只能为 -1 或 1，且不能跨过当前曲目或队列边界。
func (p *Player) MoveUpcoming(row, delta int) bool {
	if delta != -1 && delta != 1 || !p.editableUpcoming(row) || !p.editableUpcoming(row+delta) {
		return false
	}
	p.order[row], p.order[row+delta] = p.order[row+delta], p.order[row]
	p.queueChanged()
	return true
}

// ClearUpcoming 清除当前之后的全部待播曲目，保留当前及历史。
func (p *Player) ClearUpcoming() bool {
	if !p.editableUpcoming(p.at + 1) {
		return false
	}
	p.order = p.order[:p.at+1]
	p.compactQueue()
	p.queueChanged()
	return true
}

func (p *Player) editableUpcoming(row int) bool {
	return p.radio == "" && p.feed == nil && p.at >= 0 && row > p.at && row < len(p.order)
}

// compactQueue 同步移除底层队列中的废弃条目，保持原始队列的相对顺序。
// 使用新存储且不重设 track：Cue 的指针可能指向旧队列，实际加载的回调
// 也可能持有独立的当前曲目指针；两者都必须继续代表原来的曲目。
func (p *Player) compactQueue() {
	kept := make([]bool, len(p.queue))
	for _, i := range p.order {
		kept[i] = true
	}
	indices := make([]int, len(p.queue))
	queue := make([]music.Track, 0, len(p.order))
	for i, t := range p.queue {
		if kept[i] {
			indices[i] = len(queue)
			queue = append(queue, t)
		}
	}
	for row, i := range p.order {
		p.order[row] = indices[i]
	}
	p.queue = queue
}

// queueChanged 标记队列结构已变，并复用预取的身份检查和异步释放；不改变当前加载的 gen。
func (p *Player) queueChanged() {
	p.queueGen++
	quality := music.Qualities[len(music.Qualities)/2]
	if p.Quality != nil {
		quality = p.Quality()
	}
	p.getAhead(quality)
	p.sync()
}
