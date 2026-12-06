package qqmusic

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestCatalogFallbackAndBrowsePages(t *testing.T) {
	// Album and artist fallback filters unrelated mids, while chart and release pages carry continuation offsets.
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "search_for_qq_cp") {
			reply(w, object{"data": object{"song": object{"list": []any{object{"mid": "songA", "name": "Song", "album": object{"mid": "albumA", "name": "Album"}, "singer": []any{object{"mid": "artistA", "name": "Singer"}}}, object{"mid": "songB", "album": object{"mid": "albumB", "name": "Album"}, "singer": []any{object{"mid": "artistB", "name": "Singer"}}}}}}})
			return
		}
		if strings.Contains(r.URL.Path, "songlist") {
			reply(w, object{"data": object{"list": []any{object{"dissid": 123, "dissname": "List"}}}})
			return
		}
		if strings.Contains(r.URL.Path, "smartbox") {
			reply(w, object{"data": object{"song": object{"itemlist": []any{object{"name": "Song"}}}, "singer": object{"itemlist": []any{object{"name": "Song"}, object{"name": "Singer"}}}}})
			return
		}
		k, m := moduleRequest(t, r)
		p := obj(m["param"])
		switch str(m["method"]) {
		case "GetAlbumDetail":
			moduleReply(w, k, object{"basicInfo": object{"albumName": "Album"}, "singer": object{"singerList": []any{object{"mid": "artistA", "name": "Singer"}}}})
		case "GetAll":
			moduleReply(w, k, object{"group": []any{object{"toplist": []any{object{"topId": 26, "title": "Chart"}}}}})
		case "GetDetail":
			if str(p["period"]) == "" {
				moduleReply(w, k, object{"data": object{"period": "2026-01"}})
				return
			}
			moduleReply(w, k, object{"data": object{"period": "2026-01", "title": "Chart", "totalNum": 100}, "songInfoList": []any{object{"mid": "songA"}}})
		case "get_new_album_info":
			list := []any{}
			for i := 0; i < int(number(p["num"])); i++ {
				list = append(list, object{"mid": fmt.Sprintf("album%d", i), "name": "Album"})
			}
			moduleReply(w, k, object{"albums": list})
		default:
			t.Error("unexpected module")
			w.WriteHeader(500)
		}
	})
	album, e := s.Album("albumA")
	if e != nil || len(album.Tracks) != 1 || album.Tracks[0].ID != "songA" {
		t.Fatal("album included another mid", e)
	}
	artist, e := s.Artist("ar:artistA:Singer")
	if e != nil || len(artist.Tracks) != 1 || len(artist.Albums) != 1 {
		t.Fatal("artist included unrelated singer", e)
	}
	for _, kind := range []music.SearchKind{music.SearchAlbums, music.SearchArtists} {
		result, e := s.Search("q", kind, 0)
		if e != nil || result.Len() != 2 {
			t.Fatal("derived search mapping failed", e)
		}
	}
	suggestions, e := s.Suggest("q")
	if e != nil || len(suggestions) != 2 {
		t.Fatal("suggestion deduplication failed", e)
	}
	chart, e := s.Browse("top:26")
	if e != nil || chart.Sections[0].MorePage != "top:26|2026-01|30" || len(chart.Sections[0].Tracks) != 1 {
		t.Fatal("chart continuation failed", e)
	}
	albums, e := s.Browse("newalbums|20")
	if e != nil || len(albums.Sections[0].Albums) != 20 || albums.Sections[0].MorePage != "newalbums|40" {
		t.Fatal("release continuation failed", e)
	}
	for _, page := range []string{"charts", "playlists"} {
		if _, e = s.Browse(page); e != nil {
			t.Fatal("browse failed", e)
		}
	}
	home, e := s.Home()
	if e != nil || len(home.Sections) != 4 || len(home.Sections[0].Tracks) != 1 {
		t.Fatal("home mapping failed", e)
	}
}
func TestResponseLimitsAndRedirects(t *testing.T) {
	// Invalid JSON, oversized responses and redirects fail without following an untrusted destination.
	for _, mode := range []string{"redirect", "large", "extra", "bad"} {
		t.Run(mode, func(t *testing.T) {
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				switch mode {
				case "redirect":
					http.Redirect(w, r, "https://example.invalid/", 302)
				case "large":
					fmt.Fprint(w, strings.Repeat(" ", responseLimit+1))
				case "extra":
					fmt.Fprint(w, `{"code":0} {"code":0}`)
				default:
					fmt.Fprint(w, `not json`)
				}
			})
			if _, e := s.Suggest("q"); e == nil {
				t.Fatal("unsafe response accepted")
			}
		})
	}
}
