package bilibili

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

const testBV = "BV1xx411c7mD"
const testBV2 = "BV1GJ411x7h7"
const keys = `"wbi_img":{"img_url":"https://i.example/7cd084941338484aae1ad9425b84077c.png","sub_url":"https://i.example/4932caff0ff746eab6f01bf08b70ac45.png"}`
const video = `{"bvid":"BV1xx411c7mD","aid":9007199254740993,"title":"A &amp; B","owner":{"mid":9007199254740995,"name":"Uploader"},"pages":[{"cid":9007199254740997,"part":"First","duration":60},{"cid":9007199254740999,"part":"Second","duration":70}]}`

func reply(w http.ResponseWriter, data string) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, `{"code":0,"data":`+data+`}`)
}
func testSource(t *testing.T, handle http.HandlerFunc) *Source {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != userAgent || (r.URL.Path != "/short" && r.Header.Get("Referer") != origin) {
			t.Error("missing request headers")
		}
		switch r.URL.Path {
		case "/x/frontend/finger/spi":
			reply(w, `{"b_3":"visitor3","b_4":"visitor4"}`)
		case "/x/web-interface/nav":
			reply(w, `{`+keys+`}`)
		case "/x/web-interface/view":
			reply(w, video)
		default:
			handle(w, r)
		}
	}))
	s := New(t.TempDir())
	s.client = server.Client()
	s.endpoint = server.URL
	s.passport = server.URL
	s.suggestEndpoint = server.URL
	s.shortEndpoint = server.URL
	s.pollInterval = time.Millisecond
	t.Cleanup(func() { s.Close(); server.Close() })
	return s
}
func installSession(t *testing.T, s *Source, id string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.Session = &session{Account: music.Account{ID: id, Name: "Listener"}, Cookies: map[string]string{"SESSDATA": "session%2Csecret", "bili_jct": "csrf", "DedeUserID": id}}
	if err := s.saveLocked(next); err != nil {
		t.Fatal(err)
	}
}
func unexpected(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected path %s", r.URL.Path)
		w.WriteHeader(500)
	}
}

func TestWBISignature(t *testing.T) {
	// WBI matches the published fixed vector, including punctuation stripping and URL encoding.
	key, err := mixinKey("https://i/7cd084941338484aae1ad9425b84077c.png", "https://i/4932caff0ff746eab6f01bf08b70ac45.png")
	if err != nil || key != "ea1db124af3c7062474693fa704f4ff8" {
		t.Fatal("incorrect mixin key", err)
	}
	got := signWBI(values("foo", "114", "bar", "514", "baz", "1919810"), key, 1702204169)
	want := "bar=514&baz=1919810&foo=114&wts=1702204169&w_rid=6149fdadf571698ca7e6a567265cd0ee"
	if got != want {
		t.Fatalf("signature mismatch: %s", got)
	}
	if q := signWBI(values("x", "a b!'()*中"), key, 1); !strings.HasPrefix(q, "wts=1&x=a%20b%E4%B8%AD&") {
		t.Fatal("incorrect encoding")
	}
	if _, err = mixinKey("https://i/short.png", ""); err == nil {
		t.Fatal("accepted short key")
	}
}
func TestQRCodeStatesAndPersistence(t *testing.T) {
	// QR polling shows waiting/scanned/success, merges cookies without decoding, and persists a private session.
	for _, fromHeaders := range []bool{false, true} {
		t.Run(fmt.Sprint(fromHeaders), func(t *testing.T) {
			var polls atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/x/frontend/finger/spi":
					reply(w, `{"b_3":"B3","b_4":"B4"}`)
				case "/x/passport-login/web/qrcode/generate":
					reply(w, `{"url":"https://passport.bilibili.com/scan?k=key","qrcode_key":"key"}`)
				case "/x/passport-login/web/qrcode/poll":
					if r.URL.Query().Get("qrcode_key") != "key" {
						t.Error("wrong QR key")
					}
					n := polls.Add(1)
					if n == 1 {
						reply(w, `{"code":86101}`)
						return
					}
					if n == 2 {
						reply(w, `{"code":86090}`)
						return
					}
					if fromHeaders {
						http.SetCookie(w, &http.Cookie{Name: "SESSDATA", Value: "secret%2Cencoded", Path: "/", Expires: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)})
						http.SetCookie(w, &http.Cookie{Name: "bili_jct", Value: "csrf"})
						http.SetCookie(w, &http.Cookie{Name: "DedeUserID", Value: "9007199254740993"})
						reply(w, `{"code":0,"url":"https://passport.biligame.com/?gourl=ignored"}`)
					} else {
						reply(w, `{"code":0,"url":"https://passport.biligame.com/?SESSDATA=secret%2Cencoded&bili_jct=csrf&DedeUserID=9007199254740993&gourl=ignored"}`)
					}
				case "/x/web-interface/nav":
					c, e := r.Cookie("SESSDATA")
					if e != nil || c.Value != "secret%2Cencoded" {
						t.Error("session encoding lost")
					}
					reply(w, `{"isLogin":true,"mid":9007199254740993,"uname":"Listener","face":"//i.example/avatar.jpg"}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(500)
				}
			}))
			defer srv.Close()
			dir := t.TempDir()
			s := New(dir)
			defer s.Close()
			s.client = srv.Client()
			s.endpoint = srv.URL
			s.passport = srv.URL
			s.pollInterval = time.Millisecond
			var prompts []music.SignInPrompt
			s.OnSignInPrompt(func(p music.SignInPrompt) { prompts = append(prompts, p) })
			a, err := s.SignIn()
			if err != nil || a == nil || a.ID != "9007199254740993" {
				t.Fatal("login failed", err)
			}
			if len(prompts) < 5 || prompts[1].QR == "" || prompts[2].QR == "" || prompts[3].Text == prompts[2].Text {
				t.Fatal("QR transitions missing")
			}
			data, err := os.ReadFile(s.path)
			if err != nil {
				t.Fatal(err)
			}
			var state stored
			if json.Unmarshal(data, &state) != nil || state.Session.Cookies["SESSDATA"] != "secret%2Cencoded" || len(state.Session.Cookies) != 3 {
				t.Fatal("bad persisted session")
			}
			st, _ := os.Stat(s.path)
			if st.Mode().Perm() != 0600 {
				t.Fatal("account file not private")
			}
			again := New(dir)
			defer again.Close()
			o, e := again.begin(true)
			if e != nil || o.account.ID != a.ID {
				t.Fatal("session not restored", e)
			}
			if err = s.SignOut(); err != nil {
				t.Fatal(err)
			}
			a, err = s.Account()
			if a != nil || err != nil {
				t.Fatal("signout retained account")
			}
			again = New(dir)
			defer again.Close()
			if _, e = again.begin(true); !errors.Is(e, music.ErrSignIn) {
				t.Fatal("signout not persisted")
			}
		})
	}
}
func TestQRCodeExpiredAndMissingCookies(t *testing.T) {
	// Expired codes and confirmed polls without session cookies cannot install an account.
	for _, status := range []string{`{"code":86038}`, `{"code":0,"url":"https://passport.biligame.com/?gourl=none"}`} {
		t.Run(status, func(t *testing.T) {
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/generate") {
					reply(w, `{"url":"https://passport.bilibili.com/scan","qrcode_key":"key"}`)
				} else {
					reply(w, status)
				}
			})
			if a, err := s.SignIn(); a != nil || !errors.Is(err, music.ErrSignIn) {
				t.Fatal("invalid QR accepted", err)
			}
		})
	}
}
func TestVisitorIDsCached(t *testing.T) {
	// Search reuses visitor IDs in memory and after reopening the data directory.
	var visits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/frontend/finger/spi":
			visits.Add(1)
			reply(w, `{"b_3":"B3","b_4":"B4"}`)
		case "/x/web-interface/nav":
			reply(w, `{`+keys+`}`)
		default:
			for _, name := range []string{"buvid3", "buvid4"} {
				if _, err := r.Cookie(name); err != nil {
					t.Error("missing visitor ID")
				}
			}
			reply(w, `{"result":[],"numPages":0}`)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	for i := 0; i < 2; i++ {
		s := New(dir)
		s.client = srv.Client()
		s.endpoint = srv.URL
		for j := 0; j < 2; j++ {
			if _, err := s.Search("music", music.SearchTracks, 0); err != nil {
				t.Fatal(err)
			}
		}
		s.Close()
	}
	if visits.Load() != 1 {
		t.Fatal("visitor IDs not cached")
	}
}
func TestSearchAndLikedPagination(t *testing.T) {
	// 短页和重复页按服务端页码继续，歌曲须带上此前漏填、导致播放找不到音源的 Source。
	var searchPages, likedPages []string
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/x/web-interface/wbi/search/type":
			if q.Get("w_rid") == "" {
				t.Error("unsigned search")
			}
			searchPages = append(searchPages, q.Get("page"))
			switch q.Get("page") {
			case "1":
				reply(w, `{"result":[{"bvid":"BV1xx411c7mD","title":"<em>A</em>","duration":"1:23"},{"bvid":"BV1xx411c7mD"},{"bvid":"invalid"}],"numPages":3}`)
			case "2":
				reply(w, `{"result":[{"bvid":"BV1xx411c7mD"}],"numPages":3}`)
			case "3":
				reply(w, `{"result":[{"bvid":"BV1GJ411x7h7"}],"numPages":3}`)
			}
		case "/x/v3/fav/folder/created/list-all":
			reply(w, `{"list":[{"id":10,"title":"Default"}]}`)
		case "/x/v3/fav/resource/list":
			likedPages = append(likedPages, q.Get("pn"))
			switch q.Get("pn") {
			case "1":
				reply(w, `{"medias":[{"bvid":"BV1xx411c7mD","page":1}],"has_more":true}`)
			case "2":
				reply(w, `{"medias":[],"has_more":true}`)
			case "3":
				reply(w, `{"medias":[{"bvid":"BV1GJ411x7h7","page":1}],"has_more":false}`)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	first, err := s.Search("music", music.SearchTracks, 0)
	if err != nil || len(first.Tracks) != 1 || !first.More || first.Tracks[0].Duration != 83000 || first.Tracks[0].Source != ID {
		t.Fatal("first search page", err)
	}
	second, err := s.Search("music", music.SearchTracks, len(first.Tracks))
	if err != nil || len(second.Tracks) != 1 || second.Tracks[0].ID != testBV2 || second.More {
		t.Fatal("second search page", err)
	}
	if !reflect.DeepEqual(searchPages, []string{"1", "2", "3"}) {
		t.Fatal("wrong search pages", searchPages)
	}
	installSession(t, s, "42")
	p, err := s.Liked(0)
	if err != nil || len(p.Tracks) != 1 || !p.More {
		t.Fatal("first liked page", err)
	}
	p, err = s.Liked(1)
	if err != nil || len(p.Tracks) != 1 || p.Tracks[0].ID != testBV2 || p.More {
		t.Fatal("second liked page", err)
	}
	if !reflect.DeepEqual(likedPages, []string{"1", "2", "3"}) {
		t.Fatal("wrong liked pages", likedPages)
	}
}
func TestMultiPartAlbumPlaylistAndStream(t *testing.T) {
	// The same parts keep the same IDs in albums, playlists, pasted links and signed playback requests.
	var folderPages []string
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/v3/fav/resource/list":
			pn := r.URL.Query().Get("pn")
			folderPages = append(folderPages, pn)
			if pn == "1" {
				reply(w, `{"info":{"id":10,"title":"Folder","media_count":2},"medias":[{"bvid":"BV1xx411c7mD","page":2}],"has_more":true}`)
			} else {
				reply(w, `{"medias":[{"bvid":"BV1GJ411x7h7","page":1,"duration":12}],"has_more":false}`)
			}
		case "/x/player/wbi/playurl":
			q := r.URL.Query()
			if q.Get("cid") != "9007199254740999" || q.Get("w_rid") == "" {
				t.Error("wrong part or missing signature")
			}
			reply(w, `{"dash":{"audio":[{"baseUrl":"https://cdn.example/audio","codecs":"mp4a.40.2","bandwidth":192000}]}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	album, err := s.Album(testBV)
	if err != nil || len(album.Tracks) != 2 {
		t.Fatal("album", err)
	}
	want := []string{testBV, testBV + "|9007199254740999"}
	if album.Tracks[0].ID != want[0] || album.Tracks[1].ID != want[1] || album.Tracks[1].Duration != 70000 {
		t.Fatal("bad parts mapping")
	}
	pl, err := s.Playlist("fav:10")
	if err != nil || len(pl.Tracks) != 3 || pl.Tracks[1].ID != want[1] || pl.TrackCount != 3 {
		t.Fatal("playlist parts", err)
	}
	if !reflect.DeepEqual(folderPages, []string{"1", "2"}) {
		t.Fatal("playlist pagination")
	}
	found, err := s.Search("https://www.bilibili.com/video/"+testBV+"?p=2", music.SearchTracks, 0)
	if err != nil || len(found.Tracks) != 2 || found.Tracks[0].ID != want[1] || found.Tracks[1].ID != want[0] {
		t.Fatal("pasted part", err)
	}
	stream, err := s.Stream(want[1], "high")
	if err != nil || stream.Type != "m4a" || stream.Headers["User-Agent"] != userAgent || stream.Headers["Referer"] != origin {
		t.Fatal("stream", err)
	}
	if _, err = s.Stream(testBV+"|123", "high"); !errors.Is(err, music.ErrUnavailable) {
		t.Fatal("foreign cid accepted")
	}
}
func TestStreamFormatsAndAddresses(t *testing.T) {
	// HE-AAC, previews and unsafe media addresses are refused; AAC-LC quality selects the correct track.
	cases := []struct {
		name, audio, extra string
		want               int
		reason             string
	}{
		{"HE-AAC", `[{"codecs":"mp4a.40.5","baseUrl":"https://cdn.example/a","bandwidth":192000}]`, "", 0, "HE-AAC"},
		{"userinfo", `[{"codecs":"mp4a.40.2","baseUrl":"https://secret@cdn.example/a"}]`, "", 0, ""},
		{"http", `[{"codecs":"mp4a.40.2","baseUrl":"http://cdn.example/a"}]`, "", 0, ""},
		{"empty host", `[{"codecs":"mp4a.40.2","baseUrl":"https:///audio"}]`, "", 0, ""},
		{"preview", `[{"codecs":"mp4a.40.2","baseUrl":"https://cdn.example/a"}]`, `,"is_preview":1`, 0, ""},
		{"standard", `[{"codecs":"mp4a.40.2","baseUrl":"https://cdn.example/a","bandwidth":192000},{"codecs":"mp4a.40.2","base_url":"https://cdn.example/b","bandwidth":132000}]`, "", 132000, ""},
		{"backup", `[{"codecs":"mp4a.40.2","baseUrl":"javascript:alert(1)","backup_url":["https://cdn.example/a"],"bandwidth":132000}]`, "", 132000, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) { reply(w, `{"dash":{"audio":`+c.audio+`}`+c.extra+`}`) })
			stream, err := s.Stream(testBV, "standard")
			if c.want == 0 {
				if stream != nil || !errors.Is(err, music.ErrUnavailable) || !strings.Contains(music.Reason(err), c.reason) {
					t.Fatal("unsupported audio accepted", err)
				}
			} else if err != nil || stream.BitRate != c.want || !validMediaURL(stream.URL) {
				t.Fatal("wrong AAC selected", err)
			}
		})
	}
}
func TestCommentsPagingAndLike(t *testing.T) {
	// Comment pagination preserves large IDs and authenticated likes send CSRF exactly once.
	var pages []string
	var writes atomic.Int32
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/v2/reply":
			pages = append(pages, r.URL.Query().Get("pn"))
			id := "9007199254740993"
			if r.URL.Query().Get("pn") == "2" {
				id = "9007199254740995"
			}
			reply(w, `{"page":{"count":40},"replies":[{"rpid":`+id+`,"member":{"uname":"User"},"content":{"message":"Text"},"ctime":123,"like":2}]}`)
		case "/x/v2/reply/action":
			writes.Add(1)
			r.ParseForm()
			if r.Method != "POST" || r.Form.Get("csrf") != "csrf" || r.Form.Get("rpid") != "9007199254740993" || r.Form.Get("oid") != "9007199254740993" {
				t.Error("invalid comment like")
			}
			reply(w, `{}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	installSession(t, s, "42")
	p, err := s.Comments(testBV, 0)
	if err != nil || !p.More || len(p.Comments) != 1 || p.Comments[0].ID != "9007199254740993" || p.Comments[0].Time != 123000 {
		t.Fatal("comments", err)
	}
	p, err = s.Comments(testBV, 1)
	if err != nil || p.More || len(p.Comments) != 1 || p.Comments[0].ID != "9007199254740995" {
		t.Fatal("second comment page", err)
	}
	if !reflect.DeepEqual(pages, []string{"1", "2"}) {
		t.Fatal("wrong comment pages")
	}
	if err = s.LikeComment(testBV, "9007199254740993", true); err != nil || writes.Load() != 1 {
		t.Fatal("like comment", err)
	}
}
func TestCloseAndSignOutCancelRequests(t *testing.T) {
	// Closing or signing out cancels active HTTP work, drops late results and leaves the instance reusable.
	for _, signout := range []bool{false, true} {
		t.Run(fmt.Sprint(signout), func(t *testing.T) {
			entered := make(chan struct{})
			released := make(chan struct{})
			var first atomic.Bool
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				if first.CompareAndSwap(false, true) {
					close(entered)
					select {
					case <-r.Context().Done():
					case <-released:
					}
				}
				reply(w, `{"tag":[{"value":"suggestion"}]}`)
			})
			done := make(chan error, 1)
			go func() { _, err := s.Suggest("old"); done <- err }()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("request did not start")
			}
			var err error
			if signout {
				err = s.SignOut()
			} else {
				err = s.Close()
			}
			close(released)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case err = <-done:
				if !errors.Is(err, music.ErrSignIn) {
					t.Fatal("old response accepted", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("request not canceled")
			}
			out, err := s.Suggest("new")
			if err != nil || len(out) != 1 {
				t.Fatal("source not reusable", err)
			}
		})
	}
}
func TestOldLoginCannotRestoreSignedOutSession(t *testing.T) {
	// A confirmed QR response arriving after signout must never resurrect the old account on disk.
	entered := make(chan struct{})
	release := make(chan struct{})
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/generate") {
			reply(w, `{"url":"https://passport.bilibili.com/scan","qrcode_key":"key"}`)
			return
		}
		close(entered)
		<-release
		reply(w, `{"code":0,"url":"https://passport.biligame.com/?SESSDATA=old&bili_jct=csrf&DedeUserID=42"}`)
	})
	done := make(chan error, 1)
	go func() { _, err := s.SignIn(); done <- err }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("poll not started")
	}
	if err := s.SignOut(); err != nil {
		t.Fatal(err)
	}
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, music.ErrSignIn) {
			t.Fatal("old login succeeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("login not canceled")
	}
	fresh := New(strings.TrimSuffix(s.path, "/session.json"))
	defer fresh.Close()
	if a, err := fresh.Account(); a != nil || err != nil {
		t.Fatal("session resurrected", err)
	}
}
func TestResponseBoundsAndNoRedirectOrRetry(t *testing.T) {
	// Redirects, oversized/malformed JSON and server errors fail without leaking response text or retrying writes.
	for _, mode := range []string{"redirect", "large", "malformed", "extra", "server error", "write"} {
		t.Run(mode, func(t *testing.T) {
			var requests atomic.Int32
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				switch mode {
				case "redirect":
					w.Header().Set("Location", "https://example.invalid/leak")
					w.WriteHeader(302)
				case "large":
					io.WriteString(w, strings.Repeat("x", responseLimit+1))
				case "malformed":
					io.WriteString(w, "sensitive-secret")
				case "extra":
					io.WriteString(w, `{"code":0,"result":{}} {}`)
				default:
					io.WriteString(w, `{"code":-352,"message":"sensitive-secret"}`)
				}
			})
			var err error
			if mode == "write" {
				installSession(t, s, "42")
				err = s.LikeComment(testBV, "123", true)
			} else {
				_, err = s.Suggest("query")
			}
			if err == nil || strings.Contains(err.Error(), "sensitive-secret") || requests.Load() != 1 {
				t.Fatal("unsafe response handling", err)
			}
		})
	}
}
func TestInvalidInputsAndUnsupportedOperations(t *testing.T) {
	// Invalid identifiers and offsets are rejected and unsupported capabilities never return success.
	s := testSource(t, unexpected(t))
	for _, id := range []string{"", "../foo", "BV1xx411c7mD|0", "BV1xx411c7mD|1|2"} {
		if _, _, e := splitID(id); !errors.Is(e, music.ErrUnavailable) {
			t.Fatal("invalid ID accepted")
		}
	}
	if _, err := s.Search("music", music.SearchTracks, -1); err == nil {
		t.Fatal("negative offset accepted")
	}
	if _, err := s.Playlist("fav:0"); err == nil {
		t.Fatal("invalid folder accepted")
	}
	for _, name := range []string{"lyrics", "like", "isLiked", "postComment", "followArtist", "createPlaylist", "stations", "recent", "saveAlbum", "remotePlay"} {
		if s.Can(name) {
			t.Fatalf("advertised unsupported %s", name)
		}
	}
	if _, err := s.Lyrics(testBV); !errors.Is(err, music.ErrUnsupported) {
		t.Fatal("lyrics did not fail")
	}
	if err := s.Like(testBV, true); !errors.Is(err, music.ErrUnsupported) {
		t.Fatal("like did not fail")
	}
}
func TestConcurrentVisitorPersistence(t *testing.T) {
	// Concurrent visitor initialization and account reads must leave an intact atomic account file.
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) { reply(w, `{"result":[],"numPages":0}`) })
	installSession(t, s, "42")
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Search("music", music.SearchTracks, 0)
			if err != nil {
				errs <- err
			}
			data, err := os.ReadFile(s.path)
			if err == nil {
				var st stored
				err = json.Unmarshal(data, &st)
				if err == nil && st.Session == nil {
					err = fmt.Errorf("session lost")
				}
			}
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
