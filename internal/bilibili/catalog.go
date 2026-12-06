package bilibili

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

var bvPattern = regexp.MustCompile(`^BV[0-9A-Za-z]{10}$`)
var pastedPattern = regexp.MustCompile(`(?:^|[^0-9A-Za-z])(BV[0-9A-Za-z]{10}|av[1-9][0-9]*)(?:$|[^0-9A-Za-z])`)
var tagsPattern = regexp.MustCompile(`<[^>]*>`)

func clean(s string) string {
	return strings.TrimSpace(html.UnescapeString(tagsPattern.ReplaceAllString(s, "")))
}
func image(v any) string {
	s := str(v)
	if strings.HasPrefix(s, "//") {
		s = "https:" + s
	}
	return strings.Replace(s, "http://", "https://", 1)
}
func validVideo(id string) bool {
	return bvPattern.MatchString(id) || (strings.HasPrefix(id, "av") && validNumber(strings.TrimPrefix(id, "av")))
}
func splitID(id string) (string, string, error) {
	parts := strings.Split(id, "|")
	if len(parts) > 2 || !validVideo(parts[0]) || (len(parts) == 2 && !validNumber(parts[1])) {
		return "", "", unavailable("Invalid Bilibili video ID")
	}
	if len(parts) == 2 {
		return parts[0], parts[1], nil
	}
	return id, "", nil
}
func seconds(v any) int64 {
	s := str(v)
	var n int64
	for _, p := range strings.Split(s, ":") {
		x, e := strconv.ParseInt(p, 10, 64)
		if e != nil || x < 0 || x > 10000000 {
			return 0
		}
		n = n*60 + x
		if n > 10000000 {
			return 0
		}
	}
	return n * 1000
}
func ownerOf(v object) music.Artist {
	a := obj(v["owner"])
	if a == nil {
		a = obj(v["upper"])
	}
	if a == nil {
		a = obj(v["author"])
	}
	mid, name := str(a["mid"]), str(a["name"])
	if mid == "" {
		mid = str(v["mid"])
	}
	if name == "" {
		name = str(v["author"])
	}
	if clean(name) == "" {
		name = i18n.T("Unknown uploader")
	}
	return music.Artist{ID: mid, Name: clean(name), ImageURL: image(a["face"])}
}
func videoTrack(v object) music.Track {
	id := str(v["bvid"])
	title := clean(str(v["title"]))
	if title == "" {
		title = id
	}
	pic := image(v["pic"])
	if pic == "" {
		pic = image(v["cover"])
	}
	duration := v["duration"]
	if duration == nil {
		duration = v["length"]
	}
	a := ownerOf(v)
	return music.Track{ID: id, Source: ID, Name: title, Artists: []music.Artist{a}, Album: music.Album{ID: id, Name: title, ImageURL: pic, Artists: []music.Artist{a}}, Duration: seconds(duration), URL: origin + "video/" + id, Unavailable: number(v["attr"]) == 9}
}
func tracksOf(v object) []music.Track {
	var out []music.Track
	seen := map[string]bool{}
	pages := rows(v["pages"])
	if len(pages) > 500 {
		pages = pages[:500]
	}
	for i, p := range pages {
		part := obj(p)
		cid := str(part["cid"])
		if !validNumber(cid) || seen[cid] {
			continue
		}
		seen[cid] = true
		t := videoTrack(v)
		t.Duration = seconds(part["duration"])
		// First P keeps the canonical BV ID used by search/favorites; later Ps use
		// BV|cid, never an index that can shift when an uploader reorders parts.
		if i > 0 {
			t.ID += "|" + cid
			t.URL += "?p=" + strconv.Itoa(i+1)
		}
		if len(pages) > 1 {
			t.Name = i18n.Tf("P%d %s", i+1, clean(str(part["part"])))
		}
		out = append(out, t)
	}
	if len(out) == 0 && validNumber(str(v["cid"])) {
		out = append(out, videoTrack(v))
	}
	return out
}
func (s *Source) view(o operation, id string) (object, error) {
	if !validVideo(id) {
		return nil, unavailable("Invalid Bilibili video ID")
	}
	q := values("bvid", id)
	if strings.HasPrefix(id, "av") {
		q = values("aid", id[2:])
	}
	d, err := s.get(o, "/x/web-interface/view", q, false)
	if err != nil {
		return nil, err
	}
	if !bvPattern.MatchString(str(d["bvid"])) || !validNumber(str(d["aid"])) {
		return nil, unavailable("Bilibili returned invalid video details")
	}
	return d, nil
}
func (s *Source) locate(o operation, id string) (object, string, error) {
	bv, cid, err := splitID(id)
	if err != nil {
		return nil, "", err
	}
	v, err := s.view(o, bv)
	if err != nil {
		return nil, "", err
	}
	pages := rows(v["pages"])
	if cid == "" {
		if len(pages) > 0 {
			cid = str(obj(pages[0])["cid"])
		} else {
			cid = str(v["cid"])
		}
	} else {
		found := false
		for _, p := range pages {
			found = found || str(obj(p)["cid"]) == cid
		}
		if !found {
			return nil, "", unavailable("This video part is no longer available")
		}
	}
	if !validNumber(cid) {
		return nil, "", unavailable("This video has nothing to play")
	}
	return v, cid, nil
}
func (s *Source) Album(id string) (*music.AlbumPage, error) {
	if !validVideo(id) {
		return nil, unavailable("Invalid Bilibili video ID")
	}
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	v, err := s.view(o, id)
	if err != nil {
		return nil, err
	}
	t := videoTrack(v)
	return &music.AlbumPage{Album: t.Album, Tracks: tracksOf(v)}, s.current(o)
}
func (s *Source) pasted(o operation, text string) (string, int, error) {
	text = strings.TrimSpace(text)
	u, err := url.Parse(text)
	if err == nil && u.Hostname() == "b23.tv" {
		if u.Scheme != "https" || u.User != nil || u.Port() != "" || !regexp.MustCompile(`^/[A-Za-z0-9]+/?$`).MatchString(u.Path) {
			return "", 0, unavailable("Invalid Bilibili short link")
		}
		req, e := http.NewRequestWithContext(o.ctx, "GET", s.shortEndpoint+u.EscapedPath(), nil)
		if e != nil {
			return "", 0, unavailable("Invalid Bilibili short link")
		}
		req.Header.Set("User-Agent", userAgent)
		client := *s.client
		client.Timeout = 15 * time.Second
		client.Jar = nil
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		res, e := client.Do(req)
		if e != nil {
			return "", 0, unavailable("Could not resolve the Bilibili short link")
		}
		res.Body.Close()
		target, e := url.Parse(res.Header.Get("Location"))
		if e != nil || target.Scheme != "https" || target.User != nil || target.Port() != "" || (target.Hostname() != "www.bilibili.com" && target.Hostname() != "bilibili.com") {
			return "", 0, unavailable("Invalid Bilibili short link destination")
		}
		text = target.String()
		u = target
	}
	m := pastedPattern.FindStringSubmatch(text)
	if len(m) == 0 {
		return "", 0, nil
	}
	page := 0
	if u != nil {
		p := u.Query().Get("p")
		if p != "" {
			page, err = strconv.Atoi(p)
			if err != nil || page < 1 || page > 500 {
				return "", 0, unavailable("Invalid Bilibili video part")
			}
		}
	}
	return m[1], page, s.current(o)
}
func (s *Source) cursor(o operation, key string, offset int) cursor {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := cursor{next: offset/pageSize + 1, seen: map[string]bool{}}
	if offset != 0 {
		if known, ok := s.cursors[key][offset]; ok {
			c.next = known.next
			for id, v := range known.seen {
				c.seen[id] = v
			}
		}
	}
	return c
}
func (s *Source) keepCursor(o operation, key string, offset int, c cursor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.gen != s.generation || o.ctx.Err() != nil {
		return canceled()
	}
	if len(s.cursors) >= 64 {
		delete(s.cursors, key)
		if len(s.cursors) >= 64 {
			for k := range s.cursors {
				delete(s.cursors, k)
				break
			}
		}
	}
	if s.cursors[key] == nil {
		s.cursors[key] = map[int]cursor{}
	}
	if len(s.cursors[key]) >= 128 {
		s.cursors[key] = map[int]cursor{}
	}
	s.cursors[key][offset] = c
	return nil
}
func (s *Source) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	if kind != music.SearchTracks && kind != music.SearchAlbums && kind != music.SearchArtists && kind != music.SearchPlaylists {
		return nil, music.ErrUnsupported
	}
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	result := &music.SearchResult{}
	if len(query) > 4096 {
		return nil, unavailable("The Bilibili search query is too long")
	}
	bv, p, err := s.pasted(o, query)
	if err != nil {
		return nil, err
	}
	if bv != "" {
		if offset > 0 {
			return result, nil
		}
		v, e := s.view(o, bv)
		if e != nil {
			return nil, e
		}
		switch kind {
		case music.SearchTracks:
			result.Tracks = tracksOf(v)
			if p > 1 && p <= len(result.Tracks) {
				t := result.Tracks[p-1]
				result.Tracks = append([]music.Track{t}, append(result.Tracks[:p-1], result.Tracks[p:]...)...)
			}
		case music.SearchAlbums:
			result.Albums = []music.Album{videoTrack(v).Album}
		}
		return result, s.current(o)
	}
	if strings.TrimSpace(query) == "" {
		return result, nil
	}
	if kind == music.SearchPlaylists {
		if offset > 0 {
			return result, nil
		}
		pls, e := s.playlists(o)
		if e != nil {
			return nil, e
		}
		for _, pl := range pls {
			if strings.Contains(strings.ToLower(pl.Name), strings.ToLower(query)) {
				result.Playlists = append(result.Playlists, pl)
			}
		}
		return result, s.current(o)
	}
	if err = s.visitor(o); err != nil {
		return nil, err
	}
	typ := "video"
	if kind == music.SearchArtists {
		typ = "bili_user"
	}
	key := "search:" + string(kind) + ":" + query
	c := s.cursor(o, key, offset)
	for tries := 0; tries < 5; tries++ {
		d, e := s.get(o, "/x/web-interface/wbi/search/type", values("search_type", typ, "keyword", query, "page", strconv.Itoa(c.next), "page_size", strconv.Itoa(pageSize)), true)
		if e != nil {
			return nil, e
		}
		for _, row := range rows(d["result"]) {
			r := obj(row)
			id := str(r["bvid"])
			if kind == music.SearchArtists {
				id = str(r["mid"])
				if !validNumber(id) {
					continue
				}
			} else if !bvPattern.MatchString(id) {
				continue
			}
			if c.seen[id] {
				continue
			}
			c.seen[id] = true
			switch kind {
			case music.SearchTracks:
				result.Tracks = append(result.Tracks, videoTrack(r))
			case music.SearchAlbums:
				result.Albums = append(result.Albums, videoTrack(r).Album)
			case music.SearchArtists:
				result.Artists = append(result.Artists, music.Artist{ID: id, Name: clean(str(r["uname"])), ImageURL: image(r["upic"])})
			}
		}
		result.More = int64(c.next) < number(d["numPages"])
		c.next++
		if result.Len() > 0 || !result.More {
			break
		}
	}
	result.More = result.More && result.Len() > 0
	if err = s.keepCursor(o, key, offset+result.Len(), c); err != nil {
		return nil, err
	}
	return result, nil
}
func (s *Source) Suggest(query string) ([]string, error) {
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	if len(query) > 4096 {
		return nil, unavailable("The Bilibili search query is too long")
	}
	d, _, err := s.request(o, s.suggestEndpoint, "/main/suggest", values("term", query, "main_ver", "v1"), false, false)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, tag := range rows(d["tag"]) {
		if v := clean(str(obj(tag)["value"])); v != "" {
			out = append(out, v)
			if len(out) == 10 {
				break
			}
		}
	}
	return out, s.current(o)
}
func (s *Source) Artist(id string) (*music.ArtistPage, error) {
	if !validNumber(id) {
		return nil, unavailable("Invalid Bilibili uploader ID")
	}
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	if err = s.visitor(o); err != nil {
		return nil, err
	}
	info, infoErr := s.get(o, "/x/space/wbi/acc/info", values("mid", id), true)
	page := &music.ArtistPage{Artist: music.Artist{ID: id, Name: clean(str(info["name"])), ImageURL: image(info["face"])}}
	seen := map[string]bool{}
	var videoErr error
	for pn := 1; pn <= 10; pn++ {
		d, e := s.get(o, "/x/space/wbi/arc/search", values("mid", id, "ps", "50", "pn", strconv.Itoa(pn), "order", "pubdate"), true)
		if e != nil {
			videoErr = e
			break
		}
		list := rows(obj(d["list"])["vlist"])
		for _, row := range list {
			r := obj(row)
			bv := str(r["bvid"])
			if !bvPattern.MatchString(bv) || seen[bv] {
				continue
			}
			seen[bv] = true
			t := videoTrack(r)
			if page.Artist.Name == "" {
				page.Artist.Name = t.Artists[0].Name
			}
			page.Tracks = append(page.Tracks, t)
		}
		if len(list) == 0 || int64(pn*50) >= number(obj(d["page"])["count"]) {
			break
		}
	}
	if err = s.current(o); err != nil {
		return nil, err
	}
	if len(page.Tracks) == 0 && infoErr != nil {
		return nil, infoErr
	}
	if len(page.Tracks) == 0 && videoErr != nil && page.Artist.Name == "" {
		return nil, videoErr
	}
	if page.Artist.Name == "" {
		page.Artist.Name = i18n.T("Unknown uploader")
	}
	return page, nil
}
