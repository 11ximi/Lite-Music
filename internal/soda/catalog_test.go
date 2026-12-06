package soda

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func testSource(t *testing.T, handler http.HandlerFunc) *Source {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	s := New(t.TempDir())
	s.endpoint = server.URL
	s.client = server.Client()
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func sendJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Error(err)
	}
}
func requestBody(t *testing.T, r *http.Request) object {
	t.Helper()
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	var b object
	if err := decoder.Decode(&b); err != nil {
		t.Error(err)
	}
	return b
}
func playlistResource(id string) object {
	return object{"entity": object{"playlist": object{"id": json.Number(id), "title": "List " + id, "count_tracks": 2}}}
}
func trackResource(id string) object {
	return object{"entity": object{"track_wrapper": object{"track": object{"id": json.Number(id), "name": "Track " + id, "duration": 200000, "album": object{"id": 3, "name": "Album"}, "artists": []any{object{"id": 4, "name": "Artist"}}}}}}
}
func discoverFixture() object {
	return object{"blocks": []any{object{"inner_block": []any{object{"resources": []any{
		object{"type": "radio", "entity": object{"radio": object{"radio_id": 5, "radio_name": "Mood"}}},
		playlistResource("6"),
	}}}}}}
}
func TestDiscoveryAndCategoryNavigation(t *testing.T) {
	// Public discovery preserves resource IDs and provides playable category and playlist destinations.
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("User-Agent") != "Luna/19.1.0 Android" {
			t.Error("wrong public request")
		}
		b := requestBody(t, r)
		switch r.URL.Path {
		case "/luna/discover/mix":
			if number(b["count"]) != 8 {
				t.Error("missing recommendation count")
			}
			sendJSON(t, w, object{"inner_block": []any{object{"resources": []any{playlistResource("9007199254740993"), playlistResource("2"), playlistResource("2")}}}})
		case "/luna/discover":
			sendJSON(t, w, discoverFixture())
		case "/luna/feed/radio/tracks":
			if str(b["radio_id"]) != "5" || number(b["count"]) != 30 || str(b["cursor"]) != "" {
				t.Error("wrong category parameters")
			}
			sendJSON(t, w, object{"items": []any{trackResource("10"), trackResource("10"), playlistResource("6")}})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	home, err := s.Home()
	if err != nil {
		t.Fatal(err)
	}
	if len(home.Sections) != 2 || home.Sections[0].MorePage != "recommended" || home.Sections[1].MorePage != "categories" {
		t.Fatal("missing navigation")
	}
	if len(home.Sections[0].Playlists) != 2 || home.Sections[0].Playlists[0].ID != "9007199254740993" {
		t.Fatal("lost ID precision or deduplication")
	}
	categories, err := s.Browse("categories")
	if err != nil || len(categories.Sections[0].Playlists) != 1 || categories.Sections[0].Playlists[0].ID != "6" {
		t.Fatal("missing openable playlist", err)
	}
	radio, err := s.Browse(categories.Sections[0].Links[0].Page)
	if err != nil {
		t.Fatal(err)
	}
	if len(radio.Sections[0].Tracks) != 1 || radio.Sections[0].Tracks[0].ID != "10" || len(radio.Sections[0].Playlists) != 1 {
		t.Fatal("category content conversion failed")
	}
	rec, err := s.Browse("recommended")
	if err != nil || len(rec.Sections[0].Playlists) != 2 {
		t.Fatal("recommendations failed", err)
	}
}
func TestHomePartialFailure(t *testing.T) {
	// One unavailable discovery endpoint leaves the other section accessible.
	for _, failed := range []string{"/luna/discover", "/luna/discover/mix", "both"} {
		t.Run(failed, func(t *testing.T) {
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == failed || failed == "both" {
					w.WriteHeader(503)
					return
				}
				if r.URL.Path == "/luna/discover" {
					sendJSON(t, w, discoverFixture())
					return
				}
				sendJSON(t, w, object{"inner_block": []any{object{"resources": []any{playlistResource("1")}}}})
			})
			page, err := s.Home()
			if failed == "both" {
				if !errors.Is(err, music.ErrUnavailable) {
					t.Fatal("missing failure", err)
				}
				return
			}
			if err != nil || len(page.Sections) != 2 {
				t.Fatal("partial content lost", err)
			}
			if failed == "/luna/discover" && len(page.Sections[0].Playlists) != 1 {
				t.Fatal("featured content lost")
			}
			if failed == "/luna/discover/mix" && len(page.Sections[1].Links) != 1 {
				t.Fatal("categories lost")
			}
		})
	}
}
func TestPlaylistPagination(t *testing.T) {
	// 分页须保留元数据、歌曲顺序和完整 ID，并带上此前漏填、导致播放找不到音源的 Source。
	calls := 0
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		b := requestBody(t, r)
		if r.URL.Path != "/luna/playlist/detail" || str(b["playlist_id"]) != "7" || number(b["count"]) != 50 {
			t.Error("wrong playlist request")
		}
		if calls == 1 {
			if _, ok := b["cursor"]; ok {
				t.Error("unexpected initial cursor")
			}
			sendJSON(t, w, object{"playlist": object{"id": 7, "title": "Public", "description": "Description", "owner": object{"nickname": "Owner"}, "url_cover": "https://img.test/cover"}, "media_resources": []any{trackResource("9007199254740993"), trackResource("2")}, "next_cursor": json.Number("9007199254740994"), "has_more": true})
		} else {
			if str(b["cursor"]) != "9007199254740994" {
				t.Error("cursor rounded")
			}
			sendJSON(t, w, object{"media_resources": []any{trackResource("2"), object{"track": object{"id": 3, "name": "Third"}}}, "has_more": false})
		}
	})
	p, err := s.Playlist("7")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, track := range p.Tracks {
		ids = append(ids, track.ID)
	}
	if calls != 2 || !reflect.DeepEqual(ids, []string{"9007199254740993", "2", "3"}) || p.TrackCount != 3 || p.Owner != "Owner" || p.Description != "Description" || p.ImageURL != "https://img.test/cover" {
		t.Fatal("playlist metadata or pagination failed")
	}
	if p.Tracks[0].Duration != 200000 || p.Tracks[0].Artists[0].Name != "Artist" || p.Tracks[0].Album.Name != "Album" || p.Tracks[0].Source != ID {
		t.Fatal("track metadata lost")
	}
}
func TestPlaylistPaginationStops(t *testing.T) {
	// Repeated cursors, duplicate pages and invalid cursors cannot cause unbounded fetching.
	for _, mode := range []string{"repeat", "duplicate", "limit", "invalid", "mismatch"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				_ = requestBody(t, r)
				cursor := fmt.Sprint(calls)
				id := fmt.Sprint(calls)
				if mode == "repeat" {
					cursor = "1"
				}
				if mode == "duplicate" {
					id = "1"
				}
				if mode == "invalid" {
					cursor = "../next"
				}
				playlistID := 7
				if mode == "mismatch" {
					playlistID = 8
				}
				sendJSON(t, w, object{"playlist": object{"id": playlistID}, "media_resources": []any{trackResource(id)}, "next_cursor": cursor, "has_more": true})
			})
			p, err := s.Playlist("7")
			if mode == "invalid" || mode == "mismatch" {
				if !errors.Is(err, music.ErrUnavailable) || p != nil {
					t.Fatal("invalid page accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			expected := 2
			if mode == "limit" {
				expected = 10
			}
			if calls != expected {
				t.Fatalf("requests=%d expected=%d", calls, expected)
			}
		})
	}
}
func TestUnsupportedAndInvalidInputs(t *testing.T) {
	// Unsupported account operations and malformed public IDs never make network requests.
	var calls atomic.Int32
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(500) })
	for _, cap := range []string{"search", "playlists", "liked", "isLiked", "like", "artist", "unknown"} {
		if s.Can(cap) {
			t.Fatalf("unsupported capability %s", cap)
		}
	}
	account, err := s.Account()
	if err != nil || account != nil {
		t.Fatal("guest has an account", err)
	}
	_, err = s.Search("query", music.SearchTracks, -1)
	if !errors.Is(err, music.ErrUnsupported) {
		t.Fatal(err)
	}
	for _, id := range []string{"", "-1", "1&x=2", "1/2", "account:1", "１２"} {
		if _, err = s.Playlist(id); !errors.Is(err, music.ErrUnavailable) {
			t.Fatal("invalid ID accepted")
		}
		if _, err = s.Lyrics(id); !errors.Is(err, music.ErrUnavailable) {
			t.Fatal("invalid ID accepted")
		}
		if _, err = s.Stream(id, "standard"); !errors.Is(err, music.ErrUnavailable) {
			t.Fatal("invalid ID accepted")
		}
		if _, err = s.Browse("radio:" + id); !errors.Is(err, music.ErrUnavailable) {
			t.Fatal("invalid category accepted")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid input reached network")
	}
}
