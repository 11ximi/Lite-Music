package speech

import "math"

// resampler 将交错多声道音频平均为单声道，再重采样到 SampleRate。
// 加窗 sinc 滤波抑制新采样率一半以上的频率，避免混叠；保留跨块状态以保证结果连续。
type resampler struct {
	ch   int
	step float64 // 每个输出采样对应的输入采样数
	fc   float64 // 截止频率，单位为周期/输入采样
	half int     // 滤波器半宽，单位为输入采样
	buf  []float32
	base int64   // buf[0] 对应的输入采样位置
	t    float64 // 下一个输出对应的输入采样位置
}

func newResampler(rate, channels int) *resampler {
	step := float64(rate) / SampleRate
	r := &resampler{ch: max(channels, 1), step: step}
	// 截止频率略低于输出奈奎斯特频率，滤波器向两侧各延伸约 8 个输出采样间隔。
	r.fc = 0.45 / max(step, 1)
	r.half = int(math.Ceil(8 * max(step, 1)))
	return r
}

func (r *resampler) push(out, in []float32) []float32 {
	for i := 0; i+r.ch <= len(in); i += r.ch {
		var sum float32
		for c := range r.ch {
			sum += in[i+c]
		}
		r.buf = append(r.buf, sum/float32(r.ch))
	}
	for {
		center := int64(math.Floor(r.t))
		if center+int64(r.half) >= r.base+int64(len(r.buf)) {
			break
		}
		var acc, norm float64
		for j := center - int64(r.half) + 1; j <= center+int64(r.half); j++ {
			x := r.t - float64(j)
			w := r.tap(x)
			norm += w
			if k := j - r.base; k >= 0 {
				acc += w * float64(r.buf[k])
			}
		}
		out = append(out, float32(acc/norm))
		r.t += r.step
	}
	// 丢弃后续输出不再需要的输入采样。
	if drop := int64(math.Floor(r.t)) - int64(r.half) - r.base; drop > 0 {
		drop = min(drop, int64(len(r.buf)))
		r.buf = r.buf[:copy(r.buf, r.buf[drop:])]
		r.base += drop
	}
	return out
}

// tap 返回距采样位置 x 个输入采样间隔处的滤波权重。
func (r *resampler) tap(x float64) float64 {
	n := float64(r.half)
	if x <= -n || x >= n {
		return 0
	}
	s := 2 * r.fc
	if x != 0 {
		s = math.Sin(2*math.Pi*r.fc*x) / (math.Pi * x)
	}
	// Blackman 窗。
	p := math.Pi * (x/n + 1)
	return s * (0.42 - 0.5*math.Cos(p) + 0.08*math.Cos(2*p))
}
