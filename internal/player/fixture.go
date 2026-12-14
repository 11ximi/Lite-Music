package player

import (
	"time"

	"github.com/egoist/mygo/audio"

	"github.com/YisuCoder/Lite-Music/internal/lyrics"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 以下方法跳过实际加载，直接把播放器设为加载完成后的状态。
// 它们保持导出，因为 app 包的测试会跨包调用。

// Cue 把 tracks 按顺序设为队列，并让第一首成为当前曲目。
func (p *Player) Cue(tracks []music.Track) {
	p.cue(tracks)
	if p.Changed != nil {
		p.Changed()
	}
}

// cue 只更新队列；队列编辑完成其余状态更新后再统一通知。
func (p *Player) cue(tracks []music.Track) {
	p.queue = tracks
	p.order = make([]int, len(tracks))
	for i := range p.order {
		p.order[i] = i
	}
	p.at = 0
	p.track = &p.queue[0]
	p.queueGen++
}

// SetLyrics 把歌词设为当前曲目的歌词，并标记为已加载。
func (p *Player) SetLyrics(lines []lyrics.Line) {
	p.lyrics, p.lyricsLoaded = lines, true
	if p.Changed != nil {
		p.Changed()
	}
}

// Hold 让播放器处于 pos 位置的“播放中”状态，但没有实际音频：位置保持不变。
func (p *Player) Hold(pos time.Duration) {
	p.pending = pos
	p.playing = true
	if p.Changed != nil {
		p.Changed()
	}
}

// Attach 把 out 设为当前曲目的音频并标记为播放中。
func (p *Player) Attach(out *audio.Player) {
	p.out = out
	p.playing = true
	if p.Changed != nil {
		p.Changed()
	}
}

// SetStream 把 st 设为当前曲目的流信息。
func (p *Player) SetStream(st *music.Stream) {
	p.info = st
	if p.Changed != nil {
		p.Changed()
	}
}
