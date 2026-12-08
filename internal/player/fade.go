package player

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
)

// 暂停与恢复时淡出、淡入的时长。既要短到暂停立即响应，又要长到不产生爆音。
const (
	fadeOut = 350 * time.Millisecond
	fadeIn  = 500 * time.Millisecond
)

// fader 设置正在播放的播放器音量：听众音量与曲目归一化增益的乘积，
// 再乘以暂停/恢复时的淡变电平。淡变在独立 goroutine 上推进：audio 包允许
// 任意 goroutine 修改播放器，若在主线程则每一步都会重绘窗口。
type fader struct {
	mu    sync.Mutex
	out   *audio.Player
	gain  float64 // 听众音量与曲目增益的乘积
	from  float64 // 淡变起点；在 dur 内由 from 到 to
	to    float64
	start time.Time
	dur   time.Duration
	gen   int // 淡变计数，用于终止被后续淡变取代的 goroutine
}

// level 返回 now 时刻的电平，使用缓入缓出曲线。
func (f *fader) level(now time.Time) float64 {
	t := 1.0
	if f.dur > 0 {
		t = min(1, now.Sub(f.start).Seconds()/f.dur.Seconds())
	}
	return f.from + (f.to-f.from)*(0.5-0.5*math.Cos(math.Pi*t))
}

func (f *fader) apply(now time.Time) {
	if f.out != nil {
		f.out.SetVolume(f.gain * f.level(now))
	}
}

// attach 把 out 设为淡变目标，并将电平设为 level。
func (f *fader) attach(out *audio.Player, level float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gen++
	f.out, f.from, f.to, f.dur = out, level, level, 0
	f.apply(time.Now())
}

// setGain 立即修改音量与增益。
func (f *fader) setGain(g float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gain = g
	f.apply(time.Now())
}

// silent 报告电平是否已淡出到 0。
func (f *fader) silent() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.level(time.Now()) == 0
}

// fade 在最多 d 时间内把电平从当前值渐变到 to，随后在其 goroutine 上调用 done；
// 若被新的淡变取代则不再调用。
func (f *fader) fade(to float64, d time.Duration, done func()) {
	f.mu.Lock()
	now := time.Now()
	from := f.level(now)
	f.gen++
	gen := f.gen
	// 已完成部分路程：只走剩余时间。
	if span := math.Abs(to - from); span < 1 {
		d = time.Duration(float64(d) * span)
	}
	f.from, f.to, f.start, f.dur = from, to, now, d
	f.mu.Unlock()
	go func() {
		tick := time.NewTicker(8 * time.Millisecond)
		defer tick.Stop()
		for {
			f.mu.Lock()
			if f.gen != gen {
				f.mu.Unlock()
				return
			}
			now := time.Now()
			f.apply(now)
			finished := now.Sub(f.start) >= f.dur
			f.mu.Unlock()
			if finished {
				if done != nil {
					done()
				}
				return
			}
			<-tick.C
		}
	}()
}
