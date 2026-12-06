package bilibili

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

type object = map[string]any

const responseLimit = 16 << 20

var mixinTable = []int{46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13, 37, 48, 7, 16, 24, 55, 40, 61, 26, 17, 0, 1, 60, 51, 30, 4, 22, 25, 54, 21, 56, 59, 6, 63, 57, 62, 11, 36, 20, 34, 44, 52}

func mixinKey(img, sub string) (string, error) {
	keyOf := func(address string) string {
		u, e := url.Parse(address)
		if e != nil {
			return ""
		}
		return strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path))
	}
	raw := keyOf(img) + keyOf(sub)
	if len(raw) != 64 {
		return "", unavailable("Bilibili returned invalid signing keys")
	}
	var b strings.Builder
	for _, i := range mixinTable[:32] {
		b.WriteByte(raw[i])
	}
	return b.String(), nil
}
func signWBI(params url.Values, key string, now int64) string {
	values := url.Values{}
	for k, vs := range params {
		if len(vs) > 0 {
			values.Set(k, strings.Map(func(r rune) rune {
				if strings.ContainsRune("!'()*", r) {
					return -1
				}
				return r
			}, vs[0]))
		}
	}
	values.Set("wts", strconv.FormatInt(now, 10))
	values.Del("w_rid")
	q := strings.ReplaceAll(values.Encode(), "+", "%20")
	digest := md5.Sum([]byte(q + key))
	return q + "&w_rid=" + hex.EncodeToString(digest[:])
}
func (s *Source) signed(o operation, params url.Values) (string, error) {
	// Fetch keys for each operation so a stale daily key never triggers a write retry.
	d, _, err := s.request(o, s.endpoint, "/x/web-interface/nav", nil, false, true)
	if err != nil {
		return "", err
	}
	w := obj(d["wbi_img"])
	key, err := mixinKey(str(w["img_url"]), str(w["sub_url"]))
	if err != nil {
		return "", err
	}
	return signWBI(params, key, time.Now().Unix()), nil
}
func (s *Source) get(o operation, p string, q url.Values, wbi bool) (object, error) {
	var query string
	var err error
	if wbi {
		query, err = s.signed(o, q)
		if err != nil {
			return nil, err
		}
	} else {
		query = q.Encode()
	}
	d, _, err := s.requestQuery(o, s.endpoint, p, query, false, false)
	return d, err
}
func (s *Source) request(o operation, base, p string, q url.Values, post, allowGuestNav bool) (object, *http.Response, error) {
	return s.requestQuery(o, base, p, q.Encode(), post, allowGuestNav)
}
func (s *Source) requestQuery(o operation, base, p, query string, post, allowGuestNav bool) (object, *http.Response, error) {
	if err := s.current(o); err != nil {
		return nil, nil, err
	}
	method := "GET"
	address := base + p
	var body io.Reader
	if post {
		method = "POST"
		body = strings.NewReader(query)
	} else if query != "" {
		address += "?" + query
	}
	req, err := http.NewRequestWithContext(o.ctx, method, address, body)
	if err != nil {
		return nil, nil, unavailable("Invalid Bilibili request address")
	}
	if req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil {
		return nil, nil, unavailable("Invalid Bilibili request address")
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", origin)
	if post {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", strings.TrimSuffix(origin, "/"))
	}
	// Account cookies only go to the API and passport, never short links or suggestion hosts.
	if base == s.endpoint || base == s.passport {
		s.mu.Lock()
		visitor := clone(s.state.Visitor)
		s.mu.Unlock()
		for k, v := range visitor {
			req.AddCookie(&http.Cookie{Name: k, Value: v})
		}
		for k, v := range sessionCookies(o.cookies) {
			req.AddCookie(&http.Cookie{Name: k, Value: v})
		}
	}
	client := *s.client
	client.Timeout = 15 * time.Second
	client.Jar = nil
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		if s.current(o) != nil {
			return nil, nil, canceled()
		}
		return nil, nil, unavailable("Could not connect to Bilibili")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, responseLimit+1))
	if err != nil {
		return nil, res, unavailable("Could not read the Bilibili response")
	}
	if err = s.current(o); err != nil {
		return nil, res, err
	}
	if len(raw) > responseLimit {
		return nil, res, unavailable("The Bilibili response is too large")
	}
	if res.StatusCode != http.StatusOK {
		return nil, res, music.Fail(music.ErrUnavailable, i18n.Tf("Bilibili request failed (HTTP %d)", res.StatusCode))
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var envelope object
	if dec.Decode(&envelope) != nil || envelope == nil {
		return nil, res, unavailable("Bilibili returned invalid data")
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return nil, res, unavailable("Bilibili returned invalid data")
	}
	code, ok := envelope["code"]
	if !ok {
		if base == s.suggestEndpoint && obj(envelope["result"]) != nil {
			return obj(envelope["result"]), res, nil
		}
		return nil, res, unavailable("Bilibili returned invalid data")
	}
	n, valid := statusNumber(code)
	if !valid {
		return nil, res, unavailable("Bilibili returned an invalid status code")
	}
	if n != 0 && !(allowGuestNav && n == -101) {
		if n == -101 {
			return nil, res, music.Fail(music.ErrSignIn, i18n.T("Your Bilibili session expired. Please sign in again"))
		}
		if n == -352 || n == -412 {
			return nil, res, unavailable("Bilibili is checking for bots. Please try again later")
		}
		return nil, res, music.Fail(music.ErrUnavailable, i18n.Tf("Bilibili returned an error (%d)", n))
	}
	d := obj(envelope["data"])
	if d == nil {
		d = obj(envelope["result"])
	}
	if d == nil {
		d = object{}
	}
	return d, res, nil
}
func (s *Source) visitor(o operation) error {
	s.mu.Lock()
	ready := s.state.Visitor["buvid3"] != ""
	s.mu.Unlock()
	if ready {
		return s.current(o)
	}
	d, _, err := s.request(o, s.endpoint, "/x/frontend/finger/spi", nil, false, false)
	if err != nil {
		return err
	}
	b3, b4 := str(d["b_3"]), str(d["b_4"])
	if !cookieSafe(b3) || b3 == "" || !cookieSafe(b4) {
		return unavailable("Bilibili gave this visit no ID")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.gen != s.generation || o.ctx.Err() != nil {
		return canceled()
	}
	next := s.state
	next.Visitor = map[string]string{"buvid3": b3, "buvid4": b4}
	return s.saveLocked(next)
}
func sessionCookies(in map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"SESSDATA", "bili_jct", "DedeUserID", "DedeUserID__ckMd5", "sid"} {
		if v := in[k]; v != "" && cookieSafe(v) {
			out[k] = v
		}
	}
	return out
}
func visitorCookies(in map[string]string) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"buvid3", "buvid4"} {
		if v := in[k]; v != "" && cookieSafe(v) {
			out[k] = v
		}
	}
	return out
}
func cookieSafe(s string) bool {
	for _, r := range s {
		if r < 0x21 || r > 0x7e || strings.ContainsRune(";\"\\,", r) {
			return false
		}
	}
	return true
}
func validSession(c map[string]string) bool {
	return c["SESSDATA"] != "" && cookieSafe(c["SESSDATA"]) && c["bili_jct"] != "" && cookieSafe(c["bili_jct"]) && validNumber(c["DedeUserID"])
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
func statusNumber(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	value, err := n.Int64()
	return value, err == nil
}
func number(v any) int64 { n, _ := strconv.ParseInt(str(v), 10, 64); return n }
func flag(v any) bool    { b, _ := v.(bool); return b }
func values(kv ...string) url.Values {
	q := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		q.Set(kv[i], kv[i+1])
	}
	return q
}
func validNumber(s string) bool {
	if len(s) == 0 || len(s) > 19 || s[0] < '1' || s[0] > '9' {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	n, e := strconv.ParseInt(s, 10, 64)
	return e == nil && n > 0
}
func checkOffset(n int) error {
	if n < 0 || n > 1000000 {
		return unavailable("Invalid Bilibili page offset")
	}
	return nil
}
