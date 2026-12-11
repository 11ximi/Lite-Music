package netease

import (
	"errors"
	"net/http"
	"testing"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// 购买记录使用独立接口和字段，保留大整数专辑 ID、封面与歌手，但不当作收藏或发行日期。
func TestPurchasedAlbums(t *testing.T) {
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		expectPath(t, path, "/api/digitalAlbum/purchased")
		if number(b["offset"]) != 50 || number(b["limit"]) != pageSize || b["total"] != true {
			t.Errorf("购买记录分页参数错误：%v", b)
		}
		if cookie, err := r.Cookie("MUSIC_U"); err != nil || cookie.Value != "test-secret" {
			t.Error("购买记录未使用当前账号")
		}
		return response(`{"code":200,"paidAlbums":[{"albumId":9007199254740993,"albumName":"购买的专辑","cover":"http://img.test/cover","artists":[{"id":2,"name":"歌手"}],"paidTime":1704067200000}],"total":52}`), nil
	})
	installSession(t, s, "1")
	page, err := s.PurchasedAlbums(50)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Albums) != 1 || !page.More {
		t.Fatalf("购买记录或后续分页丢失：%+v", page)
	}
	al := page.Albums[0]
	if al.ID != "9007199254740993" || al.Name != "购买的专辑" || al.ImageURL != "https://img.test/cover" || len(al.Artists) != 1 || al.Artists[0].ID != "2" || al.Saved || al.Released != "" {
		t.Fatalf("购买记录转换错误：%+v", al)
	}
}

// 空购买记录必须结束分页，缺失或损坏的数据不能伪装成没有购买记录。
func TestPurchasedAlbumsPages(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		bad, more  bool
	}{
		{"empty", `{"paidAlbums":[],"total":0}`, false, false},
		{"empty despite more", `{"paidAlbums":[],"total":100}`, false, false},
		{"last", `{"paidAlbums":[{"albumId":8,"albumName":"专辑"}],"total":1}`, false, false},
		{"missing list", `{"total":0}`, true, false},
		{"wrong list type", `{"paidAlbums":{}}`, true, false},
		{"not an album", `{"paidAlbums":[{"id":8,"name":"收藏专辑"}],"total":1}`, true, false},
		{"invalid id", `{"paidAlbums":[{"albumId":"bad","albumName":"专辑"}]}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testSource(t, func(*http.Request, string, object) (*http.Response, error) { return response(tc.body), nil })
			installSession(t, s, "1")
			page, err := s.PurchasedAlbums(0)
			if (err != nil) != tc.bad {
				t.Fatalf("错误=%v，预期失败=%v", err, tc.bad)
			}
			if err == nil && page.More != tc.more {
				t.Fatalf("分页状态错误：%+v", page)
			}
		})
	}
}

// 未登录或非法偏移不发送购买查询；过期会话返回登录错误，不作为空购买列表。
func TestPurchasedAlbumsAuthentication(t *testing.T) {
	calls := 0
	s := testSource(t, func(*http.Request, string, object) (*http.Response, error) {
		calls++
		return response(`{"code":301}`), nil
	})
	if _, err := s.PurchasedAlbums(0); !errors.Is(err, music.ErrSignIn) || calls != 0 {
		t.Fatalf("未登录仍发送请求：%v，次数=%d", err, calls)
	}
	installSession(t, s, "1")
	if _, err := s.PurchasedAlbums(-1); err == nil || calls != 0 {
		t.Fatal("非法偏移未被拒绝")
	}
	if _, err := s.PurchasedAlbums(0); !errors.Is(err, music.ErrSignIn) || calls != 1 {
		t.Fatalf("会话过期未转为登录错误：%v", err)
	}
	if account, _, _ := s.accountSnapshot(); account != nil {
		t.Fatal("过期账号仍被保留")
	}
}

// 购买查询在账号切换前已发出时，旧账号的成功响应也不能返回给调用方。
func TestPurchasedAlbumsDiscardOldAccount(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	s := testSource(t, func(*http.Request, string, object) (*http.Response, error) {
		close(started)
		<-release
		return response(`{"paidAlbums":[{"albumId":8,"albumName":"旧账号专辑"}],"total":1}`), nil
	})
	installSession(t, s, "1")
	done := make(chan error, 1)
	go func() { _, err := s.PurchasedAlbums(0); done <- err }()
	<-started
	if err := s.SignOut(); err != nil {
		t.Fatal(err)
	}
	installSession(t, s, "2")
	close(release)
	if err := <-done; !errors.Is(err, music.ErrSignIn) {
		t.Fatalf("旧账号响应未丢弃：%v", err)
	}
}
