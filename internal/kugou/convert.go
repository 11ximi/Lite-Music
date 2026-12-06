package kugou

import (
	"encoding/hex"
	"strconv"
	"strings"
	"unicode"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func image(v any) string {
	return strings.ReplaceAll(strings.Replace(str(v), "http://", "https://", 1), "{size}", "480")
}
func encodeID(h, hq, flac, album, audio string, duration int64) string {
	return strings.Join([]string{strings.ToLower(h), strings.ToLower(hq), strings.ToLower(flac), album, audio, strconv.FormatInt(duration, 10)}, "|")
}
func decodeID(id string) ([]string, error) {
	p := strings.Split(id, "|")
	if len(p) != 6 {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou track ID"))
	}
	for i := 0; i < 3; i++ {
		if p[i] == "" && i > 0 {
			continue
		}
		b, e := hex.DecodeString(p[i])
		if e != nil || len(b) != 16 {
			return nil, music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou track hash"))
		}
	}
	for _, v := range p[3:5] {
		if v != "" && v != "0" && !numericID(v) {
			return nil, music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou track ID"))
		}
	}
	n, e := strconv.ParseInt(p[5], 10, 64)
	if e != nil || n < 0 || n > 7*24*60*60*1000 {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou track duration"))
	}
	return p, nil
}
func artists(names any, ids any) []music.Artist {
	out := []music.Artist{}
	ii := rows(ids)
	for i, name := range strings.FieldsFunc(str(names), func(r rune) bool { return r == '/' || r == ',' || r == '、' || r == '，' }) {
		name = strings.TrimFunc(name, unicode.IsSpace)
		if name == "" {
			continue
		}
		id := name
		if i < len(ii) {
			id = str(ii[i])
		}
		out = append(out, music.Artist{ID: id, Name: name})
	}
	return out
}
func authors(v any) []music.Artist {
	out := []music.Artist{}
	for _, v := range rows(v) {
		a := obj(v)
		out = append(out, music.Artist{ID: str(first(a["author_id"], a["id"], a["name"])), Name: str(first(a["author_name"], a["name"]))})
	}
	return out
}
func searchTrack(v any) music.Track {
	a := obj(v)
	dur := number(a["Duration"]) * 1000
	h := str(a["FileHash"])
	return music.Track{Source: ID, ID: encodeID(h, str(a["HQFileHash"]), str(a["SQFileHash"]), str(a["AlbumID"]), str(first(a["Audioid"], a["MixSongID"])), dur), Name: str(first(a["SongName"], a["FileName"])), Artists: artists(a["SingerName"], a["SingerId"]), Album: music.Album{ID: str(a["AlbumID"]), Name: str(a["AlbumName"])}, Duration: dur, URL: "https://www.kugou.com/song/#hash=" + h}
}
func rankTrack(v any) music.Track {
	a := obj(v)
	info := obj(a["audio_info"])
	base := obj(a["base"])
	album := str(first(base["album_id"], a["album_id"]))
	ai := obj(a["album_info"])
	dur := number(first(info["duration_128"], a["timelen"]))
	return music.Track{Source: ID, ID: encodeID(str(info["hash_128"]), str(info["hash_320"]), str(info["hash_flac"]), album, str(first(base["album_audio_id"], base["audio_id"], a["album_audio_id"], a["audio_id"])), dur), Name: str(first(base["audio_name"], base["name"], a["songname"], a["name"])), Artists: authors(a["authors"]), Album: music.Album{ID: album, Name: str(ai["album_name"]), ImageURL: image(first(ai["sizable_cover"], ai["cover"]))}, Duration: dur}
}
func playlistTrack(v any) music.Track {
	a := obj(v)
	aa := authors(a["singerinfo"])
	name := str(a["name"])
	if i := strings.Index(name, " - "); i > 0 {
		for _, artist := range aa {
			if strings.Contains(name[:i], artist.Name) {
				name = strings.TrimSpace(name[i+3:])
				break
			}
		}
	}
	dur := number(a["timelen"])
	ai := obj(a["albuminfo"])
	return music.Track{Source: ID, ID: encodeID(str(a["hash"]), "", "", str(a["album_id"]), str(first(a["mixsongid"], a["audio_id"])), dur), Name: name, Artists: aa, Album: music.Album{ID: str(a["album_id"]), Name: str(ai["name"]), ImageURL: image(first(ai["cover"], a["cover"]))}, Duration: dur}
}

// Hash is the stable deduplication key when servers omit optional quality fields.
func trackKey(t music.Track) string { return strings.SplitN(t.ID, "|", 2)[0] }
func appendTracks(out []music.Track, raw []any, convert func(any) music.Track, seen map[string]bool) ([]music.Track, int) {
	added := 0
	for _, v := range raw {
		t := convert(v)
		if _, err := decodeID(t.ID); err != nil {
			continue
		}
		k := trackKey(t)
		if !seen[k] {
			seen[k] = true
			out = append(out, t)
			added++
		}
	}
	return out, added
}
func (s *Source) cache(gen uint64, tracks []music.Track) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.generation {
		return music.ErrSignIn
	}
	for _, t := range tracks {
		s.tracks[t.ID] = t
	}
	if len(s.tracks) > 20000 {
		for k := range s.tracks {
			delete(s.tracks, k)
			if len(s.tracks) <= 10000 {
				break
			}
		}
	}
	return nil
}
