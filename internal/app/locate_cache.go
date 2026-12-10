package app

import "github.com/YisuCoder/Lite-Music/internal/music"

// locateCache 只保留当前列表的定位结果。列表采用整体替换，和浏览页分行缓存一样，
// 切歌、换列表、加载更多或重新分行时失效，滚动和播放进度刷新不再遍历整张列表。
type locateCache struct {
	tracks     []music.Track
	page       *music.Browse
	rows       []browseRow
	id, source string
	at         int
	valid      bool
}

func (l *locateCache) matches(current *music.Track) bool {
	return l.valid && current != nil && l.id == current.ID && l.source == current.Source
}

func (l *locateCache) track(tracks []music.Track, current *music.Track) int {
	if current == nil {
		return -1
	}
	if l.page == nil && l.matches(current) && len(l.tracks) == len(tracks) && sameList(l.tracks, tracks) {
		return l.at
	}
	at := trackIndex(tracks, current)
	*l = locateCache{tracks: tracks, id: current.ID, source: current.Source, at: at, valid: true}
	return at
}

func (l *locateCache) browse(page *music.Browse, rows []browseRow, current *music.Track) int {
	if current == nil {
		return -1
	}
	if l.page == page && l.matches(current) && len(l.rows) == len(rows) && (len(rows) == 0 || &l.rows[0] == &rows[0]) {
		return l.at
	}
	at := -1
	for j, r := range rows {
		if r.kind == rowTrack && sameTrack(&page.Sections[r.section].Tracks[r.from], current) {
			at = j + 1
			break
		}
	}
	*l = locateCache{page: page, rows: rows, id: current.ID, source: current.Source, at: at, valid: true}
	return at
}
