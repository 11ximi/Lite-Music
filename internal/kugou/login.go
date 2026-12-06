package kugou

import (
	"context"
	"net/url"
	"path/filepath"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func (s *Source) show(gen uint64, qr, text string) {
	s.mu.Lock()
	f := s.prompt
	valid := s.generation == gen
	s.mu.Unlock()
	if valid && f != nil {
		f(music.SignInPrompt{QR: qr, Text: text})
	}
}
func (s *Source) SignIn() (*music.Account, error) {
	s.mu.Lock()
	if f := s.flight; f != nil {
		s.mu.Unlock()
		<-f.done
		if f.account == nil {
			return nil, f.err
		}
		a := *f.account
		return &a, f.err
	}
	if s.initErr != nil {
		e := s.initErr
		s.mu.Unlock()
		return nil, e
	}
	s.resetLocked()
	gen := s.generation
	ctx, cancel := context.WithTimeout(s.ctx, s.loginTimeout)
	f := &loginFlight{done: make(chan struct{})}
	s.flight = f
	s.mu.Unlock()
	sess, err := s.login(ctx, gen)
	s.mu.Lock()
	defer s.mu.Unlock()
	defer cancel()
	var a *music.Account
	if gen != s.generation || ctx.Err() != nil {
		err = music.Fail(music.ErrSignIn, i18n.T("This sign-in was canceled"))
	} else if sess != nil {
		next := s.state
		next.Session = sess
		if err = atomicJSON(filepath.Join(s.dir, "session.json"), next); err == nil {
			s.state = next
			account := sess.Account
			a = &account
			// Persisting the new account and invalidating old requests are one locked operation.
			s.resetLocked()
		}
	}
	f.account, f.err = a, err
	if s.flight == f {
		s.flight = nil
	}
	close(f.done)
	return a, err
}
func (s *Source) login(ctx context.Context, gen uint64) (*session, error) {
	r, err := s.request(ctx, gen, s.loginEndpoint, "/v2/qrcode", "", object{"appid": 1001, "type": 1, "plat": 4, "qrcode_txt": "https://h5.kugou.com/apps/loginQRCode/html/index.html?appid=1005&", "srcappid": 2919}, nil, true, false)
	if err != nil {
		return nil, err
	}
	key := str(obj(r["data"])["qrcode"])
	if key == "" {
		return nil, music.Fail(music.ErrSignIn, i18n.T("Could not start the sign-in, try again"))
	}
	qr := "https://h5.kugou.com/apps/loginQRCode/html/index.html?qrcode=" + url.QueryEscape(key)
	s.show(gen, qr, i18n.T("Open the KuGou Music app and scan this code to sign in"))
	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, music.Fail(music.ErrSignIn, i18n.T("QR sign-in was canceled or timed out. Please try again"))
		case <-ticker.C:
		}
		s.mu.Lock()
		dev := s.state.Dev
		s.mu.Unlock()
		r, err = s.request(ctx, gen, s.loginEndpoint, "/v2/get_userinfo_qrcode", "", object{"plat": 4, "appid": 1005, "srcappid": 2919, "qrcode": key, "dev": dev}, nil, true, false)
		if err != nil {
			return nil, err
		}
		d := obj(r["data"])
		switch number(d["status"]) {
		case 0:
			return nil, music.Fail(music.ErrSignIn, i18n.T("The QR code expired, try signing in again"))
		case 1:
			s.show(gen, qr, i18n.T("Waiting for the KuGou Music app to scan"))
		case 2, 3:
			s.show(gen, qr, i18n.T("Scanned. Please confirm sign-in in the KuGou app"))
		case 4:
			token, uid := str(d["token"]), str(d["userid"])
			if token == "" || !numericID(uid) {
				return nil, music.Fail(music.ErrSignIn, i18n.T("Sign-in succeeded but no ticket came back, try again"))
			}
			name := str(d["nickname"])
			if name == "" {
				name = i18n.Tf("KuGou %s", uid)
			}
			return &session{Account: music.Account{ID: uid, Name: name}, Token: token}, nil
		default:
			return nil, music.Fail(music.ErrSignIn, i18n.T("KuGou returned an unknown QR sign-in status"))
		}
	}
}
