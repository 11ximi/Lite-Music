package app

import (
	"testing"

	"github.com/egoist/mygo"
)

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
