package soda

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func loginTestSource(t *testing.T, handler http.HandlerFunc) *Source {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	source := New(t.TempDir())
	source.client = server.Client()
	source.client.Timeout = 5 * time.Second
	source.accountEndpoint = server.URL
	t.Cleanup(func() { _ = source.Close() })
	return source
}

func deviceReply(w http.ResponseWriter) {
	_, _ = w.Write([]byte(`{"device_id_str":"123456","install_id_str":"654321"}`))
}
func profileReply(w http.ResponseWriter) {
	_, _ = w.Write([]byte(`{"status_code":0,"my_info":{"id":"456","nickname":"测试账号"}}`))
}

// 网页确认和在线账号核验同时成功才保存，恢复后重新核验，退出只删除本音源会话。
func TestSignInVerifiesPersistsAndSignsOut(t *testing.T) {
	var profiles atomic.Int32
	s := loginTestSource(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/service/2/desktop/device_register/":
			if r.Header.Get("Cookie") != "" {
				t.Error("registration carried account cookies")
			}
			deviceReply(w)
		case "/luna/pc/me":
			profiles.Add(1)
			if r.Header.Get("Cookie") != "sessionid=fixture-session" {
				t.Error("verification missed filtered session")
			}
			profileReply(w)
		default:
			t.Error("unexpected request")
			w.WriteHeader(404)
		}
	})
	s.showSignInPage = func(p music.SignInPage) (string, error) {
		if p.HTML == "" || p.URL != accountOrigin+"/passport/" || p.CookiesOf != accountOrigin+"/" || p.Context == nil || p.Context.Err() != nil {
			t.Fatal("missing isolated browser request")
		}
		if _, err := os.Stat(s.path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("persisted before verification")
		}
		return "sessionid=fixture-session; passport_csrf_token=discard; unrelated=discard", nil
	}
	account, err := s.SignIn()
	if err != nil || account.ID != "456" {
		t.Fatal("sign-in failed", err)
	}
	stat, err := os.Stat(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if stat.Mode().Perm() != 0600 {
		t.Fatalf("session mode %v", stat.Mode().Perm())
	}
	saved, err := os.ReadFile(s.path)
	if err != nil || strings.Contains(string(saved), "discard") {
		t.Fatal("non-session cookies persisted")
	}
	restored := New(strings.TrimSuffix(s.path, "/session.json"))
	restored.client = s.client
	restored.accountEndpoint = s.accountEndpoint
	defer restored.Close()
	account, err = restored.Account()
	if err != nil || account.ID != "456" || profiles.Load() != 2 {
		t.Fatal("restored session was not verified", err)
	}
	if err := restored.SignOut(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("session survived sign-out")
	}
	if a, e := restored.Account(); a != nil || e != nil {
		t.Fatal("signed-out account returned", e)
	}
}

// 回归：网页已返回 Cookie 也不能绕过账号核验，失败不得覆盖之前的有效会话。
func TestSignInFailureKeepsPreviousSession(t *testing.T) {
	for _, mode := range []string{"page", "challenge", "no-session", "business", "invalid-profile", "redirect", "bad-json", "oversized"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			s := loginTestSource(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path == "/service/2/desktop/device_register/" {
					deviceReply(w)
					return
				}
				switch mode {
				case "business":
					_, _ = w.Write([]byte(`{"status_code":2046,"message":"private-ticket"}`))
				case "redirect":
					w.Header().Set("Location", "/private-ticket")
					w.WriteHeader(302)
				case "bad-json":
					_, _ = w.Write([]byte(`private-ticket`))
				case "oversized":
					_, _ = w.Write([]byte(strings.Repeat(" ", accountLimit+1)))
				default:
					_, _ = w.Write([]byte(`{"status_code":0,"my_info":{"id":"0"}}`))
				}
			})
			old := &accountSession{Version: 1, Account: music.Account{ID: "789", Name: "原账号"}, Cookie: "sessionid=fixture-old"}
			if err := s.saveSession(old); err != nil {
				t.Fatal(err)
			}
			s.session = old
			before, _ := os.ReadFile(s.path)
			s.showSignInPage = func(music.SignInPage) (string, error) {
				if mode == "page" {
					return "", errors.New("private-ticket")
				}
				if mode == "challenge" {
					return "", music.ErrSignInChallenge
				}
				if mode == "no-session" {
					return "unrelated=fixture", nil
				}
				return "sessionid=fixture-session", nil
			}
			if _, err := s.SignIn(); !errors.Is(err, music.ErrSignIn) || strings.Contains(err.Error(), "private-ticket") {
				t.Fatal("unsanitized or missing error", err)
			}
			after, _ := os.ReadFile(s.path)
			if string(before) != string(after) || s.session.Account.ID != "789" {
				t.Fatal("failed sign-in replaced previous account")
			}
			expected := int32(2)
			if mode == "page" || mode == "challenge" || mode == "no-session" {
				expected = 1
			}
			if calls.Load() != expected {
				t.Fatal("request redirected or unexpectedly verified")
			}
		})
	}
}

// 回归：退出或切换音源后，迟到的网页结果不能重新保存账号。
func TestSignInCancellationRejectsLateResult(t *testing.T) {
	for _, action := range []string{"close", "signOut"} {
		t.Run(action, func(t *testing.T) {
			var profileCalls atomic.Int32
			s := loginTestSource(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/service/2/desktop/device_register/" {
					deviceReply(w)
					return
				}
				profileCalls.Add(1)
				profileReply(w)
			})
			entered := make(chan context.Context, 1)
			release := make(chan struct{})
			s.showSignInPage = func(p music.SignInPage) (string, error) {
				entered <- p.Context
				<-release
				return "sessionid=fixture-late", nil
			}
			done := make(chan error, 1)
			go func() { _, err := s.SignIn(); done <- err }()
			var ctx context.Context
			select {
			case ctx = <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("page not opened")
			}
			var err error
			if action == "close" {
				err = s.Close()
			} else {
				err = s.SignOut()
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-ctx.Done():
			default:
				t.Fatal("page context not canceled")
			}
			close(release)
			select {
			case err := <-done:
				if !errors.Is(err, music.ErrSignIn) {
					t.Fatal("late sign-in accepted", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("sign-in stuck")
			}
			if _, err := os.Stat(s.path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("late session persisted")
			}
			if profileCalls.Load() != 0 {
				t.Fatal("late session made account request")
			}
		})
	}
}

// 账号恢复时拒绝与保存账号不一致的在线身份，公开曲库请求不携带账号 Cookie。
func TestAccountMismatchAndPublicCookieIsolation(t *testing.T) {
	s := loginTestSource(t, func(w http.ResponseWriter, r *http.Request) { profileReply(w) })
	s.session = &accountSession{Version: 1, Account: music.Account{ID: "789"}, Cookie: "sessionid=fixture"}
	if _, err := s.Account(); !errors.Is(err, music.ErrSignIn) {
		t.Fatal("mismatched account accepted", err)
	}
	public := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("public request leaked session")
		}
		_, _ = w.Write([]byte(`{"lyric":{"content":"[00:01]public"}}`))
	}))
	defer public.Close()
	s.endpoint = public.URL
	s.client = public.Client()
	if _, err := s.Lyrics("1"); err != nil {
		t.Fatal(err)
	}
}

// 恶意 Cookie 头不允许注入请求头，重复身份字段也不被接受。
func TestSessionCookieValidation(t *testing.T) {
	for _, header := range []string{"", "sessionid=", "sessionid=a\r\nSecret: x", "sessionid=a; sessionid=b", "unrelated=a"} {
		if _, err := sessionCookies(header); !errors.Is(err, music.ErrSignIn) {
			t.Fatal("invalid cookie accepted")
		}
	}
}
