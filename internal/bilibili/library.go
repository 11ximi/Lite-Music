package bilibili

import (
	"strconv"
	"strings"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func folderPlaylist(f object, mine bool) music.Playlist {
	return music.Playlist{ID: "fav:" + str(f["id"]), Name: clean(str(f["title"])), ImageURL: image(f["cover"]), Owner: str(obj(f["upper"])["name"]), TrackCount: int(number(f["media_count"])), Mine: mine, Saved: !mine}
}
func (s *Source) folders(o operation) ([]object, error) {
	if o.account == nil {
		return nil, music.Fail(music.ErrSignIn, i18n.T("Sign in to Bilibili to do this"))
	}
	d, err := s.get(o, "/x/v3/fav/folder/created/list-all", values("up_mid", o.account.ID, "type", "0"), false)
	if err != nil {
		return nil, err
	}
	var out []object
	for _, v := range rows(d["list"]) {
		f := obj(v)
		if validNumber(str(f["id"])) {
			out = append(out, f)
		}
	}
	return out, nil
}
func (s *Source) playlists(o operation) ([]music.Playlist, error) {
	folders, err := s.folders(o)
	if err != nil {
		return nil, err
	}
	out := []music.Playlist{}
	seen := map[string]bool{}
	// The API lists the default favorites folder first; keep all folders visible.
	for _, f := range folders {
		p := folderPlaylist(f, true)
		if !seen[p.ID] {
			out = append(out, p)
			seen[p.ID] = true
		}
	}
	for pn := 1; pn <= 20; pn++ {
		d, e := s.get(o, "/x/v3/fav/folder/collected/list", values("up_mid", o.account.ID, "pn", strconv.Itoa(pn), "ps", "50", "platform", "web"), false)
		if e != nil {
			if pn == 1 && len(out) > 0 {
				break
			}
			return nil, e
		}
		list := rows(d["list"])
		for _, v := range list {
			f := obj(v)
			if !validNumber(str(f["id"])) {
				continue
			}
			p := folderPlaylist(f, false)
			if number(f["type"]) == 21 {
				p.ID = "season:" + str(f["id"])
			}
			if !seen[p.ID] {
				out = append(out, p)
				seen[p.ID] = true
			}
		}
		if !flag(d["has_more"]) || len(list) == 0 {
			break
		}
	}
	return out, s.current(o)
}
func (s *Source) Playlists() ([]music.Playlist, error) {
	o, err := s.begin(true)
	if err != nil {
		return nil, err
	}
	return s.playlists(o)
}
func (s *Source) folderPage(o operation, id string, pn int) (object, error) {
	return s.get(o, "/x/v3/fav/resource/list", values("media_id", id, "pn", strconv.Itoa(pn), "ps", "20", "platform", "web", "order", "mtime", "type", "0", "tid", "0"), false)
}
func (s *Source) mediaTracks(o operation, medias []any, expand bool) ([]music.Track, error) {
	var out []music.Track
	seen := map[string]bool{}
	for _, row := range medias {
		m := obj(row)
		if !bvPattern.MatchString(str(m["bvid"])) {
			continue
		}
		t := videoTrack(m)
		parts := []music.Track{t}
		if expand && !t.Unavailable && number(m["page"]) != 1 {
			v, err := s.view(o, t.ID)
			if err == nil {
				if ps := tracksOf(v); len(ps) > 0 {
					parts = ps
				}
			} else if s.current(o) != nil {
				return nil, canceled()
			}
		}
		for _, p := range parts {
			if !seen[p.ID] {
				out = append(out, p)
				seen[p.ID] = true
			}
		}
	}
	return out, s.current(o)
}
func (s *Source) Playlist(id string) (*music.Playlist, error) {
	kind, num, ok := strings.Cut(id, ":")
	if !ok || (kind != "fav" && kind != "season") || !validNumber(num) {
		return nil, unavailable("Invalid Bilibili playlist ID")
	}
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	var info object
	var medias []any
	for pn := 1; pn <= 50; pn++ {
		var d object
		if kind == "fav" {
			d, err = s.folderPage(o, num, pn)
		} else {
			d, err = s.get(o, "/x/space/fav/season/list", values("season_id", num, "pn", strconv.Itoa(pn), "ps", "20"), false)
		}
		if err != nil {
			return nil, err
		}
		if pn == 1 {
			info = obj(d["info"])
		}
		list := rows(d["medias"])
		medias = append(medias, list...)
		more := flag(d["has_more"])
		if kind == "season" {
			more = int64(len(medias)) < number(info["media_count"])
		}
		if len(list) == 0 || !more {
			break
		}
	}
	tracks, err := s.mediaTracks(o, medias, true)
	if err != nil {
		return nil, err
	}
	mine := o.account != nil && str(obj(info["upper"])["mid"]) == o.account.ID
	p := folderPlaylist(info, mine)
	p.ID = id
	p.Description = clean(str(info["intro"]))
	p.Tracks = tracks
	p.TrackCount = len(tracks)
	if kind == "season" {
		p.Mine = false
		p.Saved = true
	}
	return &p, s.current(o)
}
func (s *Source) Liked(offset int) (*music.Page, error) {
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	o, err := s.begin(true)
	if err != nil {
		return nil, err
	}
	folders, err := s.folders(o)
	if err != nil {
		return nil, err
	}
	if len(folders) == 0 {
		return &music.Page{}, nil
	}
	// Bilibili returns the default folder first; attr's privacy bit is not a default marker.
	id := str(folders[0]["id"])
	key := "liked:" + id
	c := s.cursor(o, key, offset)
	page := &music.Page{}
	for tries := 0; tries < 50; tries++ {
		d, e := s.folderPage(o, id, c.next)
		if e != nil {
			return nil, e
		}
		c.next++
		tracks, e := s.mediaTracks(o, rows(d["medias"]), false)
		if e != nil {
			return nil, e
		}
		for _, t := range tracks {
			if !c.seen[t.ID] {
				page.Tracks = append(page.Tracks, t)
				c.seen[t.ID] = true
			}
		}
		page.More = flag(d["has_more"])
		if len(page.Tracks) > 0 || !page.More {
			break
		}
	}
	page.More = page.More && len(page.Tracks) > 0
	if err = s.keepCursor(o, key, offset+len(page.Tracks), c); err != nil {
		return nil, err
	}
	return page, nil
}
