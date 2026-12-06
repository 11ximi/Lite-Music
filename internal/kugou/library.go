package kugou

import (
	"encoding/json"
	"path/filepath"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func jsonNumber(s string) json.Number { return json.Number(s) }

// Local collections are device-wide, as in the reference plugin.
func (s *Source) Liked(offset int) (*music.Page, error) {
	if e := checkOffset(offset); e != nil {
		return nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.initErr != nil {
		return nil, s.initErr
	}
	start := min(offset, len(s.library.Tracks))
	end := min(start+pageSize, len(s.library.Tracks))
	tracks := append([]music.Track(nil), s.library.Tracks[start:end]...)
	// 早期保存的歌曲可能没有来源字段，读取时一并补全。
	for i := range tracks {
		tracks[i].Source = ID
	}
	return &music.Page{Tracks: tracks, More: end < len(s.library.Tracks)}, nil
}
func (s *Source) IsLiked(ids []string) (map[string]bool, error) {
	for _, id := range ids {
		if _, e := decodeID(id); e != nil {
			return nil, e
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.initErr != nil {
		return nil, s.initErr
	}
	out := map[string]bool{}
	liked := map[string]bool{}
	for _, t := range s.library.Tracks {
		liked[trackKey(t)] = true
	}
	for _, id := range ids {
		out[id] = liked[trackKey(music.Track{ID: id})]
	}
	return out, nil
}
func (s *Source) Like(id string, on bool) error {
	if _, e := decodeID(id); e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.initErr != nil {
		return s.initErr
	}
	next := library{Tracks: append([]music.Track(nil), s.library.Tracks...), Albums: s.library.Albums}
	key := trackKey(music.Track{ID: id})
	at := -1
	for i, t := range next.Tracks {
		if trackKey(t) == key {
			at = i
			break
		}
	}
	if on && at < 0 {
		t, ok := s.tracks[id]
		if !ok {
			return music.Fail(music.ErrUnavailable, i18n.T("Open or search for this song before liking it"))
		}
		next.Tracks = append(next.Tracks, t)
	} else if !on && at >= 0 {
		next.Tracks = append(next.Tracks[:at], next.Tracks[at+1:]...)
	}
	if e := atomicJSON(filepath.Join(s.dir, "liked.json"), next); e != nil {
		return e
	}
	s.library = next
	return nil
}
func (s *Source) SaveAlbum(id string, on bool) error {
	if !numericID(id) {
		return music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou album ID"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.initErr != nil {
		return s.initErr
	}
	next := library{Tracks: s.library.Tracks, Albums: append([]music.Album(nil), s.library.Albums...)}
	at := -1
	for i, a := range next.Albums {
		if a.ID == id {
			at = i
			break
		}
	}
	if on && at < 0 {
		a, ok := s.albums[id]
		if !ok {
			return music.Fail(music.ErrUnavailable, i18n.T("Open this album before saving it"))
		}
		a.Saved = true
		next.Albums = append(next.Albums, a)
	} else if !on && at >= 0 {
		next.Albums = append(next.Albums[:at], next.Albums[at+1:]...)
	}
	if e := atomicJSON(filepath.Join(s.dir, "liked.json"), next); e != nil {
		return e
	}
	s.library = next
	return nil
}
func (s *Source) SavedAlbums(offset int) (*music.AlbumList, error) {
	if e := checkOffset(offset); e != nil {
		return nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.initErr != nil {
		return nil, s.initErr
	}
	start := min(offset, len(s.library.Albums))
	end := min(start+pageSize, len(s.library.Albums))
	return &music.AlbumList{Albums: append([]music.Album(nil), s.library.Albums[start:end]...), More: end < len(s.library.Albums)}, nil
}
