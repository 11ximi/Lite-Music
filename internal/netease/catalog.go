package netease

import (
	"errors"
	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"strings"
)

func (s *Source) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	types := map[music.SearchKind]int{music.SearchTracks: 1, music.SearchAlbums: 10, music.SearchArtists: 100, music.SearchPlaylists: 1000, music.SearchShows: 1009}
	typ, ok := types[kind]
	if !ok {
		return nil, music.ErrUnsupported
	}
	out := &music.SearchResult{}
	if strings.TrimSpace(query) == "" {
		return out, nil
	}
	b, err := s.api("/api/search/get", object{"s": query, "type": typ, "limit": pageSize, "offset": offset}, requestOptions{})
	if err != nil {
		return nil, err
	}
	r := obj(b["result"])
	count := int64(0)
	switch kind {
	case music.SearchTracks:
		out.Tracks = convert(r["songs"], trackOf)
		count = number(r["songCount"])
	case music.SearchAlbums:
		out.Albums = convert(r["albums"], albumOf)
		count = number(r["albumCount"])
	case music.SearchArtists:
		out.Artists = convert(r["artists"], artistOf)
		count = number(r["artistCount"])
	case music.SearchPlaylists:
		out.Playlists = convert(r["playlists"], s.playlistOf)
		count = number(r["playlistCount"])
	case music.SearchShows:
		out.Shows = convert(r["djRadios"], showOf)
		count = number(r["djRadiosCount"])
	}
	out.More = out.Len() > 0 && (int64(offset)+int64(out.Len()) < count || flag(r["hasMore"]))
	return out, nil
}
func (s *Source) Suggest(query string) ([]string, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	b, err := s.api("/api/search/suggest/keyword", object{"s": query}, requestOptions{})
	if err != nil {
		return nil, err
	}
	out := []string{}
	seen := map[string]bool{}
	for _, v := range rows(obj(b["result"])["allMatch"]) {
		text := str(obj(v)["keyword"])
		if text != "" && !seen[text] {
			out = append(out, text)
			seen[text] = true
		}
		if len(out) == 10 {
			break
		}
	}
	return out, nil
}

func (s *Source) songDetails(ids []string, opt requestOptions) ([]music.Track, error) {
	found := map[string]music.Track{}
	unique := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		if err := checkID(id); err != nil {
			return nil, err
		}
		if !seen[id] {
			unique = append(unique, id)
			seen[id] = true
		}
	}
	// 每批至多五百首；顺序执行限制并发和内存占用，最终恢复原顺序及重复项。
	for at := 0; at < len(unique); at += 500 {
		batch := unique[at:min(at+500, len(unique))]
		c := make([]object, len(batch))
		for i, id := range batch {
			c[i] = object{"id": id}
		}
		b, err := s.api("/api/v3/song/detail", object{"c": jsonText(c)}, opt)
		if err != nil {
			return nil, err
		}
		privileges := map[string]object{}
		for _, v := range rows(b["privileges"]) {
			p := obj(v)
			privileges[str(p["id"])] = p
		}
		for _, v := range rows(b["songs"]) {
			t := trackOf(v)
			if p := privileges[t.ID]; p != nil {
				t.Unavailable = number(p["st"]) < 0
			}
			found[t.ID] = t
		}
	}
	out := make([]music.Track, 0, len(ids))
	for _, id := range ids {
		t, ok := found[id]
		if !ok {
			t = music.Track{ID: id, Source: ID, Name: i18n.Tf("Song %s (unavailable)", id), Unavailable: true}
		}
		out = append(out, t)
	}
	return out, nil
}
func (s *Source) rawPlaylist(id string, opt requestOptions) (object, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	b, err := s.api("/api/v6/playlist/detail", object{"id": id, "n": 100000, "s": 0}, opt)
	if err != nil {
		return nil, err
	}
	p := obj(b["playlist"])
	if p == nil {
		return nil, music.ErrUnavailable
	}
	return p, nil
}
func (s *Source) Playlist(id string) (*music.Playlist, error) {
	s.mu.Lock()
	gen := s.generation
	s.mu.Unlock()
	opt := requestOptions{generation: &gen}
	raw, err := s.rawPlaylist(id, opt)
	if err != nil {
		return nil, err
	}
	p := s.playlistOf(raw)
	ids := convert(raw["trackIds"], func(v any) string { return str(obj(v)["id"]) })
	if len(ids) > 0 {
		p.Tracks, err = s.songDetails(ids, opt)
		if err != nil {
			return nil, err
		}
	}
	if _, ok := raw["trackCount"]; !ok {
		p.TrackCount = len(p.Tracks)
	}
	return &p, nil
}
func (s *Source) Playlists() ([]music.Playlist, error) {
	a, gen, err := s.accountSnapshot()
	if err != nil {
		return nil, err
	}
	out := []music.Playlist{}
	for offset := 0; offset < 100000; offset += 1000 {
		b, err := s.api("/api/user/playlist", object{"uid": a.ID, "limit": 1000, "offset": offset, "includeVideo": false}, requestOptions{auth: true, generation: &gen})
		if err != nil {
			return nil, err
		}
		list := convert(b["playlist"], s.playlistOf)
		out = append(out, list...)
		if !flag(b["more"]) || len(list) < 1000 {
			return out, nil
		}
	}
	return nil, errors.New(i18n.T("Too many pages of NetEase playlists"))
}
func (s *Source) Album(id string) (*music.AlbumPage, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	b, err := s.api("/api/v1/album/"+id, nil, requestOptions{})
	if err != nil {
		return nil, err
	}
	if obj(b["album"]) == nil {
		return nil, music.ErrUnavailable
	}
	return &music.AlbumPage{Album: albumOf(b["album"]), Tracks: convert(b["songs"], trackOf)}, nil
}
func (s *Source) Artist(id string) (*music.ArtistPage, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	b, err := s.api("/api/v1/artist/"+id, nil, requestOptions{})
	if err != nil {
		return nil, err
	}
	if obj(b["artist"]) == nil {
		return nil, music.ErrUnavailable
	}
	albums, err := s.api("/api/artist/albums/"+id, object{"offset": 0, "limit": 100, "total": true}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return &music.ArtistPage{Artist: artistOf(b["artist"]), Tracks: convert(b["hotSongs"], trackOf), Albums: convert(albums["hotAlbums"], albumOf)}, nil
}
func (s *Source) likedIDs() ([]string, uint64, error) {
	a, gen, err := s.accountSnapshot()
	if err != nil {
		return nil, gen, err
	}
	b, err := s.api("/api/song/like/get", object{"uid": a.ID}, requestOptions{auth: true, generation: &gen})
	if err != nil {
		return nil, gen, err
	}
	return convert(b["ids"], str), gen, nil
}
func (s *Source) Liked(offset int) (*music.Page, error) {
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	ids, gen, err := s.likedIDs()
	if err != nil {
		return nil, err
	}
	start := min(offset, len(ids))
	end := start + min(pageSize, len(ids)-start)
	tracks, err := s.songDetails(ids[start:end], requestOptions{auth: true, generation: &gen})
	if err != nil {
		return nil, err
	}
	return &music.Page{Tracks: tracks, More: end < len(ids)}, nil
}
func (s *Source) IsLiked(ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = false
	}
	_, _, err := s.accountSnapshot()
	if errors.Is(err, music.ErrSignIn) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	likes, _, err := s.likedIDs()
	if err != nil {
		return nil, err
	}
	for _, id := range likes {
		if _, ok := out[id]; ok {
			out[id] = true
		}
	}
	return out, nil
}
func (s *Source) Recent() ([]music.Track, error) {
	b, err := s.api("/api/play-record/song/list", object{"limit": 100}, requestOptions{auth: true})
	if err != nil {
		return nil, err
	}
	out := []music.Track{}
	for _, v := range rows(obj(b["data"])["list"]) {
		song := obj(v)["data"]
		if validID(str(obj(song)["id"])) {
			out = append(out, trackOf(song))
		}
	}
	return out, nil
}
func (s *Source) Home() (*music.Browse, error) {
	b, err := s.api("/api/personalized/playlist", object{"limit": 24, "total": true, "n": 1000}, requestOptions{})
	if err != nil {
		return nil, err
	}
	return &music.Browse{Title: i18n.T("Discover Music"), Subtitle: i18n.T("NetEase Cloud Music"), Sections: []music.Section{{Title: i18n.T("Discover"), Links: []music.Link{{Title: i18n.T("Daily Picks"), Page: "daily", Subtitle: i18n.T("Recommendations for your taste")}, {Title: i18n.T("Charts"), Page: "charts", Subtitle: i18n.T("Discover trending music")}}}, {Title: i18n.T("Recommended Playlists"), Playlists: convert(b["result"], s.playlistOf)}}}, nil
}
func (s *Source) Browse(page string) (*music.Browse, error) {
	switch page {
	case "charts":
		b, err := s.api("/api/toplist", nil, requestOptions{})
		if err != nil {
			return nil, err
		}
		return &music.Browse{Title: i18n.T("Charts"), Sections: []music.Section{{Playlists: convert(b["list"], s.playlistOf)}}}, nil
	case "daily":
		_, gen, err := s.accountSnapshot()
		if err != nil {
			return nil, err
		}
		opt := requestOptions{auth: true, generation: &gen}
		songs, err := s.api("/api/v3/discovery/recommend/songs", nil, opt)
		if err != nil {
			return nil, err
		}
		resources, err := s.api("/api/v1/discovery/recommend/resource", nil, opt)
		if err != nil {
			return nil, err
		}
		return &music.Browse{Title: i18n.T("Daily Picks"), Sections: []music.Section{{Title: i18n.T("Today's Songs"), Tracks: convert(first(obj(songs["data"])["dailySongs"], songs["recommend"]), trackOf)}, {Title: i18n.T("Recommended Playlists"), Playlists: convert(resources["recommend"], s.playlistOf)}}}, nil
	}
	return nil, music.ErrUnavailable
}
