package netease

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/11ximi/lite-music/internal/i18n"
	"github.com/11ximi/lite-music/internal/music"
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
	// 云搜索返回完整封面与权限字段；旧 search/get 已不再给出封面地址。
	b, err := s.api("/api/cloudsearch/pc", object{"s": query, "type": typ, "limit": pageSize, "offset": offset}, requestOptions{})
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

// PreviewPlaylist 只请求歌单前 limit 首曲目，供榜单卡片使用首曲封面。
func (s *Source) PreviewPlaylist(id string, limit int) ([]music.Track, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	if limit <= 0 {
		return nil, nil
	}
	b, err := s.api("/api/v6/playlist/detail", object{"id": id, "n": limit, "s": 0}, requestOptions{})
	if err != nil {
		return nil, err
	}
	p := obj(b["playlist"])
	if p == nil {
		return nil, music.ErrUnavailable
	}
	tracks := convert(p["tracks"], trackOf)
	if len(tracks) > limit {
		tracks = tracks[:limit]
	}
	return tracks, nil
}
func (s *Source) Playlist(id string) (*music.Playlist, error) {
	return s.PlaylistProgress(id, nil)
}

// PlaylistProgress 在辅助权限查询前发布完整、有序的歌曲，最终结果不修改已发布快照。
func (s *Source) PlaylistProgress(id string, publish func(*music.Playlist)) (*music.Playlist, error) {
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
		var preview func([]music.Track)
		if publish != nil {
			preview = func(tracks []music.Track) {
				snapshot := p
				snapshot.Tracks = tracks
				snapshot.PermissionsPending = true
				if _, ok := raw["trackCount"]; !ok {
					snapshot.TrackCount = len(tracks)
				}
				publish(&snapshot)
			}
		}
		p.Tracks, err = s.playlistTracks(ids, p.Tracks, opt, preview)
		if err != nil {
			return nil, err
		}
	}
	if _, ok := raw["trackCount"]; !ok {
		p.TrackCount = len(p.Tracks)
	}
	return &p, nil
}

// playlistTracks 按 trackIds 的顺序整理歌曲。歌单详情通常已带完整歌曲，
// 只对服务端截掉的部分补查详情，省下一次重复的大响应。
func (s *Source) playlistTracks(ids []string, have []music.Track, opt requestOptions, publish func([]music.Track)) ([]music.Track, error) {
	found := make(map[string]music.Track, len(have))
	detailed := make(map[string]bool, len(have))
	for _, t := range have {
		found[t.ID] = t
		detailed[t.ID] = true
	}
	var missing []string
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, ok := found[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		more, err := s.songDetails(missing, opt)
		if err != nil {
			return nil, err
		}
		for _, t := range more {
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
	// 补缺及排序全部完成才发布独立切片，权限补全只改 found 中的值及最终结果。
	if len(detailed) > 0 {
		if publish != nil {
			publish(append([]music.Track(nil), out...))
		}
		// 详情自带的歌曲没有权限字段，用只返回权限的接口补上，避免重新下载歌曲信息。
		s.markPrivileges(ids, found, detailed, opt)
		for i, t := range out {
			if updated, ok := found[t.ID]; ok {
				out[i] = updated
			}
		}
	}
	return out, nil
}

// markPrivileges 用轻量的权限接口标记详情自带歌曲是否可播放；查询失败不阻止
// 浏览，播放时仍会再判断。
func (s *Source) markPrivileges(ids []string, found map[string]music.Track, detailed map[string]bool, opt requestOptions) {
	seen := map[string]bool{}
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	b, err := s.api("/api/song/enhance/privilege", object{"ids": jsonText(unique)}, opt)
	if err != nil {
		return
	}
	for _, v := range rows(b["data"]) {
		p := obj(v)
		id := str(p["id"])
		if t, ok := found[id]; ok && detailed[id] {
			t.Unavailable = number(p["st"]) < 0
			found[id] = t
		}
	}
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

// likedFresh 是喜欢列表 ID 的共用时长：网易云对短时间内重复请求返回 405，
// 同一账号在这个时间内只请求一次，列表和心形按钮共用结果。
const likedFresh = 30 * time.Second

func (s *Source) likedIDs() ([]string, uint64, error) {
	a, gen, err := s.accountSnapshot()
	if err != nil {
		return nil, gen, err
	}
	s.likedMu.Lock()
	defer s.likedMu.Unlock()
	s.mu.Lock()
	if s.likedGen == gen && s.likedUID == a.ID && time.Since(s.likedAt) < likedFresh {
		ids := append([]string(nil), s.likedCache...)
		s.mu.Unlock()
		return ids, gen, nil
	}
	s.mu.Unlock()
	b, err := s.api("/api/song/like/get", object{"uid": a.ID}, requestOptions{auth: true, generation: &gen})
	if err != nil {
		return nil, gen, err
	}
	ids := convert(b["ids"], str)
	s.mu.Lock()
	// 退出或换账号后不能把旧账号的喜欢列表写回缓存。
	if s.generation == gen {
		s.likedCache, s.likedAt, s.likedGen, s.likedUID = ids, time.Now(), gen, a.ID
	}
	s.mu.Unlock()
	return ids, gen, nil
}

// noteLike 把喜欢切换写进缓存，省掉紧接着的重新请求。
func (s *Source) noteLike(id string, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.likedAt.IsZero() {
		return
	}
	ids := make([]string, 0, len(s.likedCache)+1)
	found := false
	for _, x := range s.likedCache {
		if x == id {
			found = true
			if !on {
				continue
			}
		}
		ids = append(ids, x)
	}
	if on && !found {
		ids = append(ids, id)
	}
	s.likedCache = ids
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
	return s.HomeProgress(nil)
}

// HomeProgress 先发布推荐与导航，入口封面完成后再返回完整首页，慢封面不阻塞浏览。
func (s *Source) HomeProgress(publish func(*music.Browse)) (*music.Browse, error) {
	const homeCount = 24
	links := []music.Link{
		{Title: i18n.T("Daily Picks"), Page: "daily", Icon: "calendar", Subtitle: i18n.T("Recommendations for your taste")},
	}
	// 封面独立写入，发布的导航不再被后台修改，避免与主线程绘制产生数据竞争。
	var dailyCover string
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if d, e := s.api("/api/v3/discovery/recommend/songs", nil, requestOptions{}); e == nil {
			if songs := rows(obj(d["data"])["dailySongs"]); len(songs) > 0 {
				dailyCover = trackOf(songs[0]).Album.ImageURL
			}
		}
	}()
	// 推荐歌单每天固定顺序且忽略分页参数；取两组，每次加载轮换一组，
	// 让刷新按钮能看到不同的歌单。
	b, err := s.api("/api/personalized/playlist", object{"limit": 2 * homeCount, "total": true, "n": 1000}, requestOptions{})
	if err != nil {
		wg.Wait()
		return nil, err
	}
	playlists := rows(b["result"])
	shown := playlists
	if len(playlists) >= 2*homeCount {
		s.mu.Lock()
		start := (s.homeShown % (len(playlists) / homeCount)) * homeCount
		s.homeShown++
		s.mu.Unlock()
		shown = playlists[start : start+homeCount]
	}
	recommended := convert(shown, s.playlistOf)
	page := func(links []music.Link) *music.Browse {
		return &music.Browse{Title: i18n.T("Discover Music"), Subtitle: i18n.T("NetEase Cloud Music"), Sections: []music.Section{{Title: i18n.T("Discover"), Links: links}, {Title: i18n.T("Recommended Playlists"), Playlists: recommended}}}
	}
	if publish != nil {
		publish(page(append([]music.Link(nil), links...)))
	}
	wg.Wait()
	links[0].ImageURL = dailyCover
	return page(links), nil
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
