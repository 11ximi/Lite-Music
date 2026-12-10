package netease

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

type object = map[string]any

const responseLimit = 16 << 20
const separator = "-36cd479b6b5-"

type requestOptions struct {
	auth  bool
	jar   map[string]string
	ctx   context.Context
	codes []int64
	// 指定代数时，整个多步操作都绑定同一账号。
	generation *uint64
}

func encodeEAPI(path string, data object) (string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", errors.New(i18n.T("Invalid NetEase request parameters"))
	}
	digest := md5.Sum([]byte("nobody" + path + "use" + string(raw) + "md5forencrypt"))
	text := []byte(path + separator + string(raw) + separator + hex.EncodeToString(digest[:]))
	pad := aes.BlockSize - len(text)%aes.BlockSize
	text = append(text, bytes.Repeat([]byte{byte(pad)}, pad)...)
	block, err := aes.NewCipher([]byte("e82ckenh8dichen8"))
	if err != nil {
		return "", err
	}
	encrypted := make([]byte, len(text))
	for i := 0; i < len(text); i += aes.BlockSize {
		block.Encrypt(encrypted[i:i+aes.BlockSize], text[i:i+aes.BlockSize])
	}
	return strings.ToUpper(hex.EncodeToString(encrypted)), nil
}

func cloneCookies(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (s *Source) api(path string, data object, opt requestOptions) (object, error) {
	s.mu.Lock()
	gen := s.generation
	if opt.generation != nil && gen != *opt.generation {
		s.mu.Unlock()
		return nil, music.ErrSignIn
	}
	sess := s.state.Session
	if s.initErr != nil {
		err := s.initErr
		s.mu.Unlock()
		return nil, err
	}
	if opt.auth && sess == nil {
		s.mu.Unlock()
		return nil, music.ErrSignIn
	}
	cookies := map[string]string{}
	if opt.jar != nil {
		cookies = cloneCookies(opt.jar)
	} else if sess != nil {
		cookies = cloneCookies(sess.Cookies)
	}
	device := s.state.DeviceID
	s.mu.Unlock()
	header := object{"os": "pc", "osver": "Microsoft-Windows-10-Professional-build-19045-64bit", "appver": "3.1.17.204416", "deviceId": device, "channel": "netease", "buildver": "1700000000", "resolution": "1920x1080", "__csrf": cookies["__csrf"], "requestId": strconv.FormatInt(time.Now().UnixMilli(), 10) + "_" + device[:min(4, len(device))]}
	for _, key := range []string{"MUSIC_U", "MUSIC_A", "NMTID"} {
		if cookies[key] != "" {
			header[key] = cookies[key]
		}
	}
	body := object{}
	for k, v := range data {
		body[k] = v
	}
	body["csrf_token"] = cookies["__csrf"]
	body["e_r"] = false
	body["header"] = header
	params, err := encodeEAPI(path, body)
	if err != nil {
		return nil, err
	}
	ctx := opt.ctx
	if ctx == nil {
		ctx = s.ctx
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", s.endpoint+"/eapi/"+strings.TrimPrefix(path, "/api/"), strings.NewReader("params="+params))
	if err != nil {
		return nil, errors.New(i18n.T("Invalid NetEase request address"))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", origin+"/")
	for k, v := range header {
		cookies[k] = fmt.Sprint(v)
	}
	for k, v := range cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: strings.ReplaceAll(url.QueryEscape(v), "+", "%20")})
	}
	// 禁止全部重定向，避免凭据或加密正文被重放到其他主机，也避免写操作重试。
	client := *s.client
	client.Timeout = 15 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New(i18n.T("The NetEase request was canceled or timed out"))
		}
		return nil, errors.New(i18n.T("Could not connect to NetEase"))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(i18n.T("NetEase request failed (HTTP %d)"), res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, responseLimit+1))
	if err != nil {
		return nil, errors.New(i18n.T("Could not read the NetEase response"))
	}
	if len(raw) > responseLimit {
		return nil, errors.New(i18n.T("The NetEase response is too large"))
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var result object
	if decoder.Decode(&result) != nil || result == nil {
		return nil, errors.New(i18n.T("NetEase returned invalid data"))
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, errors.New(i18n.T("The NetEase response contains extra data"))
	}
	code := int64(200)
	if _, ok := result["code"]; ok {
		code = number(result["code"])
	}
	if code == 301 || code == 302 || code == 401 {
		if opt.jar == nil && sess != nil {
			s.mu.Lock()
			if gen == s.generation && s.state.Session != nil {
				s.generation++
				if s.flight != nil {
					s.flight.cancel()
					s.flight = nil
				}
				s.state.Session = nil
				err = s.saveLocked(s.state)
			}
			s.mu.Unlock()
			if err != nil {
				return nil, err
			}
		}
		return nil, music.Fail(music.ErrSignIn, i18n.T("Your NetEase session expired. Please sign in again"))
	}
	allowed := code == 200
	for _, c := range opt.codes {
		allowed = allowed || code == c
	}
	if !allowed {
		if code == 404 {
			return nil, music.ErrUnavailable
		}
		// 405 是网易云的频率限制，短时间内反复请求同一个接口就会触发。
		if code == 405 {
			return nil, fmt.Errorf(i18n.T("NetEase is limiting requests (%d)"), code)
		}
		return nil, fmt.Errorf(i18n.T("NetEase returned an error (%d)"), code)
	}
	received := res.Cookies()
	if opt.jar != nil {
		for _, c := range received {
			v, e := url.PathUnescape(c.Value)
			if e == nil {
				if c.MaxAge < 0 {
					delete(opt.jar, c.Name)
				} else {
					opt.jar[c.Name] = v
				}
			}
		}
	} else {
		s.mu.Lock()
		defer s.mu.Unlock()
		// 旧请求既不能更新 Cookie，也不能向视图返回旧账号的结果。
		if gen != s.generation {
			return nil, music.ErrSignIn
		}
		if sess != nil && s.state.Session != nil && len(received) > 0 {
			next := *s.state.Session
			next.Cookies = cloneCookies(next.Cookies)
			for _, c := range received {
				v, e := url.PathUnescape(c.Value)
				if e == nil {
					if c.MaxAge < 0 {
						delete(next.Cookies, c.Name)
					} else {
						next.Cookies[c.Name] = v
					}
				}
			}
			if err := s.saveLocked(stored{DeviceID: s.state.DeviceID, Session: &next}); err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

func validID(id string) bool {
	if id == "" || id[0] < '1' || id[0] > '9' {
		return false
	}
	for _, r := range id[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
func checkID(id string) error {
	if !validID(id) {
		return music.Fail(music.ErrUnavailable, i18n.T("Invalid NetEase resource ID"))
	}
	return nil
}
func checkOffset(offset int) error {
	if offset < 0 {
		return errors.New(i18n.T("Invalid page offset"))
	}
	return nil
}
func obj(v any) object { m, _ := v.(map[string]any); return m }
func rows(v any) []any { a, _ := v.([]any); return a }
func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	}
	return ""
}
func number(v any) int64 {
	switch x := v.(type) {
	case json.Number:
		n, _ := x.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	}
	return 0
}
func flag(v any) bool { b, _ := v.(bool); return b }
func first(values ...any) any {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

// image 返回 HTTPS 地址，并让网易云图片 CDN 预留显示尺寸；music.SizedImage
// 会把 {size} 换成实际请求的像素宽度，避免每张封面都下载几百 KB 的原图。
func image(v any) string {
	u := strings.Replace(str(v), "http://", "https://", 1)
	if strings.Contains(u, ".music.126.net/") && !strings.Contains(u, "?") {
		u += "?param={size}y{size}"
	}
	return u
}
func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }
