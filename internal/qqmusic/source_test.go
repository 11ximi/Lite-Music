package qqmusic

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func testSource(t *testing.T, h http.HandlerFunc) *Source {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	s := New(t.TempDir(), nil)
	s.endpoint = server.URL
	t.Cleanup(func() { s.Close() })
	return s
}
func reply(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
func moduleRequest(t *testing.T, r *http.Request) (string, object) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(r.URL.Query().Get("data")))
	dec.UseNumber()
	var data object
	if e := dec.Decode(&data); e != nil {
		t.Error(e)
	}
	for k, v := range data {
		if k != "comm" {
			return k, obj(v)
		}
	}
	return "", nil
}
func moduleReply(w http.ResponseWriter, k string, data object) {
	reply(w, object{"code": 0, k: object{"code": 0, "data": data}})
}
func loginAs(t *testing.T, s *Source, cookie string) {
	t.Helper()
	s.showSignInPage = func(p music.SignInPage) (string, error) {
		if p.URL != origin || p.CookiesOf != origin || len(p.Until) != 2 || p.UserAgent != userAgent {
			t.Error("incorrect sign-in page")
		}
		return cookie, nil
	}
	if _, e := s.SignIn(); e != nil {
		t.Fatal(e)
	}
}
func TestHashAndCookies(t *testing.T) {
	// 哈希及 Cookie 解码保留认证参数。
	if hash33("") != 5381 || hash33("abc") != 193485963 || hash33("😀") != 7743522 {
		t.Fatal("hash33 mismatch")
	}
	c, e := parseCookies("uin=o000123; qm_keyst=a%2Bb; qqmusic_key=other; tmeLoginType=2")
	if e != nil || uin(c) != "123" || c["qm_keyst"] != "a+b" || c["qqmusic_key"] != "other" {
		t.Fatal("cookie mapping failed", e)
	}
	for _, bad := range []string{"uin=123", "uin=x; qm_keyst=k", "uin=1; qm_keyst=%0a"} {
		if _, e = parseCookies(bad); e == nil {
			t.Fatal("accepted invalid cookies")
		}
	}
}

// 网页搜索签名须与 QQ 音乐页面使用的 zzc 算法一致，否则搜索会被风控拒绝。
func TestWebSign(t *testing.T) {
	if got := webSign("123"); got != "zzcec1b555gzqzg7laztguyjl2bu20r6x1w50c55f60" {
		t.Fatalf("webSign = %q", got)
	}
}

func TestLoginPersistenceAndFailure(t *testing.T) {
	// 验证后安全保存登录状态，切换失败保留原账号。
	reject := false
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if reject {
			reply(w, object{"code": 1})
			return
		}
		if r.URL.Query().Get("userid") != "123" || r.URL.Query().Get("g_tk_new_20200303") != fmt.Sprint(hash33("secret")) {
			t.Error("wrong profile auth")
		}
		c, e := r.Cookie("qm_keyst")
		if e != nil || c.Value != "secret" {
			t.Error("missing cookie")
		}
		reply(w, object{"code": 0, "data": object{"creator": object{"nick": "Listener", "headpic": "https://example.org/a"}}})
	})
	loginAs(t, s, "uin=o00123; qm_keyst=secret; qqmusic_key=other; tmeLoginType=2")
	info, e := os.Stat(s.path)
	if e != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatal("insecure session", e)
	}
	restored := New(strings.TrimSuffix(s.path, "/session.json"), nil)
	defer restored.Close()
	a, e := restored.Account()
	if e != nil || a == nil || a.ID != "123" || a.Name != "Listener" {
		t.Fatal("session not restored", e)
	}
	reject = true
	if _, e = s.SignIn(); e == nil {
		t.Fatal("unverified login accepted")
	}
	a, _ = s.Account()
	if a == nil || a.ID != "123" {
		t.Fatal("failed login overwrote account")
	}
	if e = s.SignOut(); e != nil {
		t.Fatal(e)
	}
	a, _ = New(strings.TrimSuffix(s.path, "/session.json"), nil).Account()
	if a != nil {
		t.Fatal("sign-out not persisted")
	}
}

// 停用音源必须取消应用注入的登录窗口；此前只取消账号处理，网页仍等待到超时。
func TestCloseCancelsInjectedLoginPage(t *testing.T) {
	entered := make(chan music.SignInPage, 1)
	pageDone := make(chan struct{})
	s := New(t.TempDir(), func(p music.SignInPage) (string, error) {
		entered <- p
		if p.Context == nil {
			close(pageDone)
			return "", errors.New("missing sign-in context")
		}
		<-p.Context.Done()
		close(pageDone)
		return "", p.Context.Err()
	})
	defer s.Close()
	done := make(chan error, 1)
	go func() { _, err := s.SignIn(); done <- err }()
	p := <-entered
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if p.Context == nil {
		t.Fatal("the application login page has no cancellation context")
	}
	select {
	case <-pageDone:
	case <-time.After(2 * time.Second):
		t.Fatal("closing the source did not close its login page")
	}
	if err := <-done; !errors.Is(err, music.ErrSignIn) {
		t.Fatalf("unexpected login result: %v", err)
	}
}

// 未注入登录窗口时返回可处理的登录错误，读取音源无需全局初始化。
func TestSignInWithoutPage(t *testing.T) {
	s := New(t.TempDir(), nil)
	defer s.Close()
	if _, err := s.SignIn(); !errors.Is(err, music.ErrSignIn) {
		t.Fatalf("unexpected login result: %v", err)
	}
}

func TestSignOutDiscardsLateLogin(t *testing.T) {
	// 退出后迟到的登录页面结果不能恢复账号，关闭后实例可复用。
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		reply(w, object{"code": 0, "data": object{"creator": object{"nick": "Listener"}}})
	})
	entered, release := make(chan struct{}), make(chan struct{})
	s.showSignInPage = func(music.SignInPage) (string, error) { close(entered); <-release; return "uin=1; qm_keyst=k", nil }
	done := make(chan error, 1)
	go func() { _, e := s.SignIn(); done <- e }()
	<-entered
	if e := s.SignOut(); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		if !errors.Is(e, music.ErrSignIn) {
			t.Fatal("login not canceled", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("login blocked")
	}
	close(release)
	s.Close()
	loginAs(t, s, "uin=2; qm_keyst=k")
	a, _ := s.Account()
	if a == nil || a.ID != "2" {
		t.Fatal("source not reusable")
	}
}
func TestCloseCancelsRequests(t *testing.T) {
	// 关闭取消在途请求并丢弃其响应。
	entered := make(chan struct{})
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) { close(entered); <-r.Context().Done() })
	done := make(chan error, 1)
	go func() { _, e := s.Search("q", music.SearchTracks, 0); done <- e }()
	<-entered
	s.Close()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("canceled request succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("request not canceled")
	}
}
func TestSearchPagingAndMediaMapping(t *testing.T) {
	// 搜索须保留分页、完整 ID 和来源标识；此前漏掉 Source 导致点播时找不到音源。
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/musics.fcg":
			if !strings.HasPrefix(r.URL.Query().Get("sign"), "zzc") {
				t.Error("search request was not signed")
			}
			k, m := moduleRequest(t, r)
			p := obj(m["param"])
			if number(p["page_num"]) != 2 || number(p["num_per_page"]) != 30 || str(p["query"]) != "q" || number(p["search_type"]) != 0 || len(str(p["searchid"])) != 37 {
				t.Error("wrong search request")
			}
			song := object{"list": []any{object{"songmid": "songMid", "songname": "Song", "media_mid": "mediaMid", "albummid": "albumMid", "interval": 123, "singer": []any{object{"mid": "artistMid", "name": "Singer"}}}}}
			moduleReply(w, k, object{"body": object{"song": song}, "meta": object{"sum": 61}})
		case "/cgi-bin/musicu.fcg":
			k, m := moduleRequest(t, r)
			p := obj(m["param"])
			if str(rows(p["filename"])[0]) != "RS03mediaMid.mp3" {
				t.Error("media mid lost")
			}
			moduleReply(w, k, object{"midurlinfo": []any{object{"purl": "RS03mediaMid.mp3?vkey=private"}}, "sip": []string{"https://audio.example/"}})
		case "/soso/fcgi-bin/client_music_search_songlist":
			if r.URL.Query().Get("page_no") != "1" {
				t.Error("wrong playlist page")
			}
			fmt.Fprint(w, `{"code":0,"data":{"list":[{"dissid":9007199254740993,"dissname":"List"}]}}`)
		default:
			t.Error("unexpected path")
			w.WriteHeader(404)
		}
	})
	r, e := s.Search("q", music.SearchTracks, 30)
	if e != nil || len(r.Tracks) != 1 || !r.More || r.Tracks[0].Duration != 123000 || r.Tracks[0].Source != ID || r.Tracks[0].Artists[0].ID != "ar:artistMid:Singer" {
		t.Fatal("search mapping failed", e)
	}
	p, e := s.Search("q", music.SearchPlaylists, 20)
	if e != nil || p.Playlists[0].ID != "9007199254740993" {
		t.Fatal("large ID corrupted", e)
	}
	stream, e := s.Stream("songMid", "high")
	if e != nil || stream.Quality != "high" {
		t.Fatal("stream failed", e)
	}
	if _, e = s.Search("q", music.SearchTracks, -1); e == nil {
		t.Fatal("negative offset accepted")
	}
	if _, e = s.Album("../escape"); e == nil {
		t.Fatal("invalid mid accepted")
	}
}

// 搜索偶发 2001 风控码时换搜索 ID 重试一次，避免把可恢复的风控当成搜索失败。
func TestSearchRetriesRejectedRequest(t *testing.T) {
	n := 0
	var ids []string
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		k, m := moduleRequest(t, r)
		if m["module"] != "music.search.SearchCgiService" {
			t.Error("unexpected request")
			return
		}
		ids = append(ids, str(obj(m["param"])["searchid"]))
		n++
		if n == 1 {
			reply(w, object{"code": 0, k: object{"code": 2001}})
			return
		}
		song := object{"list": []any{object{"songmid": "songMid", "songname": "Song"}}}
		moduleReply(w, k, object{"body": object{"song": song}, "meta": object{"sum": 1}})
	})
	r, e := s.Search("q", music.SearchTracks, 0)
	if e != nil || len(r.Tracks) != 1 || r.More {
		t.Fatalf("retry failed: %v %+v", e, r)
	}
	if n != 2 || ids[0] == ids[1] {
		t.Fatalf("requests=%d ids=%v", n, ids)
	}
}

func TestStreamLooksUpMissingMediaMid(t *testing.T) {
	// 搜索结果缺少 media mid 时，播放须先补全文件标识，避免向 vkey 请求错误的文件。
	looked := false
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		k, m := moduleRequest(t, r)
		switch m["method"] {
		case "CgiGetTrackInfo":
			looked = true
			moduleReply(w, k, object{"tracks": []any{object{"file": object{"media_mid": "mediaMid"}}}})
		case "CgiGetVkey":
			if f := str(rows(obj(m["param"])["filename"])[0]); f != "RS02mediaMid.mp3" {
				t.Errorf("vkey filename %q", f)
			}
			moduleReply(w, k, object{"midurlinfo": []any{object{"purl": "RS02mediaMid.mp3?vkey=private"}}, "sip": []string{"https://audio.example/"}})
		default:
			t.Error("unexpected module", m["method"])
			w.WriteHeader(404)
		}
	})
	stream, e := s.Stream("song", "standard")
	if e != nil || stream.URL != "https://audio.example/RS02mediaMid.mp3?vkey=private" {
		t.Fatal("stream failed", e)
	}
	if !looked {
		t.Fatal("media mid not looked up")
	}
}
func TestStreamFallsBackTo128k(t *testing.T) {
	// 高音质或无损受限时回退 RS02，并报告实际 128k 音质。
	cases := []struct {
		name, quality, firstPrefix, firstPurl string
	}{
		{"high empty", "high", "RS03", ""},
		{"lossless wrong prefix", "lossless", "RS01", "RS02song.mp3"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requests := []string{}
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				k, m := moduleRequest(t, r)
				if str(m["method"]) == "CgiGetTrackInfo" {
					moduleReply(w, k, object{"tracks": []any{}})
					return
				}
				requests = append(requests, str(rows(obj(m["param"])["filename"])[0]))
				purl := c.firstPurl
				if str(rows(obj(m["param"])["filename"])[0]) == "RS02song.mp3" {
					purl = "RS02song.mp3?vkey=private"
				}
				moduleReply(w, k, object{"midurlinfo": []any{object{"purl": purl}}, "sip": []string{"https://audio.example/"}})
			})
			stream, e := s.Stream("song", c.quality)
			if e != nil || stream.Quality != "standard" || stream.URL != "https://audio.example/RS02song.mp3?vkey=private" {
				t.Fatal("fallback failed", e)
			}
			if len(requests) != 2 || requests[1] != "RS02song.mp3" {
				t.Fatal("unexpected quality chain", requests)
			}
		})
	}
}
func TestStreamRejectsTrialsAndUnsafeURLs(t *testing.T) {
	// 拒绝试听标记、替换文件及危险 CDN 地址。
	cases := []struct {
		purl, sip string
		meta      object
	}{{"C400song.mp3", "https://audio.example/", nil}, {"RS02song.mp3?end=60000", "https://audio.example/", nil}, {"RS02song.mp3", "https://audio.example/", object{"is_trial": 1}}, {"RS02song.mp3", "http://audio.example/", nil}, {"//evil.example/RS02song.mp3", "https://audio.example/", nil}, {"https://user:pass@audio.example/RS02song.mp3", "https://audio.example/", nil}, {"RS02song.mp3", "https:///", nil}}
	for i, c := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				k, m := moduleRequest(t, r)
				if str(m["method"]) == "CgiGetTrackInfo" {
					moduleReply(w, k, object{"tracks": []any{}})
					return
				}
				m = object{"purl": c.purl}
				for k, v := range c.meta {
					m[k] = v
				}
				moduleReply(w, k, object{"midurlinfo": []any{m}, "sip": []string{c.sip}})
			})
			if stream, e := s.Stream("song", "standard"); stream != nil || !errors.Is(e, music.ErrUnavailable) {
				t.Fatal("restricted stream accepted", e)
			}
		})
	}
}
func TestLyricsTranslationAndFallback(t *testing.T) {
	// 保留翻译歌词，模块无歌词时改用公开 CGI。
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprint(fallback), func(t *testing.T) {
			encode := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
			data := object{"lyric": encode("[00:01.00]Words"), "trans": encode("[00:01.00]Translation")}
			s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "musicu") {
					k, _ := moduleRequest(t, r)
					if fallback {
						moduleReply(w, k, object{})
					} else {
						moduleReply(w, k, data)
					}
				} else {
					reply(w, data)
				}
			})
			l, e := s.Lyrics("song")
			if e != nil || l.LRC != "[00:01.00]Words" || l.Translation != "[00:01.00]Translation" {
				t.Fatal("lyric mapping failed", e)
			}
		})
	}
}
func TestLikedAndPlaylistPages(t *testing.T) {
	// 收藏和歌单保留数字 ID、分页偏移及嵌套歌曲信息。
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "profile") {
			reply(w, object{"code": 0, "data": object{"creator": object{"nick": "Listener"}, "mymusic": []any{object{"title": "I Like", "jumpurl": "https://y.qq.com/taoge.html?id=9007199254740993"}}}})
			return
		}
		k, m := moduleRequest(t, r)
		p := obj(m["param"])
		if str(p["disstid"]) != "9007199254740993" {
			t.Error("playlist id rounded")
		}
		offset := number(p["song_begin"])
		list := []any{object{"songinfo": object{"mid": "song", "name": "Song"}}}
		if offset > 0 {
			list = nil
		}
		moduleReply(w, k, object{"dirinfo": object{"title": "List"}, "songlist": list, "total_song_num": 2})
	})
	loginAs(t, s, "uin=1; qm_keyst=k")
	p, e := s.Liked(0)
	if e != nil || len(p.Tracks) != 1 || !p.More {
		t.Fatal("liked mapping failed", e)
	}
	pl, e := s.Playlist("9007199254740993")
	if e != nil || len(pl.Tracks) != 1 || pl.TrackCount != 2 {
		t.Fatal("playlist pagination failed", e)
	}
}
