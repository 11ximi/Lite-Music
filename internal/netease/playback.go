package netease

import (
	"encoding/json"
	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var yrcLine = regexp.MustCompile(`^\[(\d+),(\d+)\](.*)$`)
var yrcWord = regexp.MustCompile(`\((\d+),(\d+),[^)]*\)`)
var lrcTime = regexp.MustCompile(`\[(\d+):(\d+)(?:\.(\d+))?\]`)

func digits(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
func parseYRC(text string) []music.LyricLine {
	out := []music.LyricLine{}
	for _, row := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		m := yrcLine.FindStringSubmatch(row)
		if m == nil {
			continue
		}
		line := music.LyricLine{Start: digits(m[1]), End: digits(m[1]) + digits(m[2])}
		markers := yrcWord.FindAllStringSubmatchIndex(m[3], -1)
		for i, marker := range markers {
			end := len(m[3])
			if i+1 < len(markers) {
				end = markers[i+1][0]
			}
			start := digits(m[3][marker[2]:marker[3]])
			length := digits(m[3][marker[4]:marker[5]])
			text := m[3][marker[1]:end]
			line.Words = append(line.Words, music.LyricWord{Start: start, End: start + length, Text: text})
			line.Text += text
		}
		if len(line.Words) > 0 {
			out = append(out, line)
		}
	}
	return out
}
func translatedLines(text string) []music.LyricLine {
	out := []music.LyricLine{}
	for _, row := range strings.Split(text, "\n") {
		words := strings.TrimSpace(lrcTime.ReplaceAllString(row, ""))
		for _, m := range lrcTime.FindAllStringSubmatch(row, -1) {
			fraction := (m[3] + "000")[:3]
			out = append(out, music.LyricLine{Start: digits(m[1])*60000 + digits(m[2])*1000 + digits(fraction), Text: words})
		}
	}
	return out
}
func (s *Source) Lyrics(id string) (*music.Lyrics, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	b, err := s.api("/api/song/lyric/v1", object{"id": id, "cp": false, "lv": 0, "tv": 0, "rv": 0, "kv": 0, "yv": 0, "ytv": 0, "yrv": 0}, requestOptions{})
	if err != nil {
		return nil, err
	}
	translation := str(obj(b["ytlyric"])["lyric"])
	if translation == "" {
		translation = str(obj(b["tlyric"])["lyric"])
	}
	out := &music.Lyrics{LRC: str(obj(b["lrc"])["lyric"]), Translation: translation, Lines: parseYRC(str(obj(b["yrc"])["lyric"]))}
	translated := translatedLines(translation)
	for i := range out.Lines {
		best := int64(501)
		for _, t := range translated {
			d := t.Start - out.Lines[i].Start
			if d < 0 {
				d = -d
			}
			if d < best {
				best = d
				out.Lines[i].Translation = t.Text
			}
		}
	}
	return out, nil
}
func finite(v any) float64 {
	var n float64
	switch x := v.(type) {
	case json.Number:
		n, _ = x.Float64()
	case string:
		n, _ = strconv.ParseFloat(x, 64)
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	return n
}
func (s *Source) Stream(id, quality string) (*music.Stream, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	level := map[string]string{"standard": "standard", "high": "exhigh", "lossless": "lossless"}[quality]
	if level == "" {
		level = "standard"
	}
	b, err := s.api("/api/song/enhance/player/url/v1", object{"ids": jsonText([]string{id}), "level": level, "encodeType": "flac"}, requestOptions{})
	if err != nil {
		return nil, err
	}
	var item object
	for _, v := range rows(b["data"]) {
		if str(obj(v)["id"]) == id {
			item = obj(v)
			break
		}
	}
	if item == nil || str(item["url"]) == "" || number(item["code"]) != 200 {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("This song is unavailable. Check your account, subscription, purchase and region permissions"))
	}
	if item["freeTrialInfo"] != nil || number(obj(item["freeTrialPrivilege"])["listenType"]) == 1 {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("Your account can only preview this song. Check playback permissions in NetEase"))
	}
	typ := strings.ToLower(str(item["type"]))
	if typ != "mp3" && typ != "flac" && typ != "ogg" {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("NetEase returned an unsupported audio format"))
	}
	u, err := url.Parse(str(item["url"]))
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("NetEase returned an invalid audio address"))
	}
	actual := str(item["level"])
	switch actual {
	case "exhigh":
		actual = "high"
	case "standard", "high", "lossless":
	case "":
		actual = quality
		if actual != "high" && actual != "lossless" {
			actual = "standard"
		}
	}
	return &music.Stream{URL: u.String(), Type: typ, Quality: actual, BitRate: int(number(item["br"])), Size: number(item["size"]), Gain: finite(item["gain"]), Peak: finite(item["peak"]), Headers: map[string]string{"User-Agent": userAgent, "Referer": origin + "/"}}, nil
}
