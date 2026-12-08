package player

import "github.com/YisuCoder/Lite-Music/internal/music"

// 当前曲目开始播放后即请求下一曲音频，并让其在此期间下载，轮到它时即可立即播放：
// 有些音源（如调用外部程序解析的）可能要数秒才能给出流。

// ahead 是提前请求的下一曲音频。
type ahead struct {
	source, id, quality string
	done                chan struct{} // info、dl 和 err 就绪后关闭
	info                *music.Stream
	dl                  *download // 本地文件为 nil，会立即打开
	err                 error
}

func (a *ahead) is(t music.Track, quality string) bool {
	return a.source == t.Source && a.id == t.ID && a.quality == quality
}

// upNext 返回当前曲目自然结束后要播放的曲目；电台的下一曲不算，
// 因为其 feed 可能还没给出。
func (p *Player) upNext() (music.Track, bool) {
	if p.at < 0 || p.at >= len(p.order) || p.repeat == RepeatOne {
		return music.Track{}, false
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.repeat != RepeatAll || p.feed != nil {
			return music.Track{}, false
		}
		at = 0
	}
	if at == p.at {
		return music.Track{}, false
	}
	return p.queue[p.order[at]], true
}

// getAhead 按 quality 提前请求下一曲音频，除非已缓存或由音源在其他位置播放。
// 之前提前请求、现已不是下一曲的会被释放。
func (p *Player) getAhead(quality string) {
	t, ok := p.upNext()
	if a := p.ahead; a != nil {
		if ok && a.is(t, quality) {
			return
		}
		p.dropAhead()
	}
	if !ok {
		return
	}
	src := p.sourceOf(&t)
	if src == nil || p.Cache.has(t.Source, t.ID, quality) {
		return
	}
	a := &ahead{source: t.Source, id: t.ID, quality: quality, done: make(chan struct{})}
	p.ahead = a
	go func() {
		defer close(a.done)
		info, err := src.Stream(t.ID, quality)
		if err == nil && info == nil {
			err = music.ErrUnavailable
		}
		if err != nil {
			a.err = err
			return
		}
		a.info = info
		if _, isFile := music.PathOf(info.URL); !isFile {
			a.dl = p.Cache.download(t.Source, t.ID, quality, info)
		}
	}()
}

// takeAhead 返回为 t 按 quality 提前请求的音频（若有），由调用方打开或关闭。
func (p *Player) takeAhead(t music.Track, quality string) *ahead {
	a := p.ahead
	if a == nil || !a.is(t, quality) {
		return nil
	}
	p.ahead = nil
	return a
}

// dropAhead 释放提前请求的音频；尚未下载完的停止下载，已下载完的留在缓存中。
func (p *Player) dropAhead() {
	a := p.ahead
	p.ahead = nil
	if a == nil {
		return
	}
	go a.close()
}

// close 在提前请求完成后停止它（若仍在下载）。
func (a *ahead) close() {
	<-a.done
	if a.dl != nil {
		a.dl.Close()
	}
}
