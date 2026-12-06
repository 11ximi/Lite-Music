package soda

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func variant(rate int, kind, quality, address string) object {
	return object{"main_url": address, "video_meta": object{"codec_type": "aac", "vtype": kind, "quality": quality, "bitrate": rate, "size": json.Number("9007199254740993")}}
}
func playbackData(model object) object {
	raw, _ := json.Marshal(model)
	return object{"track": object{"id": 1, "duration": 200000}, "track_player": object{"video_model": string(raw)}}
}
func TestStreamVariants(t *testing.T) {
	// The requested quality selects the lowest or highest allowed AAC bitrate and reports the actual format.
	model := object{"video_duration": 200, "video_list": object{
		"low":                variant(128000, "aac", "medium", "https://a.douyinvod.com/low"),
		"high":               variant(256000, "m4a", "highest", "https://b.douyinvod.com/high"),
		"unsupported":        variant(400000, "mp3", "highest", "https://a.douyinvod.com/wrong"),
		"unsupportedQuality": variant(500000, "m4a", "lossless", "https://a.douyinvod.com/wrong"),
		"noQuality":          variant(600000, "m4a", "", "https://a.douyinvod.com/wrong"),
		"badHost":            variant(700000, "m4a", "highest", "https://attacker.test/wrong"),
	}}
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/luna/h5/seo_track" || r.URL.Query().Get("track_id") != "1" || r.URL.Query().Get("device_platform") != "web" || r.Header.Get("User-Agent") != webUA {
			t.Error("wrong detail request")
		}
		sendJSON(t, w, playbackData(model))
	})
	for _, quality := range []string{"standard", "high", "lossless", "unknown"} {
		stream, err := s.Stream("1", quality)
		if err != nil {
			t.Fatal(err)
		}
		expectedURL, expectedRate, expectedType, expectedQuality := "https://a.douyinvod.com/low", 128000, "aac", "standard"
		if quality == "high" || quality == "lossless" {
			expectedURL, expectedRate, expectedType, expectedQuality = "https://b.douyinvod.com/high", 256000, "m4a", "high"
		}
		if stream.URL != expectedURL || stream.BitRate != expectedRate || stream.Type != expectedType || stream.Quality != expectedQuality || stream.Size != 9007199254740993 || !reflect.DeepEqual(stream.Headers, map[string]string{"User-Agent": webUA}) {
			t.Fatal("incorrect stream selection or metadata")
		}
	}
}
func TestStreamRestrictions(t *testing.T) {
	// Preview clips and encrypted selected variants fail instead of silently falling back to another authorization.
	for _, mode := range []string{"preview", "cenc", "unknownEncryption", "modelEncryption", "invalidModel", "badCodec", "noVariants", "mismatchedTrack"} {
		t.Run(mode, func(t *testing.T) {
			selected := variant(256000, "m4a", "highest", "https://a.douyinvod.com/high")
			model := object{"video_duration": 200, "video_list": object{"selected": selected, "low": variant(128000, "aac", "medium", "https://a.douyinvod.com/low")}}
			switch mode {
			case "preview":
				model["video_duration"] = 60
			case "cenc":
				selected["encrypt_info"] = object{"encrypt": true, "encryption_method": "cenc-aes-ctr", "spade_a": "not-decoded"}
			case "unknownEncryption":
				selected["encrypt_info"] = object{"encrypt": 1}
			case "modelEncryption":
				model["encrypt_info"] = object{"encrypt": true}
			case "badCodec":
				obj(selected["video_meta"])["codec_type"] = "opus"
				delete(obj(model["video_list"]), "low")
			case "noVariants":
				delete(model, "video_list")
			}
			data := playbackData(model)
			if mode == "invalidModel" {
				obj(data["track_player"])["video_model"] = "{"
			}
			if mode == "mismatchedTrack" {
				obj(data["track"])["id"] = 2
			}
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) { sendJSON(t, w, data) })
			stream, err := s.Stream("1", "lossless")
			if !errors.Is(err, music.ErrUnavailable) || stream != nil || music.Reason(err) == "" {
				t.Fatal("restricted audio accepted", err)
			}
		})
	}
}
func TestStreamURLValidation(t *testing.T) {
	// Only HTTPS URLs on genuine douyinvod subdomains can leave the source as streams.
	for _, address := range []string{
		"", "http://a.douyinvod.com/a", "file:///etc/passwd", "https:///a", "https://douyinvod.com/a",
		"https://a.douyinvod.com.evil.test/a", "https://evildouyinvod.com/a", "https://user:secret@a.douyinvod.com/a",
		"https://a.douyinvod.com:443/a", "https://a.douyinvod.com/a\\b", "https://a.douyinvod.com/a b",
		"https://a.douyinvod.com/a\n", "https://a.douyinvod.com/a#part", "https://-a.douyinvod.com/a", "//a.douyinvod.com/a",
	} {
		// Test names and failure messages intentionally omit the media address.
		t.Run("rejected", func(t *testing.T) {
			model := object{"video_duration": 200, "video_list": object{"only": variant(128000, "aac", "medium", address)}}
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) { sendJSON(t, w, playbackData(model)) })
			if stream, err := s.Stream("1", "standard"); stream != nil || !errors.Is(err, music.ErrUnavailable) {
				t.Fatal("unsafe URL accepted")
			}
		})
	}
	if !validMediaURL("https://A.B.douyinvod.com/audio?token=service-value") {
		t.Fatal("valid service URL rejected")
	}
}
func TestLyricsYRCAndLRC(t *testing.T) {
	// YRC offsets become absolute word times and plain LRC remains available as a fallback.
	content := "[1000,2000]<0,500,0>Hello <500,1500,0>world\r\n[4000,1000]Final"
	translation := "[00:01.000]Translated\n[00:04]End"
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		sendJSON(t, w, object{"lyric": object{"content": content, "translation": translation}})
	})
	lyrics, err := s.Lyrics("1")
	if err != nil {
		t.Fatal(err)
	}
	expected := []music.LyricLine{
		{Start: 1000, End: 3000, Text: "Hello world", Translation: "Translated", Words: []music.LyricWord{{Start: 1000, End: 1500, Text: "Hello "}, {Start: 1500, End: 3000, Text: "world"}}},
		{Start: 4000, End: 5000, Text: "Final", Translation: "End"},
	}
	if !reflect.DeepEqual(lyrics.Lines, expected) {
		t.Fatalf("incorrect word timings: %+v", lyrics.Lines)
	}
	content = "[00:01.00]Plain LRC"
	lyrics, err = s.Lyrics("1")
	if err != nil || len(lyrics.Lines) != 0 || lyrics.LRC != content || lyrics.Translation != translation {
		t.Fatal("LRC fallback failed", err)
	}
}
func TestLyricsMalformedTimings(t *testing.T) {
	// Malformed and overflowing remote timestamps cannot wrap into negative lyric times.
	result := parseLyrics("[999999999999999999999,1]bad\n[1000,2000]<999999999999999999999,10,0>bad\n[2000,1000]<0,500,0>valid", "[99999999999999999:59]bad")
	if len(result.Lines) != 2 || len(result.Lines[0].Words) != 0 || result.Lines[1].Words[0].Start != 2000 {
		t.Fatal("invalid timestamp handling")
	}
}
