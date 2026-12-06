package netease

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"
)

func TestReplacementLoginIsolatesOldAccountRequests(t *testing.T) {
	// 新登录提交也推进代数，修复登录期间发出的旧账号请求覆盖新 Cookie 或清空新账号的问题。
	for _, code := range []int{200, 301} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			keyEntered := make(chan struct{})
			releaseKey := make(chan struct{})
			oldEntered := make(chan struct{})
			releaseOld := make(chan struct{})
			s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
				switch path {
				case "/api/login/qrcode/unikey":
					close(keyEntered)
					<-releaseKey
					return response(`{"code":200,"unikey":"key"}`), nil
				case "/api/login/qrcode/client/login":
					return response(`{"code":803}`, "MUSIC_U=new-secret; Path=/"), nil
				case "/api/w/nuser/account/get":
					if str(obj(b["header"])["MUSIC_U"]) == "test-secret" {
						close(oldEntered)
						<-releaseOld
						return response(fmt.Sprintf(`{"code":%d,"profile":{"userId":1}}`, code), "MUSIC_U=old-secret; Path=/"), nil
					}
					return response(`{"code":200,"profile":{"userId":2}}`), nil
				}
				return nil, errors.New("意外请求")
			})
			installSession(t, s, "1")
			loginDone := make(chan error, 1)
			go func() { _, err := s.SignIn(); loginDone <- err }()
			select {
			case <-keyEntered:
			case <-time.After(5 * time.Second):
				t.Fatal("新扫码未开始")
			}
			oldDone := make(chan error, 1)
			go func() {
				a, err := s.Account()
				if a != nil {
					err = errors.New("旧账号结果未被丢弃")
				}
				oldDone <- err
			}()
			select {
			case <-oldEntered:
			case <-time.After(5 * time.Second):
				t.Fatal("旧账号请求未开始")
			}
			close(releaseKey)
			select {
			case err := <-loginDone:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("新登录未完成")
			}
			close(releaseOld)
			select {
			case err := <-oldDone:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("旧请求未结束")
			}
			a, _, err := s.accountSnapshot()
			if err != nil || a.ID != "2" {
				t.Fatal("新账号被旧响应清空", err)
			}
			s.mu.Lock()
			cookie := s.state.Session.Cookies["MUSIC_U"]
			s.mu.Unlock()
			if cookie != "new-secret" {
				t.Error("新账号 Cookie 被旧响应覆盖")
			}
		})
	}
}

func TestConcurrentCookiePersistence(t *testing.T) {
	// 并发响应合并 Cookie 且原子保存，读盘不会看到半份 JSON 或丢失其他请求的更新。
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		expectPath(t, path, "/api/search/suggest/keyword")
		key := str(b["s"])
		return response(`{"code":200,"result":{"allMatch":[]}}`, key+"=value; Path=/"), nil
	})
	installSession(t, s, "1")
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.Suggest(fmt.Sprintf("test%d", i))
			if err != nil {
				errs <- err
				return
			}
			data, err := os.ReadFile(s.path)
			if err != nil {
				errs <- err
				return
			}
			var st stored
			if err = json.Unmarshal(data, &st); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	var st stored
	if err = json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 16; i++ {
		if st.Session.Cookies[fmt.Sprintf("test%d", i)] != "value" {
			t.Errorf("并发 Cookie %d 丢失", i)
		}
	}
}
