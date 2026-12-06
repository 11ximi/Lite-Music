package bilibili

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestShortLinksAndAVResolution(t *testing.T) {
	// Short links resolve once without credentials and only accept HTTPS Bilibili video destinations.
	for _, target := range []string{"https://www.bilibili.com/video/" + testBV + "?p=2", "https://evil.example/video/" + testBV, "http://www.bilibili.com/video/" + testBV, "https://user@www.bilibili.com/video/" + testBV} {
		t.Run(target, func(t *testing.T) {
			calls := 0
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected path %s", r.URL.Path) })
			short := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Header.Get("Cookie") != "" {
					t.Error("credentials sent to short link")
				}
				w.Header().Set("Location", target)
				w.WriteHeader(302)
			}))
			defer short.Close()
			s.shortEndpoint = short.URL
			// Both local test servers use the httptest certificate accepted by this transport.
			s.client = short.Client()
			installSession(t, s, "42")
			out, err := s.Search("https://b23.tv/abc", music.SearchTracks, 0)
			if target == "https://www.bilibili.com/video/"+testBV+"?p=2" {
				if err != nil || len(out.Tracks) != 2 || out.Tracks[0].ID != testBV+"|9007199254740999" {
					t.Fatal("short link part resolution", err)
				}
			} else if err == nil {
				t.Fatal("unsafe short link accepted")
			}
			if calls != 1 {
				t.Fatal("short link followed redirect")
			}
		})
	}
	s := testSource(t, unexpected(t))
	out, err := s.Search("av123", music.SearchTracks, 0)
	if err != nil || len(out.Tracks) != 2 || out.Tracks[0].ID != testBV {
		t.Fatal("av not canonicalized", err)
	}
}
func TestBrowseAndArtistPaging(t *testing.T) {
	// Browse maps only videos, and uploader/following pages preserve server pagination and large IDs.
	var artistPages, followingPages []string
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/web-interface/popular":
			reply(w, `{"list":[{"bvid":"BV1xx411c7mD","title":"Video"},{"bvid":"BV1xx411c7mD"},{"bvid":"BV1GJ411x7h7","goto":"live"}]}`)
		case "/x/web-interface/popular/series/list":
			reply(w, `{"list":[{"number":10}]}`)
		case "/x/web-interface/popular/series/one":
			if r.URL.Query().Get("number") != "10" {
				t.Error("wrong weekly period")
			}
			reply(w, `{"list":[{"bvid":"BV1xx411c7mD"}]}`)
		case "/x/space/wbi/acc/info":
			reply(w, `{"name":"Uploader","face":"//i.example/face"}`)
		case "/x/space/wbi/arc/search":
			pn := r.URL.Query().Get("pn")
			artistPages = append(artistPages, pn)
			if pn == "1" {
				reply(w, `{"list":{"vlist":[{"bvid":"BV1xx411c7mD","author":"Uploader","mid":9007199254740993,"length":"1:00"}]},"page":{"count":51}}`)
			} else {
				reply(w, `{"list":{"vlist":[{"bvid":"BV1GJ411x7h7","author":"Uploader","mid":9007199254740993}]},"page":{"count":51}}`)
			}
		case "/x/relation/followings":
			followingPages = append(followingPages, r.URL.Query().Get("pn"))
			reply(w, `{"list":[{"mid":9007199254740993,"uname":"Uploader"}],"total":1}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(500)
		}
	})
	for _, page := range []string{"popular", "weekly"} {
		b, err := s.Browse(page)
		if err != nil || len(b.Sections) != 1 || len(b.Sections[0].Tracks) != 1 {
			t.Fatal("browse conversion", err)
		}
	}
	a, err := s.Artist("9007199254740993")
	if err != nil || len(a.Tracks) != 2 || a.Tracks[0].Artists[0].ID != "9007199254740993" || a.Tracks[0].Duration != 60000 {
		t.Fatal("uploader mapping", err)
	}
	if !reflect.DeepEqual(artistPages, []string{"1", "2"}) {
		t.Fatal("uploader pagination")
	}
	installSession(t, s, "42")
	b, err := s.Browse("following")
	if err != nil || len(b.Sections[0].Artists) != 1 || !b.Sections[0].Artists[0].Following || !reflect.DeepEqual(followingPages, []string{"1"}) {
		t.Fatal("following mapping", err)
	}
}
func TestSuggestionCookieIsolation(t *testing.T) {
	// Suggestions on a separate host receive no account cookies, and plain result envelopes are decoded.
	s := testSource(t, unexpected(t))
	installSession(t, s, "42")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("account cookies escaped API host")
		}
		w.Write([]byte(`{"result":{"tag":[{"value":"<em>Music</em> &amp; video"}]}}`))
	}))
	defer srv.Close()
	s.suggestEndpoint = srv.URL
	s.client = srv.Client()
	result, err := s.Suggest("music")
	if err != nil || !reflect.DeepEqual(result, []string{"Music & video"}) {
		t.Fatal("suggestion mapping", err)
	}
}
