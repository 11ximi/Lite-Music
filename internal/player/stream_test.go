package player

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/YisuCoder/Lite-Music/internal/music"
)

func TestFrameSize(t *testing.T) {
	// MPEG-1 Layer III，320 kbps，44.1 kHz，无填充。
	if n := frameSize([]byte{0xff, 0xfb, 0xe0, 0x44}); n != 1044 {
		t.Errorf("frame size %d", n)
	}
	if n := frameSize([]byte{0xff, 0x00, 0xe0, 0x44}); n != 0 {
		t.Errorf("no frame: %d", n)
	}
}

// decodeAll 从开头解码整首歌曲。
func decodeAll(t *testing.T, b []byte) []float32 {
	t.Helper()
	s, err := openStream(downloaded(b), 600000)
	if err != nil {
		t.Fatal(err)
	}
	var out []float32
	buf := make([]float32, 4096)
	for {
		n, err := s.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil || n == 0 {
			return out
		}
	}
}

// maxDiff 返回 a 与 b 在较短长度内的最大差值。
func maxDiff(a, b []float32) float64 {
	d := 0.0
	for i := range min(len(a), len(b)) {
		d = math.Max(d, math.Abs(float64(a[i]-b[i])))
	}
	return d
}

// 跳到 128 kbps MP3 中间时（其帧会借用前两帧的数据），
// 播放的是该处音乐而非一段噪声。
func TestMP3SeekIsClean(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	ref := decodeAll(t, b)
	dl := downloaded(b)
	s, err := openMP3Stream(dl, int64(len(ref)/2)*1000/44100)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4096)
	for i := 1; i < 40; i++ {
		frame := s.frames * int64(i) / 41
		if err := s.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
		n, _ := s.Read(buf)
		// 解码器起点（从第一帧起按 MP3 帧计数）及其后播放的内容。
		var at int64
		if from := frame - preroll; from > 0 {
			off := s.start + int64(float64(dl.size-s.start)*float64(from)/float64(s.frames))
			off = findFrame(dl, off)
			k := int64(0)
			for p := s.start; p < off; p += int64(frameSize(dl.peek(p, 4))) {
				k++
			}
			at = (k*1152 + preroll) * 2
		} else {
			at = frame * 2
		}
		if d := maxDiff(buf[:n], ref[at:]); d > 1e-4 {
			t.Errorf("seek to frame %d: off by up to %.3f", frame, d)
		}
	}
}

// FLAC 按采样原样播放，跳转可精确到采样点。
func TestFLACSeek(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	ref := decodeAll(t, b)
	if len(ref) != 5*44100*2 {
		t.Fatalf("decoded %d samples", len(ref))
	}
	s, err := openStream(downloaded(b), 5000)
	if err != nil {
		t.Fatal(err)
	}
	if s.SampleRate() != 44100 || s.Len() != 5*44100 {
		t.Fatalf("rate %d, length %d", s.SampleRate(), s.Len())
	}
	buf := make([]float32, 4096)
	for _, frame := range []int64{0, 1, 4095, 4096, 50000, 123457, 200000} {
		if err := s.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
		n, err := s.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		if d := maxDiff(buf[:n], ref[frame*2:]); d != 0 {
			t.Errorf("seek to %d: off by up to %.4f", frame, d)
		}
	}
}

// 元数据块长度第 2 位被置位时，FLAC 应从第一个帧开始播放。此前把块长度
// 按位或进头部 4 字节，而不是加到其后，导致多数无损歌曲提前 4 字节开始，
// 解码失败并被跳过。
func TestFLACMetadataLength(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.flac")
	if err != nil {
		t.Fatal(err)
	}
	ref := decodeAll(t, b)
	// 最后一个块的头部不再位于末尾：其后跟一个 6 字节的填充块。
	off := int64(4)
	for b[off]&0x80 == 0 {
		off += 4 + (int64(b[off+1])<<16 | int64(b[off+2])<<8 | int64(b[off+3]))
	}
	start := off + 4 + (int64(b[off+1])<<16 | int64(b[off+2])<<8 | int64(b[off+3]))
	padded := append([]byte(nil), b[:start]...)
	padded[off] &^= 0x80
	padded = append(padded, 0x81, 0, 0, 6, 0, 0, 0, 0, 0, 0)
	padded = append(padded, b[start:]...)

	s, err := openStream(downloaded(padded), 5000)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 4096)
	n, err := s.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if d := maxDiff(buf[:n], ref); d != 0 {
		t.Errorf("off by up to %.4f", d)
	}
}

// 歌曲流入缓存文件（而非应用内存）即可播放，全部到达后由缓存保留；
// 下载中断则不留文件。
func TestStreamIntoCache(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	half := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cut" {
			w.Header().Set("Content-Length", strconv.Itoa(len(b)))
			w.Write(b[:len(b)/2])
			w.(http.Flusher).Flush()
			<-half
			return
		}
		w.Write(b)
	}))
	defer srv.Close()
	defer close(half)
	dir := t.TempDir()
	c := NewCache(dir, 1<<30)
	ref := decodeAll(t, b)

	st := &music.Stream{URL: srv.URL + "/whole", Size: int64(len(b)), Quality: "high", Type: "mp3"}
	s, err := openStream(c.download("src", "1", "high", st), int64(len(ref)/2)*1000/44100)
	if err != nil {
		t.Fatal(err)
	}
	var got []float32
	buf := make([]float32, 4096)
	for {
		n, err := s.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil || n == 0 {
			break
		}
	}
	s.Close()
	if d := maxDiff(got, ref); len(got) != len(ref) || d != 0 {
		t.Errorf("played %d of %d samples, off by up to %.4f", len(got), len(ref), d)
	}
	if dl, _, ok := c.lookup("src", "1", "high"); !ok {
		t.Error("not kept")
	} else {
		dl.Close()
	}

	cut := c.download("src", "2", "high", &music.Stream{URL: srv.URL + "/cut", Size: int64(len(b)), Quality: "high", Type: "mp3"})
	cut.waitFor(int64(len(b) / 2))
	cut.Close()
	for start := time.Now(); time.Since(start) < 2*time.Second; time.Sleep(10 * time.Millisecond) {
		if parts, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(parts) == 0 {
			break
		}
	}
	if parts, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(parts) != 0 {
		t.Errorf("left %v", parts)
	}
	if _, _, ok := c.lookup("src", "2", "high"); ok {
		t.Error("kept a song cut short")
	}
}

// 类型或音质可能使文件写到缓存目录之外时，歌曲仍可播放但不保留。
// 两者直接用于命名文件，因此类型为 "/../../x" 时曾把歌曲和 JSON 写到缓存目录旁。
func TestCacheKeepsOnlyKnownNames(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(b) }))
	defer srv.Close()
	root := t.TempDir()
	dir := filepath.Join(root, "cache")
	c := NewCache(dir, 1<<30)

	for _, tc := range []struct{ quality, typ string }{{"/../../pwned", "mp3"}, {"high", "/../../pwned"}} {
		dl := c.download("src", "1", tc.quality, &music.Stream{URL: srv.URL, Size: int64(len(b)), Type: tc.typ})
		dl.waitFor(int64(len(b)))
		dl.Close()
		for start := time.Now(); time.Since(start) < 2*time.Second; time.Sleep(10 * time.Millisecond) {
			if parts, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(parts) == 0 {
				break
			}
		}
	}
	var outside []string
	filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() && filepath.Dir(path) != dir {
			outside = append(outside, path)
		}
		return nil
	})
	if len(outside) != 0 {
		t.Errorf("wrote %v outside the cache", outside)
	}
	if songs := c.songs(); len(songs) != 0 {
		t.Errorf("kept %v", songs)
	}
}

// 音源声明流所需的请求头会随请求发送。
func TestStreamHeaders(t *testing.T) {
	got := make(chan http.Header, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header
		w.Write([]byte("sound"))
	}))
	defer srv.Close()
	dl := NewCache(t.TempDir(), 1<<30).download("src", "1", "high", &music.Stream{URL: srv.URL, Type: "mp3", Headers: map[string]string{"Authorization": "Bearer token"}})
	defer dl.Close()
	select {
	case h := <-got:
		if h.Get("Authorization") != "Bearer token" {
			t.Errorf("headers %v", h)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no request")
	}
	// 在测试结束前完成下载：此前缓存会在测试目录删除过程中保留歌曲，
	// 导致测试因残留文件失败。
	dl.waitFor(1 << 30)
}

// fileSource 对任意曲目返回一个文件，行为类似内置音源。
type fileSource struct {
	nothing
	path string
}

func (s fileSource) Info() music.Info { return music.Info{ID: "disk"} }
func (s fileSource) Stream(id, quality string) (*music.Stream, error) {
	return &music.Stream{URL: music.FileURL(s.path), Type: "mp3"}, nil
}

// file:// 流直接从磁盘播放，不写入缓存、不访问网络；跳转依据文件各帧的
// 真实起点，否则可变比特率会按比例推算出错。
func TestFileStreamSeeks(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	ref := decodeAll(t, b)
	// 帧后的非音频字节会使时间与字节比例失真，效果类似可变比特率。
	path := filepath.Join(t.TempDir(), "my song #1.mp3")
	if err := os.WriteFile(path, append(slices.Clone(b), make([]byte, len(b)/2)...), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := NewCache(t.TempDir(), 1<<30)
	p := &Player{Cache: cache}
	src := fileSource{path: path}
	info, s, err := p.open(src, music.Track{ID: "1", Source: "disk", Duration: int64(len(ref)/2) * 1000 / 44100}, "high", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, isFile := music.PathOf(info.URL); !isFile {
		t.Fatalf("url %q", info.URL)
	}
	buf := make([]float32, 4096)
	for _, frame := range []int64{0, 100, 44100, 123457, s.Len() - 8192} {
		if err := s.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
		n, err := s.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		if d := maxDiff(buf[:n], ref[frame*2:]); d > 1e-4 {
			t.Errorf("seek to %d: off by up to %.4f", frame, d)
		}
	}
	if songs := cache.songs(); len(songs) != 0 {
		t.Errorf("the cache took %v", songs)
	}
}

// 大小未知的歌曲可在下载中按比特率跳转，落点与已知大小时一致。此前会等待
// 全部下载：插件边获取边转换的歌曲没有大小，点击已下载位置之后会一直无声
// 直到剩余部分下载完。
func TestSeekBeforeAllIsIn(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	durationMs := int64(len(decodeAll(t, b))/2) * 1000 / 44100
	rest := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(b[:len(b)*3/4])
		w.(http.Flusher).Flush()
		<-rest
	}))
	defer srv.Close()
	defer close(rest)
	dl := (*Cache)(nil).download("s", "1", "high", &music.Stream{URL: srv.URL, Type: "mp3"})
	s, err := openStream(dl, durationMs)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	whole, err := openStream(downloaded(b), durationMs)
	if err != nil {
		t.Fatal(err)
	}
	frame := int64(2 * 44100)
	done := make(chan error, 1)
	go func() { done <- s.SetPosition(frame) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waited for the rest of the song")
	}
	if err := whole.SetPosition(frame); err != nil {
		t.Fatal(err)
	}
	got, want := make([]float32, 4096), make([]float32, 4096)
	n, err := s.Read(got)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := whole.Read(want)
	if d := maxDiff(got[:n], want[:m]); d > 1e-4 {
		t.Errorf("landed apart from where it would with its size, by up to %.4f", d)
	}
}

// 没有时长的歌曲在统计帧后给出长度。
func TestFileStreamLengthOfFrames(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.mp3")
	if err != nil {
		t.Fatal(err)
	}
	ref := decodeAll(t, b)
	path := filepath.Join(t.TempDir(), "x.mp3")
	os.WriteFile(path, b, 0o600)
	dl, err := openFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := openStream(dl, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetPosition(0); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Len(), int64(len(ref)/2); got != want {
		t.Errorf("length %d, want %d", got, want)
	}
}

// 缓存不保留的歌曲最多预留 maxPrealloc 内存，无论 API 声明多大；
// 此前会按声明全额预留。
func TestStreamSizeIsNotTrusted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("short")) }))
	defer srv.Close()
	dl := startDownload(srv.URL, 1<<40, nil, nil, nil)
	defer dl.Close()
	dl.mu.Lock()
	n := cap(dl.data)
	dl.mu.Unlock()
	if n > maxPrealloc {
		t.Errorf("set aside %d bytes", n)
	}
}

// Ogg Vorbis 文件能给出长度，并跳到指定帧。
func TestOggSeek(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.ogg")
	if err != nil {
		t.Fatal(err)
	}
	straight, err := openStream(downloaded(b), 0)
	if err != nil {
		t.Fatal(err)
	}
	// 编码器会把文件补齐到最后一个块。
	if n := straight.Len(); straight.SampleRate() != 44100 || n < 5*44100 || n > 5*44100+1024 {
		t.Fatalf("rate %d, length %d", straight.SampleRate(), n)
	}
	var ref []float32
	buf := make([]float32, 4096)
	for {
		n, err := straight.Read(buf)
		ref = append(ref, buf[:n]...)
		if err != nil {
			break
		}
	}
	if int64(len(ref)) < 5*44100*2 {
		t.Fatalf("decoded %d samples", len(ref))
	}
	s, err := openStream(downloaded(b), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range []int64{0, 4096, 50000, 123457, 200000} {
		if err := s.SetPosition(frame); err != nil {
			t.Fatal(err)
		}
		n, err := s.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		// 跳过第一个块，它与顺序解码此前的内容重叠。
		if d := maxDiff(buf[n/2:n], ref[frame*2+int64(n/2):]); d > 0.001 {
			t.Errorf("seek to %d: off by up to %.4f", frame, d)
		}
	}
}

// 边下边播时不等待文件末尾，使用音源给出的时长；
// 只有请求跳转时才等待剩余部分。
func TestOggComingIn(t *testing.T) {
	b, err := os.ReadFile("testdata/seek.ogg")
	if err != nil {
		t.Fatal(err)
	}
	dl := downloaded(b)
	dl.done = false
	s, err := openStream(dl, 4000)
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 4*44100 {
		t.Fatalf("length %d: not what the source said", s.Len())
	}
	buf := make([]float32, 4096)
	if _, err := s.Read(buf); err != nil {
		t.Fatal(err)
	}
	dl.mu.Lock()
	dl.done = true
	dl.cond.Broadcast()
	dl.mu.Unlock()
	if err := s.SetPosition(100000); err != nil {
		t.Fatal(err)
	}
	if s.Len() < 5*44100 {
		t.Fatalf("length %d once it could tell", s.Len())
	}
	if _, err := s.Read(buf); err != nil {
		t.Fatal(err)
	}
}

// 频谱只保留最近数秒的解码内容，与音频总长无关：数小时后仍测量当前播放内容，
// 忘记很久以前的内容，并在跳回后重新测量。
func TestSpectrumKeepsRecentChunks(t *testing.T) {
	const rate = 44100
	s := newSpectrum(rate)
	if keep := time.Duration(len(s.ring)) * fftSize * time.Second / rate; keep < spectrumKeep || keep > spectrumKeep+time.Second {
		t.Fatalf("keeps %v of chunks, want about %v", keep, spectrumKeep)
	}
	tone := func(at int64, frames int) {
		stereo := make([]float32, frames*2)
		for i := range frames {
			v := float32(0.5 * math.Sin(2*math.Pi*440*float64(at+int64(i))/rate))
			stereo[2*i], stereo[2*i+1] = v, v
		}
		s.feed(at, stereo)
	}
	measured := func(at time.Duration) bool {
		_, ok := s.at(int64(at.Seconds() * rate))
		return ok
	}

	// 模拟有声书跳到 10 小时处的续播位置。
	start := int64(10 * 60 * 60 * rate)
	tone(start, 30*rate)
	end := time.Duration(start/rate)*time.Second + 30*time.Second
	if !measured(end - time.Second) {
		t.Error("a second before the end decoded isn't measured")
	}
	if measured(end - 25*time.Second) {
		t.Error("25 seconds before the end decoded is still kept")
	}
	if measured(end + time.Second) {
		t.Error("what isn't decoded yet is measured")
	}
	if !measured(end - spectrumKeep + time.Second) {
		t.Errorf("%v before the end decoded isn't kept", spectrumKeep-time.Second)
	}

	// 跳回会重新解码并测量。
	back := time.Duration(start/rate)*time.Second + 2*time.Second
	tone(int64(back.Seconds()*rate), rate)
	if !measured(back + 500*time.Millisecond) {
		t.Error("what plays after a seek back isn't measured")
	}
}
