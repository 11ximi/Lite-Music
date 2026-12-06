package netease

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func accountOf(v any) *music.Account {
	p := obj(v)
	id := str(p["userId"])
	if !validID(id) {
		return nil
	}
	name := str(p["nickname"])
	if name == "" {
		name = i18n.T("NetEase listener")
	}
	return &music.Account{ID: id, Name: name, ImageURL: image(p["avatarUrl"])}
}

func (s *Source) SignIn() (*music.Account, error) {
	s.mu.Lock()
	if s.flight != nil {
		flight := s.flight
		s.mu.Unlock()
		<-flight.done
		if flight.account == nil {
			return nil, flight.err
		}
		a := *flight.account
		return &a, flight.err
	}
	if s.initErr != nil {
		err := s.initErr
		s.mu.Unlock()
		return nil, err
	}
	s.generation++
	gen := s.generation
	ctx, cancel := context.WithTimeout(s.ctx, s.loginTimeout)
	flight := &loginFlight{done: make(chan struct{}), cancel: cancel}
	s.flight = flight
	s.mu.Unlock()
	account, err := s.login(ctx, gen)
	cancel()
	s.mu.Lock()
	if account != nil {
		// 成功提交也推进代数，使登录期间仍使用旧账号的请求失效。
		gen++
	}
	if gen != s.generation {
		account = nil
		err = music.Fail(music.ErrSignIn, i18n.T("This sign-in was canceled"))
	}
	flight.account, flight.err = account, err
	if s.flight == flight {
		s.flight = nil
	}
	close(flight.done)
	s.mu.Unlock()
	return account, err
}

func (s *Source) showPrompt(gen uint64, p music.SignInPrompt) {
	s.mu.Lock()
	show := s.prompt
	current := s.generation == gen
	s.mu.Unlock()
	if current && show != nil {
		show(p)
	}
}

func (s *Source) login(ctx context.Context, gen uint64) (*music.Account, error) {
	jar := map[string]string{}
	opt := requestOptions{jar: jar, ctx: ctx, generation: &gen}
	body, err := s.api("/api/login/qrcode/unikey", object{"type": 3}, opt)
	if err != nil {
		return nil, err
	}
	key := str(body["unikey"])
	if key == "" {
		return nil, errors.New(i18n.T("NetEase did not return a sign-in QR code"))
	}
	qr := origin + "/login?codekey=" + url.QueryEscape(key)
	s.showPrompt(gen, music.SignInPrompt{QR: qr, Text: i18n.T("Scan with the NetEase Cloud Music app and confirm on your phone")})
	timer := time.NewTicker(s.pollInterval)
	defer timer.Stop()
	opt.codes = []int64{800, 801, 802, 803}
	for {
		select {
		case <-ctx.Done():
			return nil, music.Fail(music.ErrSignIn, i18n.T("QR sign-in was canceled or timed out. Please try again"))
		case <-timer.C:
		}
		body, err = s.api("/api/login/qrcode/client/login", object{"key": key, "type": 3}, opt)
		if err != nil {
			return nil, err
		}
		switch number(body["code"]) {
		case 800:
			return nil, music.Fail(music.ErrSignIn, i18n.T("The QR code expired. Please sign in again"))
		case 801:
			s.showPrompt(gen, music.SignInPrompt{QR: qr, Text: i18n.T("Waiting for the NetEase Cloud Music app to scan")})
		case 802:
			s.showPrompt(gen, music.SignInPrompt{QR: qr, Text: i18n.T("Scanned. Please confirm sign-in on your phone")})
		case 803:
			opt.codes = nil
			body, err = s.api("/api/w/nuser/account/get", nil, opt)
			if err != nil {
				return nil, err
			}
			account := accountOf(body["profile"])
			if account == nil || jar["MUSIC_U"] == "" {
				return nil, music.Fail(music.ErrSignIn, i18n.T("Could not obtain a session. Please sign in again"))
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if gen != s.generation || ctx.Err() != nil {
				return nil, music.Fail(music.ErrSignIn, i18n.T("This sign-in was canceled"))
			}
			if err = s.saveLocked(stored{DeviceID: s.state.DeviceID, Session: &session{Account: *account, Cookies: cloneCookies(jar)}}); err != nil {
				return nil, err
			}
			s.generation++
			return account, nil
		default:
			return nil, errors.New(i18n.T("NetEase returned an unknown QR sign-in status"))
		}
	}
}

func (s *Source) Account() (*music.Account, error) {
	_, gen, err := s.accountSnapshot()
	if errors.Is(err, music.ErrSignIn) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	body, err := s.api("/api/w/nuser/account/get", nil, requestOptions{auth: true, generation: &gen})
	if errors.Is(err, music.ErrSignIn) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	account := accountOf(body["profile"])
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.generation || s.state.Session == nil {
		return nil, nil
	}
	if account == nil {
		s.generation++
		s.state.Session = nil
		return nil, s.saveLocked(s.state)
	}
	next := *s.state.Session
	next.Account = *account
	if err = s.saveLocked(stored{DeviceID: s.state.DeviceID, Session: &next}); err != nil {
		return nil, err
	}
	return account, nil
}
