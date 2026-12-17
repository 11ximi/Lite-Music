package netease

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestQRLoginPersistenceAndSignOut(t *testing.T) {
	// 扫码依次等待、确认、完成后持久化独立 Cookie，退出清空磁盘且不影响其他客户端。
	status := 0
	prompts := []music.SignInPrompt{}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		if _, err := r.Cookie("MUSIC_U"); path == "/api/login/qrcode/unikey" && err == nil {
			t.Error("扫码临时会话使用了原账号")
		}
		switch path {
		case "/api/login/qrcode/unikey":
			if number(b["type"]) != 3 {
				t.Error("二维码类型错误")
			}
			return response(`{"code":200,"unikey":"a+b/测试"}`, "NMTID=temp; Path=/"), nil
		case "/api/login/qrcode/client/login":
			if str(b["key"]) != "a+b/测试" || number(b["type"]) != 3 {
				t.Error("扫码检查参数错误")
			}
			status++
			switch status {
			case 1:
				return response(`{"code":801}`), nil
			case 2:
				return response(`{"code":802}`), nil
			default:
				return response(`{"code":803}`, "MUSIC_U=new-secret; Path=/; HttpOnly", "__csrf=new-csrf; Path=/"), nil
			}
		case "/api/w/nuser/account/get":
			if str(obj(b["header"])["MUSIC_U"]) != "new-secret" || str(b["csrf_token"]) != "new-csrf" {
				t.Error("登录未使用扫码 Cookie")
			}
			return response(`{"code":200,"profile":{"userId":9007199254740993,"nickname":"新用户","avatarUrl":"http://img.test/a"}}`), nil
		}
		return nil, fmt.Errorf("意外接口 %s", path)
	})
	installSession(t, s, "1")
	s.OnSignInPrompt(func(p music.SignInPrompt) { prompts = append(prompts, p) })
	a, err := s.SignIn()
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != "9007199254740993" || a.ImageURL != "https://img.test/a" || len(prompts) != 3 {
		t.Fatal("扫码完成或提示错误")
	}
	if prompts[0].QR != "https://music.163.com/login?codekey=a%2Bb%2F%E6%B5%8B%E8%AF%95" || prompts[1].QR != prompts[0].QR || prompts[2].QR != prompts[0].QR {
		t.Error("二维码内容未保留")
	}
	file, err := os.Stat(s.path)
	if err != nil || (runtime.GOOS != "windows" && file.Mode().Perm() != 0600) {
		t.Fatal("账号文件权限错误", err)
	}
	reopened := New(filepath.Dir(s.path))
	reopened.client = s.client
	a, err = reopened.Account()
	if err != nil || a == nil || a.ID != "9007199254740993" {
		t.Fatal("重启后账号未恢复", err)
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(s.path), ".session-*.tmp"))
	if err != nil || len(files) != 0 {
		t.Error("原子写入留下临时凭据")
	}
	if err := s.SignOut(); err != nil {
		t.Fatal(err)
	}
	reopened = New(filepath.Dir(s.path))
	if a, err := reopened.Account(); err != nil || a != nil {
		t.Error("退出后仍能读取账号", err)
	}
}

func TestFailedLoginPreservesSession(t *testing.T) {
	// 二维码过期、错误状态、接口错误和缺少登录凭据均保留此前有效的账号。
	for _, status := range []int{800, 200, 500, 803} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
				switch path {
				case "/api/login/qrcode/unikey":
					return response(`{"code":200,"unikey":"key"}`), nil
				case "/api/login/qrcode/client/login":
					return response(fmt.Sprintf(`{"code":%d}`, status)), nil
				case "/api/w/nuser/account/get":
					return response(`{"code":200,"profile":{"userId":2}}`), nil
				}
				return nil, errors.New("意外请求")
			})
			installSession(t, s, "1")
			if _, err := s.SignIn(); err == nil {
				t.Fatal("无效登录成功")
			}
			a, _, err := s.accountSnapshot()
			if err != nil || a.ID != "1" {
				t.Fatal("失败登录覆盖原账号", err)
			}
			reread := New(filepath.Dir(s.path))
			a, _, err = reread.accountSnapshot()
			if err != nil || a.ID != "1" {
				t.Fatal("失败登录覆盖持久化账号", err)
			}
		})
	}
}

func TestLogoutIsolatesLateLogin(t *testing.T) {
	// 退出会阻止扫码任一步骤的迟到响应重新保存账号，修复退出后旧请求复活的问题。
	for _, blockedPath := range []string{"/api/login/qrcode/unikey", "/api/login/qrcode/client/login", "/api/w/nuser/account/get"} {
		t.Run(blockedPath, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once
			s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
				if path == blockedPath {
					once.Do(func() { close(entered) })
					<-release
				}
				switch path {
				case "/api/login/qrcode/unikey":
					return response(`{"code":200,"unikey":"key"}`), nil
				case "/api/login/qrcode/client/login":
					return response(`{"code":803}`, "MUSIC_U=late-secret; Path=/"), nil
				case "/api/w/nuser/account/get":
					return response(`{"code":200,"profile":{"userId":2}}`), nil
				}
				return nil, errors.New("意外请求")
			})
			installSession(t, s, "1")
			done := make(chan error, 1)
			go func() { _, err := s.SignIn(); done <- err }()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("扫码请求未到达")
			}
			if err := s.SignOut(); err != nil {
				t.Fatal(err)
			}
			close(release)
			select {
			case err := <-done:
				if !errors.Is(err, music.ErrSignIn) {
					t.Error("旧登录未取消", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("旧登录未结束")
			}
			if a, _, err := s.accountSnapshot(); a != nil || !errors.Is(err, music.ErrSignIn) {
				t.Error("退出后账号复活")
			}
			reopened := New(filepath.Dir(s.path))
			if a, err := reopened.Account(); a != nil || err != nil {
				t.Error("退出后磁盘账号复活", err)
			}
		})
	}
}

func TestCloseCancelsLoginAndAllowsReuse(t *testing.T) {
	// 关闭立即取消在途扫码请求，之后重新启用同一个实例仍可登录及查询。
	entered := make(chan struct{})
	var first sync.Once
	block := true
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		if path == "/api/login/qrcode/unikey" && block {
			first.Do(func() { close(entered) })
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		switch path {
		case "/api/login/qrcode/unikey":
			return response(`{"code":200,"unikey":"key"}`), nil
		case "/api/login/qrcode/client/login":
			return response(`{"code":803}`, "MUSIC_U=new-secret; Path=/"), nil
		case "/api/w/nuser/account/get":
			return response(`{"code":200,"profile":{"userId":2}}`), nil
		}
		return nil, errors.New("意外请求")
	})
	done := make(chan error, 1)
	go func() { _, err := s.SignIn(); done <- err }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("扫码未开始")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, music.ErrSignIn) {
			t.Error("关闭未取消登录", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("关闭未打断请求")
	}
	block = false
	a, err := s.SignIn()
	if err != nil || a.ID != "2" {
		t.Fatal("关闭后无法重新登录", err)
	}
	a, err = s.Account()
	if err != nil || a.ID != "2" {
		t.Fatal("重新启用后无法查询", err)
	}
}

func TestExpiredAndLateResponses(t *testing.T) {
	// 当前会话过期会清空磁盘，旧会话迟到的成功及过期响应均不能覆盖后来登录的账号。
	for _, code := range []int{200, 301} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
				expectPath(t, path, "/api/w/nuser/account/get")
				close(entered)
				<-release
				return response(fmt.Sprintf(`{"code":%d,"profile":{"userId":1}}`, code), "MUSIC_U=late-secret; Path=/"), nil
			})
			installSession(t, s, "1")
			done := make(chan error, 1)
			go func() {
				a, err := s.Account()
				if a != nil {
					done <- errors.New("旧账号仍被返回")
					return
				}
				done <- err
			}()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("账号请求未开始")
			}
			if err := s.SignOut(); err != nil {
				t.Fatal(err)
			}
			installSession(t, s, "2")
			close(release)
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("旧账号请求未结束")
			}
			a, _, err := s.accountSnapshot()
			if err != nil || a.ID != "2" {
				t.Fatal("旧响应覆盖了新账号", err)
			}
			if !reflect.DeepEqual(s.state.Session.Cookies, map[string]string{"MUSIC_U": "test-secret", "__csrf": "csrf-token"}) {
				t.Error("旧 Cookie 污染新账号")
			}
		})
	}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		return response(`{"code":301}`), nil
	})
	installSession(t, s, "1")
	a, err := s.Account()
	if err != nil || a != nil {
		t.Fatal("过期账号未清空", err)
	}
	reopened := New(filepath.Dir(s.path))
	if a, err := reopened.Account(); a != nil || err != nil {
		t.Error("过期账号仍保存在磁盘", err)
	}
}
