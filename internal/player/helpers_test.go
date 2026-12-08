package player

// downloaded 返回一个已包含 b 全部内容的下载。仅供本包测试使用。
func downloaded(b []byte) *download {
	d := &download{data: b, n: int64(len(b)), size: int64(len(b)), done: true, cancel: func() {}, users: 1}
	d.cond.L = &d.mu
	return d
}
