package netease

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func decodeRequest(r *http.Request) (string, object, error) {
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
		return "", nil, errors.New("请求格式错误")
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return "", nil, err
	}
	form, err := url.ParseQuery(string(data))
	if err != nil {
		return "", nil, err
	}
	encrypted, err := hex.DecodeString(form.Get("params"))
	if err != nil || len(encrypted) == 0 || len(encrypted)%aes.BlockSize != 0 {
		return "", nil, errors.New("EAPI 密文无效")
	}
	block, _ := aes.NewCipher([]byte("e82ckenh8dichen8"))
	clear := make([]byte, len(encrypted))
	for at := 0; at < len(clear); at += aes.BlockSize {
		block.Decrypt(clear[at:at+aes.BlockSize], encrypted[at:at+aes.BlockSize])
	}
	pad := int(clear[len(clear)-1])
	if pad < 1 || pad > aes.BlockSize || !bytes.Equal(clear[len(clear)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return "", nil, errors.New("EAPI 填充错误")
	}
	parts := strings.Split(string(clear[:len(clear)-pad]), "-36cd479b6b5-")
	if len(parts) != 3 {
		return "", nil, errors.New("EAPI 正文格式错误")
	}
	digest := fmt.Sprintf("%x", md5.Sum([]byte("nobody"+parts[0]+"use"+parts[1]+"md5forencrypt")))
	if digest != parts[2] || r.URL.Path != "/eapi/"+strings.TrimPrefix(parts[0], "/api/") {
		return "", nil, errors.New("EAPI 路径或摘要错误")
	}
	d := json.NewDecoder(strings.NewReader(parts[1]))
	d.UseNumber()
	var body object
	if err = d.Decode(&body); err != nil {
		return "", nil, err
	}
	if body["e_r"] != false || str(obj(body["header"])["deviceId"]) == "" {
		return "", nil, errors.New("EAPI 设备头或响应编码错误")
	}
	if body["csrf_token"] != obj(body["header"])["__csrf"] {
		return "", nil, errors.New("EAPI 防伪参数错误")
	}
	return parts[0], body, nil
}
func response(body string, cookies ...string) *http.Response {
	h := make(http.Header)
	for _, c := range cookies {
		h.Add("Set-Cookie", c)
	}
	return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body))}
}
func testSource(t *testing.T, handle func(*http.Request, string, object) (*http.Response, error)) *Source {
	t.Helper()
	s := New(t.TempDir())
	s.pollInterval = time.Millisecond
	s.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		path, body, err := decodeRequest(r)
		if err != nil {
			t.Error(err)
			return nil, err
		}
		return handle(r, path, body)
	})
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func installSession(t *testing.T, s *Source, id string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.saveLocked(stored{DeviceID: s.state.DeviceID, Session: &session{Account: music.Account{ID: id, Name: "测试用户"}, Cookies: map[string]string{"MUSIC_U": "test-secret", "__csrf": "csrf-token"}}}); err != nil {
		t.Fatal(err)
	}
}
func expectPath(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("接口 = %q，期望 %q", got, want)
	}
}

func TestSearchAndSuggestions(t *testing.T) {
	// 搜索传递类型及偏移，并在五类真实响应结构中保留大整数 ID 和下一页状态。
	cases := []struct {
		kind music.SearchKind
		typ  int
		body string
	}{
		{music.SearchTracks, 1, `{"songs":[{"id":9007199254740993,"name":"歌","dt":123000,"ar":[{"id":8007199254740993,"name":"艺人"}],"al":{"id":7007199254740993,"name":"专辑","picUrl":"http://img.test/a"}}],"songCount":52}`},
		{music.SearchAlbums, 10, `{"albums":[{"id":9007199254740993,"name":"专辑","artist":{"id":2,"name":"艺人"},"publishTime":1704067200000}],"albumCount":52}`},
		{music.SearchArtists, 100, `{"artists":[{"id":9007199254740993,"name":"艺人","followed":true}],"artistCount":52}`},
		{music.SearchPlaylists, 1000, `{"playlists":[{"id":9007199254740993,"trackCount":2,"tracks":[{"id":2}]}],"playlistCount":52}`},
		{music.SearchShows, 1009, `{"djRadios":[{"id":9007199254740993,"programCount":8,"dj":{"nickname":"主播"}}],"djRadiosCount":52}`},
	}
	for _, c := range cases {
		t.Run(string(c.kind), func(t *testing.T) {
			s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
				expectPath(t, path, "/api/cloudsearch/pc")
				if str(b["s"]) != "测试" || number(b["type"]) != int64(c.typ) || number(b["offset"]) != 50 || number(b["limit"]) != 50 {
					t.Error("搜索参数错误")
				}
				return response(`{"code":200,"result":` + c.body + `}`), nil
			})
			result, err := s.Search("测试", c.kind, 50)
			if err != nil {
				t.Fatal(err)
			}
			if !result.More || result.Len() != 1 {
				t.Fatal("分页结果错误")
			}
			id := ""
			switch c.kind {
			case music.SearchTracks:
				id = result.Tracks[0].ID
				if result.Tracks[0].Source != ID || result.Tracks[0].Artists[0].ID != "8007199254740993" || result.Tracks[0].Album.ImageURL != "https://img.test/a" || result.Tracks[0].Duration != 123000 {
					t.Error("歌曲转换错误")
				}
			case music.SearchAlbums:
				id = result.Albums[0].ID
				if result.Albums[0].Released != "2024-01-01" || len(result.Albums[0].Artists) != 1 {
					t.Error("专辑转换错误")
				}
			case music.SearchArtists:
				id = result.Artists[0].ID
				if !result.Artists[0].Following {
					t.Error("关注状态丢失")
				}
			case music.SearchPlaylists:
				id = result.Playlists[0].ID
				if result.Playlists[0].Tracks[0].Source != ID {
					t.Error("嵌套歌曲来源丢失")
				}
			case music.SearchShows:
				id = result.Shows[0].ID
				if result.Shows[0].EpisodeCount != 8 {
					t.Error("节目计数错误")
				}
			}
			if id != "9007199254740993" {
				t.Error("数字 ID 精度丢失")
			}
		})
	}
	s := testSource(t, func(r *http.Request, path string, b object) (*http.Response, error) {
		expectPath(t, path, "/api/search/suggest/keyword")
		return response(`{"code":200,"result":{"allMatch":[{"keyword":"一"},{"keyword":"一"},{"keyword":"二"},{}]}}`), nil
	})
	got, err := s.Suggest("歌")
	if err != nil || strings.Join(got, ",") != "一,二" {
		t.Fatalf("建议 = %v, %v", got, err)
	}
	if _, err = s.Search("x", music.SearchTracks, -1); err == nil {
		t.Error("接受了负偏移")
	}
	if _, err = s.Search("x", "invalid", 0); !errors.Is(err, music.ErrUnsupported) {
		t.Error("接受了不支持的搜索类型")
	}
}

// 网易云图片地址带上 CDN 缩放占位符，播放与列表按显示尺寸取图，不再下载原图。
func TestImageUsesTheCDNSize(t *testing.T) {
	cases := map[string]string{
		"http://p1.music.126.net/a.jpg":                "https://p1.music.126.net/a.jpg?param={size}y{size}",
		"https://p2.music.126.net/b.jpg":               "https://p2.music.126.net/b.jpg?param={size}y{size}",
		"https://p3.music.126.net/c.jpg?param=200y200": "https://p3.music.126.net/c.jpg?param=200y200",
		"https://img.test/d.jpg":                       "https://img.test/d.jpg",
	}
	for in, want := range cases {
		if got := image(in); got != want {
			t.Errorf("image(%q) = %q, want %q", in, got, want)
		}
	}
	if got := music.SizedImage(image("http://p1.music.126.net/a.jpg"), 96); got != "https://p1.music.126.net/a.jpg?param=96y96" {
		t.Errorf("按尺寸取图 = %q", got)
	}
}

func TestRequestBoundaries(t *testing.T) {
	// 重定向不转发 Cookie 或正文，过大及无效响应被拒绝，写请求失败只发送一次。
	var redirected atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Add(1); w.WriteHeader(200) }))
	defer target.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer first.Close()
	s := New(t.TempDir())
	s.endpoint = first.URL
	installSession(t, s, "1")
	if err := s.Like("2", true); err == nil {
		t.Error("接受了重定向")
	}
	if redirected.Load() != 0 {
		t.Error("凭据请求跟随了跨主机重定向")
	}
	for _, body := range []string{strings.Repeat("x", responseLimit+1), `{"code":200} {}`, `null`, `{"code":200`} {
		s.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) { return response(body), nil })
		if _, err := s.Search("x", music.SearchTracks, 0); err == nil {
			t.Error("接受了无效或超限响应")
		}
	}
	var calls atomic.Int32
	s.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) { calls.Add(1); return nil, errors.New("连接中断") })
	if err := s.Like("2", true); err == nil {
		t.Error("丢失了写入失败")
	}
	if calls.Load() != 1 {
		t.Error("自动重试了写操作")
	}
}
