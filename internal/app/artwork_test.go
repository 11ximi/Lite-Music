package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 动态 WebP 封面只显示首帧，位图释放像素后重新解码也保持一致。
func TestAnimatedWebPCover(t *testing.T) {
	b, err := os.ReadFile("testdata/animated.webp")
	if err != nil {
		t.Fatal(err)
	}
	bmp, img, _, err := artOf(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	if r := img.Bounds(); r.Dx() != 24 || r.Dy() != 24 {
		t.Errorf("first frame is %v, want 24×24", r)
	}
	if w, h := bmp.Size(); w != 24 || h != 24 {
		t.Errorf("bitmap is %d×%d, want 24×24", w, h)
	}
}

// 大封面只为缩小后的图像创建位图；此前 4000 像素封面的 96 像素缩略图耗费约 120 MB。
func TestBigCoverThumbnailSkipsFullBitmap(t *testing.T) {
	const n = 2000
	src := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			src.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	var data bytes.Buffer
	if err := jpeg.Encode(&data, src, nil); err != nil {
		t.Fatal(err)
	}
	src = nil

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	bmp, img, _, err := artOf(data.Bytes(), 96)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := bmp.Size(); w != 96 || h != 96 {
		t.Errorf("bitmap is %d×%d, want 96×96", w, h)
	}
	if r := img.Bounds(); r.Dx() != 96 || r.Dy() != 96 {
		t.Errorf("image is %v, want 96×96", r)
	}
	// JPEG 解码和缩放各约需每像素 1.5 字节；完整 RGBA 位图需 4 字节，重复解码再需 1.5 字节。
	if got, budget := after.TotalAlloc-before.TotalAlloc, uint64(4*n*n); got > budget {
		t.Errorf("loading a 96-pixel thumbnail of a %d-pixel cover allocated %d bytes, budget %d", n, got, budget)
	}
}

// 封面缓存超限时淘汰最久未使用的项，再次访问会延长保留时间。
func TestArtCacheDropsLeastRecentCovers(t *testing.T) {
	now := time.Unix(1e9, 0)
	c := newArtCache(func(func()) {})
	c.now, c.limit = func() time.Time { return now }, 100
	for _, key := range []string{"first", "second", "third"} {
		c.add(key, &artwork{used: now, size: 30})
		now = now.Add(time.Minute)
	}
	c.get("first", false)
	c.add("fourth", &artwork{used: now, size: 30})
	if _, ok := c.art["second"]; ok {
		t.Error("kept the cover asked for least recently over the limit")
	}
	for _, key := range []string{"first", "fourth"} {
		if _, ok := c.art[key]; !ok {
			t.Errorf("dropped %q, asked for last", key)
		}
	}
}

// 连续加载封面时空闲归还不能被永久放弃：此前加载非空就直接返回，
// 浏览后 Go 保留的峰值堆再也回不到系统，专用工作集停在九十 MB 以上。
func TestArtCacheTidyRetriesWhileLoading(t *testing.T) {
	c := newArtCache(func(f func()) { f() })
	freed := make(chan struct{}, 1)
	c.free = func() { freed <- struct{}{} }
	c.decoded = tidyPixels
	c.loads["cover"] = &artLoad{}

	c.tidyNow()
	if c.tidy == nil {
		t.Fatal("still loading covers, but the trim was dropped instead of retried")
	}
	c.tidy.Stop()
	c.tidy = nil

	delete(c.loads, "cover")
	c.tidyNow()
	select {
	case <-freed:
	case <-time.After(2 * time.Second):
		t.Fatal("idle after browsing, but the heap was never given back")
	}
}

// 封面仅按容量淘汰；此前五分钟过期会导致返回页面或窗口时重复加载。
func TestArtCacheKeepsCoversUnderLimit(t *testing.T) {
	now := time.Unix(1e9, 0)
	c := newArtCache(func(func()) {})
	c.now = func() time.Time { return now }
	page := &artwork{used: now, size: 100 << 10}
	c.add("page", page)
	for range 60 {
		now = now.Add(time.Minute)
		c.get("other", false)
	}
	if c.get("page", false) != page {
		t.Error("dropped a cover not asked for in an hour, under the limit")
	}
}

// 缓存淘汰仍被引用的封面后，重新获取应复用原对象；此前正在播放页重新打开会闪烁。
func TestArtCacheKeepsHeldCovers(t *testing.T) {
	now := time.Unix(1e9, 0)
	c := newArtCache(func(func()) {})
	c.now, c.limit = func() time.Time { return now }, 60
	held := &artwork{used: now, size: 30}
	c.add("now playing", held)
	for _, key := range []string{"other", "another"} {
		now = now.Add(time.Minute)
		c.add(key, &artwork{used: now, size: 30})
	}
	if _, ok := c.art["now playing"]; ok {
		t.Fatal("kept a cover over the limit")
	}
	if got := c.get("now playing", false); got != held {
		t.Error("loaded again a cover something still held")
	}
	runtime.KeepAlive(held)
}

// 并发请求的不同尺寸共享下载，背景共享封面解码，加载后不额外保留原图；此前三处重复下载和解码。
func TestArtCacheSharesCoverAcrossSizes(t *testing.T) {
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 800, 800)), nil); err != nil {
		t.Fatal(err)
	}
	var fetches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		w.Write(data.Bytes())
	}))
	defer srv.Close()
	posts := make(chan func(), 8)
	c := newArtCache(func(fn func()) { posts <- fn })
	url := srv.URL + "/cover.jpg"
	c.get(sized(url, 96), false)
	c.get(sized(url, 600), false)
	c.get(sized(url, 600), true)
	for range 3 {
		runPost(t, posts)
	}
	if n := fetches.Load(); n != 1 {
		t.Errorf("three sizes of a cover fetched it %d times, want once", n)
	}
	cover, backdrop := c.get(sized(url, 600), false), c.get(sized(url, 600), true)
	if cover == nil || backdrop == nil || backdrop.backdrop == nil {
		t.Fatal("the cover or its backdrop did not load")
	}
	if cover.bmp != backdrop.bmp {
		t.Error("the backdrop decoded the cover it is of again")
	}
	if len(c.loads) > 0 || len(c.sources) > 0 {
		t.Errorf("kept %d loads and %d sources once loaded", len(c.loads), len(c.sources))
	}
}

// 按像素总量限制并发解码，超限大图单独处理以免永久等待；此前并发解码大图耗费数百 MB。
func TestCoversDecodeWhileTheirPixelsFit(t *testing.T) {
	b := newPixelBudget(100)
	done := make(chan int)
	go func() { done <- b.take(1000) }()
	select {
	case n := <-done:
		b.give(n)
	case <-time.After(time.Second):
		t.Fatal("a cover bigger than the budget waited for ever")
	}

	first := b.take(60)
	go func() { done <- b.take(60) }()
	select {
	case <-done:
		t.Fatal("two covers decoded at once whose pixels don't fit together")
	case <-time.After(50 * time.Millisecond):
	}
	b.give(first)
	select {
	case n := <-done:
		b.give(n)
	case <-time.After(time.Second):
		t.Fatal("a cover still waited once the one before it decoded")
	}
}

// 封面按显示尺寸请求，每个尺寸单独缓存，避免为小行下载数兆字节的大图。
func TestCoverFetchedTheSizeItShows(t *testing.T) {
	var data bytes.Buffer
	jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil)
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.RawQuery)
		mu.Unlock()
		w.Write(data.Bytes())
	}))
	defer srv.Close()
	posts := make(chan func(), 8)
	c := newArtCache(func(fn func()) { posts <- fn })
	cover := srv.URL + "/cover.jpg?param={size}y{size}"
	c.get(sized(cover, 96), false)
	c.get(sized(cover, 600), false)
	for range 2 {
		runPost(t, posts)
	}
	slices.Sort(asked)
	if want := []string{"param=600y600", "param=96y96"}; !slices.Equal(asked, want) {
		t.Errorf("fetched %q, want %q", asked, want)
	}
}
