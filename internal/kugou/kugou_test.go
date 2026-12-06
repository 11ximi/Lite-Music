package kugou

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

const testHash = "0123456789abcdef0123456789abcdef"

func testID() string { return encodeID(testHash, "", "", "12", "9007199254740993", 180000) }
func testSource(t *testing.T, h http.HandlerFunc) *Source {
	t.Helper()
	server := httptest.NewTLSServer(h)
	s := New(t.TempDir())
	s.client = server.Client()
	s.endpoint = server.URL
	s.loginEndpoint = server.URL
	s.songEndpoint = server.URL
	s.lyricSearchEndpoint = server.URL
	s.lyricEndpoint = server.URL
	s.pollInterval = time.Millisecond
	s.loginTimeout = time.Second
	t.Cleanup(func() { s.Close(); server.Close() })
	return s
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func TestSignatures(t *testing.T) {
	// Signing sorts raw parameters, includes the exact JSON body and preserves decimal IDs.
	p := url.Values{"z": {"a b+"}, "appid": {"1005"}, "userid": {"9007199254740993"}, "signature": {"ignored"}}
	body := `{"x":1}`
	if got, want := signature(p, body, androidSalt), md5hex(androidSalt+"appid=1005userid=9007199254740993z=a b+"+body+androidSalt); got != want {
		t.Fatal("android signature mismatch")
	}
	if got, want := signature(p, "", webSalt), md5hex(webSalt+"appid=1005userid=9007199254740993z=a b+"+webSalt); got != want {
		t.Fatal("web signature mismatch")
	}
	if got := signKey(testHash, "123", "9007199254740993"); got != md5hex(testHash+"57ae12eb6890223e355ccfcb74edf70d10051239007199254740993") {
		t.Fatal("tracker key mismatch")
	}
}
func TestLoginPersistence(t *testing.T) {
	// QR states produce prompts and a confirmed large user ID persists securely until sign-out.
	status := 0
	var prompts []music.SignInPrompt
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("signature") != signature(q, "", webSalt) {
			t.Error("bad login signature")
		}
		if q.Get("token") != "" {
			t.Error("old token sent during login")
		}
		switch r.URL.Path {
		case "/v2/qrcode":
			reply(w, object{"data": object{"qrcode": "key+a/b"}})
		case "/v2/get_userinfo_qrcode":
			if q.Get("qrcode") != "key+a/b" {
				t.Error("QR key altered")
			}
			status++
			d := object{"status": status}
			if status == 3 {
				d = object{"status": 4, "userid": json.Number("9007199254740993"), "nickname": "Listener", "token": "secret"}
			}
			reply(w, object{"data": d})
		default:
			t.Error("unexpected login path")
		}
	})
	s.OnSignInPrompt(func(p music.SignInPrompt) { prompts = append(prompts, p) })
	a, e := s.SignIn()
	if e != nil || a.ID != "9007199254740993" || len(prompts) != 3 {
		t.Fatal("login failed", e)
	}
	if !strings.Contains(prompts[0].QR, "key%2Ba%2Fb") || prompts[1].QR != prompts[0].QR {
		t.Fatal("QR not retained")
	}
	stat, e := os.Stat(filepath.Join(s.dir, "session.json"))
	if e != nil || stat.Mode().Perm() != 0600 {
		t.Fatal("insecure session", e)
	}
	reopened := New(s.dir)
	defer reopened.Close()
	a, e = reopened.Account()
	if e != nil || a == nil || a.ID != "9007199254740993" {
		t.Fatal("session not restored", e)
	}
	if e = s.SignOut(); e != nil {
		t.Fatal(e)
	}
	reopened = New(s.dir)
	defer reopened.Close()
	a, e = reopened.Account()
	if e != nil || a != nil {
		t.Fatal("session survived logout", e)
	}
	files, e := filepath.Glob(filepath.Join(s.dir, ".kugou-*.tmp"))
	if e != nil || len(files) > 0 {
		t.Fatal("temporary session left behind")
	}
}
func TestQRFailuresPreserveAccount(t *testing.T) {
	// Expired, unknown and incomplete QR confirmations cannot replace a valid account.
	for _, status := range []int{0, 9, 4} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v2/qrcode" {
					reply(w, object{"data": object{"qrcode": "key"}})
				} else {
					reply(w, object{"data": object{"status": status}})
				}
			})
			s.state.Session = &session{Account: music.Account{ID: "1"}, Token: "old"}
			if _, e := s.SignIn(); !errors.Is(e, music.ErrSignIn) {
				t.Fatal("invalid QR accepted", e)
			}
			a, _ := s.Account()
			if a == nil || a.ID != "1" {
				t.Fatal("old account lost")
			}
		})
	}
}
func TestCancellationIsolationAndReuse(t *testing.T) {
	// Sign-out and Close cancel in-flight work so late login and search results cannot revive an old account.
	for _, path := range []string{"/v2/qrcode", "/v2/get_userinfo_qrcode", "/v2/search/song"} {
		for _, action := range []string{"logout", "close"} {
			t.Run(path+action, func(t *testing.T) {
				entered := make(chan struct{})
				release := make(chan struct{})
				var once sync.Once
				s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == path {
						blocked := false
						once.Do(func() { blocked = true; close(entered) })
						if blocked {
							<-release
						}
					}
					switch r.URL.Path {
					case "/v2/qrcode":
						reply(w, object{"data": object{"qrcode": "key"}})
					case "/v2/get_userinfo_qrcode":
						reply(w, object{"data": object{"status": 4, "userid": 2, "token": "new"}})
					case "/v2/search/song":
						reply(w, object{"status": 1, "data": object{"lists": []any{object{"FileHash": testHash, "Duration": 180}}, "total": 1}})
					}
				})
				done := make(chan error, 1)
				go func() {
					if path == "/v2/search/song" {
						_, e := s.Search("test", music.SearchTracks, 0)
						done <- e
					} else {
						_, e := s.SignIn()
						done <- e
					}
				}()
				select {
				case <-entered:
				case <-time.After(3 * time.Second):
					t.Fatal("request did not start")
				}
				if action == "logout" {
					if e := s.SignOut(); e != nil {
						t.Fatal(e)
					}
				} else {
					s.Close()
				}
				close(release)
				select {
				case e := <-done:
					if e == nil {
						t.Fatal("canceled request succeeded")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("request not canceled")
				}
				a, _ := s.Account()
				if a != nil {
					t.Fatal("late login restored account")
				}
				a, e := s.SignIn()
				if e != nil || a.ID != "2" {
					t.Fatal("instance cannot be reused", e)
				}
			})
		}
	}
}
func TestPlaylistPaginationAndLocalLibrary(t *testing.T) {
	// Overlapping playlist pages retain order without duplicates and likes retain complete tracks across restarts.
	begins := []int{}
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		at, _ := strconv.Atoi(r.URL.Query().Get("begin_idx"))
		begins = append(begins, at)
		raw := []any{}
		start, end := 0, 100
		if at == 100 {
			start, end = 99, 103
		}
		for i := start; i < end; i++ {
			raw = append(raw, object{"hash": fmt.Sprintf("%032x", i+1), "name": fmt.Sprintf("Song %d", i), "timelen": 180000, "album_id": 12, "mixsongid": json.Number("9007199254740993"), "singerinfo": []any{object{"id": 1, "name": "Artist"}}})
		}
		reply(w, object{"status": 1, "data": object{"count": 104, "songs": raw, "list_info": object{"name": "Collection"}}})
	})
	p, e := s.Playlist("collection_1")
	if e != nil || len(p.Tracks) != 103 || !reflect.DeepEqual(begins, []int{0, 100}) {
		t.Fatal("pagination failed", e, begins)
	}
	for i, tr := range p.Tracks {
		if tr.Name != fmt.Sprintf("Song %d", i) {
			t.Fatal("track order changed")
		}
	}
	tr := p.Tracks[0]
	if e = s.Like(tr.ID, true); e != nil {
		t.Fatal(e)
	}
	s.albums["12"] = music.Album{ID: "12", Name: "Album"}
	if e = s.SaveAlbum("12", true); e != nil {
		t.Fatal(e)
	}
	reopened := New(s.dir)
	defer reopened.Close()
	liked, e := reopened.Liked(0)
	if e != nil || len(liked.Tracks) != 1 || !reflect.DeepEqual(liked.Tracks[0], tr) {
		t.Fatal("full track not restored", e)
	}
	flags, e := reopened.IsLiked([]string{tr.ID})
	if e != nil || !flags[tr.ID] {
		t.Fatal("like flag not restored")
	}
	albums, e := reopened.SavedAlbums(0)
	if e != nil || len(albums.Albums) != 1 || !albums.Albums[0].Saved {
		t.Fatal("album not restored")
	}
	if e = reopened.Like(tr.ID, false); e != nil {
		t.Fatal(e)
	}
	if e = reopened.SaveAlbum("12", false); e != nil {
		t.Fatal(e)
	}
	again := New(s.dir)
	defer again.Close()
	liked, _ = again.Liked(0)
	albums, _ = again.SavedAlbums(0)
	if len(liked.Tracks)+len(albums.Albums) != 0 {
		t.Fatal("removal not persisted")
	}
}
func TestAlbumPagination(t *testing.T) {
	// Albums beyond fifty songs are fetched in order and their large IDs never pass through floating point.
	pages := []int{}
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		q := r.URL.Query()
		if q.Get("signature") != signature(q, string(raw), androidSalt) {
			t.Error("body signature mismatch")
		}
		var body object
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.UseNumber()
		d.Decode(&body)
		if r.URL.Path == "/v1/album" {
			if str(obj(rows(body["data"])[0])["album_id"]) != "9007199254740993" {
				t.Error("album ID changed")
			}
			reply(w, object{"status": 1, "data": []any{object{"album_name": "Album"}}})
			return
		}
		n := int(number(body["page"]))
		pages = append(pages, n)
		tracks := []any{}
		end := 50
		if n == 2 {
			end = 2
		}
		for i := 0; i < end; i++ {
			tracks = append(tracks, object{"audio_info": object{"hash_128": fmt.Sprintf("%032x", (n-1)*50+i+1), "duration_128": 180000}, "base": object{"album_id": "9007199254740993", "audio_name": fmt.Sprintf("Song %d", (n-1)*50+i)}})
		}
		reply(w, object{"status": 1, "data": object{"songs": tracks, "total": 52}})
	})
	a, e := s.Album("9007199254740993")
	if e != nil || len(a.Tracks) != 52 || !reflect.DeepEqual(pages, []int{1, 2}) {
		t.Fatal("album truncated", e)
	}
	if a.Tracks[51].Album.ID != a.Album.ID {
		t.Fatal("album identity lost")
	}
}
func TestStreamRestrictions(t *testing.T) {
	// Streams reject previews and unsafe URLs without trying a preview request or bypassing the account decision.
	cases := []object{{"url": "https://audio.example/full.mp3", "is_free_part": 1}, {"url": "https://audio.example/part.mp3", "timelength": 60000}, {"url": "https://audio.example/part.mp3", "free_part": object{"start": 0, "end": 60}}, {"url": "http://audio.example/full.mp3"}, {"url": "https://user:pass@audio.example/full.mp3"}, {"url": "https:///missing"}, {"url": "file:///tmp/audio"}, {"url": ""}}
	for i, d := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			calls := 0
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path == "/v5/url" && r.URL.Query().Get("IsFreePart") != "0" {
					t.Error("preview requested")
				}
				if r.URL.Path == "/v5/url" {
					reply(w, object{"status": 1, "data": d})
				} else {
					reply(w, d)
				}
			})
			for _, signed := range []bool{false, true} {
				s.state.Session = nil
				want := music.ErrSignIn
				if signed {
					s.state.Session = &session{Account: music.Account{ID: "1"}, Token: "secret"}
					want = music.ErrUnavailable
				}
				stream, e := s.Stream(testID(), "standard")
				if stream != nil || !errors.Is(e, want) {
					t.Fatalf("restricted stream accepted: %v", e)
				}
			}
			if calls != 2 {
				t.Fatal("unexpected fallback or retry")
			}
		})
	}
}
func TestStreamQualityAndLyrics(t *testing.T) {
	// Quality chooses the matching hash and key while lyrics decode UTF-8 LRC without losing timestamps.
	hq := strings.Repeat("a", 32)
	flac := strings.Repeat("b", 32)
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/v5/url":
			if q.Get("hash") != flac || q.Get("quality") != "flac" || q.Get("key") != signKey(flac, q.Get("mid"), "1") {
				t.Error("wrong quality hash or key")
			}
			reply(w, object{"status": 1, "data": object{"url": []any{"https://audio.example/full.flac"}, "ext": "flac", "timelength": 180000}})
		case "/search":
			if q.Get("hash") != strings.ToUpper(testHash) {
				t.Error("wrong lyric hash")
			}
			reply(w, object{"candidates": []any{object{"id": json.Number("9007199254740993"), "accesskey": "a+b/c"}}})
		case "/download":
			if q.Get("id") != "9007199254740993" || q.Get("accesskey") != "a+b/c" {
				t.Error("lyric credentials altered")
			}
			reply(w, object{"content": base64.StdEncoding.EncodeToString([]byte("\ufeff[00:01.20]歌词\r\n[00:02.00]Words"))})
		}
	})
	s.state.Session = &session{Account: music.Account{ID: "1"}, Token: "secret"}
	stream, e := s.Stream(encodeID(testHash, hq, flac, "12", "13", 180000), "lossless")
	if e != nil || stream.Quality != "lossless" || stream.Type != "flac" {
		t.Fatal("lossless failed", e)
	}
	lyrics, e := s.Lyrics(testID())
	if e != nil || lyrics.LRC != "[00:01.20]歌词\n[00:02.00]Words" {
		t.Fatal("lyrics corrupted", e)
	}
	for _, content := range []string{"!!!", base64.StdEncoding.EncodeToString([]byte{255})} {
		if _, e := parseLRC(content); e == nil {
			t.Fatal("invalid lyric encoding accepted")
		}
	}
}
func TestInvalidInputAndHTTPBounds(t *testing.T) {
	// Invalid inputs never reach the server and redirects or oversized responses are rejected without leaking bodies.
	calls := 0
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/should-not-follow", http.StatusFound)
		case "/large":
			io.WriteString(w, strings.Repeat("x", (16<<20)+1))
		default:
			io.WriteString(w, `{"status":0,"token":"do-not-expose"}`)
		}
	})
	if _, e := s.Search("x", music.SearchTracks, -1); e == nil {
		t.Fatal("negative offset accepted")
	}
	if _, e := s.Playlist("../secret"); e == nil {
		t.Fatal("invalid playlist ID accepted")
	}
	if _, e := s.Stream("bad", "standard"); e == nil {
		t.Fatal("invalid track ID accepted")
	}
	if calls != 0 {
		t.Fatal("invalid input sent")
	}
	for _, path := range []string{"/redirect", "/large", "/error"} {
		_, e := s.api(s.generationNow(), path, "", nil, nil)
		if !errors.Is(e, music.ErrUnavailable) || strings.Contains(e.Error(), "do-not-expose") {
			t.Fatal("unsafe response handling", e)
		}
	}
	if calls != 3 {
		t.Fatal("redirect or retry was followed")
	}
}
