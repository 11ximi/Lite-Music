// qqmusic 通过 QQ 音乐网页接口提供音乐。
package qqmusic

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

const ID = "qqmusic"
const origin = "https://y.qq.com/"
const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 Safari/537.36"

type object = map[string]any
type session struct {
	Account music.Account     `json:"account"`
	Cookies map[string]string `json:"cookies"`
}
type stored struct {
	GUID    string   `json:"guid"`
	Session *session `json:"session,omitempty"`
}
type Source struct {
	unsupported
	mu             sync.Mutex
	state          stored
	path           string
	initErr        error
	generation     uint64
	ctx            context.Context
	cancel         context.CancelFunc
	client         *http.Client
	endpoint       string // 测试时替换所有服务地址。
	showSignInPage func(music.SignInPage) (string, error)
	media          map[string]string
	loginCancel    context.CancelFunc
}
type operation struct {
	ctx     context.Context
	gen     uint64
	cookies map[string]string
	guid    string
}

func failure(kind error, message string) error { return music.Fail(kind, i18n.T(message)) }

// New 创建内置音源；show 由应用注入，负责展示隔离的账号登录窗口。
// 无需网页登录的只读调用可传 nil。
func New(dataDir string, show func(music.SignInPage) (string, error)) *Source {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Source{path: filepath.Join(dataDir, "session.json"), ctx: ctx, cancel: cancel, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, showSignInPage: show, media: map[string]string{}}
	f, err := os.Open(s.path)
	if err == nil {
		b, e := io.ReadAll(io.LimitReader(f, (1<<20)+1))
		ce := f.Close()
		if e != nil || ce != nil || len(b) > 1<<20 || json.Unmarshal(b, &s.state) != nil {
			s.initErr = failure(music.ErrSetup, "Could not read the QQ Music account file")
		} else if os.Chmod(s.path, 0600) != nil {
			s.initErr = failure(music.ErrSetup, "Could not secure the QQ Music account file")
		}
	} else if !os.IsNotExist(err) {
		s.initErr = failure(music.ErrSetup, "Could not read the QQ Music account file")
	}
	if s.initErr != nil {
		s.state = stored{}
	}
	if ss := s.state.Session; ss != nil && (uin(ss.Cookies) == "0" || ss.Cookies["qm_keyst"] == "" || ss.Account.ID != uin(ss.Cookies)) {
		s.state.Session = nil
	}
	if !numeric(s.state.GUID) {
		var b [8]byte
		if _, err = rand.Read(b[:]); err != nil {
			s.initErr = failure(music.ErrSetup, "Could not generate a QQ Music device ID")
		} else {
			s.state.GUID = strconv.FormatUint(1000000000+binary.BigEndian.Uint64(b[:])%9000000000, 10)
			if s.initErr == nil {
				s.initErr = s.saveLocked(s.state)
			}
		}
	}
	return s
}
func (*Source) Info() music.Info {
	return music.Info{ID: ID, Name: i18n.T("QQ Music"), Navigation: []music.NavItem{{Title: i18n.T("Home"), Builtin: "home", Icon: "home"}, {Title: i18n.T("Liked Songs"), Builtin: "liked", Icon: "heart"}, {Title: i18n.T("Charts"), Page: "charts", Icon: "chart"}, {Title: i18n.T("New Releases"), Page: "newalbums", Icon: "calendar"}, {Title: i18n.T("Playlists"), Page: "playlists", Icon: "playlist"}}}
}
func (*Source) Can(what string) bool {
	switch what {
	case "signIn", "signOut", "account", "search", "suggest", "playlist", "album", "artist", "liked", "home", "browse", "lyrics", "stream":
		return true
	}
	return false
}
func (s *Source) saveLocked(next stored) error {
	b, err := json.Marshal(next)
	if err != nil {
		return failure(music.ErrSetup, "Could not encode the QQ Music account file")
	}
	if os.MkdirAll(filepath.Dir(s.path), 0700) != nil {
		return failure(music.ErrSetup, "Could not create the QQ Music data directory")
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".session-*.tmp")
	if err != nil {
		return failure(music.ErrSetup, "Could not save the QQ Music account file")
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(b)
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
		return failure(music.ErrSetup, "Could not save the QQ Music account file")
	}
	s.state = next
	s.initErr = nil
	return nil
}
func (s *Source) invalidateLocked() {
	s.generation++
	s.cancel()
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if s.loginCancel != nil {
		s.loginCancel()
		s.loginCancel = nil
	}
	s.media = map[string]string{}
}
func (s *Source) Close() error { s.mu.Lock(); defer s.mu.Unlock(); s.invalidateLocked(); return nil }
func (s *Source) SignOut() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalidateLocked()
	s.state.Session = nil
	return s.saveLocked(s.state)
}
func clone(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		out[k] = v
	}
	return out
}
func (s *Source) begin(auth bool) (operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := operation{ctx: s.ctx, gen: s.generation, guid: s.state.GUID, cookies: map[string]string{}}
	if s.initErr != nil {
		return o, s.initErr
	}
	if s.state.Session != nil {
		o.cookies = clone(s.state.Session.Cookies)
	} else if auth {
		return o, failure(music.ErrSignIn, "Sign in to QQ Music first")
	}
	return o, nil
}
func (s *Source) current(o operation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != o.gen || o.ctx.Err() != nil {
		return failure(music.ErrSignIn, "This QQ Music request was canceled")
	}
	return nil
}
func parseCookies(header string) (map[string]string, error) {
	req := &http.Request{Header: http.Header{"Cookie": []string{header}}}
	out := map[string]string{}
	for _, c := range req.Cookies() {
		v, e := url.PathUnescape(c.Value)
		if e != nil || strings.ContainsAny(v, "\r\n;") {
			return nil, failure(music.ErrSignIn, "Invalid QQ Music sign-in cookies")
		}
		out[c.Name] = v
	}
	if uin(out) == "0" || out["qm_keyst"] == "" {
		return nil, failure(music.ErrSignIn, "QQ Music did not return sign-in cookies")
	}
	if out["qqmusic_key"] == "" {
		out["qqmusic_key"] = out["qm_keyst"]
	}
	if out["tmeLoginType"] == "" {
		out["tmeLoginType"] = "2"
	}
	return out, nil
}
func uin(c map[string]string) string {
	v := c["uin"]
	if v == "" {
		v = c["qqmusic_uin"]
	}
	v = strings.TrimLeft(strings.TrimPrefix(v, "o"), "0")
	if !numeric(v) {
		return "0"
	}
	return v
}
func (s *Source) SignIn() (*music.Account, error) {
	s.mu.Lock()
	if s.showSignInPage == nil {
		s.mu.Unlock()
		return nil, failure(music.ErrSignIn, "Could not open QQ Music sign-in")
	}
	s.invalidateLocked()
	o := operation{ctx: s.ctx, gen: s.generation, guid: s.state.GUID}
	ctx, cancel := context.WithCancel(o.ctx)
	o.ctx = ctx
	s.loginCancel = cancel
	show := s.showSignInPage
	s.mu.Unlock()
	defer cancel()
	type answer struct {
		cookie string
		err    error
	}
	ch := make(chan answer, 1)
	go func() {
		c, e := show(music.SignInPage{SourceID: ID, Name: i18n.T("QQ Music"), URL: origin, CookiesOf: origin, Until: []string{"uin", "qm_keyst"}, UserAgent: userAgent, Context: ctx})
		ch <- answer{c, e}
	}()
	var a answer
	select {
	case a = <-ch:
	case <-ctx.Done():
		return nil, failure(music.ErrSignIn, "QQ Music sign-in was canceled")
	}
	if a.err != nil {
		return nil, failure(music.ErrSignIn, "Could not open QQ Music sign-in")
	}
	cookies, err := parseCookies(a.cookie)
	if err != nil {
		return nil, err
	}
	o.cookies = cookies
	p, err := s.profile(o)
	if err != nil {
		return nil, failure(music.ErrSignIn, "Could not verify your QQ Music account")
	}
	creator := obj(obj(p["data"])["creator"])
	name := str(creator["nick"])
	if name == "" {
		return nil, failure(music.ErrSignIn, "Could not verify your QQ Music account")
	}
	account := music.Account{ID: uin(cookies), Name: name, ImageURL: image(creator["headpic"])}
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.gen != s.generation || ctx.Err() != nil {
		return nil, failure(music.ErrSignIn, "QQ Music sign-in was canceled")
	}
	if err = s.saveLocked(stored{GUID: s.state.GUID, Session: &session{Account: account, Cookies: cookies}}); err != nil {
		return nil, err
	}
	s.invalidateLocked()
	return &account, nil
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
func (s *Source) profile(o operation) (object, error) {
	id := uin(o.cookies)
	q := url.Values{"cv": {"4747474"}, "ct": {"24"}, "format": {"json"}, "inCharset": {"utf-8"}, "outCharset": {"utf-8"}, "notice": {"0"}, "platform": {"yqq.json"}, "needNewCode": {"0"}, "uin": {"861397272"}, "g_tk_new_20200303": {strconv.FormatUint(uint64(hash33(o.cookies["qm_keyst"])), 10)}, "g_tk": {"725250446"}, "cid": {"205360838"}, "userid": {id}, "reqfrom": {"1"}, "reqtype": {"0"}, "hostUin": {"0"}, "loginUin": {id}}
	return s.get(o, "https://c6.y.qq.com/rsc/fcgi-bin/fcg_get_profile_homepage.fcg", q)
}

var _ music.Source = (*Source)(nil)
