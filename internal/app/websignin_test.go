package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/plugin"

	"github.com/egoist/mygo"
)

// 受控 HTML 必须留在与 Cookie 相同的 HTTPS 源，不能落到有应用权限的空白页。
func TestSignInPageHTMLOrigin(t *testing.T) {
	for _, test := range []struct {
		page, cookies string
		valid         bool
	}{
		{"https://api.example.com/passport/", "https://api.example.com/", true},
		{"about:blank", "https://api.example.com/", false},
		{"https://api.example.com/", "https://other.example.com/", false},
		{"http://api.example.com/", "http://api.example.com/", false},
		{"https://user@api.example.com/", "https://api.example.com/", false},
	} {
		if validSignInHTML(plugin.WebSignIn{URL: test.page, CookiesOf: test.cookies, Until: []string{"sessionid"}}) != test.valid {
			t.Fatal("wrong origin decision")
		}
	}
}

// 回归：页面未确认前不能仅凭 Cookie 完成登录，二维码只生成一次且不传给外部服务。
func TestSignInPageHTMLBridge(t *testing.T) {
	last := ""
	snapshots := []string{`{"state":"working","qr":"https://example.com/fixture-ticket"}`, `{"state":"working","qr":"https://example.com/fixture-ticket"}`, `{"state":"complete"}`}
	draws := 0
	for i, snapshot := range snapshots {
		ready, err := pollSignInHTML(context.Background(), func(_ context.Context, script string) (any, error) {
			if strings.Contains(script, ".draw(") {
				draws++
				if !strings.Contains(script, "data:image/png;base64,") || strings.Contains(script, "fixture-ticket") {
					t.Fatal("unexpected QR transfer")
				}
				return nil, nil
			}
			return snapshot, nil
		}, &last)
		if err != nil || ready != (i == 2) {
			t.Fatal("wrong completion state", err)
		}
	}
	if draws != 1 {
		t.Fatal("QR generated more than once")
	}
}

// 网页异常和底层错误都只返回固定消息，不能泄漏票据或服务器正文。
func TestSignInPageHTMLBridgeErrors(t *testing.T) {
	for _, snapshot := range []string{`{"state":"error","detail":"private-ticket"}`, `{"state":"unexpected"}`, strings.Repeat("x", 16385)} {
		last := ""
		if ready, err := pollSignInHTML(context.Background(), func(context.Context, string) (any, error) { return snapshot, nil }, &last); ready || err == nil || strings.Contains(err.Error(), "private-ticket") {
			t.Fatal("unsafe failure", err)
		}
	}
	last := ""
	if ready, err := pollSignInHTML(context.Background(), func(context.Context, string) (any, error) {
		return `{"state":"error","error":"unsupported_challenge","detail":"private-ticket"}`, nil
	}, &last); ready || !errors.Is(err, music.ErrSignInChallenge) {
		t.Fatal("challenge explanation lost", err)
	}
	if _, err := pollSignInHTML(context.Background(), func(context.Context, string) (any, error) { return nil, errors.New("private-ticket") }, &last); err == nil || strings.Contains(err.Error(), "private-ticket") {
		t.Fatal("raw error escaped")
	}
}

// 登录页只有在所需 Cookie 都非空时才返回完整 Cookie 头。
func TestSignInPageWaitsForEveryCookie(t *testing.T) {
	until := []string{"SAPISID", "__Secure-3PSID"}
	cookies := []mygo.Cookie{{Name: "SAPISID", Value: "a"}, {Name: "__Secure-3PSID", Value: ""}, {Name: "NID", Value: "n"}}
	if _, ok := cookieHeader(cookies, until); ok {
		t.Error("done before every cookie was there")
	}
	cookies[1].Value = "b"
	if header, ok := cookieHeader(cookies, until); !ok || header != "SAPISID=a; __Secure-3PSID=b; NID=n" {
		t.Errorf("answered %q, %v", header, ok)
	}
}
