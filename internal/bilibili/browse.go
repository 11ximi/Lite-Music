package bilibili

import (
	"strconv"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func listTracks(v any) []music.Track {
	var out []music.Track
	seen := map[string]bool{}
	for _, row := range rows(v) {
		r := obj(row)
		id := str(r["bvid"])
		if !bvPattern.MatchString(id) || seen[id] {
			continue
		}
		if g := str(r["goto"]); g != "" && g != "av" {
			continue
		}
		seen[id] = true
		out = append(out, videoTrack(r))
	}
	return out
}
func (s *Source) chart(o operation, page string) ([]music.Track, error) {
	switch page {
	case "popular":
		d, e := s.get(o, "/x/web-interface/popular", values("ps", "50", "pn", "1"), false)
		return listTracks(d["list"]), e
	case "rank", "site":
		rid := "1003"
		if page == "site" {
			rid = "0"
		}
		d, e := s.get(o, "/x/web-interface/ranking/v2", values("rid", rid, "type", "all"), false)
		return listTracks(d["list"]), e
	case "classics":
		d, e := s.get(o, "/x/web-interface/popular/precious", values("page_size", "100", "page", "1"), false)
		return listTracks(d["list"]), e
	case "weekly":
		d, e := s.get(o, "/x/web-interface/popular/series/list", nil, false)
		if e != nil {
			return nil, e
		}
		list := rows(d["list"])
		if len(list) == 0 {
			return nil, unavailable("Bilibili has no weekly picks available")
		}
		id := str(obj(list[0])["number"])
		if !validNumber(id) {
			return nil, unavailable("Bilibili returned invalid weekly picks")
		}
		d, e = s.get(o, "/x/web-interface/popular/series/one", values("number", id), false)
		return listTracks(d["list"]), e
	case "chart":
		d, e := s.get(o, "/x/copyright-music-publicity/toplist/all_period", values("list_type", "1"), false)
		if e != nil {
			return nil, e
		}
		var latest int64
		for _, year := range obj(d["list"]) {
			for _, row := range rows(year) {
				n := number(obj(row)["ID"])
				if n > latest {
					latest = n
				}
			}
		}
		if latest == 0 {
			return nil, unavailable("Bilibili has no music chart available")
		}
		d, e = s.get(o, "/x/copyright-music-publicity/toplist/music_list", values("list_id", strconv.FormatInt(latest, 10)), false)
		if e != nil {
			return nil, e
		}
		var out []music.Track
		for _, row := range rows(d["list"]) {
			r := obj(row)
			v := object{"bvid": r["creation_bvid"], "title": r["creation_title"], "pic": r["creation_cover"], "mid": r["creation_up"], "author": r["creation_nickname"], "duration": r["creation_duration"]}
			if bvPattern.MatchString(str(v["bvid"])) {
				out = append(out, videoTrack(v))
			}
		}
		return out, nil
	case "fresh":
		d, e := s.get(o, "/x/web-interface/region/feed/rcmd", values("display_id", "1", "request_cnt", "20", "from_region", "1003"), false)
		return listTracks(d["archives"]), e
	case "recommended":
		d, e := s.get(o, "/x/web-interface/wbi/index/top/feed/rcmd", values("fresh_type", "4", "ps", "20", "fresh_idx", "1", "fresh_idx_1h", "1", "brush", "1", "feed_version", "V8"), true)
		return listTracks(d["item"]), e
	}
	return nil, music.ErrUnsupported
}
func (s *Source) Home() (*music.Browse, error) {
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	if err = s.visitor(o); err != nil {
		return nil, err
	}
	b := &music.Browse{Title: i18n.T("Home")}
	var last error
	for _, entry := range []struct{ page, title string }{{"recommended", "Recommended for you"}, {"rank", "Trending in Music"}, {"fresh", "New in Music"}} {
		tracks, e := s.chart(o, entry.page)
		if e != nil {
			last = e
			continue
		}
		if len(tracks) > 12 {
			tracks = tracks[:12]
		}
		if len(tracks) > 0 {
			b.Sections = append(b.Sections, music.Section{Title: i18n.T(entry.title), Tracks: tracks, MorePage: entry.page})
		}
	}
	if err = s.current(o); err != nil {
		return nil, err
	}
	if len(b.Sections) == 0 {
		if last != nil {
			return nil, last
		}
		return nil, unavailable("Bilibili did not answer. Please try again later")
	}
	return b, nil
}
func (s *Source) Browse(page string) (*music.Browse, error) {
	if page == "following" {
		return s.following()
	}
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	titles := map[string]string{"popular": "Popular Now", "rank": "Trending in Music", "site": "Bilibili Ranking", "classics": "Must-See Classics", "weekly": "Weekly Picks", "chart": "Bilibili Music Chart", "fresh": "New in Music", "recommended": "Recommended for you"}
	if page == "charts" {
		b := &music.Browse{Title: i18n.T("Charts")}
		var last error
		for _, p := range []string{"chart", "rank", "site", "popular", "weekly", "classics"} {
			tracks, e := s.chart(o, p)
			if e != nil {
				last = e
				continue
			}
			if len(tracks) > 10 {
				tracks = tracks[:10]
			}
			if len(tracks) > 0 {
				b.Sections = append(b.Sections, music.Section{Title: i18n.T(titles[p]), Tracks: tracks, MorePage: p})
			}
		}
		if err = s.current(o); err != nil {
			return nil, err
		}
		if len(b.Sections) == 0 && last != nil {
			return nil, last
		}
		return b, nil
	}
	title, ok := titles[page]
	if !ok {
		return nil, music.ErrUnsupported
	}
	tracks, err := s.chart(o, page)
	if err != nil {
		return nil, err
	}
	return &music.Browse{Title: i18n.T(title), Sections: []music.Section{{Tracks: tracks}}}, s.current(o)
}
func (s *Source) following() (*music.Browse, error) {
	o, err := s.begin(true)
	if err != nil {
		return nil, err
	}
	var people []music.Artist
	seen := map[string]bool{}
	for pn := 1; pn <= 5; pn++ {
		d, e := s.get(o, "/x/relation/followings", values("vmid", o.account.ID, "pn", strconv.Itoa(pn), "ps", "50", "order", "desc"), false)
		if e != nil {
			return nil, e
		}
		list := rows(d["list"])
		for _, row := range list {
			r := obj(row)
			id := str(r["mid"])
			if !validNumber(id) || seen[id] {
				continue
			}
			seen[id] = true
			people = append(people, music.Artist{ID: id, Name: clean(str(r["uname"])), ImageURL: image(r["face"]), Following: true})
		}
		if len(list) < 50 || int64(len(people)) >= number(d["total"]) {
			break
		}
	}
	return &music.Browse{Title: i18n.T("Following"), Sections: []music.Section{{Title: i18n.T("Who You Follow"), Artists: people, Empty: i18n.T("You do not follow anyone yet")}}}, s.current(o)
}
