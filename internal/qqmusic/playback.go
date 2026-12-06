package qqmusic

import (
	"encoding/base64"
	"errors"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"net/url"
	"strings"
)

func decodeLyric(v any) string {
	b, e := base64.StdEncoding.DecodeString(str(v))
	if e != nil {
		return ""
	}
	return string(b)
}
func (s *Source) Lyrics(id string) (*music.Lyrics, error) {
	if e := checkID(id, false); e != nil {
		return nil, e
	}
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	d, e := s.module(o, "req", "music.musichallSong.PlayLyricInfo", "GetPlayLyricInfo", object{"songMID": id, "songID": 0})
	l := &music.Lyrics{}
	if e == nil {
		l.LRC = decodeLyric(d["lyric"])
		l.Translation = decodeLyric(d["trans"])
	}
	if l.LRC == "" {
		if e = s.current(o); e != nil {
			return nil, e
		}
		r, e := s.get(o, "https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg", url.Values{"songmid": {id}, "g_tk": {"5381"}, "nob": {"1"}})
		if e != nil {
			return nil, e
		}
		l.LRC = decodeLyric(r["lyric"])
		l.Translation = decodeLyric(r["trans"])
	}
	if l.LRC == "" {
		return nil, failure(music.ErrUnavailable, "No lyrics")
	}
	return l, s.current(o)
}
func secureURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && !strings.ContainsAny(raw, "\r\n\\")
}

// Trials can be advertised in metadata or in the returned CDN path/query.
func trial(m object, purl string) bool {
	for _, k := range []string{"is_trial", "isTrial", "trial", "is_preview", "preview", "isTry", "tryplay"} {
		if v := m[k]; v == true || number(v) > 0 || str(v) == "true" {
			return true
		}
	}
	for _, k := range []string{"trial_begin", "trial_end", "try_begin", "try_end", "trybegin", "tryend", "free_trial_info"} {
		if v := m[k]; v != nil && v != "" && v != false && str(v) != "0" {
			return true
		}
	}
	lower := strings.ToLower(purl)
	if strings.Contains(lower, "trial") || strings.Contains(lower, "preview") || strings.Contains(lower, "/c400") || strings.HasPrefix(lower, "c400") {
		return true
	}
	u, e := url.Parse(purl)
	if e != nil {
		return true
	}
	q := u.Query()
	for _, k := range []string{"end", "endtime", "end_time", "time", "duration", "clip", "try"} {
		if v := q.Get(k); v != "" && v != "0" {
			return true
		}
	}
	return false
}

type streamQuality struct {
	prefix  string
	quality string
	bitrate int
}

// 搜索结果可能缺少文件的 media mid，播放前从曲目信息接口补全。
func (s *Source) mediaMid(o operation, id string) string {
	d, e := s.module(o, "req", "music.trackInfo.UniformRuleCtrl", "CgiGetTrackInfo", object{"mids": []string{id}, "types": []int{0}})
	if e != nil {
		return ""
	}
	for _, v := range rows(d["tracks"]) {
		mid := str(obj(obj(v)["file"])["media_mid"])
		if validMID(mid) {
			return mid
		}
	}
	return ""
}

func (s *Source) streamAttempt(o operation, id, media, prefix string) (string, bool, error) {
	d, e := s.module(o, "req_0", "vkey.GetVkeyServer", "CgiGetVkey", object{"guid": o.guid, "songmid": []string{id}, "filename": []string{prefix + media + ".mp3"}, "songtype": []int{0}, "uin": uin(o.cookies), "loginflag": 1, "platform": "20"})
	if e != nil {
		return "", false, e
	}
	list := rows(d["midurlinfo"])
	if len(list) == 0 {
		return "", false, failure(music.ErrUnavailable, "QQ Music did not provide playable audio")
	}
	m := obj(list[0])
	purl := str(m["purl"])
	if trial(m, purl) || trial(d, "") {
		return "", true, failure(music.ErrUnavailable, "QQ Music only provided a preview. Full playback requires the appropriate account, copyright and regional permissions")
	}
	if purl == "" {
		return "", false, failure(music.ErrUnavailable, "This track is unavailable with your QQ Music account or in your region")
	}
	// A returned file with another quality prefix may be a substituted preview.
	path, _ := url.Parse(purl)
	if path != nil {
		file := path.Path
		file = file[strings.LastIndex(file, "/")+1:]
		if !strings.HasPrefix(file, prefix) {
			return "", false, failure(music.ErrUnavailable, "QQ Music did not provide the requested full audio file")
		}
	}
	address := ""
	if strings.HasPrefix(purl, "https://") {
		address = purl
	} else {
		rel, e := url.Parse(purl)
		if e != nil || rel.IsAbs() || rel.Host != "" || strings.HasPrefix(purl, "//") {
			return "", false, failure(music.ErrUnavailable, "QQ Music returned an unsafe audio address")
		}
		for _, v := range rows(d["sip"]) {
			base := str(v)
			if !secureURL(base) {
				continue
			}
			u, _ := url.Parse(base)
			candidate := u.ResolveReference(rel).String()
			if secureURL(candidate) {
				address = candidate
				break
			}
		}
	}
	if !secureURL(address) {
		return "", false, failure(music.ErrUnavailable, "QQ Music returned an unsafe audio address")
	}
	return address, false, nil
}

func (s *Source) Stream(id, quality string) (*music.Stream, error) {
	if e := checkID(id, false); e != nil {
		return nil, e
	}
	standard := streamQuality{prefix: "RS02", quality: "standard", bitrate: 128000}
	high := streamQuality{prefix: "RS03", quality: "high", bitrate: 320000}
	lossless := streamQuality{prefix: "RS01", quality: "lossless", bitrate: 0}
	var chain []streamQuality
	switch quality {
	case "", "standard":
		chain = []streamQuality{standard}
	case "high":
		chain = []streamQuality{high, standard}
	case "lossless":
		chain = []streamQuality{lossless, standard}
	default:
		return nil, music.ErrUnsupported
	}
	o, e := s.begin(false)
	if e != nil {
		return nil, e
	}
	s.mu.Lock()
	media := s.media[id]
	s.mu.Unlock()
	if media == "" {
		media = s.mediaMid(o, id)
		if media != "" {
			s.mu.Lock()
			if o.gen != s.generation {
				s.mu.Unlock()
				return nil, s.current(o)
			}
			if len(s.media) >= 4000 {
				s.media = map[string]string{}
			}
			s.media[id] = media
			s.mu.Unlock()
		}
	}
	if media == "" {
		media = id
	}
	var last error
	trialSeen := false
	address := ""
	actual := standard
	for _, attempt := range chain {
		var isTrial bool
		address, isTrial, e = s.streamAttempt(o, id, media, attempt.prefix)
		if e == nil {
			actual = attempt
			break
		}
		if !errors.Is(e, music.ErrUnavailable) {
			return nil, e
		}
		last = e
		trialSeen = trialSeen || isTrial
	}
	if address == "" {
		if trialSeen {
			return nil, failure(music.ErrUnavailable, "QQ Music only provided a preview. Full playback requires the appropriate account, copyright and regional permissions")
		}
		if last != nil {
			return nil, last
		}
		return nil, failure(music.ErrUnavailable, "QQ Music did not provide playable audio")
	}
	// Persist the per-install GUID before returning a stream bound to it.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != o.gen || o.ctx.Err() != nil {
		return nil, failure(music.ErrSignIn, "This QQ Music request was canceled")
	}
	if e = s.saveLocked(s.state); e != nil {
		return nil, e
	}
	return &music.Stream{URL: address, Type: "mp3", Quality: actual.quality, BitRate: actual.bitrate}, nil
}
