package player

import (
	"sync/atomic"
	"time"
)

// starvedAfter 是播放流等待下载多久后播放器显示“正在缓冲”的阈值。解码只需
// 毫秒，且只在有空间时才请求更多数据；因此一次调用耗时这么久，说明它在等待
// 尚未到达的字节（跳转到未下载位置之后，或网络比歌曲播放更慢）。
const starvedAfter = 250 * time.Millisecond

// watched 是正在播放的流，记录每次调用的耗时。
type watched struct {
	stream
	now func() time.Time
	// 在耗时达到 starvedAfter 的调用返回时收到通知，
	// 用于停止显示“正在缓冲”。
	ended func()
	since atomic.Int64 // 当前调用的开始时间（Unix 纳秒），0 表示空闲
}

func (w *watched) Read(dst []float32) (int, error) {
	defer w.begin()()
	return w.stream.Read(dst)
}

func (w *watched) SetPosition(frame int64) error {
	defer w.begin()()
	return w.stream.SetPosition(frame)
}

func (w *watched) begin() func() {
	start := w.now()
	w.since.Store(start.UnixNano())
	return func() {
		w.since.Store(0)
		if w.ended != nil && w.now().Sub(start) >= starvedAfter {
			w.ended()
		}
	}
}

// starved 报告当前调用是否已等待 starvedAfter。
func (w *watched) starved() bool {
	since := w.since.Load()
	return since != 0 && w.now().UnixNano()-since >= int64(starvedAfter)
}
