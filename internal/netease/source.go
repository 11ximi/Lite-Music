// Package netease 通过网易云的原生协议提供音乐。
package netease

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

const ID = "netease"
const origin = "https://music.163.com"
const apiOrigin = "https://interface.music.163.com"
const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/124.0.0.0 Safari/537.36 NeteaseMusicDesktop/3.1.17.204416"
const pageSize = 50

type session struct {
	Account music.Account     `json:"account"`
	Cookies map[string]string `json:"cookies"`
}
type stored struct {
	DeviceID string   `json:"deviceId"`
	Session  *session `json:"session,omitempty"`
}
type loginFlight struct {
	done    chan struct{}
	account *music.Account
	err     error
	cancel  context.CancelFunc
}

type Source struct {
	mu           sync.Mutex
	state        stored
	path         string
	initErr      error
	generation   uint64
	flight       *loginFlight
	prompt       func(music.SignInPrompt)
	ctx          context.Context
	client       *http.Client
	endpoint     string
	pollInterval time.Duration
	loginTimeout time.Duration
	// homeShown 记录首页推荐歌单展示到第几组，顺序由服务端按天固定。
	homeShown int
	// likedMu 让同一账号的喜欢列表查询排队，后到的直接用前一次的结果。
	likedMu sync.Mutex
	// likedCache 缓存喜欢列表的 ID：接口对短时间内重复请求返回 405。
	likedCache []string
	likedAt    time.Time
	likedGen   uint64
	likedUID   string
}

func New(dataDir string) *Source {
	s := &Source{path: filepath.Join(dataDir, "session.json"), ctx: context.Background(),
		endpoint: apiOrigin, pollInterval: 2 * time.Second, loginTimeout: 240 * time.Second,
		client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	f, err := os.Open(s.path)
	if err == nil {
		data, readErr := io.ReadAll(io.LimitReader(f, (1<<20)+1))
		closeErr := f.Close()
		if readErr != nil || closeErr != nil || len(data) > 1<<20 {
			s.initErr = errors.New(i18n.T("Could not read the NetEase account file"))
		} else if json.Unmarshal(data, &s.state) != nil {
			s.initErr = errors.New(i18n.T("Invalid NetEase account file"))
		} else if err := os.Chmod(s.path, 0600); err != nil {
			s.initErr = errors.New(i18n.T("Could not secure the NetEase account file"))
		}
	} else if !os.IsNotExist(err) {
		s.initErr = errors.New(i18n.T("Could not read the NetEase account file"))
	}
	if s.initErr != nil {
		s.state = stored{}
	}
	if s.state.Session != nil && (!validID(s.state.Session.Account.ID) || s.state.Session.Cookies["MUSIC_U"] == "") {
		s.state.Session = nil
	}
	if s.state.DeviceID == "" {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			s.initErr = errors.New(i18n.T("Could not generate a NetEase device ID"))
		} else {
			s.state.DeviceID = hex.EncodeToString(b[:])
		}
	}
	return s
}

func (*Source) Info() music.Info {
	return music.Info{ID: ID, Name: i18n.T("NetEase Cloud Music"),
		Navigation: []music.NavItem{{Title: i18n.T("Discover Music"), Builtin: "home", Icon: "home"}, {Title: i18n.T("Charts"), Page: "charts", Icon: "chart"}, {Title: i18n.T("Daily Picks"), Page: "daily", Icon: "calendar"}, {Title: i18n.T("Liked Songs"), Builtin: "liked", Icon: "heart"}, {Title: i18n.T("Saved Albums"), Builtin: "savedAlbums", Icon: "album"}, {Title: i18n.T("Purchased Albums"), Builtin: "purchasedAlbums", Icon: "shoppingBag"}, {Title: i18n.T("Personal FM"), Builtin: "stations", Icon: "radio"}, {Title: i18n.T("Podcasts"), Builtin: "shows", Icon: "podcast"}}}
}

func (*Source) Can(what string) bool {
	switch what {
	case "signIn", "signOut", "account", "search", "suggest", "playlists", "playlist", "album", "artist", "liked", "recent", "home", "browse", "isLiked", "like", "createPlaylist", "renamePlaylist", "deletePlaylist", "addToPlaylist", "removeFromPlaylist", "movePlaylistTrack", "followArtist", "saveAlbum", "savedAlbums", "purchasedAlbums", "shows", "show", "subscribeShow", "stations", "comments", "likeComment", "lyrics", "stream":
		return true
	}
	return false
}
func (s *Source) OnSignInPrompt(show func(music.SignInPrompt)) {
	s.mu.Lock()
	s.prompt = show
	s.mu.Unlock()
}

// 保存与代数检查持有同一把锁，避免退出后旧响应重新写入账号。
func (s *Source) saveLocked(next stored) error {
	data, err := json.Marshal(next)
	if err != nil {
		return errors.New(i18n.T("Could not encode the NetEase account file"))
	}
	if err = os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return errors.New(i18n.T("Could not create the NetEase data directory"))
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".session-*.tmp")
	if err != nil {
		return errors.New(i18n.T("Could not save the NetEase account file"))
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), s.path)
	}
	if err != nil {
		return errors.New(i18n.T("Could not save the NetEase account file"))
	}
	s.state = next
	s.initErr = nil
	return nil
}

func (s *Source) SignOut() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	s.dropLikes()
	if s.flight != nil {
		s.flight.cancel()
		s.flight = nil
	}
	// 即使磁盘写入失败，当前进程也立即停止使用凭据，并向调用者报告错误。
	s.state.Session = nil
	return s.saveLocked(s.state)
}

// Close 取消当前扫码，保留账号并允许之后重新启用。
func (s *Source) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	s.dropLikes()
	if s.flight != nil {
		s.flight.cancel()
		s.flight = nil
	}
	return nil
}

// dropLikes 清掉喜欢列表缓存，退出或停用后不再保留账号的喜欢。
func (s *Source) dropLikes() {
	s.likedCache, s.likedAt, s.likedGen, s.likedUID = nil, time.Time{}, 0, ""
}

func (s *Source) accountSnapshot() (*music.Account, uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.initErr != nil {
		return nil, s.generation, s.initErr
	}
	if s.state.Session == nil {
		return nil, s.generation, music.ErrSignIn
	}
	a := s.state.Session.Account
	return &a, s.generation, nil
}

var _ music.Source = (*Source)(nil)
var _ music.Prompter = (*Source)(nil)
