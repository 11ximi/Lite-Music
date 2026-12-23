package music

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Agent 是应用获取播放与展示内容时声明的身份。
const Agent = "LiteMusic/0.2"

// fetchClient 用于获取封面：封面较小，慢请求不应长时间占用连接。
var fetchClient = &http.Client{Timeout: 30 * time.Second}

// maxFetch 是封面允许的最大字节数。
const maxFetch = 64 << 20

// SizedImage 返回以 px 像素宽显示图片 u 时应获取的 URL：
// URL 中用 {size} 占位时填入尺寸，否则原样返回。
func SizedImage(u string, px int) string {
	if px <= 0 {
		px = placeholderSize
	}
	if !strings.Contains(u, "size") {
		return u
	}
	return sizePlaceholder.ReplaceAllLiteralString(u, strconv.Itoa(px))
}

// placeholderSize 是未指定尺寸时请求图片所用的尺寸：应用显示图片的最大尺寸。
const placeholderSize = 600

// sizePlaceholder 匹配图片 URL 中的尺寸占位符，兼容音源给出的原始形式和
// URL 解析重写后的转义形式。
var sizePlaceholder = regexp.MustCompile(`\{size\}|%7[Bb]size%7[Dd]`)

// Fetch 返回 url 的内容（网页或 file://），如图片封面。
func Fetch(u string) ([]byte, error) {
	if path, ok := PathOf(u); ok {
		return os.ReadFile(path)
	}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", Agent)
	res, err := fetchClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, maxFetch))
}

// HeadersStay 在需要发送 headers 时返回 client 的副本：重定向到 host 及其
// 子域之外时去掉这些请求头，避免音源的令牌等泄露给他人。Go 仅对 Cookie 和
// Authorization 执行此规则，这里扩展到所有请求头。
func HeadersStay(client *http.Client, host string, headers map[string]string) *http.Client {
	if len(headers) == 0 {
		return client
	}
	host = strings.ToLower(host)
	c := *client
	c.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if to := strings.ToLower(next.URL.Hostname()); to != host && !strings.HasSuffix(to, "."+host) {
			for k := range headers {
				next.Header.Del(k)
			}
		}
		return nil
	}
	return &c
}

// FileURL 返回路径对应的 file:// URL。
func FileURL(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // C:/Music
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// PathOf 返回 file:// URL 指向的路径，以及 u 是否为 file:// URL。
func PathOf(u string) (string, bool) {
	if !strings.HasPrefix(u, "file:") {
		return "", false
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Path == "" {
		return "", false
	}
	path := parsed.Path
	if runtime.GOOS == "windows" {
		path = strings.TrimPrefix(path, "/")
	}
	return filepath.FromSlash(path), true
}
