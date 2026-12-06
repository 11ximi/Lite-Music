package kugou

import (
	"strconv"
	"strings"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func (s *Source) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	if kind != music.SearchTracks {
		return nil, music.ErrUnsupported
	}
	if e := checkOffset(offset); e != nil {
		return nil, e
	}
	if strings.TrimSpace(query) == "" {
		return &music.SearchResult{}, nil
	}
	gen := s.generationNow()
	out := []music.Track{}
	seen := map[string]bool{}
	start := offset / pageSize
	skip := offset % pageSize
	var total int64
	consumed := 0
	// An arbitrary offset spans at most two server pages; malformed rows must not cause an unbounded scan.
	for page := start + 1; page <= start+2 && consumed < pageSize; page++ {
		r, e := s.api(gen, "/v2/search/song", "complexsearch.kugou.com", object{"keyword": query, "page": page, "pagesize": pageSize, "platform": "AndroidFilter", "iscorrection": 1, "privilegefilter": 0, "area_code": 1, "dopicfull": 1}, nil)
		if e != nil {
			return nil, e
		}
		d := obj(r["data"])
		raw := rows(d["lists"])
		total = number(d["total"])
		if skip > len(raw) {
			skip = len(raw)
		}
		take := min(len(raw)-skip, pageSize-consumed)
		out, _ = appendTracks(out, raw[skip:skip+take], searchTrack, seen)
		consumed += take
		skip = 0
		if int64(page*pageSize) >= total || len(raw) < pageSize {
			break
		}
	}
	if len(out) > pageSize {
		out = out[:pageSize]
	}
	if e := s.cache(gen, out); e != nil {
		return nil, e
	}
	return &music.SearchResult{Tracks: out, More: int64(offset+pageSize) < total}, nil
}
func (s *Source) Suggest(query string) ([]string, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	r, e := s.api(s.generationNow(), "/v2/getSearchTip", "searchtip.kugou.com", object{"keyword": query, "AlbumTipCount": 10, "CorrectTipCount": 10, "MVTipCount": 10, "MusicTipCount": 10, "radiotip": 1}, nil)
	if e != nil {
		return nil, e
	}
	out := []string{}
	seen := map[string]bool{}
	for _, v := range rows(r["data"]) {
		for _, v := range rows(obj(v)["RecordDatas"]) {
			s := str(obj(v)["HintInfo"])
			if s != "" && !seen[s] {
				out = append(out, s)
				seen[s] = true
				if len(out) == 10 {
					return out, nil
				}
			}
		}
	}
	return out, nil
}
func (s *Source) Playlist(id string) (*music.Playlist, error) {
	if e := checkID(id); e != nil {
		return nil, e
	}
	gen := s.generationNow()
	s.mu.Lock()
	p := s.playlists[id]
	s.mu.Unlock()
	p.ID = id
	seen := map[string]bool{}
	for page := 0; page < 1000; page++ {
		r, e := s.api(gen, "/pubsongs/v2/get_other_list_file_nofilt", "", object{"area_code": 1, "begin_idx": page * 100, "plat": 1, "type": 1, "mode": 1, "personal_switch": 1, "extend_fields": "abtags,hot_cmt,popularization", "pagesize": 100, "global_collection_id": id}, nil)
		if e != nil {
			return nil, e
		}
		d := obj(r["data"])
		info := obj(d["list_info"])
		if p.Name == "" {
			p.Name = str(info["name"])
		}
		p.Description = str(info["tags"])
		raw := rows(first(d["songs"], d["musics"]))
		var added int
		p.Tracks, added = appendTracks(p.Tracks, raw, playlistTrack, seen)
		total := number(d["count"])
		if (total > 0 && int64((page+1)*100) >= total) || (total == 0 && len(raw) < 100) {
			p.TrackCount = len(p.Tracks)
			if e = s.cache(gen, p.Tracks); e != nil {
				return nil, e
			}
			return &p, nil
		}
		if len(raw) == 0 || added == 0 {
			return nil, music.Fail(music.ErrUnavailable, i18n.T("KuGou playlist pagination stopped making progress"))
		}
	}
	return nil, music.Fail(music.ErrUnavailable, i18n.T("Too many pages in the KuGou playlist"))
}
func (s *Source) Album(id string) (*music.AlbumPage, error) {
	if !numericID(id) {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou album ID"))
	}
	gen := s.generationNow()
	s.mu.Lock()
	st := s.state
	s.mu.Unlock()
	now := time.Now().UnixMilli()
	data := object{"appid": 1005, "clienttime": now, "clientver": 20489, "data": []any{object{"album_id": id, "album_name": "", "author_name": ""}}, "dfid": st.DFID, "fields": "", "key": md5hex("1005" + androidSalt + "20489" + strconv.FormatInt(now, 10)), "mid": st.MID}
	r, e := s.api(gen, "/v1/album", "kmr.service.kugou.com", data, data)
	if e != nil {
		return nil, e
	}
	info := rows(r["data"])
	if len(info) == 0 {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("KuGou album was not found"))
	}
	a := obj(info[0])
	album := music.Album{ID: id, Name: str(first(a["album_name"], a["albumname"], a["name"])), ImageURL: image(first(a["sizable_cover"], a["cover"], a["imgurl"])), Released: str(first(a["publish_date"], a["publish_time"])), Artists: artists(a["author_name"], nil)}
	out := &music.AlbumPage{Album: album}
	seen := map[string]bool{}
	for page := 1; page <= 1000; page++ {
		r, e = s.api(gen, "/v1/album_audio/lite", "openapi.kugou.com", nil, object{"album_id": id, "is_buy": "", "page": page, "pagesize": 50})
		if e != nil {
			return nil, e
		}
		d := obj(r["data"])
		raw := rows(d["songs"])
		var added int
		out.Tracks, added = appendTracks(out.Tracks, raw, rankTrack, seen)
		total := number(first(d["total"], d["count"]))
		if (total > 0 && int64(page*50) >= total) || (total == 0 && len(raw) < 50) {
			if e = s.cache(gen, out.Tracks); e != nil {
				return nil, e
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if gen != s.generation {
				return nil, music.ErrSignIn
			}
			for _, saved := range s.library.Albums {
				if saved.ID == id {
					out.Album.Saved = true
				}
			}
			s.albums[id] = out.Album
			return out, nil
		}
		if len(raw) == 0 || added == 0 {
			return nil, music.Fail(music.ErrUnavailable, i18n.T("KuGou album pagination stopped making progress"))
		}
	}
	return nil, music.Fail(music.ErrUnavailable, i18n.T("Too many pages in the KuGou album"))
}
func (s *Source) charts(gen uint64) ([]music.Link, error) {
	r, e := s.api(gen, "/ocean/v6/rank/list", "", object{"plat": 2, "withsong": 0, "parentid": 0}, nil)
	if e != nil {
		return nil, e
	}
	out := []music.Link{}
	for _, v := range rows(obj(r["data"])["info"]) {
		a := obj(v)
		id := str(a["rankid"])
		if !numericID(id) {
			continue
		}
		out = append(out, music.Link{Title: str(a["rankname"]), Subtitle: str(a["update_frequency"]), ImageURL: image(first(a["img_9"], a["imgurl"], a["album_img_9"])), Page: "rank:" + id})
	}
	return out, nil
}
func (s *Source) recommended(gen uint64, page, size int) ([]music.Playlist, bool, error) {
	s.mu.Lock()
	st := s.state
	s.mu.Unlock()
	now := time.Now().Unix()
	uid := "0"
	if st.Session != nil {
		uid = st.Session.Account.ID
	}
	data := object{"appid": 1005, "mid": st.MID, "clientver": 20489, "platform": "android", "clienttime": now, "userid": jsonNumber(uid), "module_id": 1, "page": page, "pagesize": size, "key": md5hex("1005" + androidSalt + "20489" + strconv.FormatInt(now, 10)), "special_recommend": object{"withtag": 1, "withsong": 1, "sort": 1, "ugc": 1, "is_selected": 0, "withrecommend": 1, "area_code": 1, "categoryid": 0}, "req_multi": 1, "retrun_min": 5, "return_special_falg": 1}
	r, e := s.api(gen, "/v2/special_recommend", "specialrec.service.kugou.com", nil, data)
	if e != nil {
		return nil, false, e
	}
	d := obj(r["data"])
	out := []music.Playlist{}
	for _, v := range rows(d["special_list"]) {
		a := obj(v)
		p := music.Playlist{ID: str(first(a["global_collection_id"], a["specialid"])), Name: str(a["specialname"]), ImageURL: image(first(a["imgurl"], a["pic"], a["flexible_cover"])), Owner: str(a["nickname"])}
		if resourceID(p.ID) {
			out = append(out, p)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.generation {
		return nil, false, music.ErrSignIn
	}
	for _, p := range out {
		s.playlists[p.ID] = p
	}
	return out, number(d["has_next"]) == 1, nil
}
func (s *Source) Home() (*music.Browse, error) {
	gen := s.generationNow()
	links, e1 := s.charts(gen)
	pls, _, e2 := s.recommended(gen, 1, 6)
	if e1 != nil && e2 != nil {
		return nil, e1
	}
	out := &music.Browse{Title: i18n.T("KuGou Music")}
	if e1 == nil {
		out.Sections = append(out.Sections, music.Section{Title: i18n.T("Top Charts"), Links: links[:min(6, len(links))], MorePage: "charts"})
	}
	if e2 == nil {
		out.Sections = append(out.Sections, music.Section{Title: i18n.T("Recommended Playlists"), Playlists: pls, MorePage: "playlists"})
	}
	if gen != s.generationNow() {
		return nil, music.ErrSignIn
	}
	return out, nil
}
func (s *Source) Browse(page string) (*music.Browse, error) {
	gen := s.generationNow()
	switch {
	case page == "charts":
		links, e := s.charts(gen)
		if e != nil {
			return nil, e
		}
		return &music.Browse{Title: i18n.T("Charts"), Sections: []music.Section{{Links: links}}}, nil
	case page == "playlists" || strings.HasPrefix(page, "playlists@"):
		n := 1
		if page != "playlists" {
			v, e := strconv.Atoi(strings.TrimPrefix(page, "playlists@"))
			if e != nil || v < 1 || v > 1000 {
				return nil, music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou page"))
			}
			n = v
		}
		pls, more, e := s.recommended(gen, n, pageSize)
		if e != nil {
			return nil, e
		}
		section := music.Section{Playlists: pls}
		if more {
			section.MorePage = "playlists@" + strconv.Itoa(n+1)
		}
		return &music.Browse{Title: i18n.T("Playlists"), Sections: []music.Section{section}}, nil
	case strings.HasPrefix(page, "rank:"):
		id := strings.TrimPrefix(page, "rank:")
		if !numericID(id) {
			return nil, music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou chart ID"))
		}
		out := []music.Track{}
		seen := map[string]bool{}
		for n := 1; n <= 1000; n++ {
			r, e := s.api(gen, "/openapi/kmr/v2/rank/audio", "", nil, object{"show_portrait_mv": 1, "show_type_total": 1, "filter_original_remarks": 1, "area_code": 1, "pagesize": 100, "rank_cid": 0, "type": 1, "page": n, "rank_id": id})
			if e != nil {
				return nil, e
			}
			d := obj(r["data"])
			raw := rows(d["songlist"])
			var added int
			out, added = appendTracks(out, raw, rankTrack, seen)
			total := number(first(d["total"], d["count"]))
			if (total > 0 && int64(n*100) >= total) || (total == 0 && len(raw) < 100) {
				if e = s.cache(gen, out); e != nil {
					return nil, e
				}
				return &music.Browse{Title: i18n.T("Charts"), Sections: []music.Section{{Tracks: out}}}, nil
			}
			if added == 0 {
				return nil, music.Fail(music.ErrUnavailable, i18n.T("KuGou chart pagination stopped making progress"))
			}
		}
		return nil, music.Fail(music.ErrUnavailable, i18n.T("Too many pages in the KuGou chart"))
	}
	return nil, music.Fail(music.ErrUnavailable, i18n.T("No such page"))
}
