// Package kugou provides KuGou's native music protocol.
package kugou

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

const ID = "kugou"
const pageSize = 30

type session struct {
	Account music.Account `json:"account"`
	Token   string        `json:"token"`
}
type stored struct {
	MID     string   `json:"mid"`
	DFID    string   `json:"dfid"`
	Dev     string   `json:"dev"`
	Session *session `json:"session,omitempty"`
}
type library struct {
	Tracks []music.Track `json:"tracks"`
	Albums []music.Album `json:"albums"`
}
type loginFlight struct {
	done    chan struct{}
	account *music.Account
	err     error
}
type Source struct {
	unsupported
	mu                                                                        sync.Mutex
	state                                                                     stored
	library                                                                   library
	initErr                                                                   error
	dir                                                                       string
	generation                                                                uint64
	ctx                                                                       context.Context
	cancel                                                                    context.CancelFunc
	flight                                                                    *loginFlight
	prompt                                                                    func(music.SignInPrompt)
	client                                                                    *http.Client
	endpoint, loginEndpoint, songEndpoint, lyricSearchEndpoint, lyricEndpoint string
	pollInterval, loginTimeout                                                time.Duration
	tracks                                                                    map[string]music.Track
	albums                                                                    map[string]music.Album
	playlists                                                                 map[string]music.Playlist
}

func New(dataDir string) *Source {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Source{dir: dataDir, ctx: ctx, cancel: cancel, endpoint: "https://gateway.kugou.com", loginEndpoint: "https://login-user.kugou.com", songEndpoint: "https://m.kugou.com", lyricSearchEndpoint: "https://krcs.kugou.com", lyricEndpoint: "https://lyrics.kugou.com", pollInterval: 2 * time.Second, loginTimeout: 180 * time.Second, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, tracks: map[string]music.Track{}, albums: map[string]music.Album{}, playlists: map[string]music.Playlist{}}
	for _, item := range []struct {
		name  string
		value any
	}{{"session.json", &s.state}, {"liked.json", &s.library}} {
		f, err := os.Open(filepath.Join(dataDir, item.name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			s.initErr = music.Fail(music.ErrSetup, i18n.T("Could not read the KuGou data file"))
			continue
		}
		raw, e := io.ReadAll(io.LimitReader(f, (16<<20)+1))
		f.Close()
		if e != nil || len(raw) > 16<<20 || json.Unmarshal(raw, item.value) != nil {
			s.initErr = music.Fail(music.ErrSetup, i18n.T("Invalid KuGou data file"))
		}
		if os.Chmod(filepath.Join(dataDir, item.name), 0600) != nil {
			s.initErr = music.Fail(music.ErrSetup, i18n.T("Could not secure the KuGou data file"))
		}
	}
	if s.state.Session != nil && (!numericID(s.state.Session.Account.ID) || s.state.Session.Token == "") {
		s.state.Session = nil
	}
	if s.state.MID == "" {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			s.initErr = music.Fail(music.ErrSetup, i18n.T("Could not create a KuGou device ID"))
		} else {
			s.state.MID = decimalMD5(hex.EncodeToString(b[:16]))
			s.state.DFID = hex.EncodeToString(b[16:28])
			s.state.Dev = hex.EncodeToString(b[27:32])
		}
	}
	return s
}
func atomicJSON(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return music.Fail(music.ErrSetup, i18n.T("Could not encode KuGou data"))
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return music.Fail(music.ErrSetup, i18n.T("Could not create the KuGou data directory"))
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".kugou-*.tmp")
	if err != nil {
		return music.Fail(music.ErrSetup, i18n.T("Could not save KuGou data"))
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	e := f.Close()
	if err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return music.Fail(music.ErrSetup, i18n.T("Could not save KuGou data"))
	}
	return nil
}
func (s *Source) resetLocked() {
	s.cancel()
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.generation++
	s.flight = nil
}
func (s *Source) Close() error { s.mu.Lock(); defer s.mu.Unlock(); s.resetLocked(); return nil }
func (s *Source) SignOut() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetLocked()
	s.state.Session = nil
	return atomicJSON(filepath.Join(s.dir, "session.json"), s.state)
}
func (s *Source) Account() (*music.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.initErr != nil {
		return nil, s.initErr
	}
	if s.state.Session == nil {
		return nil, nil
	}
	a := s.state.Session.Account
	return &a, nil
}
func (s *Source) OnSignInPrompt(f func(music.SignInPrompt)) { s.mu.Lock(); s.prompt = f; s.mu.Unlock() }
func (*Source) Info() music.Info {
	return music.Info{ID: ID, Name: i18n.T("KuGou Music"), Playback: music.PlaybackStream, Navigation: []music.NavItem{{Title: i18n.T("Home"), Builtin: "home", Icon: "home"}, {Title: i18n.T("Charts"), Page: "charts", Icon: "chart"}, {Title: i18n.T("Playlists"), Page: "playlists", Icon: "playlist"}, {Title: i18n.T("Liked Songs"), Builtin: "liked", Icon: "heart"}, {Title: i18n.T("Saved Albums"), Builtin: "savedAlbums", Icon: "album"}}}
}
func (*Source) Can(what string) bool {
	switch what {
	case "signIn", "signOut", "account", "search", "suggest", "playlist", "album", "liked", "home", "browse", "isLiked", "like", "saveAlbum", "savedAlbums", "lyrics", "stream":
		return true
	}
	return false
}
func (*Source) Setting(string) string           { return "" }
func (*Source) SetSetting(string, string) error { return music.ErrUnsupported }

var _ music.Source = (*Source)(nil)
var _ music.Prompter = (*Source)(nil)
