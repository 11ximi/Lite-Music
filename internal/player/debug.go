package player

// Log 若设置，接收播放链路的诊断事件；默认关闭，只有 MM_PERF_DIR 诊断时
// 由应用替换。事件只在后台解码线程产生，不参与正常播放判断。
var Log func(event string, fields map[string]any)
