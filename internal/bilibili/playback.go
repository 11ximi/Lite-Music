package bilibili

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func validMediaURL(address string) bool {
	u, e := url.Parse(address)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Opaque == "" && u.Fragment == ""
}
func audioURL(a object) string {
	for _, k := range []string{"baseUrl", "base_url"} {
		v := str(a[k])
		if validMediaURL(v) {
			return v
		}
	}
	for _, k := range []string{"backupUrl", "backup_url"} {
		for _, v := range rows(a[k]) {
			if validMediaURL(str(v)) {
				return str(v)
			}
		}
	}
	return ""
}
func (s *Source) Stream(id, quality string) (*music.Stream, error) {
	if _, _, err := splitID(id); err != nil {
		return nil, err
	}
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	if err = s.visitor(o); err != nil {
		return nil, err
	}
	v, cid, err := s.locate(o, id)
	if err != nil {
		return nil, err
	}
	d, err := s.get(o, "/x/player/wbi/playurl", values("bvid", str(v["bvid"]), "cid", cid, "fnval", "16", "fourk", "0", "fnver", "0"), true)
	if err != nil {
		return nil, err
	}
	// Do not accept preview streams or restrictions even if an audio entry exists.
	if number(d["is_preview"]) != 0 || flag(d["is_preview"]) || number(d["is_pay"]) != 0 || flag(d["is_pay"]) {
		return nil, unavailable("This video requires access that is not available to this account")
	}
	var lc []object
	hasHE := false
	for _, row := range rows(obj(d["dash"])["audio"]) {
		a := obj(row)
		codec := strings.ToLower(str(a["codecs"]))
		if strings.Contains(codec, "mp4a.40.5") {
			hasHE = true
			continue
		}
		if codec == "mp4a.40.2" && audioURL(a) != "" {
			lc = append(lc, a)
		}
	}
	if len(lc) == 0 {
		if hasHE {
			return nil, unavailable("This video only provides HE-AAC audio, which the built-in player cannot decode")
		}
		return nil, unavailable("Bilibili has no supported AAC audio for this video")
	}
	sort.SliceStable(lc, func(i, j int) bool { return number(lc[i]["bandwidth"]) > number(lc[j]["bandwidth"]) })
	pick := lc[0]
	tier := "high"
	if quality == "standard" {
		tier = "standard"
		pick = lc[len(lc)-1]
		for _, a := range lc {
			if number(a["bandwidth"]) <= 140000 {
				pick = a
				break
			}
		}
	}
	if err = s.current(o); err != nil {
		return nil, err
	}
	return &music.Stream{URL: audioURL(pick), Type: "m4a", Quality: tier, BitRate: int(number(pick["bandwidth"])), Headers: map[string]string{"User-Agent": userAgent, "Referer": origin}}, nil
}
func (s *Source) Comments(id string, offset int) (*music.CommentPage, error) {
	if err := checkOffset(offset); err != nil {
		return nil, err
	}
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	v, _, err := s.locate(o, id)
	if err != nil {
		return nil, err
	}
	key := "comments:" + str(v["bvid"])
	c := s.cursor(o, key, offset)
	page := &music.CommentPage{}
	d, err := s.get(o, "/x/v2/reply", values("type", "1", "oid", str(v["aid"]), "pn", strconv.Itoa(c.next), "ps", "20", "sort", "1"), false)
	if err != nil {
		return nil, err
	}
	page.Total = int(number(obj(d["page"])["count"]))
	for _, row := range rows(d["replies"]) {
		r := obj(row)
		id := str(r["rpid_str"])
		if id == "" {
			id = str(r["rpid"])
		}
		if !validNumber(id) || c.seen[id] {
			continue
		}
		c.seen[id] = true
		m := obj(r["member"])
		page.Comments = append(page.Comments, music.Comment{ID: id, Author: clean(str(m["uname"])), AvatarURL: image(m["avatar"]), Text: str(obj(r["content"])["message"]), Time: number(r["ctime"]) * 1000, Likes: int(number(r["like"])), Liked: number(r["action"]) == 1})
	}
	page.More = o.account != nil && len(page.Comments) > 0 && c.next*pageSize < page.Total
	c.next++
	if err = s.keepCursor(o, key, offset+len(page.Comments), c); err != nil {
		return nil, err
	}
	return page, nil
}
func (s *Source) LikeComment(trackID, commentID string, on bool) error {
	if !validNumber(commentID) {
		return unavailable("Invalid Bilibili comment ID")
	}
	o, err := s.begin(true)
	if err != nil {
		return err
	}
	v, _, err := s.locate(o, trackID)
	if err != nil {
		return err
	}
	action := "0"
	if on {
		action = "1"
	}
	_, _, err = s.request(o, s.endpoint, "/x/v2/reply/action", values("type", "1", "oid", str(v["aid"]), "rpid", commentID, "action", action, "csrf", o.cookies["bili_jct"]), true, false)
	if err != nil {
		return err
	}
	return s.current(o)
}
