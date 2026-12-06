package kugou

import (
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func signKey(hash, mid, uid string) string {
	return md5hex(hash + "57ae12eb6890223e355ccfcb74edf70d1005" + mid + uid)
}
func secureURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Opaque == ""
}
func mediaURL(v any) string {
	if a := rows(v); a != nil {
		for _, v := range a {
			if secureURL(str(v)) {
				return str(v)
			}
		}
		return ""
	}
	if secureURL(str(v)) {
		return str(v)
	}
	return ""
}

// Deny explicit preview markers and shortened audio even when a full URL is present.
func preview(d object, duration int64) bool {
	for _, k := range []string{"is_free_part", "isFreePart", "IsFreePart", "is_trial", "isTrial", "is_try", "isTry", "try_play", "is_preview"} {
		if d[k] == true || number(d[k]) > 0 || str(d[k]) == "true" {
			return true
		}
	}
	for _, k := range []string{"trans_param", "privilege", "pay_info"} {
		if nested := obj(d[k]); nested != nil && preview(nested, 0) {
			return true
		}
	}
	if number(d["fail_process"]) == 4 {
		return true
	}
	for _, k := range []string{"free_part", "freePart", "try_info", "trial_info"} {
		if v := d[k]; v != nil {
			if m := obj(v); len(m) > 0 {
				return true
			}
			if number(v) > 0 || str(v) != "" && str(v) != "0" {
				return true
			}
		}
	}
	for _, k := range []string{"timelength", "timeLength", "duration", "timeLengthMs"} {
		n := number(d[k])
		if n <= 0 || duration <= 0 {
			continue
		}
		if (k == "duration" || k == "timeLength") && n < 10000 {
			n *= 1000
		}
		if n+2000 < duration {
			return true
		}
	}
	return false
}
func (s *Source) Stream(id, quality string) (*music.Stream, error) {
	parts, e := decodeID(id)
	if e != nil {
		return nil, e
	}
	if quality == "" {
		quality = "standard"
	}
	if quality != "standard" && quality != "high" && quality != "lossless" {
		return nil, music.ErrUnsupported
	}
	gen := s.generationNow()
	s.mu.Lock()
	st := s.state
	s.mu.Unlock()
	h := parts[0]
	actual := "standard"
	q := "128"
	ext := "mp3"
	if quality == "lossless" && parts[2] != "" {
		h = parts[2]
		actual = "lossless"
		q = "flac"
		ext = "flac"
	} else if quality != "standard" && parts[1] != "" {
		h = parts[1]
		actual = "high"
		q = "320"
	}
	h = strings.ToLower(h)
	dur, _ := strconv.ParseInt(parts[5], 10, 64)
	unavailable := func() error {
		if st.Session == nil {
			return music.Fail(music.ErrSignIn, i18n.T("Sign in to your KuGou account to play this song"))
		}
		return music.Fail(music.ErrUnavailable, i18n.T("This song is not available with your KuGou account"))
	}
	var d object
	if st.Session != nil {
		p := object{"album_id": first(parts[3], "0"), "area_code": 1, "hash": h, "ssa_flag": "is_fromtrack", "version": 11430, "page_id": 151369488, "quality": q, "album_audio_id": first(parts[4], "0"), "behavior": "play", "pid": 2, "cmd": 26, "pidversion": 3001, "ppage_id": "463467626,350369493,788954147", "cdnBackup": 1, "module": "", "clientver": 11430, "key": signKey(h, st.MID, st.Session.Account.ID), "IsFreePart": 0}
		r, err := s.api(gen, "/v5/url", "trackercdn.kugou.com", p, nil)
		if err != nil {
			return nil, err
		}
		d = obj(r["data"])
		if a := rows(r["data"]); len(a) > 0 {
			d = obj(a[0])
		}
		if preview(r, dur) || preview(d, dur) {
			return nil, unavailable()
		}
	} else {
		// The guest endpoint only supplies standard quality; do not claim a higher one.
		actual = "standard"
		ext = "mp3"
		r, err := s.request(nil, gen, s.songEndpoint, "/app/i/getSongInfo.php", "", object{"cmd": "playInfo", "hash": parts[0]}, nil, false, true)
		if err != nil {
			return nil, err
		}
		d = r
		if preview(d, dur) {
			return nil, unavailable()
		}
	}
	raw := mediaURL(d["url"])
	if raw == "" {
		raw = mediaURL(d["backupUrl"])
	}
	if raw == "" {
		return nil, unavailable()
	}
	if str(first(d["ext"], d["extName"])) == "flac" {
		ext = "flac"
	}
	if gen != s.generationNow() {
		return nil, music.ErrSignIn
	}
	return &music.Stream{URL: raw, Type: ext, Quality: actual, BitRate: int(number(first(d["bitrate"], d["bitRate"]))), Size: number(first(d["size"], d["fileSize"]))}, nil
}
func parseLRC(content string) (string, error) {
	raw, e := base64.StdEncoding.DecodeString(strings.TrimSpace(content))
	if e != nil {
		raw, e = base64.RawStdEncoding.DecodeString(strings.TrimSpace(content))
	}
	if e != nil || !utf8.Valid(raw) {
		return "", music.Fail(music.ErrUnavailable, i18n.T("KuGou returned invalid lyrics"))
	}
	s := strings.TrimPrefix(string(raw), "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return s, nil
}
func (s *Source) Lyrics(id string) (*music.Lyrics, error) {
	p, e := decodeID(id)
	if e != nil {
		return nil, e
	}
	gen := s.generationNow()
	r, e := s.request(nil, gen, s.lyricSearchEndpoint, "/search", "", object{"ver": 1, "man": "yes", "client": "mobi", "keyword": "", "duration": "", "hash": strings.ToUpper(p[0])}, nil, false, true)
	if e != nil {
		return nil, e
	}
	candidates := rows(r["candidates"])
	if len(candidates) == 0 {
		return &music.Lyrics{}, nil
	}
	c := obj(candidates[0])
	if !numericID(str(c["id"])) || str(c["accesskey"]) == "" {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("KuGou returned invalid lyric details"))
	}
	r, e = s.request(nil, gen, s.lyricEndpoint, "/download", "", object{"ver": 1, "client": "mobi", "id": c["id"], "accesskey": c["accesskey"], "fmt": "lrc", "charset": "utf8", "cmd": 123}, nil, false, true)
	if e != nil {
		return nil, e
	}
	lrc, e := parseLRC(str(r["content"]))
	if e != nil {
		return nil, e
	}
	if gen != s.generationNow() {
		return nil, music.ErrSignIn
	}
	return &music.Lyrics{LRC: lrc}, nil
}
