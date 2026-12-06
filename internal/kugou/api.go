package kugou

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/i18n"
	"github.com/YisuCoder/Lite-Music/internal/music"
)

type object = map[string]any

const androidSalt = "OIlwieks28dk2k092lksi2UIkp"
const webSalt = "NVPh5oo715z5DIWAeQlhMDsWXXQV4hwt"
const userAgent = "Android15-1070-11083-46-0-DiscoveryDRADProtocol-wifi"

func md5hex(s string) string     { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }
func decimalMD5(s string) string { n := new(big.Int); n.SetString(md5hex(s), 16); return n.String() }
func signature(p url.Values, body, salt string) string {
	keys := make([]string, 0, len(p))
	for k := range p {
		if k != "signature" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(salt)
	for _, k := range keys {
		b.WriteString(k + "=" + p.Get(k))
	}
	b.WriteString(body)
	b.WriteString(salt)
	return md5hex(b.String())
}
func obj(v any) object { m, _ := v.(map[string]any); return m }
func rows(v any) []any { a, _ := v.([]any); return a }
func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	}
	return ""
}
func number(v any) int64 { n, _ := strconv.ParseInt(str(v), 10, 64); return n }
func first(v ...any) any {
	for _, x := range v {
		if x != nil && str(x) != "" {
			return x
		}
		if x != nil {
			switch x.(type) {
			case map[string]any, []any:
				return x
			}
		}
	}
	return nil
}
func textJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
func numericID(s string) bool {
	if len(s) == 0 || len(s) > 40 || s == "0" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func resourceID(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
func checkOffset(n int) error {
	if n < 0 || n > 1000000 {
		return music.Fail(music.ErrUnavailable, i18n.T("Invalid page offset"))
	}
	return nil
}
func checkID(s string) error {
	if !resourceID(s) {
		return music.Fail(music.ErrUnavailable, i18n.T("Invalid KuGou resource ID"))
	}
	return nil
}
func (s *Source) generationNow() uint64 { s.mu.Lock(); defer s.mu.Unlock(); return s.generation }

// Every operation pins all its requests to one generation, including public requests.
func (s *Source) request(ctx context.Context, gen uint64, base, path, router string, p object, data object, web, plain bool) (object, error) {
	s.mu.Lock()
	if gen != s.generation {
		s.mu.Unlock()
		return nil, music.ErrSignIn
	}
	if s.initErr != nil {
		e := s.initErr
		s.mu.Unlock()
		return nil, e
	}
	root := s.ctx
	st := s.state
	s.mu.Unlock()
	reqCtx, cancel := context.WithCancel(root)
	defer cancel()
	if ctx != nil {
		stop := context.AfterFunc(ctx, cancel)
		defer stop()
	}
	q := url.Values{}
	body := ""
	method := "GET"
	if data != nil {
		body = textJSON(data)
		method = "POST"
	}
	if !plain {
		q.Set("dfid", st.DFID)
		q.Set("mid", st.MID)
		q.Set("uuid", "-")
		q.Set("appid", "1005")
		q.Set("clientver", "20489")
		q.Set("clienttime", strconv.FormatInt(time.Now().Unix(), 10))
		if !web && st.Session != nil {
			q.Set("token", st.Session.Token)
			q.Set("userid", st.Session.Account.ID)
		}
	}
	for k, v := range p {
		value := str(v)
		switch v.(type) {
		case object, []any:
			value = textJSON(v)
		}
		q.Set(k, value)
	}
	if !plain {
		salt := androidSalt
		if web {
			salt = webSalt
		}
		q.Set("signature", signature(q, body, salt))
	}
	req, err := http.NewRequestWithContext(reqCtx, method, base+path+"?"+q.Encode(), strings.NewReader(body))
	if err != nil {
		return nil, music.Fail(music.ErrSetup, i18n.T("Invalid KuGou request address"))
	}
	req.Header.Set("User-Agent", userAgent)
	if !plain && !web {
		for k, v := range map[string]string{"dfid": st.DFID, "mid": st.MID, "clienttime": q.Get("clienttime"), "kg-rc": "1", "kg-thash": "5d816a0", "kg-rec": "1", "kg-rf": "B9EDA08A64250DEFFBCADDEE00F8F25F"} {
			req.Header.Set(k, v)
		}
	}
	if router != "" {
		req.Header.Set("x-router", router)
	}
	if path == "/openapi/kmr/v2/rank/audio" {
		req.Header.Set("kg-tid", "369")
	}
	if path == "/v1/album_audio/lite" {
		req.Header.Set("kg-tid", "255")
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json;charset=utf-8")
	}
	client := *s.client
	client.Timeout = 15 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("Could not complete the KuGou request"))
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("KuGou request failed"))
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (16<<20)+1))
	if err != nil || len(raw) > 16<<20 {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("Could not read the KuGou response"))
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var result object
	var extra any
	if dec.Decode(&result) != nil || result == nil || dec.Decode(&extra) != io.EOF {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("KuGou returned invalid data"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.generation || reqCtx.Err() != nil {
		return nil, music.ErrSignIn
	}
	if !plain && !web && number(result["status"]) == 0 {
		return nil, music.Fail(music.ErrUnavailable, i18n.T("KuGou could not complete this operation"))
	}
	return result, nil
}
func (s *Source) api(gen uint64, path, router string, p, data object) (object, error) {
	return s.request(nil, gen, s.endpoint, path, router, p, data, false, false)
}
