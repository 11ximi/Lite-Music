package bilibili

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestReplacementLoginRejectsLateAccountResponse(t *testing.T) {
	// A late old-account nav response, even from a transport ignoring cancellation, cannot erase a replacement account.
	for _, expired := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "expired"}[expired], func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/x/frontend/finger/spi":
					reply(w, `{"b_3":"B3","b_4":"B4"}`)
				case "/x/passport-login/web/qrcode/generate":
					reply(w, `{"url":"https://passport.bilibili.com/scan","qrcode_key":"key"}`)
				case "/x/passport-login/web/qrcode/poll":
					reply(w, `{"code":0,"url":"https://passport.biligame.com/?SESSDATA=new&bili_jct=newcsrf&DedeUserID=2"}`)
				case "/x/web-interface/nav":
					c, _ := r.Cookie("SESSDATA")
					if c != nil && c.Value == "session%2Csecret" {
						close(entered)
						<-release
						if expired {
							w.Write([]byte(`{"code":-101,"data":{"isLogin":false}}`))
						} else {
							reply(w, `{"isLogin":true,"mid":1,"uname":"Old"}`)
						}
						return
					}
					reply(w, `{"isLogin":true,"mid":2,"uname":"New"}`)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(500)
				}
			}))
			defer srv.Close()
			s := New(t.TempDir())
			defer s.Close()
			s.client = srv.Client()
			s.endpoint = srv.URL
			s.passport = srv.URL
			s.pollInterval = time.Millisecond
			base := s.client.Transport
			s.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
				c, _ := r.Cookie("SESSDATA")
				if r.URL.Path == "/x/web-interface/nav" && c != nil && c.Value == "session%2Csecret" {
					r = r.Clone(context.WithoutCancel(r.Context()))
				}
				return base.RoundTrip(r)
			})
			installSession(t, s, "1")
			oldDone := make(chan error, 1)
			go func() {
				a, err := s.Account()
				if a != nil {
					err = errors.New("old account returned")
				}
				oldDone <- err
			}()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("old account request did not start")
			}
			a, err := s.SignIn()
			close(release)
			if err != nil || a == nil || a.ID != "2" {
				t.Fatal("replacement login failed", err)
			}
			select {
			case err = <-oldDone:
				if !errors.Is(err, music.ErrSignIn) {
					t.Fatal("late response not rejected", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("late request did not finish")
			}
			o, err := s.begin(true)
			if err != nil || o.account.ID != "2" || o.cookies["SESSDATA"] != "new" {
				t.Fatal("new account overwritten", err)
			}
		})
	}
}
func TestCloseCancelsLoginAndAllowsNewAttempt(t *testing.T) {
	// Close aborts a waiting QR login and the same instance can start another login afterwards.
	var generated atomic.Int32
	prompted := make(chan struct{}, 1)
	s := testSource(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/generate") {
			generated.Add(1)
			reply(w, `{"url":"https://passport.bilibili.com/scan","qrcode_key":"key"}`)
		} else {
			reply(w, `{"code":86038}`)
		}
	})
	s.pollInterval = time.Hour
	s.OnSignInPrompt(func(p music.SignInPrompt) {
		if p.QR != "" {
			select {
			case prompted <- struct{}{}:
			default:
			}
		}
	})
	done := make(chan error, 1)
	go func() { _, err := s.SignIn(); done <- err }()
	select {
	case <-prompted:
	case <-time.After(5 * time.Second):
		t.Fatal("QR not shown")
	}
	s.Close()
	select {
	case err := <-done:
		if !errors.Is(err, music.ErrSignIn) {
			t.Fatal("login not canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("login still waiting")
	}
	s.pollInterval = time.Millisecond
	if _, err := s.SignIn(); !errors.Is(err, music.ErrSignIn) {
		t.Fatal("second QR attempt", err)
	}
	if generated.Load() != 2 {
		t.Fatal("source not reusable for login")
	}
}
