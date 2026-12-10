package app

import "github.com/YisuCoder/Lite-Music/internal/music"

// playTrack 将单曲点击交给用户选择的队列策略，整张歌单播放不经过此入口。
func (a *app) playTrack(tracks []music.Track, i int) {
	if i < 0 || i >= len(tracks) || tracks[i].Unavailable {
		return
	}
	if a.settings.KeepQueue {
		a.pl.PlayQueuedTrack(tracks[i])
	} else {
		a.pl.PlayTrack(tracks, i)
	}
	// 记下播放来源，定位按钮才能回到列表里的这首歌。
	a.rememberPlayingFrom(a.route)
}
