package soda

import (
	"bytes"
	"context"
	"encoding/json"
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

func unavailable(reason string) error { return music.Fail(music.ErrUnavailable, reason) }
func validID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
func checkID(id string) error {
	if !validID(id) {
		return unavailable(i18n.T("Invalid Soda Music resource ID"))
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
func number(v any) int64    { n, _ := strconv.ParseInt(str(v), 10, 64); return n }
func decimal(v any) float64 { n, _ := strconv.ParseFloat(str(v), 64); return n }
func first(v ...any) any {
	for _, x := range v {
		if x != nil && x != "" {
			return x
		}
	}
	return nil
}

func decode(raw []byte) (object, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var result object
	if d.Decode(&result) != nil || result == nil {
		return nil, unavailable(i18n.T("Soda Music returned invalid data"))
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, unavailable(i18n.T("Soda Music returned invalid data"))
	}
	return result, nil
}

func (s *Source) api(ctx context.Context, path string, body object) (object, error) {
	endpoint, err := url.Parse(s.endpoint)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, unavailable(i18n.T("Invalid Soda Music request address"))
	}
	var reader io.Reader
	method, ua := http.MethodGet, webUA
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, unavailable(i18n.T("Invalid Soda Music request parameters"))
		}
		reader = bytes.NewReader(raw)
		method = http.MethodPost
		ua = "Luna/19.1.0 Android"
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(s.endpoint, "/")+path, reader)
	if err != nil {
		return nil, unavailable(i18n.T("Invalid Soda Music request address"))
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	client := *s.client
	client.Timeout = 15 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return nil, unavailable(i18n.T("The Soda Music request failed or was canceled"))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, unavailable(i18n.Tf("Soda Music request failed (HTTP %d)", res.StatusCode))
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, responseLimit+1))
	if err != nil {
		return nil, unavailable(i18n.T("Could not read the Soda Music response"))
	}
	if len(raw) > responseLimit {
		return nil, unavailable(i18n.T("The Soda Music response is too large"))
	}
	result, err := decode(raw)
	if err != nil {
		return nil, err
	}
	status := first(obj(result["status_info"])["status_code"], result["status_code"])
	if status != nil && str(status) != "0" {
		return nil, unavailable(i18n.T("Soda Music cannot provide this public content"))
	}
	if ctx.Err() != nil {
		return nil, unavailable(i18n.T("The Soda Music request was canceled"))
	}
	return result, nil
}
