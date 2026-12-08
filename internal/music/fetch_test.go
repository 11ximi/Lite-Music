package music

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// 为某主机设置的请求头不会离开该主机：重定向到其他主机时不会携带，
// 音源令牌不会泄露给陌生人。Go 本身只会拦截 Cookie 和 Authorization。
func TestHeadersStayOnTheirHost(t *testing.T) {
	var leaked string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("X-Token")
		w.Write([]byte("cover"))
	}))
	defer other.Close()
	// 就请求头而言，127.0.0.1 与 localhost 属于不同主机。
	port := must(url.Parse(other.URL)).Port()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://localhost:"+port+"/c.jpg", http.StatusFound)
	}))
	defer srv.Close()
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/c.jpg", nil)
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"X-Token": "secret"}
	req.Header.Set("X-Token", "secret")
	res, err := HeadersStay(srv.Client(), req.URL.Hostname(), headers).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if leaked != "" {
		t.Errorf("the redirect took the header along: %q", leaked)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// URL 中的 {size}（原始或转义形式）会替换为显示尺寸；未指定尺寸时使用
// 应用显示图片的最大尺寸；没有占位符的 URL 原样返回。
func TestSizedImageFillsItsPlaceholder(t *testing.T) {
	for _, c := range []struct {
		in   string
		px   int
		want string
	}{
		{"https://img.example.com/a.jpg?param={size}y{size}", 96, "https://img.example.com/a.jpg?param=96y96"},
		{"https://img.example.com/%7Bsize%7D/a.jpg", 240, "https://img.example.com/240/a.jpg"},
		{"https://img.example.com/a.jpg?w={size}", 0, "https://img.example.com/a.jpg?w=600"},
		{"https://img.example.com/a.jpg?size=big", 96, "https://img.example.com/a.jpg?size=big"},
	} {
		if got := SizedImage(c.in, c.px); got != c.want {
			t.Errorf("SizedImage(%q, %d) = %q, want %q", c.in, c.px, got, c.want)
		}
	}
}
