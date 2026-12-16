package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"math"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

// artwork 保存可绘制封面及派生的主色和模糊背景。
type artwork struct {
	bmp      *ui.Bitmap
	backdrop *ui.Bitmap
	tint     style.Color // 封面最鲜艳的颜色
	failed   bool
	used     time.Time // 上次请求时间
	size     int       // 保留的字节数：封面数据、纹理及背景像素
}

// artCache 在协程中加载封面，缓存上限为 artLimit 字节；显示时保留 GPU 像素，CPU 只留压缩数据。
// 所有方法由主线程调用，后台结果通过 post 返回。
type artCache struct {
	art map[string]*artwork
	// gone 弱引用已淘汰但仍被页面持有的封面，重新获取时复用，避免重复加载。
	gone map[string]weak.Pointer[artwork]
	busy map[string]bool
	// loads 按尺寸键共享加载，sources 按 URL 共享下载；背景与封面共享解码，最后一个加载完成后释放中间数据。
	loads   map[string]*artLoad
	sources map[string]*artSource
	sem     chan struct{}
	pixels  *pixelBudget // 并发解码的封面数
	post    func(func())
	now     func() time.Time
	size    int // art 中封面占用的字节数
	limit   int
	store   *coverStore // 压缩封面落盘，RAM 淘汰后仍可快速恢复。
	// decoded 统计上次归还堆内存后解码的像素，空闲时由 tidy 触发归还。
	decoded int
	tidy    *time.Timer
	free    func() // 归还堆内存，测试中替换以免真的回收
}

// artLimit 限制封面及其纹理的总字节数；不按时间过期，返回旧页面可直接复用。
// 浏览很多页面时会持续带入新封面，上限过高会长时间占用几十 MB 纹理。
const artLimit = 16 << 20

func newArtCache(post func(func())) *artCache {
	return &artCache{art: map[string]*artwork{}, gone: map[string]weak.Pointer[artwork]{}, busy: map[string]bool{}, loads: map[string]*artLoad{}, sources: map[string]*artSource{}, sem: make(chan struct{}, 8), pixels: newPixelBudget(decodePixels), post: post, now: time.Now, limit: artLimit, free: debug.FreeOSMemory}
}

// 超限时按最近使用顺序淘汰到上限的四分之三，减少排序频率，正在显示的封面因刚被访问而保留。
func (c *artCache) add(key string, a *artwork) {
	c.art[key] = a
	c.size += a.size
	if c.size <= c.limit {
		return
	}
	for key, p := range c.gone {
		if p.Value() == nil {
			delete(c.gone, key)
		}
	}
	keys := make([]string, 0, len(c.art))
	for key := range c.art {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(x, y string) int { return c.art[x].used.Compare(c.art[y].used) })
	for _, key := range keys {
		if c.size <= c.limit*3/4 {
			break
		}
		a := c.art[key]
		delete(c.art, key)
		c.size -= a.size
		c.gone[key] = weak.Make(a)
	}
}

// textureBytes 估算位图及其减半层占用的像素内存。此前缓存只计压缩数据，
// 上限实际能留下多出数倍的纹理，浏览越久占用越大。
func textureBytes(b *ui.Bitmap) int {
	if b == nil {
		return 0
	}
	w, h := b.Size()
	// 各减半层相加约为底图的三分之一。
	return w * h * 4 * 4 / 3
}

// get 返回封面，加载期间返回 nil。
func (c *artCache) get(url string, backdrop bool) *artwork {
	if url == "" {
		return nil
	}
	key := url
	if backdrop {
		key += "#backdrop"
	}
	now := c.now()
	if a, ok := c.art[key]; ok {
		a.used = now
		return a
	}
	if a := c.gone[key].Value(); a != nil {
		delete(c.gone, key)
		a.used = now
		c.add(key, a)
		return a
	}
	if c.busy[key] {
		return nil
	}
	c.busy[key] = true
	l := c.hold(url)
	go func() {
		c.load(url, l)
		var blurred *image.RGBA
		if l.err == nil && backdrop {
			blurred = blurImage(l.img)
		}
		c.post(func() {
			delete(c.busy, key)
			c.letGo(url, l)
			c.decoded += l.pixels
			l.pixels = 0
			c.tidyUp()
			if l.err != nil {
				c.add(key, &artwork{failed: true, used: c.now()})
				return
			}
			// 背景与封面共享位图但各计容量，因为任意一项都可能单独保留。
			a := &artwork{bmp: l.bmp, tint: l.tint, used: c.now(), size: l.size + textureBytes(l.bmp)}
			if blurred != nil {
				a.backdrop = ui.NewBitmap(blurred)
				a.size += len(blurred.Pix)
			}
			c.add(key, a)
			// 保留到 post 触发的显示帧之后再释放像素，后续可从压缩数据重新解码。
			time.AfterFunc(artRelease, func() { mygo.RunOnMain(l.bmp.ReleasePixels) })
		})
	}()
	return nil
}

// artLoad 在同一尺寸下供封面和背景共享。
type artLoad struct {
	once sync.Once
	src  *artSource
	bmp  *ui.Bitmap
	img  image.Image
	tint style.Color
	size int
	err  error
	n    int // 等待该加载的数量，在主线程计数
	// pixels 记录原始封面解码所需的像素数。
	pixels int
}

// artSource 共享下载数据；支持服务端缩放的不同尺寸各自下载。
type artSource struct {
	url  string
	once sync.Once
	data []byte
	err  error
	n    int // 引用该加载的数量，在主线程计数
}

// hold 获取并持有指定尺寸的共享加载，直到 letGo。
func (c *artCache) hold(key string) *artLoad {
	l := c.loads[key]
	if l == nil {
		url := fetchURL(key)
		s := c.sources[url]
		if s == nil {
			s = &artSource{url: url}
			c.sources[url] = s
		}
		s.n++
		l = &artLoad{src: s}
		c.loads[key] = l
	}
	l.n++
	return l
}

// letGo 释放加载引用，无其他使用者时一并释放下载数据。
func (c *artCache) letGo(key string, l *artLoad) {
	if l.n--; l.n > 0 {
		return
	}
	if c.loads[key] == l {
		delete(c.loads, key)
	}
	s := l.src
	if s.n--; s.n == 0 && c.sources[s.url] == s {
		delete(c.sources, s.url)
	}
}

// load 在协程中下载并解码；同键后续请求等待首个请求完成。
func (c *artCache) load(key string, l *artLoad) {
	l.once.Do(func() {
		_, px := splitSized(key)
		s := l.src
		// 从下载到解码持续占用并发槽，防止下载快于解码而堆积数 MB 的原图。
		c.sem <- struct{}{}
		defer func() { <-c.sem }()
		s.once.Do(func() {
			if c.store != nil {
				s.data, s.err = c.store.fetch(s.url)
			} else {
				s.data, s.err = music.Fetch(s.url)
			}
		})
		if l.err = s.err; l.err != nil {
			return
		}
		decode := func(data []byte) {
			n := coverPixels(data)
			l.pixels += n
			took := c.pixels.take(n)
			l.bmp, l.img, l.size, l.err = artOf(data, px)
			c.pixels.give(took)
		}
		decode(s.data)
		if l.err != nil && c.store != nil && c.store.invalidate(s.url) {
			// 文件头有效并不代表像素完整；坏磁盘条目只重取一次，不反复解码同一坏文件。
			if data, err := c.store.fetch(s.url); err == nil {
				decode(data)
			} else {
				l.err = err
			}
		}
		if l.err == nil {
			l.tint = dominantColor(l.img)
		} else if c.store != nil {
			c.store.invalidate(s.url)
		}
	})
}

// decodePixels 限制并发解码像素总量；3000 像素宽的图缩小前可占约 25 MB，大图只允许两三张，小图仍可八张并行。
const decodePixels = 24 << 20

// coverPixels 从图像头读取像素数，无法读取时返回 0。
func coverPixels(data []byte) int {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(stillCover(data)))
	if err != nil {
		return 0
	}
	return cfg.Width * cfg.Height
}

// 大量解码结束并空闲 tidyAfter 后归还堆内存，tidyPixels 为触发阈值，避免 Go 长时间保留峰值占用。
// 阈值按解码像素计，四字节一像素：1M 像素约等于 4 MB。此前取 32M 像素（约 128 MB），
// 按缩略图尺寸浏览几乎到不了，归还只在启动时发生，页面越开越多后占用便一直留在进程里。
const (
	tidyAfter  = 3 * time.Second
	tidyPixels = 1 << 20
)

// tidyUp 在大量解码结束且空闲一段时间后归还堆内存。
func (c *artCache) tidyUp() {
	if c.decoded < tidyPixels {
		return
	}
	if c.tidy != nil {
		c.tidy.Reset(tidyAfter)
		return
	}
	var t *time.Timer
	t = time.AfterFunc(tidyAfter, func() {
		c.post(func() {
			if c.tidy != t {
				return
			}
			c.tidy = nil
			c.tidyNow()
		})
	})
	c.tidy = t
}

// tidyNow 在计时器到期时归还；仍有加载就重新安排，不能就此放弃。
func (c *artCache) tidyNow() {
	// 连续翻页会让加载始终非空，旧实现直接 return，浏览后 Go 保留的峰值堆再也回不到系统。
	if len(c.loads) > 0 {
		c.tidyUp()
		return
	}
	c.decoded = 0
	go c.free()
}

// pixelBudget 按可用像素容量限制并发。
type pixelBudget struct {
	mu         sync.Mutex
	cond       sync.Cond
	free, size int
}

func newPixelBudget(size int) *pixelBudget {
	b := &pixelBudget{free: size, size: size}
	b.cond.L = &b.mu
	return b
}

// take 等待并占用 n 个像素；单图超限时占满预算以便独占处理，返回实际占用量供释放。
func (b *pixelBudget) take(n int) int {
	n = min(n, b.size)
	b.mu.Lock()
	for b.free < n {
		b.cond.Wait()
	}
	b.free -= n
	b.mu.Unlock()
	return n
}

func (b *pixelBudget) give(n int) {
	b.mu.Lock()
	b.free += n
	b.mu.Unlock()
	b.cond.Broadcast()
}

// artRelease 保留像素至首次显示帧及其缩略图生成之后。
const artRelease = 2 * time.Second

// artOf 解码封面并按 px 缩小，只为缩小后的图像创建位图，避免嵌入式大封面产生完整位图。
func artOf(b []byte, px int) (*ui.Bitmap, image.Image, int, error) {
	b = stillCover(b)
	img, err := decodeImage(b)
	if err != nil {
		return nil, nil, 0, err
	}
	if size := img.Bounds().Size(); px > 0 && max(size.X, size.Y) > px*3/2 {
		if small, data, err := shrinkArt(img, px); err == nil {
			bmp, err := ui.DecodeBitmap(data)
			if err != nil {
				return nil, nil, 0, err
			}
			return bmp, small, len(data), nil
		}
	}
	bmp, err := ui.DecodeBitmap(b)
	if err != nil {
		return nil, nil, 0, err
	}
	return bmp, img, len(b), nil
}

// fetchURL 优先使用音源提供的服务端缩放地址。
func fetchURL(key string) string {
	url, px := splitSized(key)
	return music.SizedImage(url, px)
}

func splitSized(key string) (string, int) {
	i := strings.LastIndexByte(key, '#')
	if i < 0 {
		return key, 0
	}
	px, err := strconv.Atoi(key[i+1:])
	if err != nil {
		return key, 0
	}
	return key[:i], px
}

// shrinkArt 将长边缩至 px 并编码，位图保留数据以便重新解码像素。
func shrinkArt(img image.Image, px int) (image.Image, []byte, error) {
	size := img.Bounds().Size()
	w, h := px, size.Y*px/size.X
	if size.Y > size.X {
		w, h = size.X*px/size.Y, px
	}
	img = halveTo(img, max(w, h))
	small := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, small, &jpeg.Options{Quality: 90}); err != nil {
		return nil, nil, err
	}
	return small, buf.Bytes(), nil
}

// halveTo 先逐次按四像素均值减半，直到长边不足 px 的两倍；大图直接高质量缩放约慢三倍。
func halveTo(img image.Image, px int) image.Image {
	size := img.Bounds().Size()
	for max(size.X, size.Y) >= 4*px {
		half := image.NewRGBA(image.Rect(0, 0, max(size.X/2, 1), max(size.Y/2, 1)))
		draw.ApproxBiLinear.Scale(half, half.Bounds(), img, img.Bounds(), draw.Src, nil)
		img, size = half, half.Bounds().Size()
	}
	return img
}

func decodeImage(b []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(stillCover(b)))
	return img, err
}

// stillCover 将动态 WebP 转为首帧静态图，不依赖文件扩展名，避免静态解码器失败。
func stillCover(b []byte) []byte {
	if still := firstWebPFrame(b); still != nil {
		return still
	}
	return b
}

// firstWebPFrame 提取动态 WebP 首帧，非动态 WebP 返回 nil。
func firstWebPFrame(b []byte) []byte {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return nil
	}
	chunk := func(b []byte) (name string, body, rest []byte, ok bool) {
		if len(b) < 8 {
			return "", nil, nil, false
		}
		n := int(binary.LittleEndian.Uint32(b[4:8]))
		if n > len(b)-8 {
			return "", nil, nil, false
		}
		end := min(len(b), 8+n+n&1)
		return string(b[:4]), b[8 : 8+n], b[end:], true
	}
	riff := func(chunks ...[]byte) []byte {
		body := []byte("WEBP")
		for _, c := range chunks {
			body = append(body, c...)
		}
		out := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body)))
		return append(out, body...)
	}
	for rest := b[12:]; ; {
		name, body, next, ok := chunk(rest)
		if !ok {
			return nil
		}
		rest = next
		if name != "ANMF" || len(body) < 16 {
			continue
		}
		// 帧头包含位置、尺寸和时长，随后是静态 WebP 数据块，透明度块在前。
		w, h := body[6:9], body[9:12]
		frame := body[16:]
		var alpha []byte
		for len(frame) > 0 {
			name, _, after, ok := chunk(frame)
			if !ok {
				return nil
			}
			whole := frame[:len(frame)-len(after)]
			switch name {
			case "ALPH":
				alpha = whole
			case "VP8L":
				return riff(whole)
			case "VP8 ":
				if alpha == nil {
					return riff(whole)
				}
				// 带透明度时必须用含尺寸的扩展头。
				vp8x := []byte{'V', 'P', '8', 'X', 10, 0, 0, 0, 0x10, 0, 0, 0}
				vp8x = append(append(vp8x, w...), h...)
				return riff(vp8x, alpha, whole)
			}
			frame = after
		}
		return nil
	}
}

func shrink(img image.Image, n int) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			x0, x1 := b.Min.X+x*b.Dx()/n, b.Min.X+(x+1)*b.Dx()/n
			y0, y1 := b.Min.Y+y*b.Dy()/n, b.Min.Y+(y+1)*b.Dy()/n
			var r, g, bl, cnt uint32
			for yy := y0; yy < max(y1, y0+1); yy += max(1, (y1-y0)/4) {
				for xx := x0; xx < max(x1, x0+1); xx += max(1, (x1-x0)/4) {
					cr, cg, cb, _ := img.At(xx, yy).RGBA()
					r, g, bl, cnt = r+cr>>8, g+cg>>8, bl+cb>>8, cnt+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / cnt), uint8(g / cnt), uint8(bl / cnt), 255})
		}
	}
	return out
}

// dominantColor 取覆盖较广的鲜艳色相，并平均该色相的饱和像素。
func dominantColor(img image.Image) style.Color {
	small := shrink(img, 24)
	const buckets = 18
	var weight [buckets]float64
	var sum [buckets][3]float64
	var gray [3]float64
	for i := 0; i < len(small.Pix); i += 4 {
		r, g, b := float64(small.Pix[i])/255, float64(small.Pix[i+1])/255, float64(small.Pix[i+2])/255
		h, s, v := hsv(r, g, b)
		gray[0], gray[1], gray[2] = gray[0]+r, gray[1]+g, gray[2]+b
		w := s * s * v
		if s < 0.15 || v < 0.15 {
			continue
		}
		k := int(h/360*buckets) % buckets
		weight[k] += w
		sum[k][0], sum[k][1], sum[k][2] = sum[k][0]+r*w, sum[k][1]+g*w, sum[k][2]+b*w
	}
	best := 0
	for k := range weight {
		if weight[k] > weight[best] {
			best = k
		}
	}
	if weight[best] < 2 {
		n := float64(len(small.Pix) / 4)
		return style.RGB(uint8(gray[0]/n*255), uint8(gray[1]/n*255), uint8(gray[2]/n*255))
	}
	w := weight[best]
	return style.RGB(uint8(sum[best][0]/w*255), uint8(sum[best][1]/w*255), uint8(sum[best][2]/w*255))
}

func hsv(r, g, b float64) (h, s, v float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v = mx
	if mx == 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	switch {
	case d == 0:
		h = 0
	case mx == r:
		h = math.Mod((g-b)/d, 6) * 60
	case mx == g:
		h = ((b-r)/d + 2) * 60
	default:
		h = ((r-g)/d + 4) * 60
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

// blurImage 缩小并模糊封面、增强饱和度，用作平滑放大的背景。
func blurImage(img image.Image) *image.RGBA {
	const n = 48
	small := shrink(img, n)
	px := make([][3]float64, n*n)
	for i := range px {
		r, g, b := float64(small.Pix[4*i]), float64(small.Pix[4*i+1]), float64(small.Pix[4*i+2])
		l := 0.3*r + 0.59*g + 0.11*b
		px[i] = [3]float64{l + (r-l)*1.5, l + (g-l)*1.5, l + (b-l)*1.5}
	}
	tmp := make([][3]float64, n*n)
	for range 3 {
		boxBlur(px, tmp, n, 5)
	}
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for i, p := range px {
		for c := range 3 {
			out.Pix[4*i+c] = uint8(math.Max(0, math.Min(255, p[c])))
		}
		out.Pix[4*i+3] = 255
	}
	return out
}

// boxBlur 先横向再纵向做半径 r 的均值模糊，边缘使用钳制采样。
func boxBlur(px, tmp [][3]float64, n, r int) {
	at := func(i int) int { return max(0, min(n-1, i)) }
	for y := range n {
		for x := range n {
			var s [3]float64
			for k := -r; k <= r; k++ {
				p := px[y*n+at(x+k)]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			d := float64(2*r + 1)
			tmp[y*n+x] = [3]float64{s[0] / d, s[1] / d, s[2] / d}
		}
	}
	for y := range n {
		for x := range n {
			var s [3]float64
			for k := -r; k <= r; k++ {
				p := tmp[at(y+k)*n+x]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			d := float64(2*r + 1)
			px[y*n+x] = [3]float64{s[0] / d, s[1] / d, s[2] / d}
		}
	}
}
