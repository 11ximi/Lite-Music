package bilibili

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

func (s *Source) showPrompt(o operation, p music.SignInPrompt) {
	s.mu.Lock()
	show := s.prompt
	current := o.gen == s.generation && o.ctx.Err() == nil
	s.mu.Unlock()
	if current && show != nil {
		show(p)
	}
}
func (s *Source) SignIn() (*music.Account, error) {
	s.mu.Lock()
	if s.flight != nil {
		f := s.flight
		s.mu.Unlock()
		<-f.done
		if f.account == nil {
			return nil, f.err
		}
		a := *f.account
		return &a, f.err
	}
	if s.initErr != nil {
		err := s.initErr
		s.mu.Unlock()
		return nil, err
	}
	s.invalidateLocked()
	ctx, cancel := context.WithTimeout(s.ctx, s.loginTimeout)
	o := operation{ctx: ctx, gen: s.generation, cookies: map[string]string{}}
	f := &loginFlight{done: make(chan struct{}), cancel: cancel}
	s.flight = f
	s.mu.Unlock()
	a, err := s.login(o)
	s.mu.Lock()
	if o.gen != s.generation || ctx.Err() != nil {
		a = nil
		err = canceled()
	}
	if err == nil && a != nil {
		next := s.state
		next.Session = &session{Account: *a, Cookies: sessionCookies(o.cookies)}
		err = s.saveLocked(next)
		if err == nil {
			s.invalidateLocked()
		} else {
			a = nil
		}
	}
	f.account, f.err = a, err
	if s.flight == f {
		s.flight = nil
	}
	close(f.done)
	s.mu.Unlock()
	cancel()
	return a, err
}
func (s *Source) login(o operation) (*music.Account, error) {
	if err := s.visitor(o); err != nil {
		return nil, err
	}
	s.showPrompt(o, music.SignInPrompt{Text: i18n.T("Getting a QR code from Bilibili")})
	d, _, err := s.request(o, s.passport, "/x/passport-login/web/qrcode/generate", nil, false, false)
	if err != nil {
		return nil, err
	}
	qr, key := str(d["url"]), str(d["qrcode_key"])
	u, e := url.Parse(qr)
	if e != nil || u.Scheme != "https" || u.Hostname() != "passport.bilibili.com" || u.User != nil || key == "" {
		return nil, music.Fail(music.ErrSignIn, i18n.T("Bilibili did not return a valid sign-in QR code"))
	}
	s.showPrompt(o, music.SignInPrompt{QR: qr, Text: i18n.T("Scan with the Bilibili app, then confirm on your phone")})
	ticker := time.NewTicker(s.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-o.ctx.Done():
			return nil, canceled()
		case <-ticker.C:
		}
		d, res, err := s.request(o, s.passport, "/x/passport-login/web/qrcode/poll", values("qrcode_key", key), false, false)
		if err != nil {
			return nil, err
		}
		status, valid := statusNumber(d["code"])
		if !valid {
			return nil, music.Fail(music.ErrSignIn, i18n.T("Bilibili returned an unknown QR sign-in status"))
		}
		switch status {
		case 86101:
			s.showPrompt(o, music.SignInPrompt{QR: qr, Text: i18n.T("Waiting for the Bilibili app to scan")})
		case 86090:
			s.showPrompt(o, music.SignInPrompt{QR: qr, Text: i18n.T("Scanned. Please confirm sign-in on your phone")})
		case 86038:
			s.showPrompt(o, music.SignInPrompt{QR: qr, Text: i18n.T("The QR code expired. Please sign in again")})
			return nil, music.Fail(music.ErrSignIn, i18n.T("The QR code expired. Please sign in again"))
		case 0:
			for k, v := range takeCookies(str(d["url"]), res) {
				o.cookies[k] = v
			}
			if !validSession(o.cookies) {
				return nil, music.Fail(music.ErrSignIn, i18n.T("Could not obtain a Bilibili session. Please sign in again"))
			}
			nav, _, err := s.request(o, s.endpoint, "/x/web-interface/nav", nil, false, false)
			if err != nil {
				return nil, err
			}
			a := accountOf(nav)
			if a == nil || a.ID != o.cookies["DedeUserID"] {
				return nil, music.Fail(music.ErrSignIn, i18n.T("Bilibili did not accept that sign-in. Please try again"))
			}
			s.showPrompt(o, music.SignInPrompt{Text: i18n.T("Signed in to Bilibili")})
			return a, nil
		default:
			return nil, music.Fail(music.ErrSignIn, i18n.T("Bilibili returned an unknown QR sign-in status"))
		}
	}
}

// Preserve percent encoding, as browsers do: decoding SESSDATA can change its meaning.
func takeCookies(address string, res *http.Response) map[string]string {
	out := map[string]string{}
	if u, e := url.Parse(address); e == nil {
		for _, p := range strings.Split(u.RawQuery, "&") {
			k, v, ok := strings.Cut(p, "=")
			if ok {
				out[k] = v
			}
		}
	}
	if res != nil {
		for _, c := range res.Cookies() {
			if c.MaxAge >= 0 {
				out[c.Name] = c.Value
			} else {
				delete(out, c.Name)
			}
		}
	}
	return sessionCookies(out)
}
func accountOf(d object) *music.Account {
	id := str(d["mid"])
	if !flag(d["isLogin"]) || !validNumber(id) {
		return nil
	}
	name := clean(str(d["uname"]))
	if name == "" {
		name = i18n.T("Bilibili listener")
	}
	return &music.Account{ID: id, Name: name, ImageURL: image(d["face"]), Page: "following"}
}
func (s *Source) Account() (*music.Account, error) {
	o, err := s.begin(false)
	if err != nil {
		return nil, err
	}
	if o.account == nil {
		return nil, nil
	}
	d, _, err := s.request(o, s.endpoint, "/x/web-interface/nav", nil, false, true)
	if err != nil {
		return nil, err
	}
	a := accountOf(d)
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.gen != s.generation || o.ctx.Err() != nil {
		return nil, canceled()
	}
	if a == nil || a.ID != o.account.ID {
		s.invalidateLocked()
		s.state.Session = nil
		return nil, s.saveLocked(s.state)
	}
	next := s.state
	next.Session = &session{Account: *a, Cookies: clone(o.cookies)}
	if err = s.saveLocked(next); err != nil {
		return nil, err
	}
	return a, nil
}
