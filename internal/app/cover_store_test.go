package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func coverStoreImage(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetRGBA(x, y, color.RGBA{shade, uint8(x), uint8(y), 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func checkCoverFetch(t *testing.T, c *coverStore, url string, want []byte) {
	t.Helper()
	got, err := c.fetch(url)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("fetch %s: got %d bytes, err %v; want %d bytes", url, len(got), err, len(want))
	}
}

// 重新创建实例后仍可从磁盘取得封面，不会再次访问网络。
func TestCoverStorePersistsAcrossInstances(t *testing.T) {
	data := coverStoreImage(t, 20)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	dir := t.TempDir()
	checkCoverFetch(t, newCoverStore(dir, 128<<20), srv.URL, data)
	checkCoverFetch(t, newCoverStore(dir, 128<<20), srv.URL, data)
	if got := calls.Load(); got != 1 {
		t.Fatalf("network requests = %d, want 1", got)
	}
}

// 图像头仍有效但像素已截断的磁盘封面应自动重新下载，不会将损坏长期保留。
func TestCoverStoreRecoversTruncatedPixelsDuringLoad(t *testing.T) {
	data := coverStoreImage(t, 35)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	store := newCoverStore(t.TempDir(), 128<<20)
	checkCoverFetch(t, store, srv.URL, data)
	entries, err := os.ReadDir(store.dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("缓存文件未写入：%v", err)
	}
	// PNG 的前 33 字节包含完整 IHDR，DecodeConfig 成功，Decode 会因缺少像素失败。
	if err := os.WriteFile(filepath.Join(store.dir, entries[0].Name()), data[:33], 0o600); err != nil {
		t.Fatal(err)
	}
	cache := newArtCache(func(func()) {})
	cache.store = store
	load := cache.hold(srv.URL)
	cache.load(srv.URL, load)
	if load.err != nil || load.bmp == nil || calls.Load() != 2 {
		t.Fatalf("损坏像素未自动恢复：err=%v，网络次数=%d", load.err, calls.Load())
	}
	checkCoverFetch(t, newCoverStore(store.dir, 128<<20), srv.URL, data)
	if calls.Load() != 2 {
		t.Fatal("恢复后的封面未复用磁盘缓存")
	}
}

// 本地封面每次直接读取，文件修改或删除后不会返回旧缓存。
func TestCoverStoreLocalFileChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	dir := t.TempDir()
	c := newCoverStore(dir, 128<<20)
	for _, shade := range []uint8{10, 90} {
		data := coverStoreImage(t, shade)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		checkCoverFetch(t, c, music.FileURL(path), data)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := c.fetch(music.FileURL(path)); err == nil {
		t.Fatal("removed local cover still available")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("local fetch left disk cache entries: %v, %v", entries, err)
	}
}

// 网络失败、空响应和无效图片不会被缓存，后续请求可恢复为有效封面。
func TestCoverStoreDoesNotCacheFailures(t *testing.T) {
	for _, failure := range []string{"http", "empty", "invalid"} {
		t.Run(failure, func(t *testing.T) {
			data := coverStoreImage(t, 30)
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					switch failure {
					case "http":
						http.Error(w, "unavailable", http.StatusServiceUnavailable)
					case "invalid":
						_, _ = w.Write([]byte("broken image"))
					}
					return
				}
				_, _ = w.Write(data)
			}))
			defer srv.Close()
			c := newCoverStore(t.TempDir(), 128<<20)
			_, err := c.fetch(srv.URL)
			if failure == "http" && err == nil {
				t.Fatal("HTTP failure was hidden")
			}
			checkCoverFetch(t, c, srv.URL, data)
			checkCoverFetch(t, c, srv.URL, data)
			if got := calls.Load(); got != 2 {
				t.Fatalf("network requests = %d, want 2", got)
			}
		})
	}
}

// 损坏或过大的磁盘文件会回退网络并修复，不会持续毒化封面缓存。
func TestCoverStoreRepairsBadFiles(t *testing.T) {
	for _, oversized := range []bool{false, true} {
		t.Run(fmt.Sprint(oversized), func(t *testing.T) {
			data := coverStoreImage(t, 40)
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				_, _ = w.Write(data)
			}))
			defer srv.Close()
			dir := t.TempDir()
			limit := int64(len(data) * 2)
			c := newCoverStore(dir, limit)
			checkCoverFetch(t, c, srv.URL, data)
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("cache entries: %v, %v", entries, err)
			}
			bad := []byte("corrupted")
			if oversized {
				bad = bytes.Repeat([]byte{0}, int(limit)+1)
			}
			if err := os.WriteFile(filepath.Join(dir, entries[0].Name()), bad, 0o600); err != nil {
				t.Fatal(err)
			}
			checkCoverFetch(t, c, srv.URL, data)
			checkCoverFetch(t, c, srv.URL, data)
			if got := calls.Load(); got != 2 {
				t.Fatalf("network requests = %d, want 2", got)
			}
		})
	}
}

// 容量不足时淘汰磁盘上最久未使用的封面，命中会延长其保留时间。
func TestCoverStoreEvictsLeastRecentlyUsed(t *testing.T) {
	data := coverStoreImage(t, 50)
	var mu sync.Mutex
	calls := make(map[string]int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls[r.URL.Path]++
		mu.Unlock()
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	dir := t.TempDir()
	c := newCoverStore(dir, int64(len(data)*2))
	c.now = func() time.Time { return time.Unix(300, 0) }
	checkCoverFetch(t, c, srv.URL+"/a", data)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache entries: %v, %v", entries, err)
	}
	first := entries[0].Name()
	checkCoverFetch(t, c, srv.URL+"/b", data)
	entries, err = os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("cache entries: %v, %v", entries, err)
	}
	// 主动设置历史 mtime，淘汰次序不取决于测试运行速度或文件系统时间精度。
	for _, e := range entries {
		used := time.Unix(100, 0)
		if e.Name() != first {
			used = time.Unix(200, 0)
		}
		if err := os.Chtimes(filepath.Join(dir, e.Name()), used, used); err != nil {
			t.Fatal(err)
		}
	}
	checkCoverFetch(t, c, srv.URL+"/a", data)
	checkCoverFetch(t, c, srv.URL+"/c", data)
	checkCoverFetch(t, c, srv.URL+"/a", data)
	checkCoverFetch(t, c, srv.URL+"/b", data)
	mu.Lock()
	defer mu.Unlock()
	if calls["/a"] != 1 || calls["/b"] != 2 || calls["/c"] != 1 {
		t.Fatalf("network requests = %v, want a:1 b:2 c:1", calls)
	}
}

// 不可用的缓存目录、禁用缓存或单张超限都不影响网络获取。
func TestCoverStoreUnavailableOrTooSmall(t *testing.T) {
	data := coverStoreImage(t, 60)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*coverStore{
		newCoverStore(filepath.Join(blocked, "covers"), 128<<20),
		newCoverStore("", 128<<20),
		newCoverStore(t.TempDir(), 0),
		newCoverStore(t.TempDir(), int64(len(data)-1)),
	} {
		before := calls.Load()
		checkCoverFetch(t, c, srv.URL, data)
		checkCoverFetch(t, c, srv.URL, data)
		if got := calls.Load() - before; got != 2 {
			t.Fatalf("network requests = %d, want 2", got)
		}
	}
}

// 并发请求同一封面都能取得正确数据，共享目录的并发写入仍遵守容量上限。
func TestCoverStoreConcurrentFetches(t *testing.T) {
	data := coverStoreImage(t, 70)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	dir := t.TempDir()
	c := newCoverStore(dir, int64(len(data)*3))
	var wg sync.WaitGroup
	fetch := func(c *coverStore, url string) {
		defer wg.Done()
		got, err := c.fetch(url)
		if err != nil || !bytes.Equal(got, data) {
			t.Errorf("concurrent fetch: %d bytes, err %v", len(got), err)
		}
	}
	for range 24 {
		wg.Add(1)
		go fetch(c, srv.URL)
	}
	wg.Wait()
	other := newCoverStore(dir, c.limit)
	for i := range 24 {
		wg.Add(1)
		store := c
		if i%2 == 0 {
			store = other
		}
		go fetch(store, fmt.Sprintf("%s/%d", srv.URL, i))
	}
	wg.Wait()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var size int64
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		size += info.Size()
	}
	if size > c.limit {
		t.Fatalf("disk bytes = %d, limit %d", size, c.limit)
	}
}

// 原子替换失败时仍返回网络封面并清理临时文件。
func TestCoverStoreCleansFailedRename(t *testing.T) {
	data := coverStoreImage(t, 80)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	dir := t.TempDir()
	c := newCoverStore(dir, 128<<20)
	checkCoverFetch(t, c, srv.URL, data)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache entries: %v, %v", entries, err)
	}
	path := filepath.Join(dir, entries[0].Name())
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	// 非空目录既无法作为坏缓存删除，也无法被临时文件替换。
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "occupied"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	checkCoverFetch(t, c, srv.URL, data)
	entries, err = os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("temporary file left behind: %v, %v", entries, err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("network requests = %d, want 2", got)
	}
}

// 达到读取上限的超大本地封面被拒绝，不尝试读入内存。
func TestCoverStoreRejectsOversizedLocalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	if err := os.WriteFile(path, bytes.Repeat([]byte{1}, int(coverFileLimit)+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newCoverStore(t.TempDir(), 128<<20).fetch(music.FileURL(path)); err == nil {
		t.Fatal("oversized local cover was read")
	}
}
