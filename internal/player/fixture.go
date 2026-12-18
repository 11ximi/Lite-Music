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
}

// Hold 让播放器处于 pos 位置的“播放中”状态，但没有实际音频：位置保持不变。
func (p *Player) Hold(pos time.Duration) {
	p.pending = pos
	p.playing = true
}

// Buffer 把播放器设为正在缓冲的状态，不启动真实加载。
func (p *Player) Buffer() {
	p.loading, p.playing, p.err = true, true, ""
}

// Fail 把播放器设为加载失败并停止。
func (p *Player) Fail(message string) {
	p.loading, p.playing, p.err = false, false, message
}

// Attach 把 out 设为当前曲目的音频并标记为播放中。
func (p *Player) Attach(out *audio.Player) {
	p.out = out
	p.playing = true
}

// SetStream 把 st 设为当前曲目的流信息。
func (p *Player) SetStream(st *music.Stream) { p.info = st }
