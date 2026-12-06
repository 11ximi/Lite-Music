// Package bilibili provides Bilibili's native web audio source.
package bilibili

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

const ID = "bilibili"
const origin = "https://www.bilibili.com/"
const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
const pageSize = 20

type session struct {
	Account music.Account     `json:"account"`
	Cookies map[string]string `json:"cookies"`
}
type stored struct {
	Visitor map[string]string `json:"visitor,omitempty"`
	Session *session          `json:"session,omitempty"`
}
type loginFlight struct {
	done    chan struct{}
	account *music.Account
	err     error
	cancel  context.CancelFunc
}
type cursor struct {
	next int
	seen map[string]bool
}
type Source struct {
	unsupported
	mu                                                 sync.Mutex
	state                                              stored
	path                                               string
	initErr                                            error
	generation                                         uint64
	ctx                                                context.Context
	cancel                                             context.CancelFunc
	flight                                             *loginFlight
	prompt                                             func(music.SignInPrompt)
	client                                             *http.Client
	endpoint, passport, suggestEndpoint, shortEndpoint string
	pollInterval, loginTimeout                         time.Duration
	cursors                                            map[string]map[int]cursor
}

func New(dataDir string) *Source {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Source{path: filepath.Join(dataDir, "session.json"), ctx: ctx, cancel: cancel,
		endpoint: "https://api.bilibili.com", passport: "https://passport.bilibili.com", suggestEndpoint: "https://s.search.bilibili.com", shortEndpoint: "https://b23.tv",
		pollInterval: 1500 * time.Millisecond, loginTimeout: 180 * time.Second,
		cursors: make(map[string]map[int]cursor), client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	f, err := os.Open(s.path)
	if err == nil {
		raw, e := io.ReadAll(io.LimitReader(f, (1<<20)+1))
		ce := f.Close()
		if e != nil || ce != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &s.state) != nil {
			s.initErr = setup("Could not read the Bilibili account file")
		} else if os.Chmod(s.path, 0600) != nil {
			s.initErr = setup("Could not secure the Bilibili account file")
		}
	} else if !os.IsNotExist(err) {
		s.initErr = setup("Could not read the Bilibili account file")
	}
	if s.initErr != nil {
		s.state = stored{}
	}
	if s.state.Session != nil && (!validNumber(s.state.Session.Account.ID) || !validSession(s.state.Session.Cookies)) {
		s.state.Session = nil
	}
	s.state.Visitor = visitorCookies(s.state.Visitor)
	return s
}
func setup(msg string) error       { return music.Fail(music.ErrSetup, i18n.T(msg)) }
func unavailable(msg string) error { return music.Fail(music.ErrUnavailable, i18n.T(msg)) }
func canceled() error {
	return music.Fail(music.ErrSignIn, i18n.T("This Bilibili request was canceled. Please try again"))
}
func (*Source) Info() music.Info {
	return music.Info{ID: ID, Name: i18n.T("Bilibili"), Playback: music.PlaybackStream, Navigation: []music.NavItem{
		{Title: i18n.T("Home"), Builtin: "home", Icon: "home"}, {Title: i18n.T("Charts"), Page: "charts", Icon: "chart"}, {Title: i18n.T("Favorites"), Builtin: "liked", Icon: "heart"}, {Title: i18n.T("Following"), Page: "following", Icon: "artist"}}}
}
func (*Source) Can(what string) bool {
	switch what {
	case "signIn", "signOut", "account", "search", "suggest", "playlists", "playlist", "album", "artist", "liked", "home", "browse", "comments", "likeComment", "stream":
		return true
	}
	return false
}
func (*Source) Setting(string) string           { return "" }
func (*Source) SetSetting(string, string) error { return music.ErrUnsupported }
func (s *Source) OnSignInPrompt(show func(music.SignInPrompt)) {
	s.mu.Lock()
	s.prompt = show
	s.mu.Unlock()
}

// The caller holds mu for both the generation check and atomic persistence.
func (s *Source) saveLocked(next stored) error {
	raw, err := json.Marshal(next)
	if err != nil {
		return setup("Could not encode the Bilibili account file")
	}
	if os.MkdirAll(filepath.Dir(s.path), 0700) != nil {
		return setup("Could not create the Bilibili data directory")
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".session-*.tmp")
	if err != nil {
		return setup("Could not save the Bilibili account file")
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err == nil {
		err = os.Rename(f.Name(), s.path)
	}
	if err != nil {
		return setup("Could not save the Bilibili account file")
	}
	s.state = next
	s.initErr = nil
	return nil
}
func (s *Source) invalidateLocked() {
	s.generation++
	s.cancel()
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.cursors = make(map[string]map[int]cursor)
	if s.flight != nil {
		s.flight.cancel()
		s.flight = nil
	}
}
func (s *Source) SignOut() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalidateLocked()
	s.state.Session = nil
	return s.saveLocked(s.state)
}

// Close cancels in-flight work without discarding the saved account; reuse is allowed.
func (s *Source) Close() error { s.mu.Lock(); defer s.mu.Unlock(); s.invalidateLocked(); return nil }

type operation struct {
	ctx     context.Context
	gen     uint64
	cookies map[string]string
	account *music.Account
}

func (s *Source) begin(auth bool) (operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := operation{ctx: s.ctx, gen: s.generation, cookies: map[string]string{}}
	if s.initErr != nil {
		return o, s.initErr
	}
	if s.state.Session != nil {
		o.cookies = clone(s.state.Session.Cookies)
		a := s.state.Session.Account
		o.account = &a
	}
	if auth && o.account == nil {
		return o, music.Fail(music.ErrSignIn, i18n.T("Sign in to Bilibili to do this"))
	}
	return o, nil
}
func (s *Source) current(o operation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.gen != s.generation || o.ctx.Err() != nil {
		return canceled()
	}
	return nil
}
func clone(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

var _ music.Source = (*Source)(nil)
var _ music.Prompter = (*Source)(nil)
