package kugou

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestGuestDurationUnits(t *testing.T) {
	// Guest timeLength is in seconds; treating it as milliseconds wrongly rejected complete free songs.
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, object{"url": "https://audio.example/full.mp3", "timeLength": 180, "bitRate": 128000})
	})
	stream, e := s.Stream(testID(), "lossless")
	if e != nil || stream == nil || stream.Quality != "standard" {
		t.Fatal("complete guest stream rejected or mislabeled", e)
	}
}
func TestLikedRestoresMissingSource(t *testing.T) {
	// 旧版收藏未保存 Source，读取时须补全，避免收藏歌曲点播时找不到音源。
	s := New(t.TempDir())
	defer s.Close()
	s.library.Tracks = []music.Track{{ID: testID(), Name: "Song"}}
	page, err := s.Liked(0)
	if err != nil || len(page.Tracks) != 1 || page.Tracks[0].Source != ID {
		t.Fatal("旧收藏缺少播放音源", err)
	}
}

func TestSearchOffsetsAndMalformedRows(t *testing.T) {
	// 非整页偏移须跨页截取且坏数据不能无限扫描；此前漏填 Source 导致歌曲无法找到播放音源。
	calls := 0
	malformed := false
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		page := int(number(r.URL.Query().Get("page")))
		raw := []any{}
		for i := 0; i < pageSize; i++ {
			if malformed {
				raw = append(raw, object{"FileHash": "bad"})
			} else {
				n := (page-1)*pageSize + i
				raw = append(raw, object{"FileHash": fmt.Sprintf("%032x", n+1), "SongName": fmt.Sprint(n), "Duration": 180})
			}
		}
		reply(w, object{"status": 1, "data": object{"lists": raw, "total": 1000000}})
	})
	out, e := s.Search("test", music.SearchTracks, 17)
	if e != nil || len(out.Tracks) != 30 || out.Tracks[0].Name != "17" || out.Tracks[29].Name != "46" || out.Tracks[0].Source != ID || !out.More || calls != 2 {
		t.Fatal("offset slicing failed", e, calls)
	}
	malformed = true
	calls = 0
	out, e = s.Search("test", music.SearchTracks, 0)
	if e != nil || len(out.Tracks) != 0 || calls != 1 {
		t.Fatal("malformed rows caused extra scanning", e, calls)
	}
}
func TestReplacementLoginInvalidatesOldResponses(t *testing.T) {
	// A successful replacement login invalidates requests made with the old account during QR polling.
	entered := make(chan struct{})
	release := make(chan struct{})
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/search/song":
			close(entered)
			<-release
			reply(w, object{"status": 1, "data": object{"lists": []any{object{"FileHash": testHash, "Duration": 180}}, "total": 1}})
		case "/v2/qrcode":
			reply(w, object{"data": object{"qrcode": "key"}})
		case "/v2/get_userinfo_qrcode":
			reply(w, object{"data": object{"status": 4, "userid": 2, "token": "new"}})
		}
	})
	s.state.Session = &session{Account: music.Account{ID: "1"}, Token: "old"}
	done := make(chan error, 1)
	go func() { _, e := s.Search("test", music.SearchTracks, 0); done <- e }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("old request did not start")
	}
	a, e := s.SignIn()
	close(release)
	if e != nil || a.ID != "2" {
		t.Fatal("replacement login failed", e)
	}
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("old response accepted")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("old request not canceled")
	}
	s.mu.Lock()
	cached := len(s.tracks)
	s.mu.Unlock()
	if cached != 0 {
		t.Fatal("old account result polluted cache")
	}
}
func TestCloseCancelsPollingInterval(t *testing.T) {
	// Close must cancel a QR login waiting between polls immediately, rather than waiting for the next tick.
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) { reply(w, object{"data": object{"qrcode": "key"}}) })
	s.pollInterval = time.Hour
	prompted := make(chan struct{})
	var once sync.Once
	s.OnSignInPrompt(func(music.SignInPrompt) { once.Do(func() { close(prompted) }) })
	done := make(chan error, 1)
	go func() { _, e := s.SignIn(); done <- e }()
	select {
	case <-prompted:
	case <-time.After(3 * time.Second):
		t.Fatal("QR not shown")
	}
	s.Close()
	select {
	case e := <-done:
		if !errors.Is(e, music.ErrSignIn) {
			t.Fatal("login cancellation not reported", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("poll wait not canceled")
	}
}
func TestChartPaginationAndRecommendations(t *testing.T) {
	// Chart pages preserve order and recommended playlist cards retain their identity when opened.
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ocean/v6/rank/list":
			reply(w, object{"status": 1, "data": object{"info": []any{object{"rankid": 1, "rankname": "Chart"}}}})
		case "/v2/special_recommend":
			reply(w, object{"status": 1, "data": object{"special_list": []any{object{"global_collection_id": "abc_12", "specialname": "Recommended", "imgurl": "https://img.example/{size}"}}, "has_next": 1}})
		case "/openapi/kmr/v2/rank/audio":
			raw, _ := io.ReadAll(r.Body)
			var b object
			d := json.NewDecoder(strings.NewReader(string(raw)))
			d.UseNumber()
			d.Decode(&b)
			page := int(number(b["page"]))
			count := 100
			if page == 2 {
				count = 1
			}
			tracks := []any{}
			for i := 0; i < count; i++ {
				tracks = append(tracks, object{"audio_info": object{"hash_128": fmt.Sprintf("%032x", (page-1)*100+i+1)}, "name": fmt.Sprint((page-1)*100 + i)})
			}
			reply(w, object{"status": 1, "data": object{"songlist": tracks, "total": 101}})
		case "/pubsongs/v2/get_other_list_file_nofilt":
			reply(w, object{"status": 1, "data": object{"songs": []any{object{"hash": testHash, "name": "Song"}}, "count": 1}})
		default:
			t.Error("unexpected catalog call")
		}
	})
	home, e := s.Home()
	if e != nil || len(home.Sections) != 2 || len(home.Sections[0].Links) != 1 || len(home.Sections[1].Playlists) != 1 {
		t.Fatal("home composition failed", e)
	}
	p, e := s.Playlist(home.Sections[1].Playlists[0].ID)
	if e != nil || p.Name != "Recommended" || p.ImageURL != "https://img.example/480" {
		t.Fatal("card metadata lost", e)
	}
	page, e := s.Browse("rank:1")
	if e != nil || len(page.Sections[0].Tracks) != 101 || page.Sections[0].Tracks[100].Name != "100" {
		t.Fatal("chart truncated or reordered", e)
	}
	more, e := s.Browse("playlists@2")
	if e != nil || more.Sections[0].MorePage != "playlists@3" {
		t.Fatal("recommendation pagination lost", e)
	}
}
func TestCanceledRequestIgnoresLateTransport(t *testing.T) {
	// Even a transport that ignores cancellation cannot return or cache an old account response after sign-out.
	entered := make(chan struct{})
	release := make(chan struct{})
	s := New(t.TempDir())
	defer s.Close()
	s.client.Transport = lateTransport(func(r *http.Request) (*http.Response, error) {
		close(entered)
		<-release
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":1,"data":{"lists":[{"FileHash":"0123456789abcdef0123456789abcdef","Duration":180}],"total":1}}`)), Header: make(http.Header), Request: r}, nil
	})
	done := make(chan error, 1)
	go func() { _, e := s.Search("test", music.SearchTracks, 0); done <- e }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	if e := s.SignOut(); e != nil {
		t.Fatal(e)
	}
	close(release)
	select {
	case e := <-done:
		if !errors.Is(e, music.ErrSignIn) {
			t.Fatal("late response not isolated", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("late request did not finish")
	}
	if _, e := s.request(context.Background(), s.generationNow()-1, s.endpoint, "/test", "", nil, nil, false, false); !errors.Is(e, music.ErrSignIn) {
		t.Fatal("stale generation accepted")
	}
}

type lateTransport func(*http.Request) (*http.Response, error)

func (f lateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
