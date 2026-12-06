package soda

import (
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func validMediaURL(raw string) bool {
	if strings.ContainsAny(raw, "\\ \t\r\n") {
		return false
	}
	for _, c := range raw {
		if c < 0x21 || c == 0x7f {
			return false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Port() != "" || u.Fragment != "" || !strings.HasPrefix(u.Path, "/") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if !strings.HasSuffix(host, ".douyinvod.com") {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
func encrypted(row object) bool {
	// Reject encryption metadata rather than attempting to interpret content keys.
	if info := row["encrypt_info"]; info != nil {
		if m := obj(info); m == nil || len(m) > 0 {
			return true
		}
	}
	return false
}
func (s *Source) Stream(id, quality string) (*music.Stream, error) {
	data, err := s.detail(s.operation(), id)
	if err != nil {
		return nil, err
	}
	model, err := decode([]byte(str(obj(data["track_player"])["video_model"])))
	if err != nil {
		return nil, unavailable(i18n.T("Soda Music returned invalid playback information"))
	}
	track := obj(first(data["track"], obj(data["seo_track"])["track"]))
	full, duration := decimal(first(track["duration"], track["duration_ms"])), decimal(model["video_duration"])
	if full > 0 && (duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0)) {
		return nil, unavailable(i18n.T("Soda Music returned an invalid audio duration"))
	}
	if full > 0 && duration*1000+2000 < full {
		return nil, unavailable(i18n.T("Only a preview is available for this track"))
	}
	var variants []object
	for _, value := range obj(model["video_list"]) {
		row := obj(value)
		meta := obj(row["video_meta"])
		kind, q := str(meta["vtype"]), str(meta["quality"])
		if str(meta["codec_type"]) != "aac" || (kind != "aac" && kind != "m4a") || (q != "medium" && q != "higher" && q != "highest") || !validMediaURL(str(row["main_url"])) {
			continue
		}
		variants = append(variants, row)
	}
	if len(variants) == 0 {
		return nil, unavailable(i18n.T("No public AAC audio is available for this track"))
	}
	sort.Slice(variants, func(i, j int) bool {
		a, b := number(obj(variants[i]["video_meta"])["bitrate"]), number(obj(variants[j]["video_meta"])["bitrate"])
		if a == b {
			return str(variants[i]["main_url"]) < str(variants[j]["main_url"])
		}
		return a < b
	})
	selected := variants[0]
	actual := "standard"
	if quality == "high" || quality == "lossless" {
		selected = variants[len(variants)-1]
	}
	meta := obj(selected["video_meta"])
	if encrypted(selected) || encrypted(model) || encrypted(obj(data["track_player"])) {
		return nil, unavailable(i18n.T("Encrypted audio is not supported by this source"))
	}
	if str(meta["quality"]) != "medium" {
		actual = "high"
	}
	return &music.Stream{URL: str(selected["main_url"]), Type: str(meta["vtype"]), Quality: actual, BitRate: int(number(meta["bitrate"])), Size: number(meta["size"]), Headers: map[string]string{"User-Agent": webUA}}, nil
}

var yrcHeader = regexp.MustCompile(`^\[(\d+),(\d+)\](.*)$`)
var yrcWord = regexp.MustCompile(`<(\d+),(\d+),\d+>([^<]*)`)
var lrcLine = regexp.MustCompile(`\[(\d+):(\d{1,2})(?:\.(\d{1,3}))?\]`)

// lyricTime bounds additions even when the remote document contains huge numbers.
func lyricTime(text string) (int64, bool) {
	n, err := strconv.ParseInt(text, 10, 64)
	return n, err == nil && n >= 0 && n <= math.MaxInt64/4
}
func parseLyrics(content, translation string) *music.Lyrics {
	result := &music.Lyrics{LRC: content, Translation: translation}
	translated := map[int64]string{}
	for _, raw := range strings.Split(translation, "\n") {
		matches := lrcLine.FindAllStringSubmatchIndex(raw, -1)
		if len(matches) == 0 {
			continue
		}
		text := strings.TrimSpace(raw[matches[len(matches)-1][1]:])
		for _, m := range matches {
			min, ok := lyricTime(raw[m[2]:m[3]])
			if !ok {
				continue
			}
			sec, _ := strconv.ParseInt(raw[m[4]:m[5]], 10, 64)
			if sec >= 60 || min > (math.MaxInt64-59999)/60000 {
				continue
			}
			fraction := int64(0)
			if m[6] >= 0 {
				fraction, _ = strconv.ParseInt((raw[m[6]:m[7]] + "000")[:3], 10, 64)
			}
			translated[min*60000+sec*1000+fraction] = text
		}
	}
	for _, raw := range strings.Split(content, "\n") {
		h := yrcHeader.FindStringSubmatch(strings.TrimSpace(raw))
		if h == nil {
			continue
		}
		start, ok := lyricTime(h[1])
		if !ok {
			continue
		}
		duration, ok := lyricTime(h[2])
		if !ok {
			continue
		}
		line := music.LyricLine{Start: start, End: start + duration, Text: h[3], Translation: translated[start]}
		for _, w := range yrcWord.FindAllStringSubmatch(h[3], -1) {
			offset, ok := lyricTime(w[1])
			if !ok {
				continue
			}
			length, ok := lyricTime(w[2])
			if !ok {
				continue
			}
			line.Words = append(line.Words, music.LyricWord{Start: start + offset, End: start + offset + length, Text: w[3]})
		}
		if len(line.Words) > 0 {
			var text strings.Builder
			for _, word := range line.Words {
				text.WriteString(word.Text)
			}
			line.Text = text.String()
		}
		result.Lines = append(result.Lines, line)
	}
	return result
}
func (s *Source) Lyrics(id string) (*music.Lyrics, error) {
	data, err := s.detail(s.operation(), id)
	if err != nil {
		return nil, err
	}
	lyric := obj(data["lyric"])
	translation := str(first(lyric["translation"], lyric["translated_content"], obj(data["translation"])["content"]))
	return parseLyrics(str(lyric["content"]), translation), nil
}
