package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/11ximi/lite-music/internal/music"
)

const (
	// 登录 Cookie 的检查间隔。
	signInPagePoll = 400 * time.Millisecond
	// 网页登录的最长等待时间。
	signInPageFor = 5 * time.Minute
)

// showSourceSignInPage 在独立会话中打开登录页，返回登录 Cookie。
func (a *app) showSourceSignInPage(p music.SignInPage) (string, error) {
	ctx := p.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// WebKitGTK 首次加载必须在主线程，否则随后创建窗口会导致进程退出。
	var available bool
	mygo.RunOnMain(func() { available = mygo.WebViewAvailable() })
	if !available {
		return "", errors.New(T("This computer can't show the page to sign in on"))
	}
	session := mygo.NewEphemeralSession()
	over := a.win
	if a.signInOver != nil {
		if w := a.signInOver.Load(); w != nil && !w.IsDestroyed() {
			over = w
		}
	}
	if over != nil && over.IsDestroyed() {
		over = nil
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     Tf("Sign in to %s", p.Name),
		URL:       p.URL,
		Width:     480,
		Height:    680,
		MinWidth:  360,
		MinHeight: 480,
		Parent:    over,
		Page:      mygo.PageOptions{Session: session, UserAgent: p.UserAgent},
	})
	removeWindowBorder(win)
	closed := make(chan struct{})
	win.OnClosed(func() { close(closed) })
	defer win.Close()
	a.post(func() {
		if a.signInPages == nil {
			a.signInPages = map[string]*mygo.Window{}
		}
		a.signInPages[p.SourceID] = win
	})
	defer a.post(func() {
		if a.signInPages[p.SourceID] == win {
			delete(a.signInPages, p.SourceID)
		}
	})
	tick := time.NewTicker(signInPagePoll)
	defer tick.Stop()
	timeout := time.NewTimer(signInPageFor)
	defer timeout.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-closed:
			return "", errors.New(T("The sign-in window was closed before you finished signing in"))
		case <-timeout.C:
			win.Close()
			return "", errors.New(T("Signing in took too long. Try again."))
		case <-tick.C:
			cookies, err := session.Cookies.List(mygo.CookieFilter{URL: p.CookiesOf})
			if err != nil {
				// 底层错误可能含请求地址或凭据，不写入日志。
				continue
			}
			if header, ok := cookieHeader(cookies, p.Until); ok {
				win.Close()
				return header, nil
			}
		}
	}
}

// cookieHeader 仅在所需 Cookie 均非空时返回完整请求头。
func cookieHeader(cookies []mygo.Cookie, until []string) (string, bool) {
	have := map[string]bool{}
	parts := make([]string, 0, len(cookies))
	for _, c := range cookies {
		if c.Value == "" {
			continue
		}
		have[c.Name] = true
		parts = append(parts, c.Name+"="+c.Value)
	}
	for _, name := range until {
		if !have[name] {
			return "", false
		}
	}
	return strings.Join(parts, "; "), true
}

// closeSignInPage 关闭指定音源的登录窗口。
func (a *app) closeSignInPage(id string) {
	if w := a.signInPages[id]; w != nil {
		w.Close()
	}
}
