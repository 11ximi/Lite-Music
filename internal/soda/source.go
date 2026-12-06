// Package soda 提供汽水公共曲库及独立网页登录。
package soda

import (
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

const ID = "soda"
const origin = "https://beta-luna.douyin.com"
const webUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36"

type Source struct {
	unsupported
	mu              sync.Mutex
	ctx             context.Context
	cancel          context.CancelFunc
	client          *http.Client
	endpoint        string
	accountEndpoint string
	path            string
	session         *accountSession
	initErr         error
	generation      uint64
	loginCancel     context.CancelFunc
	showSignInPage  func(music.SignInPage) (string, error)
}

// New 恢复本音源的私有会话；公共曲库请求始终不携带账号 Cookie。
func New(dataDir string) *Source {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Source{ctx: ctx, cancel: cancel, endpoint: origin, accountEndpoint: accountOrigin,
		path: filepath.Join(dataDir, "session.json"), showSignInPage: music.ShowSignInPage, client: &http.Client{
			Timeout:       15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}}
	s.restoreSession()
	return s
}

func (*Source) Info() music.Info {
	return music.Info{ID: ID, Name: i18n.T("Soda Music"), Playback: music.PlaybackStream,
		Navigation: []music.NavItem{
			{Title: i18n.T("Discover Music"), Builtin: "home", Icon: "home"},
			{Title: i18n.T("Featured Playlists"), Page: "recommended", Icon: "playlist"},
			{Title: i18n.T("Styles & Scenes"), Page: "categories", Icon: "note"},
		}}
}
func (*Source) Can(what string) bool {
	switch what {
	case "signIn", "signOut", "account", "home", "browse", "playlist", "lyrics", "stream":
		return true
	}
	return false
}
func (s *Source) operation() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

// Close cancels current operations, including subsequent pages, and permits reuse.
func (s *Source) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	if s.loginCancel != nil {
		s.loginCancel()
		s.loginCancel = nil
	}
	s.cancel()
	s.ctx, s.cancel = context.WithCancel(context.Background())
	return nil
}

var _ music.Source = (*Source)(nil)
