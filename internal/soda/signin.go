package soda

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

const accountOrigin = "https://api.qishui.com"
const clientVersion = "3.7.0"
const accountLimit = 2 << 20

type accountSession struct {
	Version int           `json:"version"`
	Account music.Account `json:"account"`
	Cookie  string        `json:"cookie"`
}

type loginDevice struct {
	ID      string `json:"id"`
	Install string `json:"install"`
}

func signInError(message string) error { return music.Fail(music.ErrSignIn, message) }

// sessionCookies 只保留账号接口需要的 Cookie，拒绝控制字符与重复字段。
func sessionCookies(header string) (string, error) {
	if len(header) > 65536 || strings.ContainsAny(header, "\r\n") {
		return "", signInError(i18n.T("Invalid Soda Music sign-in session"))
	}
	for _, c := range []byte(header) {
		if c < 0x20 || c >= 0x7f {
			return "", signInError(i18n.T("Invalid Soda Music sign-in session"))
		}
	}
	request := &http.Request{Header: http.Header{"Cookie": []string{header}}}
	allowed := map[string]bool{"sessionid": true, "sessionid_ss": true, "sid_tt": true, "uid_tt": true, "sid_guard": true, "sid_ucp_v1": true, "ssid_ucp_v1": true}
	seen := map[string]bool{}
	parts := []string{}
	for _, cookie := range request.Cookies() {
		if !allowed[cookie.Name] {
			continue
		}
		if seen[cookie.Name] || cookie.Value == "" || len(cookie.Value) > 8192 {
			return "", signInError(i18n.T("Invalid Soda Music sign-in session"))
		}
		seen[cookie.Name] = true
		// 使用标准库重新编码，不将网页返回的原始头直接发送到服务器。
		parts = append(parts, (&http.Cookie{Name: cookie.Name, Value: cookie.Value}).String())
	}
	if !seen["sessionid"] {
		return "", signInError(i18n.T("Soda Music did not return a sign-in session"))
	}
	return strings.Join(parts, "; "), nil
}

// accountRequest 不输出错误正文、跳转地址或底层错误，以免泄漏登录凭据。
func (s *Source) accountRequest(ctx context.Context, path string, query url.Values, body object, cookie string) (object, error) {
	endpoint, err := url.Parse(s.accountEndpoint)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || (endpoint.Path != "" && endpoint.Path != "/") {
		return nil, signInError(i18n.T("Invalid Soda Music account origin"))
	}
	var reader io.Reader
	method := http.MethodGet
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, signInError(i18n.T("Invalid Soda Music sign-in parameters"))
		}
		reader = bytes.NewReader(raw)
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(s.accountEndpoint, "/")+path+"?"+query.Encode(), reader)
	if err != nil {
		return nil, signInError(i18n.T("Invalid Soda Music sign-in parameters"))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "LunaPC/"+clientVersion+"(official)")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	client := *s.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		return nil, signInError(i18n.T("The Soda Music account request failed or was canceled"))
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, signInError(i18n.T("The Soda Music account service is unavailable"))
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, accountLimit+1))
	if err != nil || len(raw) > accountLimit {
		return nil, signInError(i18n.T("Invalid Soda Music account response"))
	}
	result, err := decode(raw)
	if err != nil {
		return nil, signInError(i18n.T("Invalid Soda Music account response"))
	}
	codes := []any{result["status_code"], obj(result["status_info"])["status_code"], obj(result["status_info"])["code"], result["error_code"], obj(result["data"])["error_code"]}
	for _, code := range codes {
		if code != nil && str(code) != "0" {
			return nil, signInError(i18n.T("Soda Music could not verify the account. Please sign in again"))
		}
	}
	if ctx.Err() != nil {
		return nil, signInError(i18n.T("Soda Music sign-in was canceled"))
	}
	return result, nil
}

func (s *Source) registerDevice(ctx context.Context) (loginDevice, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return loginDevice{}, signInError(i18n.T("Could not initialize Soda Music sign-in"))
	}
	random[6] = (random[6] & 15) | 64
	random[8] = (random[8] & 63) | 128
	text := hex.EncodeToString(random[:])
	uuid := text[:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:]
	query := url.Values{"aid": {"386088"}, "channel": {"official"}, "os": {"Windows"}, "os_version": {"Windows 10: 10.0"}, "device_platform": {"PC"}, "app_version": {clientVersion}}
	header := object{}
	for key, values := range query {
		header[key] = values[0]
	}
	header["aid"] = 386088
	for key, value := range (object{"device_id": "", "install_id": "", "sdk_version": "1.0", "sdk_version_code": 1, "mc": "00:00:00:00:00:00", "package": "com.soda.music", "language": "zh-CN", "device_model": "no detected", "time_zone": "Asia/Shanghai", "tz_name": "Asia/Shanghai", "tz_offset": 0, "resolution": "no detected", "app_region": "cn", "app_language": "zh-CN", "display_name": i18n.T("Soda Music"), "pc_uuid": uuid, "pc_serial": ""}) {
		header[key] = value
	}
	result, err := s.accountRequest(ctx, "/service/2/desktop/device_register/", query, object{"header": header, "gen_time": time.Now().UnixMilli(), "magic_tag": "ss_app_log"}, "")
	if err != nil {
		return loginDevice{}, err
	}
	device := loginDevice{str(result["device_id_str"]), str(result["install_id_str"])}
	if !validID(device.ID) || !validID(device.Install) || device.ID == "0" || device.Install == "0" {
		return loginDevice{}, signInError(i18n.T("Soda Music did not return a sign-in device"))
	}
	return device, nil
}

func (s *Source) verifiedAccount(ctx context.Context, cookie string) (*music.Account, error) {
	result, err := s.accountRequest(ctx, "/luna/pc/me", url.Values{"aid": {"386088"}}, nil, cookie)
	if err != nil {
		return nil, err
	}
	profile := obj(first(result["my_info"], result["user"]))
	id := str(profile["id"])
	if !validID(id) || id == "0" {
		return nil, signInError(i18n.T("Soda Music did not return an account"))
	}
	name := str(first(profile["nickname"], profile["public_name"]))
	if name == "" {
		name = i18n.T("Soda Music listener")
	}
	avatar := str(first(profile["avatar_url"], profile["larger_avatar_url"], profile["medium_avatar_url"]))
	if u, e := url.Parse(avatar); e != nil || u.Scheme != "https" || u.User != nil {
		avatar = ""
	}
	return &music.Account{ID: id, Name: name, ImageURL: avatar}, nil
}

// SignIn 只在同次网页登录完成且账号在线核验通过后替换已存会话。
func (s *Source) SignIn() (*music.Account, error) {
	s.mu.Lock()
	if s.loginCancel != nil {
		s.loginCancel()
	}
	s.generation++
	generation := s.generation
	ctx, cancel := context.WithCancel(s.ctx)
	s.loginCancel = cancel
	show := s.showSignInPage
	s.mu.Unlock()
	defer cancel()
	device, err := s.registerDevice(ctx)
	if err != nil {
		return nil, err
	}
	cookie, err := show(music.SignInPage{SourceID: ID, Name: i18n.T("Soda Music"), URL: accountOrigin + "/passport/", CookiesOf: accountOrigin + "/", Until: []string{"sessionid"}, UserAgent: webUA, HTML: signInHTML(device), Context: ctx})
	if err != nil {
		if errors.Is(err, music.ErrSignInChallenge) {
			return nil, signInError(i18n.T("This Soda Music security challenge is not supported (2046). Sign-in was not completed"))
		}
		return nil, signInError(i18n.T("Soda Music web sign-in was not completed. Please try again"))
	}
	cookie, err = sessionCookies(cookie)
	if err != nil {
		return nil, err
	}
	account, err := s.verifiedAccount(ctx, cookie)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil || generation != s.generation {
		return nil, signInError(i18n.T("Soda Music sign-in was canceled"))
	}
	next := &accountSession{Version: 1, Account: *account, Cookie: cookie}
	if err = s.saveSession(next); err != nil {
		return nil, err
	}
	s.session = next
	s.initErr = nil
	s.loginCancel = nil
	return account, nil
}

// Account 对恢复的会话在线核验，避免把过期 Cookie 当作已登录。
func (s *Source) Account() (*music.Account, error) {
	s.mu.Lock()
	session := s.session
	ctx := s.ctx
	generation := s.generation
	initErr := s.initErr
	s.mu.Unlock()
	if initErr != nil {
		return nil, initErr
	}
	if session == nil {
		return nil, nil
	}
	account, err := s.verifiedAccount(ctx, session.Cookie)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation || ctx.Err() != nil {
		return nil, signInError(i18n.T("Soda Music account verification was canceled"))
	}
	if account.ID != session.Account.ID {
		return nil, signInError(i18n.T("The Soda Music account differs from the saved session. Please sign in again"))
	}
	return account, nil
}

// SignOut 取消正在进行的登录，并只移除本音源保存的会话。
func (s *Source) SignOut() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	if s.loginCancel != nil {
		s.loginCancel()
		s.loginCancel = nil
	}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return unavailable(i18n.T("Could not clear the Soda Music session"))
	}
	s.session = nil
	s.initErr = nil
	return nil
}

func (s *Source) restoreSession() {
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		s.initErr = unavailable(i18n.T("Could not read the Soda Music session"))
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, accountLimit+1))
	var saved accountSession
	if err != nil || len(raw) > accountLimit || json.Unmarshal(raw, &saved) != nil || saved.Version != 1 || !validID(saved.Account.ID) || saved.Account.ID == "0" {
		s.initErr = unavailable(i18n.T("Invalid saved Soda Music session. Please sign in again"))
		return
	}
	cookie, err := sessionCookies(saved.Cookie)
	if err != nil {
		s.initErr = unavailable(i18n.T("Invalid saved Soda Music session. Please sign in again"))
		return
	}
	saved.Cookie = cookie
	s.session = &saved
}

// saveSession 以私有权限写入临时文件，再原子替换，不破坏之前有效的会话。
func (s *Source) saveSession(next *accountSession) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return unavailable(i18n.T("Could not save the Soda Music session"))
	}
	file, err := os.CreateTemp(filepath.Dir(s.path), ".session-*")
	if err != nil {
		return unavailable(i18n.T("Could not save the Soda Music session"))
	}
	defer os.Remove(file.Name())
	raw, err := json.Marshal(next)
	if err == nil {
		_, err = file.Write(raw)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(file.Name(), s.path)
	}
	if err != nil {
		return unavailable(i18n.T("Could not save the Soda Music session"))
	}
	return nil
}
