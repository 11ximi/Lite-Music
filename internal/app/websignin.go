package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"rsc.io/qr"

	"github.com/YisuCoder/Lite-Music/internal/music"
	"github.com/YisuCoder/Lite-Music/internal/plugin"
)

// Plugins of services that have no way in but their website sign in on a page
// the app shows: see plugin.WebSignIn.

const (
	// signInPagePoll is how often the page's cookies are looked at for those
	// that say the listener signed in.
	signInPagePoll = 400 * time.Millisecond
	// signInPageFor is how long the page waits for them, as long as the
	// plugin waits for a sign-in.
	signInPageFor = 5 * time.Minute
)

// webSignIn shows a plugin's sign-in page in a window of its own, over the
// one its dialog is in, in a session of its own: it sees none of the
// listener's other sign-ins, and is forgotten once the window closes. It answers the Cookie
// header of the address the plugin asked for once the cookies it named are
// all there, and closes the window. Closing it first is giving up.
func (a *app) webSignIn(o plugin.WebSignIn) (string, error) {
	return a.showSignInPage(o, music.SignInPage{})
}

// showSourceSignInPage 保留内置音源的受控页面和取消信号，不扩展插件权限。
func (a *app) showSourceSignInPage(p music.SignInPage) (string, error) {
	return a.showSignInPage(plugin.WebSignIn{Plugin: p.SourceID, Name: p.Name, URL: p.URL, CookiesOf: p.CookiesOf, Until: p.Until, UserAgent: p.UserAgent}, p)
}

func (a *app) showSignInPage(o plugin.WebSignIn, p music.SignInPage) (string, error) {
	ctx := p.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if p.HTML != "" && !validSignInHTML(o) {
		return "", errors.New(T("Invalid sign-in page origin"))
	}
	// Asked on the main thread: on Linux the first asking loads WebKitGTK and
	// makes its default web context, and WebKit then takes the thread that did
	// for its main one. Asked from here, the window made on the real main
	// thread next aborted the app.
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
	initialURL := o.URL
	if p.HTML != "" {
		initialURL = "about:blank"
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     Tf("Sign in to %s", o.Name),
		URL:       initialURL,
		Width:     480,
		Height:    680,
		MinWidth:  360,
		MinHeight: 480,
		Parent:    over,
		Page:      mygo.PageOptions{Session: session, UserAgent: o.UserAgent, Untrusted: p.HTML != ""},
	})
	closed := make(chan struct{})
	win.OnClosed(func() { close(closed) })
	defer win.Close()
	if p.HTML != "" {
		// 不开放通用消息桥或 Go 绑定；状态只由宿主主动读取。
		win.Page().SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
		win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
		win.Page().LoadHTML(p.HTML, o.URL)
	}
	a.post(func() {
		if a.signInPages == nil {
			a.signInPages = map[string]*mygo.Window{}
		}
		a.signInPages[o.Plugin] = win
	})
	defer a.post(func() {
		if a.signInPages[o.Plugin] == win {
			delete(a.signInPages, o.Plugin)
		}
	})
	tick := time.NewTicker(signInPagePoll)
	defer tick.Stop()
	timeout := time.NewTimer(signInPageFor)
	defer timeout.Stop()
	lastQR := ""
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
			if p.HTML != "" {
				pollCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				ready, err := pollSignInHTML(pollCtx, win.Page().EvalContext, &lastQR)
				cancel()
				if err != nil {
					return "", err
				}
				if !ready {
					continue
				}
			}
			cookies, err := session.Cookies.List(mygo.CookieFilter{URL: o.CookiesOf})
			if err != nil {
				// 底层错误可能含请求地址或凭据，不写入日志。
				continue
			}
			if header, ok := cookieHeader(cookies, o.Until); ok {
				win.Close()
				return header, nil
			}
		}
	}
}

// validSignInHTML 限定文档与 Cookie 属于同一个 HTTPS 源，避免空白页获得应用权限。
func validSignInHTML(o plugin.WebSignIn) bool {
	u, err := url.Parse(o.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	c, err := url.Parse(o.CookiesOf)
	return err == nil && c.Scheme == "https" && c.Host == u.Host && c.User == nil && len(o.Until) > 0
}

// pollSignInHTML 只接收状态和临时二维码，不接收页面错误正文、挑战或 Cookie。
func pollSignInHTML(ctx context.Context, eval func(context.Context, string) (any, error), lastQR *string) (bool, error) {
	failed := func() (bool, error) {
		return false, errors.New(T("The sign-in page could not finish. Close the window and try again"))
	}
	v, err := eval(ctx, `JSON.stringify({state:window.__mygoSignIn?.state,qr:window.__mygoSignIn?.qr,error:window.__mygoSignIn?.error})`)
	if err != nil {
		return failed()
	}
	raw, ok := v.(string)
	if !ok || len(raw) > 16384 {
		return failed()
	}
	var status struct {
		State string `json:"state"`
		QR    string `json:"qr"`
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &status) != nil || len(status.QR) > 4096 {
		return failed()
	}
	switch status.State {
	case "complete":
		return true, nil
	case "", "working":
	case "error":
		if status.Error == "unsupported_challenge" {
			return false, music.ErrSignInChallenge
		}
		return failed()
	default:
		return failed()
	}
	if status.QR != "" && status.QR != *lastQR {
		code, err := qr.Encode(status.QR, qr.M)
		if err != nil {
			return failed()
		}
		data, _ := json.Marshal("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()))
		if _, err := eval(ctx, "window.__mygoSignIn.draw("+string(data)+")"); err != nil {
			return failed()
		}
		*lastQR = status.QR
	}
	return false, nil
}

// cookieHeader is the Cookie header that sends cookies, once those named in
// until are all among them.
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

// closeSignInPage gives up on a plugin's sign-in page, if it shows.
func (a *app) closeSignInPage(id string) {
	if w := a.signInPages[id]; w != nil {
		w.Close()
	}
}
