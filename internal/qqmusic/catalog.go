package qqmusic

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// searchID 生成 QQ 搜索请求 ID；接口用它区分每次搜索。
func searchID() string {
	var b [18]byte
	_, _ = rand.Read(b[:])
	return strings.ToUpper(hex.EncodeToString(b[:])) + "Z"
}

// webSign 计算网页接口的 zzc 签名；搜索网关会对未签名请求返回 2001。
func webSign(payload string) string {
	sum := sha1.Sum([]byte(payload))
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	pick := func(idx []int) string {
		var b strings.Builder
		for _, i := range idx {
			if i < len(h) {
				b.WriteByte(h[i])
			}
		}
		return b.String()
	}
	scramble := [20]int{89, 39, 179, 150, 218, 82, 58, 252, 177, 52, 186, 123, 120, 64, 242, 133, 143, 161, 121, 179}
	raw := make([]byte, len(scramble))
	for i, v := range scramble {
		n, _ := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		raw[i] = byte(v) ^ byte(n)
	}
	b64 := strings.NewReplacer("/", "", "+", "", "=", "").Replace(base64.StdEncoding.EncodeToString(raw))
	return strings.ToLower("zzc" + pick([]int{23, 14, 6, 36, 16, 40, 7, 19}) + b64 + pick([]int{16, 1, 32, 12, 19, 27, 8, 5}))
}

// searchSongs 搜索歌曲；旧版 soso 接口已下线，改用网页网关并附签名。
// 接口偶发返回 2001 风控码和空结果，换搜索 ID 重试一次。
func (s *Source) searchSongs(o operation, q string, page, n int) ([]any, int64, error) {
	who := uin(o.cookies)
	if who == "" {
		who = "0"
	}
	param := object{"query": q, "search_type": 0, "num_per_page": n, "page_num": page, "remoteplace": "txt.newclient.top", "grp": 1}
	data := object{
		"comm":  object{"ct": 19, "cv": 2276, "uin": who, "format": "json", "platform": "yqq.json"},
		"req_1": object{"module": "music.search.SearchCgiService", "method": "DoSearchForQQMusicDesktop", "param": param},
	}
	var last error
	for range 2 {
		param["searchid"] = searchID()
		b, _ := json.Marshal(data)
		r, e := s.get(o, "https://u.y.qq.com/cgi-bin/musics.fcg", url.Values{"data": {string(b)}, "sign": {webSign(string(b))}})
		if e != nil {
			return nil, 0, e
		}
		m := obj(r["req_1"])
		if m != nil && number(m["code"]) == 0 {
			data := obj(m["data"])
			return rows(obj(obj(data["body"])["song"])["list"]), number(obj(data["meta"])["sum"]), nil
		}
		last = failure(music.ErrUnavailable, "QQ Music rejected the search")
	}
	return nil, 0, last
}
func (s *Source) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	if e := checkOffset(offset); e != nil {
		return nil, e
	}
	if kind != music.SearchTracks && kind != music.SearchAlbums && kind != music.SearchArtists && kind != music.SearchPlaylists {
		return nil, music.ErrUnsupported
	}
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	out := &music.SearchResult{}
	if kind == music.SearchPlaylists {
		r, e := s.featured(o, query, offset/20, 20)
		if e != nil {
			return nil, e
		}
		out.Playlists = r
		out.More = len(r) == 20
		return out, nil
	}
	n, page := 30, offset/30+1
	if kind != music.SearchTracks {
		n, page = 60, 1
	}
	list, total, e := s.searchSongs(o, query, page, n)
	if e != nil {
		return nil, e
	}
	tracks := s.tracks(o, list)
	if kind == music.SearchTracks {
		out.Tracks = tracks
		out.More = total > int64(offset+len(tracks))
		return out, nil
	}
	seen := map[string]bool{}
	for _, t := range tracks {
		if kind == music.SearchAlbums {
			if t.Album.ID != "" && !seen[t.Album.ID] {
				a := t.Album
				a.Artists = t.Artists
				out.Albums = append(out.Albums, a)
				seen[a.ID] = true
			}
		} else {
			for _, a := range t.Artists {
				if !seen[a.ID] {
					seen[a.ID] = true
					out.Artists = append(out.Artists, a)
				}
			}
		}
	}
	if kind == music.SearchAlbums {
		end := min(len(out.Albums), offset+20)
		out.More = len(out.Albums) > end
		out.Albums = out.Albums[min(offset, end):end]
	} else {
		end := min(len(out.Artists), offset+20)
		out.More = len(out.Artists) > end
		out.Artists = out.Artists[min(offset, end):end]
	}
	return out, s.current(o)
}
func (s *Source) Suggest(query string) ([]string, error) {
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	r, e := s.get(o, "https://c.y.qq.com/splcloud/fcgi-bin/smartbox_new.fcg", url.Values{"key": {query}})
	if e != nil {
		return nil, e
	}
	out := []string{}
	seen := map[string]bool{}
	for _, k := range []string{"song", "singer", "album"} {
		for _, v := range rows(obj(obj(r["data"])[k])["itemlist"]) {
			name := str(obj(v)["name"])
			if name != "" && !seen[name] && len(out) < 10 {
				out = append(out, name)
				seen[name] = true
			}
		}
	}
	return out, nil
}
func (s *Source) featured(o operation, q string, page, n int) ([]music.Playlist, error) {
	r, e := s.get(o, "https://c.y.qq.com/soso/fcgi-bin/client_music_search_songlist", url.Values{"remoteplace": {"txt.yqq.playlist"}, "page_no": {strconv.Itoa(page)}, "num_per_page": {strconv.Itoa(n)}, "query": {q}})
	if e != nil {
		return nil, e
	}
	var out []music.Playlist
	for _, v := range rows(obj(r["data"])["list"]) {
		p := playlistOf(v)
		if numeric(p.ID) {
			out = append(out, p)
		}
	}
	return out, nil
}
func (s *Source) playlistPage(o operation, id string, offset int) (object, error) {
	return s.module(o, "pl", "music.srfDissInfo.aiDissInfo", "uniform_get_Dissinfo", object{"song_begin": offset, "song_num": 100, "disstid": json.Number(id), "ctx": 1})
}
func (s *Source) Playlist(id string) (*music.Playlist, error) {
	if e := checkID(id, true); e != nil {
		return nil, e
	}
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	p := &music.Playlist{ID: id}
	for begin := 0; begin < 100000; {
		d, e := s.playlistPage(o, id, begin)
		if e != nil {
			return nil, e
		}
		info := obj(d["dirinfo"])
		p.Name = str(info["title"])
		p.ImageURL = image(first(info["picurl"], info["logo"]))
		p.TrackCount = int(number(d["total_song_num"]))
		list := rows(d["songlist"])
		p.Tracks = append(p.Tracks, s.tracks(o, list)...)
		begin += len(list)
		if len(list) == 0 || begin >= p.TrackCount {
			if p.Name == "" {
				p.Name = i18n.T("Playlist")
			}
			return p, s.current(o)
		}
	}
	return nil, failure(music.ErrUnavailable, "This QQ Music playlist is too large")
}
func (s *Source) Liked(offset int) (*music.Page, error) {
	if e := checkOffset(offset); e != nil {
		return nil, e
	}
	o, e := s.begin(true)
	if e != nil {
		return nil, e
	}
	r, e := s.profile(o)
	if e != nil {
		return nil, e
	}
	id := ""
	for _, v := range rows(obj(r["data"])["mymusic"]) {
		a := obj(v)
		title := str(a["title"])
		if title != "I Like" && title != "\u6211\u559c\u6b22" {
			continue
		}
		u, e := url.Parse(str(a["jumpurl"]))
		if e == nil && numeric(u.Query().Get("id")) {
			id = u.Query().Get("id")
			break
		}
	}
	if id == "" {
		return &music.Page{}, nil
	}
	d, e := s.playlistPage(o, id, offset)
	if e != nil {
		return nil, e
	}
	list := rows(d["songlist"])
	return &music.Page{Tracks: s.tracks(o, list), More: int64(offset+len(list)) < number(d["total_song_num"])}, s.current(o)
}
func (s *Source) Album(id string) (*music.AlbumPage, error) {
	if e := checkID(id, false); e != nil {
		return nil, e
	}
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	d, e := s.module(o, "album", "music.musichallAlbum.AlbumInfoServer", "GetAlbumDetail", object{"albumMid": id})
	if e != nil {
		return nil, e
	}
	b := obj(d["basicInfo"])
	a := music.Album{ID: id, Name: str(b["albumName"]), ImageURL: cover(id), Released: str(b["publishDate"]), Artists: artists(first(obj(d["singer"])["singerList"], b["singers"]))}
	if a.Name == "" {
		return nil, failure(music.ErrUnavailable, "QQ Music album not found")
	}
	list, _, e := s.searchSongs(o, a.Name, 1, 60)
	if e != nil {
		return nil, e
	}
	var tracks []music.Track
	for _, t := range s.tracks(o, list) {
		if t.Album.ID == id {
			tracks = append(tracks, t)
		}
	}
	return &music.AlbumPage{Album: a, Tracks: tracks}, s.current(o)
}

// 匿名歌手接口已关闭，按名称搜索后用 mid 筛选。
func (s *Source) Artist(id string) (*music.ArtistPage, error) {
	parts := strings.SplitN(id, ":", 3)
	if len(parts) != 3 || parts[0] != "ar" || !validMID(parts[1]) || strings.TrimSpace(parts[2]) == "" || len(parts[2]) > 512 {
		return nil, failure(music.ErrUnavailable, "Invalid QQ Music artist ID")
	}
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	list, _, e := s.searchSongs(o, parts[2], 1, 60)
	if e != nil {
		return nil, e
	}
	p := &music.ArtistPage{Artist: music.Artist{ID: id, Name: parts[2]}}
	seen := map[string]bool{}
	for _, t := range s.tracks(o, list) {
		match := false
		for _, a := range t.Artists {
			v := strings.SplitN(a.ID, ":", 3)
			if len(v) == 3 && v[1] == parts[1] {
				match = true
			}
		}
		if match {
			p.Tracks = append(p.Tracks, t)
			if !seen[t.Album.ID] && t.Album.ID != "" {
				seen[t.Album.ID] = true
				p.Albums = append(p.Albums, t.Album)
			}
		}
	}
	return p, s.current(o)
}
func (s *Source) charts(o operation) ([]music.Link, error) {
	d, e := s.module(o, "topList", "musicToplist.ToplistInfoServer", "GetAll", object{})
	if e != nil {
		return nil, e
	}
	var out []music.Link
	for _, g := range rows(d["group"]) {
		for _, v := range rows(obj(g)["toplist"]) {
			a := obj(v)
			id := str(a["topId"])
			if numeric(id) {
				out = append(out, music.Link{Title: str(a["title"]), ImageURL: image(first(a["headPicUrl"], a["frontPicUrl"])), Page: "top:" + id})
			}
		}
	}
	return out, nil
}
func (s *Source) newAlbums(o operation, offset, n int) ([]music.Album, error) {
	d, e := s.module(o, "na", "newalbum.NewAlbumServer", "get_new_album_info", object{"area": 1, "sin": offset, "num": n})
	if e != nil {
		return nil, e
	}
	var out []music.Album
	for _, v := range rows(d["albums"]) {
		out = append(out, albumOf(v))
	}
	return out, nil
}
func (s *Source) top(o operation, id, period string, offset, n int) (music.Section, error) {
	p := object{"topId": json.Number(id), "offset": offset, "num": n}
	if period != "" {
		p["period"] = period
	}
	d, e := s.module(o, "detail", "musicToplist.ToplistInfoServer", "GetDetail", p)
	if e != nil {
		return music.Section{}, e
	}
	real := str(obj(d["data"])["period"])
	if real != "" && real != period {
		p["period"] = real
		d, e = s.module(o, "detail", "musicToplist.ToplistInfoServer", "GetDetail", p)
		if e != nil {
			return music.Section{}, e
		}
	}
	info := obj(d["data"])
	sec := music.Section{Title: str(info["title"]), Tracks: s.tracks(o, rows(d["songInfoList"]))}
	if number(info["totalNum"]) > int64(offset+n) {
		sec.MorePage = "top:" + id + "|" + real + "|" + strconv.Itoa(offset+n)
	}
	return sec, nil
}
func (s *Source) Home() (*music.Browse, error) {
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	// \u56db\u4e2a\u5206\u533a\u4e92\u4e0d\u4f9d\u8d56\uff0c\u540c\u65f6\u8bf7\u6c42\uff0c\u907f\u514d\u9996\u6b21\u8fdb\u5165\u9996\u9875\u65f6\u9010\u7ec4\u7b49\u5f85\u7f51\u7edc\u3002
	var hot music.Section
	var fresh []music.Album
	var tops []music.Link
	var feat []music.Playlist
	var errs [4]error
	var wg sync.WaitGroup
	wg.Add(4)
	go func() { defer wg.Done(); hot, errs[0] = s.top(o, "26", "", 0, 10) }()
	go func() { defer wg.Done(); fresh, errs[1] = s.newAlbums(o, 0, 10) }()
	go func() { defer wg.Done(); tops, errs[2] = s.charts(o) }()
	go func() { defer wg.Done(); feat, errs[3] = s.featured(o, "\u534e\u8bed", 0, 8) }()
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	hot.Title = i18n.T("Hot Songs")
	return &music.Browse{Title: i18n.T("QQ Music"), Sections: []music.Section{hot, {Title: i18n.T("New Releases"), Albums: fresh, MorePage: "newalbums|10"}, {Title: i18n.T("Charts"), Links: tops}, {Title: i18n.T("Featured Playlists"), Playlists: feat}}}, s.current(o)
}
func (s *Source) Browse(page string) (*music.Browse, error) {
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	p := &music.Browse{}
	switch {
	case page == "charts":
		links, e := s.charts(o)
		if e != nil {
			return nil, e
		}
		p.Title = i18n.T("Charts")
		p.Sections = []music.Section{{Title: p.Title, Links: links}}
	case page == "newalbums" || strings.HasPrefix(page, "newalbums|"):
		offset := 0
		if page != "newalbums" {
			offset, e = strconv.Atoi(strings.TrimPrefix(page, "newalbums|"))
			if e != nil {
				return nil, failure(music.ErrUnavailable, "Invalid page offset")
			}
		}
		if e = checkOffset(offset); e != nil {
			return nil, e
		}
		a, e := s.newAlbums(o, offset, 20)
		if e != nil {
			return nil, e
		}
		p.Title = i18n.T("New Releases")
		sec := music.Section{Title: p.Title, Albums: a}
		if len(a) == 20 {
			sec.MorePage = "newalbums|" + strconv.Itoa(offset+20)
		}
		p.Sections = []music.Section{sec}
	case strings.HasPrefix(page, "top:"):
		parts := strings.Split(strings.TrimPrefix(page, "top:"), "|")
		if len(parts) > 3 {
			return nil, failure(music.ErrUnavailable, "Invalid QQ Music chart page")
		}
		if e = checkID(parts[0], true); e != nil {
			return nil, e
		}
		period := ""
		offset := 0
		if len(parts) > 1 {
			period = parts[1]
			if len(period) > 40 || strings.ContainsAny(period, "\r\n|?#") {
				return nil, failure(music.ErrUnavailable, "Invalid QQ Music chart period")
			}
		}
		if len(parts) > 2 {
			offset, e = strconv.Atoi(parts[2])
			if e != nil {
				return nil, failure(music.ErrUnavailable, "Invalid page offset")
			}
		}
		if e = checkOffset(offset); e != nil {
			return nil, e
		}
		sec, e := s.top(o, parts[0], period, offset, 30)
		if e != nil {
			return nil, e
		}
		p.Title = sec.Title
		p.Sections = []music.Section{sec}
	case page == "playlists":
		p.Title = i18n.T("Featured Playlists")
		cats := []struct{ query, title string }{{"\u534e\u8bed", "Chinese"}, {"\u6d41\u884c", "Pop"}, {"\u6b27\u7f8e", "Western"}, {"\u8f7b\u97f3\u4e50", "Easy Listening"}, {"\u5f71\u89c6\u539f\u58f0", "Soundtracks"}, {"\u7535\u5b50", "Electronic"}}
		for _, c := range cats {
			list, e := s.featured(o, c.query, 0, 10)
			if e != nil {
				return nil, e
			}
			p.Sections = append(p.Sections, music.Section{Title: i18n.T(c.title), Playlists: list})
		}
	default:
		return nil, music.ErrUnsupported
	}
	return p, s.current(o)
}
