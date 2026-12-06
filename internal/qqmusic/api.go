package qqmusic

import (
	"bytes"
	"encoding/json"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const responseLimit = 16 << 20

func hash33(s string) uint32 {
	n := uint32(5381)
	for _, c := range utf16.Encode([]rune(s)) {
		n = n*33 + uint32(c)
	}
	return n & 0x7fffffff
}
func (s *Source) get(o operation, address string, q url.Values) (object, error) {
	if err := s.current(o); err != nil {
		return nil, err
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return nil, failure(music.ErrSetup, "Invalid QQ Music service address")
	}
	if q == nil {
		q = url.Values{}
	}
	if q.Get("g_tk") == "" {
		q.Set("g_tk", strconv.FormatUint(uint64(hash33(o.cookies["qm_keyst"])), 10))
	}
	q.Set("format", "json")
	u.RawQuery = q.Encode()
	if s.endpoint != "" {
		base, e := url.Parse(s.endpoint)
		if e != nil {
			return nil, failure(music.ErrSetup, "Invalid QQ Music test endpoint")
		}
		u.Scheme = base.Scheme
		u.Host = base.Host
	}
	req, err := http.NewRequestWithContext(o.ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, failure(music.ErrSetup, "Invalid QQ Music request")
	}
	req.Header.Set("Referer", origin)
	req.Header.Set("User-Agent", userAgent)
	for k, v := range o.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	client := *s.client
	client.Timeout = 15 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return nil, failure(music.ErrUnavailable, "Could not connect to QQ Music")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, failure(music.ErrUnavailable, "QQ Music rejected the request")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, responseLimit+1))
	if err != nil || len(raw) > responseLimit {
		return nil, failure(music.ErrUnavailable, "Could not read the QQ Music response")
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] != '{' {
		if i := bytes.IndexByte(raw, '('); i > 0 && bytes.HasSuffix(raw, []byte(")")) {
			prefix := string(raw[:i])
			if validMID(prefix) {
				raw = raw[i+1 : len(raw)-1]
			}
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out object
	var extra any
	if dec.Decode(&out) != nil || out == nil || dec.Decode(&extra) != io.EOF {
		return nil, failure(music.ErrUnavailable, "QQ Music returned invalid data")
	}
	if err = s.current(o); err != nil {
		return nil, err
	}
	if number(out["code"]) != 0 {
		return nil, failure(music.ErrUnavailable, "QQ Music returned an error")
	}
	return out, nil
}
func (s *Source) module(o operation, key, module, method string, param object) (object, error) {
	data := object{"comm": object{"uin": uin(o.cookies), "ct": 24, "cv": 1859, "format": "json", "platform": "yqq.json"}, key: object{"module": module, "method": method, "param": param}}
	b, _ := json.Marshal(data)
	r, e := s.get(o, "https://u.y.qq.com/cgi-bin/musicu.fcg", url.Values{"data": {string(b)}})
	if e != nil {
		return nil, e
	}
	m := obj(r[key])
	if m == nil || number(m["code"]) != 0 || obj(m["data"]) == nil {
		return nil, failure(music.ErrUnavailable, "QQ Music could not provide this content")
	}
	return obj(m["data"]), nil
}
func obj(v any) object { m, _ := v.(map[string]any); return m }
func rows(v any) []any { a, _ := v.([]any); return a }
func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}
func number(v any) int64 {
	n, _ := strconv.ParseInt(str(v), 10, 64)
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	}
	return n
}
func first(v ...any) any {
	for _, x := range v {
		if x != nil && x != "" {
			return x
		}
	}
	return nil
}
func image(v any) string { return strings.Replace(str(v), "http://", "https://", 1) }
func numeric(s string) bool {
	if len(s) == 0 || len(s) > 20 || s[0] == '0' {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func validMID(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}
func checkID(s string, numericOnly bool) error {
	if numericOnly && numeric(s) || !numericOnly && validMID(s) {
		return nil
	}
	return failure(music.ErrUnavailable, "Invalid QQ Music resource ID")
}
func checkOffset(n int) error {
	if n < 0 || n > 1000000 {
		return failure(music.ErrUnavailable, "Invalid page offset")
	}
	return nil
}
func cover(mid string) string {
	if !validMID(mid) {
		return ""
	}
	return "https://y.gtimg.cn/music/photo_new/T002R500x500M000" + mid + ".jpg"
}
func artist(v any) music.Artist {
	a := obj(v)
	mid := str(first(a["mid"], a["singer_mid"]))
	name := str(a["name"])
	return music.Artist{ID: "ar:" + mid + ":" + name, Name: name}
}
func artists(v any) []music.Artist {
	var out []music.Artist
	for _, a := range rows(v) {
		out = append(out, artist(a))
	}
	return out
}
func albumOf(v any) music.Album {
	a := obj(v)
	mid := str(first(a["mid"], a["albummid"]))
	return music.Album{ID: mid, Name: str(first(a["name"], a["albumname"])), ImageURL: cover(mid), Artists: artists(first(a["singers"], a["singer"])), Released: str(first(a["publish_date"], a["pubTime"]))}
}
func (s *Source) tracks(o operation, list []any) []music.Track {
	var out []music.Track
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.gen != s.generation {
		return nil
	}
	for _, v := range list {
		a := obj(v)
		if x := obj(a["songinfo"]); x != nil {
			a = x
		}
		mid := str(first(a["songmid"], a["mid"]))
		if !validMID(mid) {
			continue
		}
		al := obj(a["album"])
		amid := str(first(a["albummid"], al["mid"]))
		media := str(first(a["media_mid"], obj(a["file"])["media_mid"]))
		if validMID(media) {
			if len(s.media) >= 4000 {
				s.media = map[string]string{}
			}
			s.media[mid] = media
		}
		out = append(out, music.Track{ID: mid, Source: ID, Name: str(first(a["songname"], a["name"])), Artists: artists(a["singer"]), Album: music.Album{ID: amid, Name: str(first(a["albumname"], al["name"])), ImageURL: cover(amid)}, Duration: number(a["interval"]) * 1000, URL: "https://y.qq.com/n/ryqq/songDetail/" + mid})
	}
	return out
}
func playlistOf(v any) music.Playlist {
	a := obj(v)
	return music.Playlist{ID: str(first(a["dissid"], a["diss_tid"])), Name: str(a["dissname"]), ImageURL: image(a["imgurl"]), Owner: str(first(a["nickname"], obj(a["creator"])["nick"])), TrackCount: int(number(first(a["song_count"], a["songnum"])))}
}
